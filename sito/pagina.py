#!/usr/bin/env python3
"""Crea ciò che serve a wolmuti.com: python3 sito/pagina.py
  sito/pagine/XX.html  contenuto delle cinque pagine; sito/voce.json  voce di «Software wolmuti»; sito/demo/  la demo.
Come si pubblica: SVILUPPO.md, «Sito»."""
import html, json, os, re, shutil, subprocess, sys
from testi import T
REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__))); L = ['it', 'en', 'fr', 'pt', 'es']
DATA = "2027-01-01"  # data della versione, da cambiare insieme a T["data"]
V = re.search(r'version\s*=\s*"([^"]+)"', open(REPO + '/main.go').read())[1]
REL = f'{REPO}/v{V}'; BASE = 'https://wolmuti.com/scarica/'; DEMO = '/demo/wolmuti-blacklist-monitor/'
# Questi file hanno lo stesso nome in altri programmi: si leggono da GitHub, non da /scarica/.
GIT = f'https://github.com/wolmuti/wolmuti-blacklist-monitor-releases/blob/main/v{V}/'
P = f'WolmutiBlacklistMonitor_{V}_'; sha = dict(reversed(x.split()) for x in open(REL + '/SHA256.txt'))
e = lambda s: html.escape(s, quote=False)
def pagina(l):
    i = L.index(l); t = lambda k: e(T[k][i])
    mb = lambda f: f'{os.path.getsize(f"{REL}/{f}") / 1e6:.1f}'.replace('.', '.' if l == 'en' else ',') + (' Mo' if l == 'fr' else ' MB')
    btn = lambda f, o, r: f'<a class="btn" href="{BASE}{f}">{t("per")} {o}</a><p class="req">{t(r)} · {mb(f)}</p>'
    li = lambda f, x: f'<li><a href="{BASE}{f}">{x}</a><span>{mb(f)}</span></li>'
    ul = lambda *x: '<ul class="alt">' + ''.join(x) + '</ul>'
    W = {a: (P + f'Windows_{a}_Setup.exe', P + f'Windows_{a}_Portable.zip') for a in ('x64', 'arm64')}
    det = lambda a, b: f'<details><summary>{t(a)}</summary>{b}</details>'
    nomi = {'it': 'Italiano', 'en': 'English', 'fr': 'Français', 'pt': 'Português', 'es': 'Español'}
    url = 'https://wolmuti.com/it/wolmuti-blacklist-monitor/' if l == 'it' else f'https://wolmuti.com/{l}/wolmuti-blacklist-monitor-{l}/'
    foto = lambda n, k: f'<figure><button><img src="{DEMO}schermate/{l}-{n}.jpg" width="1888" height="1280" loading="lazy" alt="{html.escape(T[k][i])}"></button><figcaption>{t(k)}</figcaption></figure>'
    # Novità: le stesse del programma, da web/lang.
    news = re.split(r'\n\n(?=\S+ [\d.]+-?\S*\n)', json.load(open(f'{REPO}/web/lang/{l}.json', encoding='utf-8'))['news_text'])
    nov = ''
    for n, x in enumerate(news):
        h, *r = [y for y in x.splitlines() if y.strip()]; punti = ''.join(f'<li>{e(y[2:])}</li>' for y in r if y.startswith('• ')); testo = ''.join(f'<p>{e(y)}</p>' for y in r if not y.startswith('• '))
        nov += f'<h3{" style=" + chr(34) + "margin-top:26px" + chr(34) if n else ""}>{e(h.split()[1])}</h3><p class="nota" style="margin:2px 0 0">{t("prima" if h.split()[1].startswith("0.1.") else "data")}</p>{testo}<ul>{punti}</ul>'
    lin = ''.join(li(P + f'Linux_{a}{x}', n) for a, x, n in (('x64', '.rpm', 'Fedora, openSUSE (.rpm)'), ('x64', '_Portable.tar.gz', t('port') + ' (.tar.gz)'), ('arm64', '.deb', 'ARM64: Ubuntu, Debian (.deb)'), ('arm64', '.rpm', 'ARM64: Fedora, openSUSE (.rpm)'), ('arm64', '_Portable.tar.gz', 'ARM64: ' + t('port').lower() + ' (.tar.gz)')))
    return f'''<div class="wbm" lang="{l}">
<section><h1>Wolmuti Blacklist Monitor <span class="beta">BETA</span></h1><p class="ver">{t('ver')} {V}</p><p class="lead">{t('lead')}</p>
<dl class="fatti">{''.join(f'<div><dt>{t(k)}</dt><dd>{t(k + "x")}</dd></div>' for k in ('f1', 'f2', 'f3'))}</dl>
<p class="prova"><button class="btn s" id="apri-demo">{t('demo')}</button><span>{t('demox')}</span></p></section>
<p class="av"><b>BETA.</b> {t('beta')}</p>
<section aria-label="Video"><div class="video"><span class="play"></span><span class="m">{t('video')}</span><small>{t('videox')}</small></div></section>
<section id="scarica"><h2>{t('scarica')}</h2><div class="box">
<div class="tabs" role="tablist" aria-label="{t('os')}" data-tuo="{t('tuo')}" hidden><button role="tab" id="t-win" aria-controls="p-win">Windows</button><button role="tab" id="t-mac" aria-controls="p-mac">macOS</button><button role="tab" id="t-lin" aria-controls="p-lin">Linux</button></div>
<div id="tel" class="nota" hidden>{t('tel')}<button class="btn s" id="copia" data-url="{url}" data-ok="{t('copiato')}" data-no="{t('copiano')}">{t('copia')}</button></div>
<div class="pan" id="p-win" role="tabpanel" aria-labelledby="t-win"><div id="w-x64">{btn(W['x64'][0], 'Windows', 'wreq')}{ul(li(W['x64'][1], t('port') + ' (.zip)'), li(W['arm64'][0], t('warm') + ' (.exe)'), li(W['arm64'][1], 'ARM: ' + t('port').lower() + ' (.zip)'))}</div>
<div id="w-arm" hidden>{btn(W['arm64'][0], 'Windows', 'wreqa')}{ul(li(W['arm64'][1], t('port') + ' (.zip)'), li(W['x64'][0], t('wx') + ' (.exe)'), li(W['x64'][1], 'Intel/AMD: ' + t('port').lower() + ' (.zip)'))}</div><p class="nota">{t('wadm')}</p></div>
<div class="pan" id="p-mac" role="tabpanel" aria-labelledby="t-mac">{btn(P + 'macOS_universal.zip', 'macOS', 'mreq')}<p class="nota">{t('mnota')}</p></div>
<div class="pan" id="p-lin" role="tabpanel" aria-labelledby="t-lin">{btn(P + 'Linux_x64.deb', 'Linux', 'lreq')}{ul(lin)}<p class="nota">{t('lnota')}</p></div>
</div><p class="nota">{t('accetti')}</p></section>
<section><h2>{t('nov')}</h2><div class="box">{nov}</div></section>
<section><h2>{t('sch')}</h2><div class="sch">{foto('inizio', 's1')}{foto('posta', 's2')}{foto('indirizzo', 's4')}{foto('richieste', 's3')}</div></section>
<section><h2>{t('man')}</h2><div class="man">{''.join(f'<a class="btn{"" if x == l else " s"}" lang="{x}" href="{BASE}Wolmuti-Blacklist-Monitor-{V}-{x.upper()}.pdf">{nomi[x]} (PDF)</a>' for x in L)}</div></section>
<section><h2>{t('lsa')}</h2>{det('dati', f'<p>{t("datix")}</p>')}{det('lic', f'<p>{t("licx")} <a href="{GIT}LICENZA-LICENSE.txt">{t("leggi")}</a></p>')}{det('imp', f'<p>{t("impx")} <a href="{GIT}SHA256.txt.asc">{t("fir")}</a> · <a href="{GIT}chiave-pubblica.asc">{t("chp")}</a></p><ul class="imp">' + ''.join(f'<li>{f}<code>{h}</code></li>' for f, h in sorted(sha.items()) if not f.startswith('LIC')) + '</ul>')}{det('mar', f'<p>{t("marx")}</p>')}{det('sic', f'<p>{t("sicx")}</p>')}{det('ass', f'<p>{t("assx")}</p>')}</section>
<dialog id="demo" aria-label="{t('demodi')}"><div><span><b class="m">{t('demodi')}</b><small>{t('demoy')}</small></span><button class="btn" id="chiudi-demo">{t('chiudi')}</button></div><iframe title="{t('demodi')}"></iframe></dialog><dialog id="zoom"><img alt=""><button class="btn">{t('chiudi')}</button></dialog></div>'''
def voce():
    pr = {'x64': ['processore Intel o AMD', 'Intel or AMD processor', 'processeur Intel ou AMD', 'processador Intel ou AMD', 'procesador Intel o AMD'], 'arm64': ['processore ARM', 'ARM processor', 'processeur ARM', 'processador ARM', 'procesador ARM']}
    ins = ['programma da installare', 'installer', 'programme à installer', 'programa para instalar', 'programa para instalar']
    por = ['portatile, si avvia senza installare', 'portable, runs without installing', 'portable, sans installation', 'portátil, sem instalar', 'portátil, sin instalar']
    f = []
    def metti(os_, nome, testi, **k):
        assert os.path.exists(f'{REL}/{nome}'), nome
        f.append({'os': os_, 'nome': nome, **dict(zip(L, testi)), **k})
    for a in pr:
        metti('windows', P + f'Windows_{a}_Setup.exe', [f'Windows 10/11 – {p} – {i}' for p, i in zip(pr[a], ins)])
        metti('windows', P + f'Windows_{a}_Portable.zip', [f'Windows 10/11 – {p} – {i}' for p, i in zip(pr[a], por)])
    metti('macos', P + 'macOS_universal.zip', T['mreq'])
    for a in pr:
        metti('linux', P + f'Linux_{a}.deb', [f'Ubuntu, Debian, Mint – {p} – .deb' for p in pr[a]])
        metti('linux', P + f'Linux_{a}.rpm', [f'Fedora, openSUSE – {p} – .rpm' for p in pr[a]])
        metti('linux', P + f'Linux_{a}_Portable.tar.gz', [f'Linux – {p} – {i}' for p, i in zip(pr[a], por)])
    for l, n in zip(L, ['Manuale in italiano', 'Manual in English', 'Manuel en français', 'Manual em português', 'Manual en español']):
        metti('manuale', f'Wolmuti-Blacklist-Monitor-{V}-{l.upper()}.pdf', [n + ' (PDF)'] * 5, lingua=l)
    metti('aggiornamento', P + 'update.json', ['Elenco firmato degli aggiornamenti', 'Signed update list', 'Liste signée des mises à jour', 'Lista assinada das atualizações', 'Lista firmada de actualizaciones'])
    return {'nome': 'Wolmuti Blacklist Monitor', 'nome_en': 'Wolmuti Blacklist Monitor', 'versione': V, 'data': DATA, 'repo': 'wolmuti/wolmuti-blacklist-monitor-releases', 'tag': 'v' + V,
            'pagina': 'https://wolmuti.com/it/wolmuti-blacklist-monitor/', 'youtube_it': '', 'youtube_en': '', 'demo': True, **{'descrizione_' + l: T['lead'][i] for i, l in enumerate(L)}, 'file': f}
if __name__ == '__main__':
    shutil.rmtree(REPO + '/sito/demo', ignore_errors=True); os.makedirs(REPO + '/sito/pagine', exist_ok=True)
    subprocess.run([sys.executable, REPO + '/tools/demo.py', REPO + '/sito/demo'], check=True)
    for l in L: open(f'{REPO}/sito/pagine/{l}.html', 'w', encoding='utf-8').write(re.sub(r'\n+', '\n', pagina(l)) + '\n')
    json.dump({'voce': voce(), 'desc': dict(zip(L, T['desc']))}, open(REPO + '/sito/voce.json', 'w', encoding='utf-8'), ensure_ascii=False, indent=1)
