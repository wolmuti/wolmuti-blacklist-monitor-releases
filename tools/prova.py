#!/usr/bin/env python3
"""Prova i pacchetti veri sul computer dove gira: installa, avvia, controlla le liste, aggiorna, disinstalla.
python3 tools/prova.py CARTELLA_VECCHIA CARTELLA_NUOVA VERSIONE [TIPO...]
VERSIONE è quella nuova. La versione vecchia è lo stesso programma che si dichiara 0.0.9.
Le liste vere ricevono poche domande, sugli indirizzi di prova pubblici (127.0.0.2).
I pacchetti vanno creati con --site http://127.0.0.1:7080 e una chiave di prova: nulla arriva a wolmuti.com.
Su Linux va eseguito come root. Le schermate finiscono in ./schermate."""
import glob, http.cookiejar, http.server, json, os, platform, shutil, subprocess, sys, tempfile, threading, time, urllib.error, urllib.parse, urllib.request, zipfile

OLD, NEW, V = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2]), sys.argv[3]
S = {'Windows': 'win', 'Darwin': 'mac'}.get(platform.system(), 'linux')
# platform.machine() su Windows ARM può dire AMD64 quando Python è emulato
ARM = 'ARM64' in (os.environ.get('PROCESSOR_ARCHITEW6432', ''), os.environ.get('PROCESSOR_ARCHITECTURE', '')) or platform.machine().lower() in ('arm64', 'aarch64') or os.environ.get('PROVA_ARM') == '1'
A = 'arm64' if ARM else 'x64'
OV = os.path.basename(glob.glob(glob.escape(OLD) + '/WolmutiBlacklistMonitor_*_macOS_universal.zip')[0])[len('WolmutiBlacklistMonitor_'):-len('_macOS_universal.zip')]
KINDS = sys.argv[4:] or {'win': ['portatile', 'utente', 'tutti', 'passaggio'], 'mac': ['app'], 'linux': ['portatile', 'deb']}[S]
SHOTS = os.path.abspath('schermate'); os.makedirs(SHOTS, exist_ok=True)
bad, LOG, serve = [], [], {'dir': NEW}

def ok(n, c, extra=''):
    print(('ok   ' if c else 'FAIL ') + n + (f'  [{extra}]' if extra != '' else ''), flush=True)
    if not c: bad.append(n)
    return c

class Site(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def out(self, c, b, t='application/json'):
        self.send_response(c); self.send_header('Content-Type', t); self.send_header('Content-Length', str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_POST(self): LOG.append(self.path + ' ' + self.rfile.read(int(self.headers.get('Content-Length', 0))).decode()); self.out(200, b'{"ok":true}')
    def do_DELETE(self): self.out(200, b'{}')
    def do_GET(self):
        if self.headers.get('User-Agent', '').startswith('Go-http-client'): return self.out(403, b'') # come fa wolmuti.com
        if '/versione' in self.path: return self.out(200, json.dumps({'versione': V}).encode())
        p = os.path.join(serve['dir'], os.path.basename(urllib.parse.unquote(self.path)))
        if self.path.startswith('/scarica/') and os.path.isfile(p): return self.out(200, open(p, 'rb').read(), 'application/octet-stream')
        self.out(404, b'{}')

def run(*c, t=180, **k):
    r = subprocess.run(c, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=t, **k)
    r.text = r.stdout.decode('utf-8', 'replace').strip(); return r

def shot(n):
    f = f'{SHOTS}/{n}.png'
    try:
        if S == 'win': run('powershell', '-NoProfile', '-Command', "Add-Type -A System.Windows.Forms,System.Drawing;$b=[Windows.Forms.Screen]::PrimaryScreen.Bounds;$i=New-Object Drawing.Bitmap $b.Width,$b.Height;[Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size);$i.Save('%s')" % f)
        elif S == 'mac': run('screencapture', '-x', f, t=30)
    except Exception as e: print('     schermata non riuscita:', e)

def instance(d, t=60):
    end = time.time() + t
    while time.time() < end:
        try:
            return json.load(open(d + '/istanza.json'))
        except (OSError, ValueError): pass
        time.sleep(.4)

def client(i):
    o = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())); u = f"http://127.0.0.1:{i['port']}"
    for n in range(20):
        try: o.open(f"{u}/?k={i['token']}", timeout=5).read(); break
        except OSError:
            if n == 19: raise
            time.sleep(.5)
    def f(p, b=None):
        q = urllib.request.Request(u + '/api/' + p, data=None if b is None else json.dumps(b).encode(), headers={'Content-Type': 'application/json', 'Origin': u})
        try: return json.loads(o.open(q, timeout=60).read() or b'null')
        except urllib.error.HTTPError as e: return {'errore': f'{e.code} {e.read().decode()}'}
    return f

