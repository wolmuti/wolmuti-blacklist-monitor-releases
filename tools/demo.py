#!/usr/bin/env python3
"""Crea la demo per la pagina del programma: python3 tools/demo.py CARTELLA
È la vera finestra di web/ con dati inventati (tools/demo/finto.js). La lingua si sceglie con #it, #en, #fr, #pt, #es."""
import json, os, re, shutil, sys
R = os.path.dirname(os.path.dirname(os.path.abspath(__file__))); O = os.path.abspath(sys.argv[1])
rd = lambda p: open(f'{R}/{p}', encoding='utf-8').read()
L = ('it', 'en', 'fr', 'pt', 'es')
liste = [{'id': m[1], 'name': m[2], 'domain': 'Domain: true' in m[0], 'consent': 'Consent: true' in m[0], 'on': 'Consent: true' not in m[0], 'terms': '#'} for m in re.finditer(r'\{ID: "([\w-]+)", Name: "([^"]+)"[^\n]*', rd('motore/liste.go'))]
dati = {'versione': re.search(r'version\s*=\s*"([^"]+)"', rd('main.go'))[1], 'liste': liste, 'lingue': {l: json.loads(rd(f'web/lang/{l}.json')) for l in L},
        'licenze': {l: rd(f'legal/LICENZA-{l.upper()}.txt') for l in L}, 'componenti': rd('legal/THIRD-PARTY.txt'), 'posta': json.loads(rd('tools/demo/posta.json'))}
os.makedirs(O, exist_ok=True)
for d in ('fonts', 'img'): shutil.copytree(f'{R}/web/{d}', f'{O}/{d}', dirs_exist_ok=True)
for f in ('app.js', 'style.css'): shutil.copy(f'{R}/web/{f}', O)
shutil.copy(R + '/tools/demo/finto.js', O)
open(O + '/dati.js', 'w', encoding='utf-8').write('const DATI = ' + json.dumps(dati, ensure_ascii=False, indent=1) + ';\n')
h = rd('web/index.html'); s = '<script src="app.js"></script>'; assert s in h
open(O + '/index.html', 'w', encoding='utf-8').write(h.replace(s, '<script src="dati.js"></script><script src="finto.js"></script>' + s))
