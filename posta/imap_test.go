package posta

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// serve risponde da server IMAP: a ogni comando le righe scritte qui, con § al posto del nome del comando.
func serve(t *testing.T, script [][2]string) (*Client, *[]string) {
	t.Helper()
	w := httptest.NewUnstartedServer(nil)
	w.StartTLS()
	cert := w.TLS.Certificates[0]
	pool := x509.NewCertPool()
	pool.AddCert(w.Certificate())
	w.Close()
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	got := &[]string{}
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		fmt.Fprint(c, "* OK pronto\r\n")
		r := bufio.NewReader(c)
		for _, s := range script {
			x, err := r.ReadString('\n')
			if err != nil {
				return
			}
			tag, cmd, _ := strings.Cut(strings.TrimSpace(x), " ")
			*got = append(*got, cmd)
			if !strings.HasPrefix(cmd, s[0]) {
				t.Errorf("comando %q, atteso %q", cmd, s[0])
			}
			fmt.Fprint(c, strings.ReplaceAll(s[1], "§ ", tag+" "))
		}
		r.ReadString('\n')
		c.Close()
	}()
	x, err := Dial(context.Background(), l.Addr().String(), false, &tls.Config{RootCAs: pool, ServerName: "example.com"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close(); l.Close() })
	return x, got
}

