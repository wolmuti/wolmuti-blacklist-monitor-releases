#!/usr/bin/env python3
"""Crea tutti i pacchetti da Linux: python3 tools/build.py VERSIONE CARTELLA [--site URL] [--pubkey CHIAVE] [--label VERSIONE] [--chiavi CARTELLA]
--chiavi CARTELLA (da «go run -C tools/firma . chiavi CARTELLA») firma Windows, .deb e .rpm e mette la chiave degli aggiornamenti.
--label serve solo alle prove: il programma dichiara un'altra versione, così si prova l'aggiornamento.
Servono: go, makensis, osslsigncode, nfpm, go-winres, rcodesign, google-chrome (icone), ImageMagick."""
import argparse, glob, json, os, re, shlex, shutil, struct, subprocess, tarfile, tempfile, zipfile
from concurrent.futures import ThreadPoolExecutor
R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
a = argparse.ArgumentParser(); a.add_argument('version'); a.add_argument('out'); a.add_argument('--site'); a.add_argument('--pubkey'); a.add_argument('--label'); a.add_argument('--chiavi'); a = a.parse_args()
V, OUT, SHORT = a.version, os.path.abspath(a.out), a.version.split('-')[0]
W = tempfile.mkdtemp(prefix='wbm-'); os.makedirs(OUT, exist_ok=True)
os.environ['PATH'] += ':' + os.path.expanduser('~/go/bin')
run = lambda *c, **k: subprocess.run(c, check=True, stdout=subprocess.DEVNULL, **k)
rd = lambda p: open(os.path.join(R, p), encoding='utf-8').read()
L = ['IT', 'EN', 'FR', 'PT', 'ES']
PDF = [f'Wolmuti-Blacklist-Monitor-{V}-{l}.pdf' for l in L]
CH = os.path.abspath(a.chiavi) if a.chiavi else ''
if CH: a.pubkey = next(x.split()[1] for x in open(CH + '/pubbliche.txt') if x.startswith('aggiornamenti '))
GS = os.environ.pop('GOOGLE_SECRET', '').strip()  # accesso con Google: senza, Gmail usa la password per app
if GS and not re.fullmatch(r'[\w-]{20,80}', GS): raise SystemExit('GOOGLE_SECRET non valido')
P = f'{OUT}/WolmutiBlacklistMonitor_{V}_'

# prima le prove: se una fallisce non si crea nessun pacchetto
for f in PDF:
    if not os.path.exists(f'{R}/docs/{f}'): raise SystemExit(f'manca docs/{f}: esegui prima tools/manuale.py')
run('go', 'vet', './...', cwd=R); subprocess.run(['go', 'test', './...'], check=True, cwd=R)

# icone
os.makedirs(W + '/ic')
def png(n): return f'{W}/ic/{n}.png'
open(W + '/ic/i.html', 'w').write('<style>*{margin:0}svg{display:block;width:1024px;height:1024px}</style>' + rd('web/img/icon.svg'))
run('google-chrome', '--headless=new', '--no-sandbox', '--hide-scrollbars', '--default-background-color=00000000', '--window-size=1024,1024', '--user-data-dir=' + W + '/cr', '--screenshot=' + png(1024), 'file://' + W + '/ic/i.html', stderr=subprocess.DEVNULL)
for n in (16, 32, 48, 64, 128, 256, 512): run('convert', png(1024), '-resize', f'{n}x{n}', png(n))
run('convert', *[png(n) for n in (16, 32, 48, 64, 128, 256)], W + '/ic/icon.ico')
ch = b''.join(t + struct.pack('>I', 8 + len(d)) + d for t, d in ((t, open(png(n), 'rb').read()) for t, n in ((b'ic11', 32), (b'ic12', 64), (b'ic07', 128), (b'ic08', 256), (b'ic09', 512), (b'ic10', 1024))))
open(W + '/ic/icon.icns', 'wb').write(b'icns' + struct.pack('>I', 8 + len(ch)) + ch)
run('convert', '-size', '164x314', 'xc:#0b1f3a', '(', png(256), '-resize', '110x110', ')', '-gravity', 'north', '-geometry', '+0+60', '-composite', '(', R + '/web/img/wolmuti-simbolo-scuro.png', '-resize', '40x40', ')', '-gravity', 'south', '-geometry', '+0+24', '-composite', '-type', 'truecolor', 'BMP3:' + W + '/ic/side.bmp')

# risorse di Windows (icona, versione)
res = {"RT_GROUP_ICON": {"APP": {"0000": "ic/icon.ico"}}, "RT_MANIFEST": {"#1": {"0409": {"identity": {"name": "Wolmuti Blacklist Monitor", "version": SHORT + ".0"}, "description": "Wolmuti Blacklist Monitor", "minimum-os": "win10", "execution-level": "as invoker", "dpi-awareness": "per monitor v2", "long-path-aware": True}}},
       "RT_VERSION": {"#1": {"0000": {"fixed": {"file_version": SHORT + ".0", "product_version": SHORT + ".0"}, "info": {"0409": {"CompanyName": "wolmuti", "FileDescription": "Wolmuti Blacklist Monitor BETA", "FileVersion": V, "LegalCopyright": "© 2026 wolmuti", "ProductName": "Wolmuti Blacklist Monitor", "ProductVersion": V, "OriginalFilename": "WolmutiBlacklistMonitor.exe"}}}}}}
