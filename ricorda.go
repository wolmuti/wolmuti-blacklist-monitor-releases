package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// Le password salvate stanno solo nel posto protetto del sistema: DPAPI su Windows, Portachiavi su macOS,
// Secret Service (GNOME Keyring, KWallet) su Linux. Mai nelle impostazioni, nel registro o negli errori.
var (
	errNoKeys = errors.New("nessun portachiavi")
	keyStore  = keys(systemKeys{}) // nelle prove se ne usa uno finto
)

const keyService = "Wolmuti Blacklist Monitor"

type keys interface {
	ready() bool
	set(id, secret string) error
	get(id string) (string, error)
	del(id string) error
}

// keyID non lascia scritto l'indirizzo nel portachiavi.
func keyID(email string) string {
	h := sha256.Sum256([]byte("wbm " + dataDir + " " + email))
	return hex.EncodeToString(h[:12])
}
