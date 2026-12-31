Leggi SVILUPPO.md prima di cambiare qualcosa, soprattutto «Regole sulle liste» e «Nomi che non si cambiano».

- Ogni testo visibile sta in `web/lang/*.json`, in cinque lingue. Mai testi nel codice.
- Nessun servizio, font o script esterno nella finestra.
- Le prove del codice non contattano mai wolmuti.com né le liste vere: usa il DNS finto e `-ldflags "-X main.siteURL=http://127.0.0.1:PORTA"`.
- Una versione pubblicata (cartella `vX.Y.Z`) non si modifica: si pubblica la successiva.
- La chiave privata degli aggiornamenti non va mai nel codice né online. Questo repository è pubblico.
