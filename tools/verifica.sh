#!/bin/sh
# Controlla le firme di una versione: sh tools/verifica.sh CARTELLA CHIAVI (cartella con windows.crt)
set -e
G=$(mktemp -d); export GNUPGHOME="$G"
gpg -q --import "$1/chiave-pubblica.asc"; gpg -q --verify "$1/SHA256.txt.asc" "$1/SHA256.txt"
(cd "$1" && sha256sum -c --quiet SHA256.txt)
for f in "$1"/*Windows*Portable.zip; do unzip -qjo "$f" '*.exe' -d "$G/$(basename "$f")"; done
for f in "$1"/*.exe "$G"/*.zip/*.exe; do osslsigncode verify -CAfile "$2/windows.crt" -in "$f" >"$G/v" 2>&1 || { cat "$G/v"; echo "firma non valida: $f"; exit 1; }; done
if command -v rpmkeys >/dev/null; then rpmkeys --dbpath "$G/r" --import "$1/chiave-pubblica.asc"; for f in "$1"/*.rpm; do rpmkeys --dbpath "$G/r" -K "$f"; rpmkeys --dbpath "$G/r" -K "$f" | grep -q 'digests signatures OK'; done; fi
for f in "$1"/*.deb; do ar t "$f" | grep -q _gpgorigin; done
rm -rf "$G"; echo "firme valide"