def install(kind, T):
    """Installa la versione vecchia; restituisce programma, comando da terminale, cartella dei dati."""
    P = f'{OLD}/WolmutiBlacklistMonitor_{OV}_'; h = os.path.expanduser('~')
    if S == 'win':
        L = os.environ['LOCALAPPDATA']
        if kind in SETUP:
            # WBM_NOASK risponde al posto della persona: me = solo per me, all = per tutti
            os.environ['WBM_NOASK'] = 'all' if kind == 'tutti' else 'me'
            r = run(f'{P}Windows_{A}_Setup.exe', '/S'); ok('installer', r.returncode == 0, r.returncode)
            if kind == 'passaggio': os.environ['WBM_NOASK'] = 'all'
            b = TUTTI if kind == 'tutti' else UTENTE; ok('collegamento nel menu', os.path.exists(menu(kind == 'tutti')))
            return b + '\\WolmutiBlacklistMonitor.exe', b + '\\wbm.exe', L + '\\Wolmuti Blacklist Monitor'
        zipfile.ZipFile(f'{P}Windows_{A}_Portable.zip').extractall(T); b = T + '\\WolmutiBlacklistMonitor'; os.makedirs(b + '\\dati-data', exist_ok=True)
        return b + '\\WolmutiBlacklistMonitor.exe', b + '\\wbm.exe', b + '\\dati-data'
    if S == 'mac':
        run('ditto', '-xk', P + 'macOS_universal.zip', T); b = T + '/Wolmuti Blacklist Monitor.app'
        r = run('codesign', '--verify', '--deep', '--strict', b); ok('app integra (codesign)', r.returncode == 0, r.text)
        r = run('plutil', '-lint', b + '/Contents/Info.plist'); ok('Info.plist valido', r.returncode == 0, r.text)
        e = b + '/Contents/MacOS/' + run('plutil', '-extract', 'CFBundleExecutable', 'raw', b + '/Contents/Info.plist').text; return e, e, h + '/Library/Application Support/Wolmuti Blacklist Monitor'
    if kind in ('deb', 'rpm'):
        r = run(*(['dpkg', '-i'] if kind == 'deb' else ['dnf', '-y', '-q', 'install']), f'{P}Linux_{A}.{kind}'); ok('pacchetto .' + kind, r.returncode == 0, r.text[-120:] if r.returncode else '')
        return '/usr/bin/wolmuti-blacklist-monitor', '/usr/bin/wbm', (os.environ.get('XDG_DATA_HOME') or h + '/.local/share') + '/wolmuti-blacklist-monitor'
    run('tar', 'xzf', f'{P}Linux_{A}_Portable.tar.gz', '-C', T); b = T + '/WolmutiBlacklistMonitor'; os.makedirs(b + '/dati-data', exist_ok=True)
    e = b + '/wolmuti-blacklist-monitor'; return e, e, b + '/dati-data'

SETUP = ('utente', 'tutti', 'passaggio')
if S == 'win': UTENTE, TUTTI = os.environ['LOCALAPPDATA'] + '\\Programs\\Wolmuti Blacklist Monitor', os.environ.get('ProgramW6432', os.environ['ProgramFiles']) + '\\Wolmuti Blacklist Monitor'
def menu(tutti): return os.environ['ProgramData' if tutti else 'APPDATA'] + '\\Microsoft\\Windows\\Start Menu\\Programs\\Wolmuti Software\\Wolmuti Blacklist Monitor.lnk'
def voce(r): return run('reg', 'query', r + r'\Software\Microsoft\Windows\CurrentVersion\Uninstall\WolmutiBlacklistMonitor', '/reg:64').returncode == 0