json.dump(res, open(W + '/winres.json', 'w'))
run('go-winres', 'make', '--in', W + '/winres.json', '--out', R + '/rsrc', '--arch', 'amd64,arm64', cwd=R)

ld = f'-s -w -X main.version={a.label or V}' + (f' -X main.siteURL={a.site}' if a.site else '') + (f' -X main.updateKey={a.pubkey}' if a.pubkey else '') + (f' -X main.googleSecret={GS}' if GS else '')
def build(goos, arch, out, extra='', pkg='.'):
    run('go', 'build', '-trimpath', '-ldflags', ld + extra, '-o', out, pkg, cwd=R, env={**os.environ, 'CGO_ENABLED': '0', 'GOOS': goos, 'GOARCH': arch})
try:
    with ThreadPoolExecutor(3) as ex:
        list(ex.map(lambda t: build(*t), [*[t for g in ('amd64', 'arm64') for t in (('windows', g, f'{W}/win-{g}.exe', ' -H windowsgui'), ('windows', g, f'{W}/wincli-{g}.exe'))], ('linux', 'amd64', W + '/lin-amd64'), ('linux', 'arm64', W + '/lin-arm64'), ('darwin', 'amd64', W + '/mac-amd64'), ('darwin', 'arm64', W + '/mac-arm64')]))
finally:
    for g in ('amd64', 'arm64'):
        if os.path.exists(f'{R}/rsrc_windows_{g}.syso'): os.remove(f'{R}/rsrc_windows_{g}.syso')

AVVIO = json.load(open(R + '/packaging/avvio.json', encoding='utf-8'))
def docs(d, k):
    for f in ('LICENZA-LICENSE.txt', 'THIRD-PARTY.txt'): shutil.copy(f'{R}/legal/{f}', d)
    for f in PDF: shutil.copy(f'{R}/docs/{f}', d)
    if k:
        t = rd('packaging/README.txt').replace('@VER@', V)
        for l in L: t = t.replace(f'@{l}@', '\n'.join('   ' + x for x in AVVIO[k][l]))
        open(d + '/LEGGIMI-README.txt', 'w', encoding='utf-8-sig', newline='\r\n').write(t)
def portable(name, k, root='WolmutiBlacklistMonitor'):
    d = f'{W}/{name}/{root}'; os.makedirs(d + '/dati-data'); docs(d, k)
    open(d + '/dati-data/LEGGIMI-README.txt', 'w', encoding='utf-8-sig', newline='\r\n').write('\n'.join(AVVIO['dati'][l] for l in L) + '\n')
    return d
def zipdir(root, out):
    with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        for b, ds, fs in sorted(os.walk(root)):
            for f in sorted(fs): z.write(os.path.join(b, f), os.path.relpath(os.path.join(b, f), root))
def tardir(root, out):
    def own(i): i.uid = i.gid = 0; i.uname = i.gname = 'root'; return i
    with tarfile.open(out, 'w:gz') as t:
        for n in os.listdir(root): t.add(f'{root}/{n}', n, filter=own)

# Windows: firma con il nostro certificato, anche del programma che disinstalla
FIRMA = ['osslsigncode', 'sign', '-certs', CH + '/windows.crt', '-key', CH + '/windows.key', '-h', 'sha256', '-n', 'Wolmuti Blacklist Monitor', '-i', 'https://wolmuti.com']
open(W + '/firma.sh', 'w').write('#!/bin/sh\nset -e\n' + (shlex.join(FIRMA) + ' -in "$1" -out "$1.f" >/dev/null\nmv "$1.f" "$1"\n' if CH else ''))
firma = lambda f: run('sh', W + '/firma.sh', f)
for f in glob.glob(W + '/win*.exe'): firma(f)
os.makedirs(W + '/lic')
for l in L: open(f'{W}/lic/{l}.txt', 'w', encoding='utf-8-sig', newline='\r\n').write(rd(f'legal/LICENZA-{l}.txt'))
for go, m in (('amd64', 'x64'), ('arm64', 'arm64')):
    d = portable('win-' + go, 'windows')
    shutil.copy(f'{W}/win-{go}.exe', d + '/WolmutiBlacklistMonitor.exe'); shutil.copy(f'{W}/wincli-{go}.exe', d + '/wbm.exe')
    zipdir(os.path.dirname(d), f'{P}Windows_{m}_Portable.zip')
    run('makensis', '-V2', f'-DVERSION={V}', f'-DVI={SHORT}.0', f'-DOUT={P}Windows_{m}_Setup.exe', f'-DSRC={d}', f'-DRES={W}/ic', f'-DLIC={W}/lic', f'-DARCH={m}', f'-DFIRMA={W}/firma.sh', R + '/packaging/installer.nsi'); firma(f'{P}Windows_{m}_Setup.exe')

