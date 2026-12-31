// firma prepara le chiavi e firma i file di una versione. Tutte le chiavi nascono da un solo segreto, FIRMA_SEME
// (64 caratteri casuali), che sta soltanto nei segreti protetti di GitHub e in una copia di riserva: mai nel codice.
//
//	go run -C tools/firma . chiavi CARTELLA          scrive le chiavi per una compilazione (da cancellare subito dopo)
//	go run -C tools/firma . pubbliche                scrive a video la parte pubblica
//	go run -C tools/firma . elenco CARTELLA VERSIONE firma SHA256.txt e crea l'elenco degli aggiornamenti
package main

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

const app = "wolmuti-blacklist-monitor"

// Data fissa: con lo stesso segreto le chiavi e il certificato vengono sempre uguali.
var nata = time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}

type chiavi struct {
	upd ed25519.PrivateKey
	win *ecdsa.PrivateKey
	crt []byte
	pgp *openpgp.Entity
}

// parte ricava dal segreto un valore diverso per ogni uso.
func parte(seme []byte, uso string, n int) ([]byte, error) {
	return hkdf.Key(sha256.New, seme, nil, app+"/"+uso, n)
}

// fisso firma senza numeri casuali (RFC 6979): il certificato non cambia da una compilazione all'altra.
type fisso struct{ *ecdsa.PrivateKey }

func (f fisso) Sign(_ io.Reader, d []byte, o crypto.SignerOpts) ([]byte, error) {
	return f.PrivateKey.Sign(nil, d, o)
}

func nuove(segreto string) (*chiavi, error) {
	seme, diversi := []byte(strings.TrimSpace(segreto)), map[byte]bool{}
	for _, x := range seme {
		diversi[x] = true
	}
	if len(seme) < 40 || len(diversi) < 15 {
		return nil, errors.New("FIRMA_SEME mancante o troppo debole: servono almeno 40 caratteri casuali")
	}
	c := &chiavi{}
	b, err := parte(seme, "aggiornamenti", ed25519.SeedSize)
	if err != nil {
		return nil, err
	}
	c.upd = ed25519.NewKeyFromSeed(b)

	if b, err = parte(seme, "windows", 48); err != nil {
		return nil, err
	}
	d := new(big.Int).SetBytes(b) // 48 byte ridotti: nessuna preferenza misurabile fra i valori
	d.Mod(d, new(big.Int).Sub(elliptic.P256().Params().N, big.NewInt(1))).Add(d, big.NewInt(1))
	if c.win, err = ecdsa.ParseRawPrivateKey(elliptic.P256(), d.FillBytes(make([]byte, 32))); err != nil {
		return nil, err
	}
	if b, err = parte(seme, "windows-numero", 15); err != nil {
		return nil, err
	}
	t := &x509.Certificate{SerialNumber: new(big.Int).SetBytes(b), Subject: pkix.Name{CommonName: "wolmuti - Fly System di Toto Alex", Organization: []string{"Fly System di Toto Alex"}, Country: []string{"IT"}},
		NotBefore: nata, NotAfter: nata.AddDate(20, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}, BasicConstraintsValid: true}
	if c.crt, err = x509.CreateCertificate(nil, t, t, &c.win.PublicKey, fisso{c.win}); err != nil {
		return nil, err
	}

	if b, err = parte(seme, "pacchetti", ed25519.SeedSize); err != nil {
		return nil, err
	}
	// i byte dopo la chiave finiscono in chiaro nella parte pubblica: vengono da un valore diverso, mai dalla chiave
	sale, err := parte(seme, "pacchetti-sale", 1024)
	if err != nil {
		return nil, err
	}
	conf := &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA, Rand: io.MultiReader(bytes.NewReader(b), bytes.NewReader(sale)), Time: func() time.Time { return nata }}
	if c.pgp, err = openpgp.NewEntity("Wolmuti Blacklist Monitor", "", "support@wolmuti.com", conf); err != nil {
		return nil, err
	}
	c.pgp.Subkeys = nil // serve solo a firmare
	return c, nil
}

