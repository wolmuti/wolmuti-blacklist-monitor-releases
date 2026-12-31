package main

import (
	"bytes"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"testing"
)

func TestStesseChiavi(t *testing.T) {
	s := make([]byte, 32)
	rand.Read(s)
	a, e1 := nuove(base64.StdEncoding.EncodeToString(s))
	b, e2 := nuove(base64.StdEncoding.EncodeToString(s) + "\n")
	if e1 != nil || e2 != nil {
		t.Fatal(e1, e2)
	}
	if !a.upd.Equal(b.upd) || !a.win.Equal(b.win) || !bytes.Equal(a.crt, b.crt) || !bytes.Equal(a.pgp.PrimaryKey.Fingerprint, b.pgp.PrimaryKey.Fingerprint) {
		t.Fatal("lo stesso segreto deve dare le stesse chiavi")
	}
	if bytes.Equal(a.upd.Seed(), a.pgp.PrivateKey.PrivateKey.(interface{ MarshalByteSecret() []byte }).MarshalByteSecret()) {
		t.Fatal("ogni uso ha la sua chiave")
	}
	var pub bytes.Buffer
	a.pgp.Serialize(&pub)
	for uso, n := range map[string]int{"aggiornamenti": 32, "windows": 48, "pacchetti": 32} {
		k, _ := parte(s, uso, n)
		if uso == "pacchetti" && !bytes.Equal(k, a.pgp.PrivateKey.PrivateKey.(interface{ MarshalByteSecret() []byte }).MarshalByteSecret()) {
			t.Fatal("la chiave dei pacchetti non viene dal segreto")
		}
		for i := 0; i+8 <= len(k); i++ {
			if bytes.Contains(pub.Bytes(), k[i:i+8]) || bytes.Contains(a.crt, k[i:i+8]) {
				t.Fatal("parte di una chiave privata nella parte pubblica: ", uso)
			}
		}
	}
	c, err := x509.ParseCertificate(a.crt)
	if err != nil || c.CheckSignature(c.SignatureAlgorithm, c.RawTBSCertificate, c.Signature) != nil {
		t.Fatal("certificato non valido", err)
	}
	s[0]++
	if d, _ := nuove(base64.StdEncoding.EncodeToString(s)); d.upd.Equal(a.upd) || d.win.Equal(a.win) || bytes.Equal(d.pgp.PrimaryKey.Fingerprint, a.pgp.PrimaryKey.Fingerprint) {
		t.Fatal("un segreto diverso deve dare chiavi diverse")
	}
	for _, x := range []string{"", "abc", base64.StdEncoding.EncodeToString(s[:16])} {
		if _, err := nuove(x); err == nil {
			t.Fatal("segreto non valido accettato")
		}
	}
}
