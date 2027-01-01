package posta

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChi(t *testing.T) {
	src := func(s string) Source {
		m, _ := Parse([]byte(s))
		return Who(m, (&Checker{}).Check(context.Background(), m), "io@example.com")
	}
	s := src("From: N <news@mail.negozio.example>\r\nTo: io+scarpe@example.com\r\nSubject: Conferma la tua registrazione\r\nList-Unsubscribe: <http://negozio.example/x>, <https://negozio.example/u>, <mailto:u@negozio.example>\r\n\r\nprivacy@altro.example dpo@negozio.example")
	if s.Key != "negozio.example" || s.Kind != KindNews || s.Tag != "scarpe" || s.Contact != "dpo@negozio.example" || !s.Signup || s.Unsub != (Unsub{Mail: "mailto:u@negozio.example", Web: "https://negozio.example/u"}) {
		t.Fatalf("%+v", s)
	}
	if s = src("From: Anna <anna@gmail.com>\r\nSubject: Ciao\r\n\r\nciao"); s.Key != "anna@gmail.com" || s.Kind != "" {
		t.Fatalf("%+v", s)
	}
	for _, x := range []string{"mailto:a@b.example,c@d.example", "mailto:", "https://a.example", "mailto:a@b.example%0d%0aBcc:x@y.example"} {
		if _, _, _, ok := Mailto(x); ok {
			t.Error(x)
		}
	}
	if to, sub, _, ok := Mailto("mailto:a+1@b.example?subject=via%0d%0aBcc:%20x@y.example&bcc=z@y.example"); !ok || to != "a+1@b.example" || strings.ContainsAny(sub, "\r\n") {
		t.Error(to, sub, ok)
	}
	for i := 1; i < 20; i++ {
		if Risk(i) < Risk(i-1) || Risk(i) > 99 {
			t.Error(i)
		}
	}
	for h, o := range map[string]string{"imap.gmail.com": "smtp.gmail.com", "outlook.office365.com": "", "imapmail.libero.it": "smtp.libero.it", "mail.azienda.example": "mail.azienda.example"} {
		if Outgoing(h) != o {
			t.Error(h, Outgoing(h))
		}
	}
}

func TestSpedizione(t *testing.T) {
	w := httptest.NewUnstartedServer(nil)
	w.StartTLS()
	cert, pool := w.TLS.Certificates[0], x509.NewCertPool()
	pool.AddCert(w.Certificate())
	w.Close()
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	auth, mail := make(chan string, 9), make(chan string, 9)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, "220 x\r\n")
			r := bufio.NewReader(c)
			for {
				s, err := r.ReadString('\n')
				if err != nil {
					break
				}
				switch s = strings.TrimSpace(s); {
				case strings.HasPrefix(s, "EHLO"):
					io.WriteString(c, "250-x\r\n250 AUTH PLAIN XOAUTH2\r\n")
				case strings.HasPrefix(s, "AUTH"):
					f := strings.Fields(s)
					b, _ := base64.StdEncoding.DecodeString(f[2])
					auth <- f[1] + " " + string(b)
					if strings.Contains(string(b), "sbagliata") {
						io.WriteString(c, "535 no\r\n")
					} else {
						io.WriteString(c, "235 ok\r\n")
					}
				case s == "DATA":
					io.WriteString(c, "354 x\r\n")
					x := ""
					for !strings.HasSuffix(x, "\r\n.\r\n") {
						y, _ := r.ReadString('\n')
						x += y
					}
					mail <- x
					io.WriteString(c, "250 ok\r\n")
				default:
					io.WriteString(c, "250 ok\r\n")
				}
			}
			c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	conf := &tls.Config{RootCAs: pool, ServerName: "example.com"}
	n := Letter{"io@example.com", "u@lista.example", "Perché\r\nBcc: x@y.example", "Ciao\nsono io"}
	if err = Send(context.Background(), "127.0.0.1", []int{port}, conf, "io", "segreta", "", n); err != nil {
		t.Fatal(err)
	}
	if a := <-auth; a != "PLAIN \x00io\x00segreta" {
		t.Fatalf("%q", a)
	}
	x := <-mail
	h, body, _ := strings.Cut(x, "\r\n\r\n")
	b, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.TrimSuffix(strings.TrimSpace(body), "."), "\r\n", ""))
	if string(b) != "Ciao\r\nsono io" || strings.Contains(h, "\nBcc") || !strings.Contains(h, "To: <u@lista.example>") {
		t.Fatalf("%q", x)
	}
	if err = Send(context.Background(), "127.0.0.1", []int{port}, conf, "io", "", "permesso", n); err != nil || <-auth != "XOAUTH2 user=io\x01auth=Bearer permesso\x01\x01" {
		t.Fatal(err)
	}
	if err = Send(context.Background(), "127.0.0.1", []int{port}, conf, "io", "sbagliata", "", n); !errors.Is(err, ErrLogin) {
		t.Fatal(err)
	}
	if err = Send(context.Background(), "127.0.0.1", []int{port}, &tls.Config{ServerName: "example.com"}, "io", "segreta", "", n); err == nil {
		t.Fatal("certificato non controllato")
	}
}
