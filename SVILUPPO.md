# Wolmuti Blacklist Monitor: come è fatto e come si compila

Controllo delle liste spam per Windows, macOS e Linux. Go senza cgo, interfaccia web locale in `web/`.

`motore/` controlla liste e cause e trova il server che spedisce. Non conosce finestra, file o lingua, quindi si può riusare in un servizio web. Il resto è il programma: `caselle.go` (caselle, controlli di ogni giorno, richieste), `store.go` (dati sul computer), `api.go` (finestra), `update.go` (aggiornamenti), `platform_*.go` (ciò che cambia fra i sistemi).

- Prove: `go vet ./... && go test -race ./...` (DNS finto: nessuna domanda alle liste)
- Immagini dei manuali: `node tools/anteprime.js CARTELLA_PLAYWRIGHT`
- Manuali in cinque lingue: `python3 tools/manuale.py` (testi in `tools/manuale/`)
- Sito: la cartella `sito/` contiene pagine, demo, voce di «Software wolmuti» e snippet di wolmuti.com. Per una nuova versione: aggiorna `sito/testi.py` (novità e data) e `DATA` in `sito/pagina.py`, lancia `python3 sito/pagina.py`, invia tutto su main; poi in WordPress metti la voce in «Software wolmuti», il codice del commit in `WOLMUTI_BM_COMMIT` dello snippet e il contenuto delle cinque pagine
- Demo cliccabile per il sito: `python3 tools/demo.py CARTELLA` (usa la finestra vera di `web/` con dati inventati; si rifà a ogni versione)
- Pacchetti: `python3 tools/build.py VERSIONE CARTELLA` (esegue prima le prove; servono osslsigncode, makensis, nfpm, go-winres, rcodesign, google-chrome, ImageMagick)
- Prove dei pacchetti su Windows, Mac e Linux veri, anche ARM: `tools/prova.py`. Su GitHub partono con un invio al ramo `prove` (`.github/workflows/controlli.yml`)
- Firma: `tools/firma` ricava tutte le chiavi da un solo segreto, `FIRMA_SEME`, che sta nei segreti di GitHub. La parte pubblica è in `packaging/chiavi-pubbliche.txt`
- Uscita di una versione: riuscite le prove, si invia main al ramo `versione`. GitHub crea i pacchetti, li firma e aggiunge la cartella `vX.Y.Z` a main (`.github/workflows/versione.yml`)
- Vulnerabilità: `govulncheck ./...`; chiavi dimenticate: `gitleaks dir .`

La versione si cambia in `main.go`, le novità in `web/lang/*.json` e `CHANGELOG.md`. Se cambiano le condizioni d'uso si alza anche `termsVersion`. `FIRMA_SEME` non va mai nel codice, nei registri o in chat, e non si cambia: le copie installate accettano solo aggiornamenti firmati con quelle chiavi.

## Regole sulle liste

- «Senza risposta» non diventa mai «libera». Per ogni lista il motore controlla anche un indirizzo che deve risultare presente e uno che non deve esserlo.
- Una lista con condizioni d'uso (`Consent`) resta spenta finché non la attiva l'utente.
- Il programma non invia richieste da solo e non compila i moduli dei siti.
- Alle liste vanno solo indirizzo del server e dominio, mai l'indirizzo email.

## Nomi che non si cambiano

Le copie installate cercano questi nomi e queste chiavi: `packaging/chiavi-pubbliche.txt`, `app=wolmuti-blacklist-monitor`, `WolmutiBlacklistMonitor_VERSIONE_update.json`, le cartelle dei dati, la chiave di registro `WolmutiBlacklistMonitor` e l'identificativo `com.wolmuti.blacklist-monitor`.
