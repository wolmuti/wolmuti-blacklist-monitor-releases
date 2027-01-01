# Wolmuti Blacklist Monitor: come è fatto e come si compila

Controllo delle liste spam per Windows, macOS e Linux. Go senza cgo, interfaccia web locale in `web/`.

`motore/` controlla liste e cause e trova il server che spedisce. Non conosce finestra, file o lingua, quindi si può riusare in un servizio web. `posta/` legge la casella con IMAP e giudica i messaggi: `imap.go` (collegamento), `server.go` (server dei gestori più usati), `leggi.go` (messaggio), `analisi.go` (indizi e punti), `parole.txt` e `nomi.txt` (frasi tipiche e marchi imitati), `chi.go` e `iscrizioni.txt` (chi spedisce, come si esce, messaggi di registrazione, rischio), `invia.go` (spedizione SMTP). Il resto è il programma: `posta.go` (ricerca, spostamento, ripristino), `rimuovi.go` (chi ha l'indirizzo, richieste di rimozione, mittenti bloccati), `ricorda*.go` (password nel posto protetto del sistema), `caselle.go` (caselle, controlli di ogni giorno, richieste), `store.go` (dati sul computer), `api.go` (finestra), `update.go` (aggiornamenti), `platform_*.go` (ciò che cambia fra i sistemi).

- Prove: `go vet ./... && go test -race ./...` (DNS finto: nessuna domanda alle liste)
- Immagini dei manuali: `node tools/anteprime.js CARTELLA_PLAYWRIGHT`
- Prima di `prove`: `node tools/finestra.js PROGRAMMA`, che apre tutte le pagine del programma vero con caselle appena collegate
- Manuali in cinque lingue: `python3 tools/manuale.py` (testi in `tools/manuale/`)
- Sito: la cartella `sito/` contiene pagine, demo, voce di «Software wolmuti» e snippet di wolmuti.com. Per una nuova versione: aggiorna `sito/testi.py` (data e testi; le novità arrivano da `web/lang`) e `DATA` in `sito/pagina.py`, lancia `python3 sito/pagina.py`, invia tutto su main; poi in WordPress metti la voce in «Software wolmuti», il codice del commit in `WOLMUTI_BM_COMMIT` dello snippet e il contenuto delle cinque pagine e il paragrafo della privacy (`sito/privacy.json`, un `<li>` nelle pagine indicate), prima di tutto il resto se cambiano i dati trattati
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
- Alle liste spam il programma non invia richieste da solo e non compila i moduli dei siti.
- Alle liste vanno solo indirizzo del server e dominio, mai l'indirizzo email. Nella ricerca dello spam si interrogano solo le liste attive con `Mail`: server che ha spedito, domini di mittente e collegamenti.
- Escluse: SpamRATS (serve una chiave), Spam Eating Monkey (condizioni non leggibili), SORBS (chiusa).

## Regole sulla posta

- La ricerca apre la casella in sola lettura (`EXAMINE`, `BODY.PEEK`): nulla risulta letto e nulla cambia.
- Si spostano solo messaggi trovati dall'ultima ricerca, scelti e confermati dall'utente. Mai `EXPUNGE` di tutta la cartella: solo i messaggi spostati, e solo se il server ha `UIDPLUS` o `MOVE`.
- La password va solo al server della posta, con certificato valido. Se il server trovato è di un altro dominio l'utente lo conferma prima. Non finisce in impostazioni, registro o finestra.
- I messaggi non si salvano e non si mandano a nessuno.
- Ogni indizio ha un codice con un testo `r_CODICE` nelle cinque lingue. Da 5 punti è spam, da 3 è dubbio. Chi l'utente conosce o dichiara fidato non viene proposto.
- Microsoft accetta solo OAuth: si entra dalla sua pagina (vedi «Accesso dalla pagina del provider»). L'applicazione è registrata in Microsoft Entra come «Wolmuti Blacklist Monitor». Le caselle aziendali possono chiedere l'approvazione dell'amministratore.
- Prova con un vero Dovecot: `WBM_IMAP=127.0.0.1:10993 WBM_CERT=cert.pem go test ./posta -run Dovecot` (password `segreta`).

## Regole sulla finestra

- Ogni elenco che la finestra conta arriva sempre, anche vuoto: un campo `omitempty` nella vista ha bloccato la pagina della posta nella 0.4.0. `tools/finestra.js` apre le pagine con una casella senza richieste.

## Regole sulle richieste di rimozione

- Una richiesta parte solo per i mittenti che l'utente ha scelto e confermato, mai in automatico e mai verso chi manda soprattutto spam: risponderebbe che l'indirizzo è usato.
- Ordine: richiesta al sito (RFC 8058, solo con firma valida, https, senza rinvii, mai verso indirizzi privati), poi email dalla casella dell'utente, poi pagina aperta dall'utente. L'indirizzo per uscire identifica l'utente: non va nel registro, e arriva alla finestra solo quando serve aprirlo.
- Con Microsoft non si spedisce: servirebbe un permesso in più (`SMTP.Send`). L'email si apre nel programma di posta.
- I messaggi di chi è bloccato si spostano in Spam ogni 6 ore, solo per le caselle che restano collegate.
- Il rischio (`posta.Risk`) è una stima fatta dai punti: 50 è il dubbio, 80 lo spam. Accanto al colore ci sono sempre numero e parola.

## Aggiornamenti

- Lo spazio web di wolmuti.com risponde 403 allo `User-Agent` predefinito di Go: ogni richiesta passa da `httpc`, che dice nome e versione del programma. Le versioni fino alla 0.3 non possono aggiornarsi da dentro.

## Installazione

- `packaging/installer.nsi`: chi lo apre resta il suo utente, solo la copia in Programmi gira da amministratore (`/MACHINE`). Così la vecchia copia dell'utente si toglie anche se la password è di un altro.
- La copia vecchia si toglie solo quando quella nuova parte. I dati non si toccano mai.
- `WBM_NOASK=all` o `me` risponde al posto della persona: serve alle prove (`utente`, `tutti`, `passaggio` in `tools/prova.py`).
- Linux: gruppo «Wolmuti Software» in `applications-merged`, con file che portano il nome del programma.

## Nomi che non si cambiano

Le copie installate cercano questi nomi e queste chiavi: `packaging/chiavi-pubbliche.txt`, `app=wolmuti-blacklist-monitor`, `WolmutiBlacklistMonitor_VERSIONE_update.json`, le cartelle dei dati, la chiave di registro `WolmutiBlacklistMonitor` e l'identificativo `com.wolmuti.blacklist-monitor`.

## Accesso dalla pagina del provider

`accesso.go` apre la pagina di Google o Microsoft nel browser dell'utente (OAuth 2.0 con PKCE). Password e verifica in due passaggi restano fra l'utente e il provider; il programma riceve un permesso, che conserva cifrato come le password.

- Serve un ID client per provider, pubblico, da registrare a nome di wolmuti: va in `microsoftID` e `googleID`. Finché è vuoto, quel provider funziona come prima. Mai usare l'ID di un altro programma.
- Google rifiuta l'accesso senza `client_secret` (provato il 01/01/2027). Il valore sta nel segreto di GitHub `GOOGLE_SECRET`, passa da `tools/build.py` e finisce solo nei pacchetti, mai nel codice. `tools/google.sh` controlla prima che sia quello giusto. Senza segreto il programma usa per Gmail la password per app.
- Registrazione: progetto Google Cloud `wolmuti-blacklist-monitor`, in produzione, non ancora verificato. Microsoft: applicazione nel tenant di wolmuti.
- Google, finché non verifica il programma, accetta 100 utenti in tutto: la password per app resta sempre disponibile.
- Prima di pubblicare una versione con un ID: privacy del sito e del programma, manuali, demo.
- Le prove usano `providerFinto`, mai i provider veri.
- Per provare un accesso vero con Google: il pacchetto `prova-windows` nella pagina Actions del ramo `prove` (portatile, con il segreto, non firmato da wolmuti e senza aggiornamenti).