def autostart():
    """Il comando registrato per l'avvio con il computer, vuoto se non c'è."""
    if S == 'win':
        r = run('reg', 'query', r'HKCU\Software\Microsoft\Windows\CurrentVersion\Run', '/v', 'WolmutiBlacklistMonitor'); return r.text if r.returncode == 0 else ''
    ps = ['~/Library/LaunchAgents/com.wolmuti.blacklist-monitor.plist'] if S == 'mac' else [(os.environ.get('XDG_CONFIG_HOME') or '~/.config') + '/autostart/wolmuti-blacklist-monitor.desktop']
    return '\n'.join(open(p, encoding='utf-8').read() for p in map(os.path.expanduser, ps) if os.path.exists(p))

def prova(kind):
    print(f'\n== {platform.platform()} {A}: {kind}', flush=True)
    T = tempfile.mkdtemp(prefix='wbm'); exe, cli, data = install(kind, T)
    if not ok('programma al suo posto', os.path.exists(exe), exe): return
    # 127.0.0.2 è l'indirizzo di prova che ogni lista dichiara sempre presente
    r = run(cli, '127.0.0.2'); ok('comando da terminale: trova l\'indirizzo di prova', r.returncode == 1, f'{r.returncode} ' + r.text.replace('\n', ' | ')[:300])
    r = run(cli, 'non valido'); ok('comando da terminale: rifiuta un dato sbagliato', r.returncode == 2, r.returncode)
    p = subprocess.Popen([exe, '-background'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    i = instance(data)
    if not ok('avvio', bool(i)): p.kill(); return
    f = client(i); n = len(LOG); f('license', {'daily': False}); s = f('state'); ok('condizioni accettate', s['accepted']); old = s['version']
    r = f('boxes', {'email': 'prova@example.com', 'ip': '8.8.8.8', 'owner': 'me'}); ok('casella aggiunta', 'id' in r, r)
    b = {}
    for _ in range(60):
        time.sleep(1); s = f('state'); b = s['boxes'][0] if s['boxes'] else {}
        if b.get('lastCheck') and not b['busy']: break
    st = {x['list']: x['state'] for x in b.get('results') or []}
    ok('liste controllate', len(st) == sum(l['on'] for l in s['lists']) == 10 and any(v != 'unknown' for v in st.values()), st)
    ok('cause controllate', {c['id']: c['state'] for c in b.get('causes') or []}.get('spf') == 'bad' or bool(b.get('causes')), [(c['id'], c['code']) for c in b.get('causes') or []])
    ok('liste con condizioni spente', all(not l['on'] for l in s['lists'] if l['consent']))
    r = f('settings', {'autostart': True}); ok('avvio con il computer: si attiva', os.path.basename(exe) in autostart(), r['errore'] if 'errore' in r else autostart()[-160:])
    if S != 'linux': # finestra: aprire il programma una seconda volta mostra quella già attiva
        subprocess.Popen([exe], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL); time.sleep(12)
        ok('finestra aperta nel browser', os.path.isdir(data + '/finestra') and bool(os.listdir(data + '/finestra'))); shot(f'{S}-{A}-{kind}-finestra')
    # aggiornamento
    c = f('update/check', {}); r = f('update/install', {}); ok('aggiornamento avviato', 'errore' not in (r or {}), r)
    s = {}
    for _ in range(90):
        time.sleep(1)
        try:
            j = instance(data, 1)
            if j: f = client(j); s = f('state')
            if s.get('version') == V: break
        except (OSError, ValueError): pass
    if not ok(f'aggiornato da {old} a {V}', s.get('version') == V, s.get('version') or c):
        try: print(open(data + '/wolmuti-blacklist-monitor.log', encoding='utf-8').read()[-1500:])
        except OSError: pass
    else: ok('dopo l\'aggiornamento restano casella e risultati', len(s['boxes']) == 1 and bool(s['boxes'][0]['lastCheck']) and s['settings']['autostart'], len(s['boxes']))
    ok('nessun dato oltre ai messaggi anonimi', all('8.8.8.8' not in x and 'prova@' not in x and 'example.com' not in x for x in LOG[n:]), LOG[n:])
    if kind == 'passaggio':
        time.sleep(3); ok('copia del solo utente tolta', not os.path.exists(UTENTE) and not voce('HKCU') and not os.path.exists(menu(False)))
        exe, cli = TUTTI + '\\WolmutiBlacklistMonitor.exe', TUTTI + '\\wbm.exe'; ok('avvio con il computer: segue la copia nuova', TUTTI.lower() in autostart().lower(), autostart()[-160:])
    if kind in SETUP: ok('una sola copia, nel posto giusto', os.path.exists(UTENTE) == (kind == 'utente') and os.path.exists(TUTTI) == (kind != 'utente') and voce('HKLM') == (kind != 'utente') and os.path.exists(menu(kind != 'utente')))
    if kind in ('deb', 'rpm'): ok('gruppo nel menu', os.path.exists('/etc/xdg/menus/applications-merged/wolmuti-blacklist-monitor.menu'))
    ok('programma al posto giusto', os.path.isfile(exe) and os.path.basename(exe) in autostart())
    if S == 'win':
        for x in (exe, cli) + ((os.path.dirname(exe) + '\\uninstall.exe',) if kind in SETUP else ()):
            r = run('powershell', '-NoProfile', '-Command', f"$s=Get-AuthenticodeSignature '{x}'; \"$($s.Status) $($s.SignerCertificate.Subject)\""); ok('firma wolmuti intatta: ' + os.path.basename(x), 'Fly System di Toto Alex' in r.text and 'HashMismatch' not in r.text and 'NotSigned' not in r.text, r.text)
    f('settings', {'autostart': False}); ok('avvio con il computer: si toglie', not autostart())
    if S == 'mac': r = run('codesign', '--verify', '--deep', '--strict', exe.split('/Contents/')[0]); ok('app aggiornata integra (codesign)', r.returncode == 0, r.text)
    f('quit', {}); time.sleep(3)
    r = run(exe, '-version'); ok('versione dichiarata', V in r.text or S == 'win', r.text)
    # disinstallazione
    if kind in SETUP:
        run(os.path.dirname(exe) + '\\uninstall.exe', '/S'); time.sleep(12)
        ok('disinstallato', not os.path.exists(os.path.dirname(exe))); ok('i dati restano', os.path.exists(data + '/impostazioni.json'))
        ok('voce di Windows tolta', not voce('HKCU') and not voce('HKLM')); ok('gruppo del menu tolto', not os.path.exists(os.path.dirname(menu(True))) and not os.path.exists(os.path.dirname(menu(False))))
    elif kind in ('deb', 'rpm'):
        run(*(['dpkg', '-r'] if kind == 'deb' else ['rpm', '-e']), 'wolmuti-blacklist-monitor'); ok('disinstallato', not os.path.exists(exe) and not os.path.lexists(cli) and not os.path.exists('/etc/xdg/menus/applications-merged/wolmuti-blacklist-monitor.menu')); ok('i dati restano', os.path.exists(data + '/impostazioni.json'))
    if kind in SETUP + ('deb', 'rpm') or S == 'mac': shutil.rmtree(data, ignore_errors=True)

if __name__ == '__main__':
    if S == 'win': sys.stdout.reconfigure(encoding='utf-8')
    w = http.server.ThreadingHTTPServer(('127.0.0.1', 7080), Site); threading.Thread(target=w.serve_forever, daemon=True).start()
    for k in KINDS:
        try: prova(k)
        except Exception as e:
            import traceback; traceback.print_exc(); bad.append(f'{k}: {e}')
    print('\nNON RIUSCITE: ' + ', '.join(bad) if bad else '\nTutto riuscito'); sys.exit(bool(bad))