func armato(tipo string, scrivi func(io.Writer) error) []byte {
	var b bytes.Buffer
	w := must(armor.Encode(&b, tipo, nil))
	if err := scrivi(w); err != nil {
		log.Fatal(err)
	}
	w.Close()
	b.WriteByte('\n')
	return b.Bytes()
}

func (c *chiavi) pubPGP() []byte { return armato(openpgp.PublicKeyType, c.pgp.Serialize) }

// pubbliche è il testo di packaging/chiavi-pubbliche.txt.
func (c *chiavi) pubbliche() []byte {
	h := sha256.Sum256(c.crt)
	return []byte(fmt.Sprintf("aggiornamenti %s\nwindows-sha256 %s\npacchetti %X\n\n%s", base64.StdEncoding.EncodeToString(c.upd.Public().(ed25519.PublicKey)), hex.EncodeToString(h[:]), c.pgp.PrimaryKey.Fingerprint, c.pubPGP()))
}

func (c *chiavi) scrivi(dir string) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	f := func(n string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o600); err != nil {
			log.Fatal(err)
		}
	}
	f("windows.key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: must(x509.MarshalPKCS8PrivateKey(c.win))}))
	f("windows.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.crt}))
	f("pacchetti.key", armato(openpgp.PrivateKeyType, func(w io.Writer) error { return c.pgp.SerializePrivate(w, nil) }))
	f("pubbliche.txt", c.pubbliche())
}

type file struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Sha256 string `json:"sha256"`
}

func (c *chiavi) elenco(dir, ver string) error {
	p := "WolmutiBlacklistMonitor_" + ver + "_"
	files := map[string]file{}
	for k, n := range map[string]string{
		"windows-setup": "Windows_x64_Setup.exe", "windows-setup-arm64": "Windows_arm64_Setup.exe",
		"windows-portable": "Windows_x64_Portable.zip", "windows-portable-arm64": "Windows_arm64_Portable.zip", "macos": "macOS_universal.zip",
		"linux-deb-amd64": "Linux_x64.deb", "linux-deb-arm64": "Linux_arm64.deb", "linux-rpm-amd64": "Linux_x64.rpm", "linux-rpm-arm64": "Linux_arm64.rpm",
		"linux-portable-amd64": "Linux_x64_Portable.tar.gz", "linux-portable-arm64": "Linux_arm64_Portable.tar.gz",
	} {
		b, err := os.ReadFile(filepath.Join(dir, p+n))
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		files[k] = file{p + n, int64(len(b)), hex.EncodeToString(h[:])}
	}
	pl, _ := json.Marshal(map[string]any{"app": app, "version": ver, "files": files})
	out, _ := json.Marshal(map[string]string{"payload": string(pl), "signature": base64.StdEncoding.EncodeToString(ed25519.Sign(c.upd, pl))})
	if err := os.WriteFile(filepath.Join(dir, p+"update.json"), out, 0o644); err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(dir, "SHA256.txt"))
	if err != nil {
		return err
	}
	var s bytes.Buffer
	if err := openpgp.ArmoredDetachSign(&s, c.pgp, bytes.NewReader(b), nil); err != nil {
		return err
	}
	s.WriteByte('\n')
	if err := os.WriteFile(filepath.Join(dir, "SHA256.txt.asc"), s.Bytes(), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "chiave-pubblica.asc"), c.pubPGP(), 0o644)
}

func main() {
	log.SetFlags(0)
	c := must(nuove(os.Getenv("FIRMA_SEME")))
	switch a := os.Args[1:]; {
	case len(a) == 2 && a[0] == "chiavi":
		c.scrivi(a[1])
	case len(a) == 1 && a[0] == "pubbliche":
		os.Stdout.Write(c.pubbliche())
	case len(a) == 3 && a[0] == "elenco":
		if err := c.elenco(a[1], a[2]); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatal("uso: chiavi CARTELLA | pubbliche | elenco CARTELLA VERSIONE")
	}
}