func TestIMAP(t *testing.T) {
	x, got := serve(t, [][2]string{
		{"CAPABILITY", "* CAPABILITY IMAP4rev1\r\n§ OK\r\n"},
		{`LOGIN "io@example.org" "a\"b\\c"`, "§ OK\r\n"},
		{"CAPABILITY", "* CAPABILITY IMAP4rev1 UIDPLUS\r\n§ OK\r\n"},
		{"LIST", "* LIST (\\HasNoChildren) \".\" INBOX\r\n* LIST () \".\" \"INBOX.Posta inviata\"\r\n* LIST (\\Junk) \".\" {10}\r\nINBOX.Boh \r\n§ OK\r\n"},
		{"CREATE \"INBOX.Trash\"", "§ OK\r\n"}, {"SUBSCRIBE", "§ OK\r\n"},
		{"EXAMINE \"INBOX\"", "* 3 EXISTS\r\n* OK [UIDVALIDITY 77] (non chiusa\r\n§ OK [READ-ONLY]\r\n"},
		{"UID SEARCH UNDELETED SINCE 1-Dec-2026", "* SEARCH 5 9 7\r\n§ OK\r\n"},
		{"UID FETCH 9,7 ", "* 3 FETCH (UID 9 INTERNALDATE \" 1-Dec-2026 10:00:00 +0100\" BODYSTRUCTURE ((\"TEXT\" \"PLAIN\" NIL NIL NIL \"7BIT\" 3 1)(\"APPLICATION\" \"PDF\" (\"NAME\" \"=?utf-8?Q?citt=C3=A0.exe?=\") NIL NIL \"BASE64\" 9) \"MIXED\") BODY[]<0> {8}\r\nFrom: (\")\r\n* 2 FETCH (FLAGS (\\Seen))\r\n* 2 FETCH (UID 7 BODY[]<0> NIL)\r\n§ OK\r\n"},
		{"SELECT", "* OK [UIDVALIDITY 77]\r\n§ OK\r\n"},
		{"UID COPY 5,9 \"INBOX.Trash\"", "§ OK [COPYUID 88 5,9 20:21] fatto\r\n"},
		{"UID STORE 5,9 +FLAGS.SILENT (\\Deleted)", "§ OK\r\n"}, {"UID EXPUNGE 5,9", "* 1 EXPUNGE\r\n§ OK\r\n"},
		{"SELECT", "* OK [UIDVALIDITY 78]\r\n§ OK\r\n"},
	})
	if err := x.Login("io@example.org", `a"b\c`); err != nil {
		t.Fatal(err)
	}
	if f, err := x.Folders(); err != nil || f.Trash != "INBOX.Trash" || f.Junk != "INBOX.Boh " || f.Sent != "INBOX.Posta inviata" {
		t.Fatalf("%+v %v", f, err)
	}
	if v, err := x.Open("INBOX", false, 0); v != 77 || err != nil {
		t.Fatal(v, err)
	}
	u, err := x.Recent(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 2)
	if err != nil || !reflect.DeepEqual(u, []uint32{9, 7}) {
		t.Fatal(u, err)
	}
	var l []Raw
	if err = x.Read(u, func(r Raw) { l = append(l, r) }); err != nil || len(l) != 1 || l[0].UID != 9 || string(l[0].Data) != `From: ("` || !reflect.DeepEqual(l[0].Files, []string{"città.exe"}) || l[0].At.IsZero() {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err = x.Open("INBOX", true, 77); err != nil {
		t.Fatal(err)
	}
	if mv, done, err := x.Move([]uint32{5, 9}, "INBOX.Trash"); err != nil || !done || !reflect.DeepEqual(mv, Moved{"INBOX.Trash", 88, []uint32{20, 21}}) {
		t.Fatalf("%+v %v %v", mv, done, err)
	}
	// Se la casella è stata ricreata i numeri indicano altri messaggi: non si tocca nulla.
	if _, err = x.Open("INBOX", true, 77); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	for _, c := range *got {
		if c == "EXPUNGE" || strings.Contains(c, " BODY[") {
			t.Error("comando vietato:", c)
		}
	}
}

func TestPasswordSbagliata(t *testing.T) {
	x, _ := serve(t, [][2]string{{"CAPABILITY", "* CAPABILITY IMAP4rev1\r\n§ OK\r\n"}, {"LOGIN", "§ NO [AUTHENTICATIONFAILED] segreta\r\n"}})
	if err := x.Login("a", "segreta"); !errors.Is(err, ErrLogin) || strings.Contains(err.Error(), "segreta") {
		t.Error(err)
	}
}

// Risposte rotte o senza fine non devono bloccare o riempire la memoria.
func TestRisposteRotte(t *testing.T) {
	for _, s := range []string{"* X (((\r\n", "* X {99999999999}\r\n", "* X {-1}\r\n", "* X )\r\n", "+ boh\r\n", "zzz OK\r\n", "* X " + strings.Repeat("(", 100) + "\r\n"} {
		x, _ := serve(t, [][2]string{{"CAPABILITY", s}})
		x.c.SetDeadline(time.Now().Add(time.Second))
		if err := x.Login("a", "b"); err == nil || errors.Is(err, ErrLogin) {
			t.Errorf("%q: %v", s, err)
		}
	}
}

// Con un server Dovecot vero: WBM_IMAP=indirizzo:porta WBM_CERT=file.pem go test ./posta -run Dovecot
func TestDovecot(t *testing.T) {
	addr := os.Getenv("WBM_IMAP")
	if addr == "" {
		t.Skip("serve un server di prova")
	}
	b, _ := os.ReadFile(os.Getenv("WBM_CERT"))
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(b)
	open := func(pass string) (*Client, error) {
		x, err := Dial(context.Background(), addr, false, &tls.Config{RootCAs: pool, ServerName: "localhost"})
		if err != nil {
			t.Fatal(err)
		}
		return x, x.Login("io@example.org", pass)
	}
	if _, err := open("sbagliata"); !errors.Is(err, ErrLogin) {
		t.Fatal(err)
	}
	x, err := open("segreta")
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	put := func(folder, raw string) {
		x.tag++
		fmt.Fprintf(x.c, "a%d APPEND %s {%d}\r\n", x.tag, folder, len(raw))
		if l, _ := x.line(); !strings.HasPrefix(l, "+") {
			t.Fatal(l)
		}
		fmt.Fprint(x.c, raw+"\r\n")
		if l, _ := x.line(); !strings.Contains(l, " OK ") {
			t.Fatal(l)
		}
	}
	put("INBOX", "From: a@example.com\r\nSubject: uno\r\n\r\nciao\r\n")
	put("INBOX", "From: b@example.com\r\nSubject: due\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\n\r\nx\r\n--B\r\nContent-Type: application/x; name=\"a b.exe\"\r\nContent-Disposition: attachment; filename*=utf-8''pi%C3%B9.exe\r\n\r\nx\r\n--B--\r\n")
	put("Sent", "From: io@example.org\r\nTo: Amico <Amico@example.com>\r\n\r\nx\r\n")
	put("Junk", "From: x@posta.cattivo.example\r\n\r\nx\r\n")
	f, err := x.Folders()
	if err != nil || f.Trash != "Cestino" || f.Junk != "Junk" || f.Sent != "Sent" {
		t.Fatalf("%+v %v", f, err)
	}
	old := time.Now().AddDate(0, 0, -7)
	k, j := map[string]bool{}, map[string]bool{}
	if err = x.Known(f.Sent, old, 100, k); err != nil || !k["amico@example.com"] {
		t.Fatal(k, err)
	}
	if err = x.Junked(f.Junk, old, 100, j); err != nil || !j["cattivo.example"] {
		t.Fatal(j, err)
	}
	v, err := x.Open("INBOX", false, 0)
	if err != nil {
		t.Fatal(err)
	}
	u, err := x.Recent(old, 500)
	if err != nil || len(u) < 2 {
		t.Fatal(u, err)
	}
	n := 0
	if err = x.Read(u, func(r Raw) {
		n++
		if m, ok := Parse(r.Data); !ok || m.Header.Get("Subject") == "due" && !strings.Contains(strings.Join(r.Files, " "), "più.exe") {
			t.Errorf("%+v", r.Files)
		}
	}); err != nil || n != len(u) {
		t.Fatal(n, err)
	}
	if t2, _ := x.cmd("UID SEARCH SEEN", func(v []any) {
		if len(v) > 1 {
			t.Error("messaggi segnati come letti:", v)
		}
	}); t2 == "" {
		t.Log("nessuna nota")
	}
	if _, err = x.Open("INBOX", true, v); err != nil {
		t.Fatal(err)
	}
	mv, done, err := x.Move(u, f.Trash)
	if err != nil || !done || len(mv.UIDs) != len(u) {
		t.Fatalf("%+v %v %v", mv, done, err)
	}
	if l, _ := x.Recent(old, 500); len(l) != 0 {
		t.Error("restano", l)
	}
	if _, err = x.Open(mv.Folder, true, mv.Valid); err != nil {
		t.Fatal(err)
	}
	if _, _, err = x.Move(mv.UIDs, "INBOX"); err != nil {
		t.Fatal(err)
	}
	x.Open("INBOX", false, 0)
	if l, _ := x.Recent(old, 500); len(l) != len(u) {
		t.Error("non rimessi a posto:", l)
	}
}

func TestNomiCartelle(t *testing.T) {
	for in, out := range map[string]string{"Posta": "Posta", "&AMk-l&AOk-ments": "Éléments", "A &- B": "A & B", "&2D3eCQ-": "😉", "rotta &x": "rotta &x"} {
		if g := clearName(in); g != out {
			t.Errorf("%q: %q, atteso %q", in, g, out)
		}
	}
	x, _ := serve(t, [][2]string{{"LIST", "* LIST () \".\" INBOX\r\n* LIST (\\Drafts) \".\" INBOX.Bozze\r\n* LIST (\\Trash) \".\" INBOX.Trash\r\n* LIST (\\Sent) \".\" INBOX.Sent\r\n* LIST (\\Junk) \".\" INBOX.Spam\r\n* LIST (\\Noselect) \".\" INBOX.Vuota\r\n* LIST () \".\" INBOX.Clienti.Anna\r\n§ OK\r\n"}})
	f, err := x.Folders()
	want := []Folder{{"INBOX", "INBOX", "inbox"}, {"INBOX.Spam", "Spam", "junk"}, {"INBOX.Clienti.Anna", "Clienti / Anna", ""}}
	if err != nil || !reflect.DeepEqual(f.All, want) {
		t.Fatal(f.All, err)
	}
}

// Con STARTTLS nulla parte in chiaro: se il server non cifra, o aggiunge testo prima di cifrare, ci si ferma.
func TestStartTLS(t *testing.T) {
	w := httptest.NewUnstartedServer(nil)
	w.StartTLS()
	cert, pool := w.TLS.Certificates[0], x509.NewCertPool()
	pool.AddCert(w.Certificate())
	w.Close()
	conf := &tls.Config{RootCAs: pool, ServerName: "example.com"}
	for name, c := range map[string]struct {
		greet, reply string
		ok           bool
	}{
		"buono":    {"* OK pronto\r\n", "* nota\r\ns OK via\r\n", true},
		"rifiuta":  {"* OK pronto\r\n", "s BAD no\r\n", false},
		"aggiunge": {"* OK pronto\r\n", "s OK via\r\n* CAPABILITY FALSA\r\n", false},
		"preauth":  {"* PREAUTH ciao\r\n", "s OK\r\n", false},
	} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		seen := make(chan string, 1)
		go func() {
			c0, err := l.Accept()
			if err != nil {
				return
			}
			defer c0.Close()
			io.WriteString(c0, c.greet)
			b := make([]byte, 64)
			n, _ := c0.Read(b)
			io.WriteString(c0, c.reply)
			if c.ok {
				s := tls.Server(c0, &tls.Config{Certificates: []tls.Certificate{cert}})
				r := bufio.NewReader(s)
				r.ReadString('\n')
				io.WriteString(s, "* CAPABILITY IMAP4rev1\r\na1 OK\r\n")
				r.ReadString('\n')
				io.WriteString(s, "a2 OK\r\n")
				seen <- ""
				r.ReadString('\n')
				return
			}
			m, _ := c0.Read(b[n:])
			seen <- string(b[:n+m])
		}()
		x, err := Dial(context.Background(), l.Addr().String(), true, conf)
		if c.ok {
			if err != nil {
				t.Fatal(name, err)
			}
			if _, err = x.cmd("CAPABILITY", nil); err != nil {
				t.Fatal(name, err)
			}
			x.Close()
		} else if err != ErrSecure {
			t.Fatal(name, err)
		} else if s := <-seen; s != "s STARTTLS\r\n" && s != "" {
			t.Fatalf("%s: mandato %q", name, s)
		}
		l.Close()
	}
	// Una porta senza cifratura non riceve nulla di utile.
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	defer l.Close()
	go func() { c, _ := l.Accept(); io.WriteString(c, "* OK in chiaro\r\n"); io.Copy(io.Discard, c) }()
	if _, err := Dial(context.Background(), l.Addr().String(), false, conf); err != ErrSecure {
		t.Fatal(err)
	}
}