# Linux
for go, m in (('amd64', 'x64'), ('arm64', 'arm64')):
    d = portable('linp-' + go, 'linux')
    shutil.copy(W + '/lin-' + go, d + '/wolmuti-blacklist-monitor'); os.chmod(d + '/wolmuti-blacklist-monitor', 0o755)
    tardir(os.path.dirname(d), f'{P}Linux_{m}_Portable.tar.gz')
    c = [{'src': d + '/wolmuti-blacklist-monitor', 'dst': '/usr/bin/wolmuti-blacklist-monitor'}, {'src': '/usr/bin/wolmuti-blacklist-monitor', 'dst': '/usr/bin/wbm', 'type': 'symlink'}, {'src': R + '/packaging/wolmuti-blacklist-monitor.desktop', 'dst': '/usr/share/applications/wolmuti-blacklist-monitor.desktop'}, {'src': R + '/packaging/wolmuti-blacklist-monitor.menu', 'dst': '/etc/xdg/menus/applications-merged/wolmuti-blacklist-monitor.menu'}, {'src': R + '/packaging/wolmuti-blacklist-monitor.directory', 'dst': '/usr/share/desktop-directories/wolmuti-blacklist-monitor.directory'}, {'src': R + '/web/img/icon.svg', 'dst': '/usr/share/icons/hicolor/scalable/apps/wolmuti-blacklist-monitor.svg'}, {'src': png(256), 'dst': '/usr/share/icons/hicolor/256x256/apps/wolmuti-blacklist-monitor.png'}]
    c += [{'src': f'{d}/{f}', 'dst': '/usr/share/doc/wolmuti-blacklist-monitor/' + f} for f in PDF + ['LICENZA-LICENSE.txt', 'THIRD-PARTY.txt']]
    cfg = {'name': 'wolmuti-blacklist-monitor', 'arch': go, 'platform': 'linux', 'version': a.label or V, 'maintainer': 'wolmuti <support@wolmuti.com>', 'vendor': 'wolmuti', 'homepage': 'https://wolmuti.com', 'license': 'Proprietary (free)', 'section': 'mail', 'description': 'Wolmuti Blacklist Monitor BETA\nChecks whether a mailbox is on the spam lists, prepares the removal requests and finds spam in the inbox. Controlla se una casella è nelle liste spam, prepara le richieste di rimozione e trova lo spam ricevuto.', 'contents': c,
           'overrides': {'deb': {'recommends': ['libnotify-bin', 'xdg-utils']}, 'rpm': {'recommends': ['libnotify', 'xdg-utils']}}}
    if CH:
        for k in ('deb', 'rpm'): cfg[k] = {'signature': {'key_file': CH + '/pacchetti.key'}}
    json.dump(cfg, open(f'{W}/nfpm-{go}.yaml', 'w'))
    for k in ('deb', 'rpm'): run('nfpm', 'package', '-f', f'{W}/nfpm-{go}.yaml', '-p', k, '-t', f'{P}Linux_{m}.{k}')

# macOS: binario universale (Intel e Apple Silicon) e firma ad hoc
m = f'{W}/mac'; C = m + '/Wolmuti Blacklist Monitor.app/Contents'
for s in ('MacOS', 'Resources'): os.makedirs(f'{C}/{s}')
def fat(x, arm, out):
    off, hdr, body = 1 << 14, struct.pack('>II', 0xCAFEBABE, 2), b''
    for cpu, sub, f in ((0x01000007, 3, x), (0x0100000C, 0, arm)):
        b = open(f, 'rb').read(); hdr += struct.pack('>IIIII', cpu, sub, off + len(body), len(b), 14); body += b + b'\0' * (-len(b) % (1 << 14))
    open(out, 'wb').write(hdr.ljust(off, b'\0') + body); os.chmod(out, 0o755)
fat(W + '/mac-amd64', W + '/mac-arm64', C + '/MacOS/wolmuti-blacklist-monitor')
open(C + '/Info.plist', 'w').write(rd('packaging/Info.plist').replace('@SHORT@', SHORT)); shutil.copy(W + '/ic/icon.icns', C + '/Resources/icon.icns')
docs(C + '/Resources', None)
run('rcodesign', 'sign', m + '/Wolmuti Blacklist Monitor.app', stderr=subprocess.DEVNULL)
docs(m, 'mac'); zipdir(m, P + 'macOS_universal.zip')

shutil.copy(R + '/legal/LICENZA-LICENSE.txt', OUT)
for f in PDF: shutil.copy(f'{R}/docs/{f}', OUT)
shutil.rmtree(W)
import hashlib
fs = sorted(f for f in os.listdir(OUT) if f != 'SHA256.txt' and not f.endswith('_update.json'))
open(OUT + '/SHA256.txt', 'w', newline='\n').write(''.join(f'{hashlib.sha256(open(f"{OUT}/{f}", "rb").read()).hexdigest()}  {f}\n' for f in fs))
print('\n'.join(fs))
