#!/bin/sh
# Controlla che GOOGLE_SECRET appartenga a googleID, senza mostrarlo: con un codice inventato Google risponde
# invalid_grant se i due vanno insieme, invalid_client o invalid_request se no.
set -e
GOOGLE_SECRET=$(printf %s "$GOOGLE_SECRET" | tr -d '[:space:]')
ID=$(sed -n 's/^\tgoogleID *= "\(.*\)"/\1/p' "$(dirname "$0")/../accesso.go")
test -n "$ID" && test -n "$GOOGLE_SECRET" || { echo "manca GOOGLE_SECRET o googleID"; exit 1; }
R=$(printf 'client_secret=%s' "$GOOGLE_SECRET" | curl -s -m 30 --retry 3 https://oauth2.googleapis.com/token -d "client_id=$ID" -d @- -d grant_type=authorization_code -d code=prova -d redirect_uri=http://127.0.0.1 -d code_verifier=0123456789012345678901234567890123456789abc)
case "$R" in *invalid_grant*) echo "accesso con Google: ID e segreto corretti" ;; *) echo "GOOGLE_SECRET non è quello di googleID"; exit 1 ;; esac
