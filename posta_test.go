package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"wolmuti-blacklist-monitor/posta"
)

// keysFinti tiene le password in memoria: nelle prove il portachiavi vero non si tocca.
type keysFinti struct {
	mu sync.Mutex
	m  map[string]string
}

func (k *keysFinti) ready() bool { return true }
func (k *keysFinti) set(id, s string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[id] = s
	return nil
}
func (k *keysFinti) get(id string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if s, ok := k.m[id]; ok {
		return s, nil
	}
	return "", errNoKeys
}
func (k *keysFinti) del(id string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, id)
	return nil
}

// caselleFinte è una casella IMAP in memoria: cartella, poi numero del messaggio, poi testo.
type caselleFinte struct {
	mu   sync.Mutex
	pass string
	box  map[string]map[int]string
	next int
	cmds []string
}

var reMove = regexp.MustCompile(`^UID MOVE (\S+) "?([^"]+)"?$`)

func uidSet(s string) (out []int) {
	for _, p := range strings.Split(s, ",") {
		a, b, ok := strings.Cut(p, ":")
		x, _ := strconv.Atoi(a)
		y := x
		if ok {
			y, _ = strconv.Atoi(b)
		}
		for ; x <= y; x++ {
			out = append(out, x)
		}
	}
	return
}

func (f *caselleFinte) answer(cmd string, open *string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cmds = append(f.cmds, cmd)
	switch {
	case strings.HasPrefix(cmd, "CAPABILITY"):
		return "* CAPABILITY IMAP4rev1 UIDPLUS MOVE\r\n§ OK\r\n"
	case strings.HasPrefix(cmd, "LOGIN"):
		if !strings.HasSuffix(cmd, `"`+f.pass+`"`) {
			return "§ NO [AUTHENTICATIONFAILED] no\r\n"
		}
	case strings.HasPrefix(cmd, "AUTHENTICATE XOAUTH2 "):
		b, _ := base64.StdEncoding.DecodeString(strings.Fields(cmd)[2])
		if string(b) != "user=io@gmail.com\x01auth=Bearer "+f.pass+"\x01\x01" {
			return "+ e30=\r\n"
		}
	case cmd == "": // dopo il motivo del rifiuto
		return "a1 NO [AUTHENTICATIONFAILED] no\r\n"
	case strings.HasPrefix(cmd, "LIST"):
		return "* LIST () \"/\" INBOX\r\n* LIST (\\Sent) \"/\" Sent\r\n* LIST (\\Junk) \"/\" Junk\r\n* LIST (\\Trash) \"/\" Cestino\r\n* LIST () \"/\" Clienti\r\n§ OK\r\n"
	case strings.HasPrefix(cmd, "SELECT"), strings.HasPrefix(cmd, "EXAMINE"):
		*open = strings.Trim(strings.Fields(cmd)[1], `"`)
		return "* OK [UIDVALIDITY 7]\r\n§ OK\r\n"
	case strings.HasPrefix(cmd, "UID SEARCH"):
		s := "* SEARCH"
		for u := range f.box[*open] {
			s += fmt.Sprint(" ", u)
		}
		return s + "\r\n§ OK\r\n"
	case strings.HasPrefix(cmd, "UID FETCH"):
		s := ""
		for _, u := range uidSet(strings.Fields(cmd)[2]) {
			if x, ok := f.box[*open][u]; ok {
				key := "BODY[]<0>"
				if i := strings.Index(cmd, "BODY.PEEK[HEADER"); i >= 0 {
					key = "BODY" + cmd[i+9:strings.LastIndex(cmd, "]")+1]
				}
				s += fmt.Sprintf("* 1 FETCH (UID %d %s {%d}\r\n%s)\r\n", u, key, len(x), x)
			}
		}
		return s + "§ OK\r\n"
	case strings.HasPrefix(cmd, "UID MOVE"):
		g := reMove.FindStringSubmatch(cmd)
		var a, b []string
		for _, u := range uidSet(g[1]) {
			if x, ok := f.box[*open][u]; ok {
				f.next++
				delete(f.box[*open], u)
				f.box[g[2]][f.next] = x
				a, b = append(a, fmt.Sprint(u)), append(b, fmt.Sprint(f.next))
			}
		}
		return "* OK [COPYUID 7 " + strings.Join(a, ",") + " " + strings.Join(b, ",") + "] fatto\r\n§ OK\r\n"
	}
	return "§ OK\r\n"
}

func (f *caselleFinte) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.cmds)
}

func (f *caselleFinte) count(b string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.box[b])
}

func (f *caselleFinte) serve(t *testing.T) func(context.Context, MailAccount) (*posta.Client, error) {
	w := httptest.NewUnstartedServer(nil)
	w.StartTLS()
	cert, pool := w.TLS.Certificates[0], x509.NewCertPool()
	pool.AddCert(w.Certificate())
	w.Close()
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				fmt.Fprint(c, "* OK pronto\r\n")
				r, open := bufio.NewReader(c), ""
				for {
					x, err := r.ReadString('\n')
					if err != nil {
						return
					}
					tag, cmd, _ := strings.Cut(strings.TrimSpace(x), " ")
					fmt.Fprint(c, strings.ReplaceAll(f.answer(cmd, &open), "§ ", tag+" "))
				}
			}()
		}
	}()
	return func(ctx context.Context, a MailAccount) (*posta.Client, error) {
		return posta.Dial(ctx, l.Addr().String(), false, &tls.Config{RootCAs: pool, ServerName: "example.com"})
	}
}

const (
	spamFinto = "From: \"PayPal\" <x@truffa.example>\r\nTo: io@example.com\r\nSubject: Conto sospeso\r\nX-Spam-Flag: YES\r\n\r\nciao\r\n"
	buona     = "From: Anna <anna@example.net>\r\nTo: io@example.com\r\nSubject: Pranzo\r\n\r\nCi vediamo domani?\r\n"
	dubbia    = "From: Shop <info@negozio.example>\r\nReply-To: tizio@gmail.com\r\nTo: io@example.com\r\nSubject: OFFERTA IMPERDIBILE PER TE\r\nAuthentication-Results: mx; spf=softfail; dkim=none\r\n\r\nciao\r\n"
)

func TestPosta(t *testing.T) {
	old, k := keyStore, &keysFinti{m: map[string]string{}}
	keyStore = k
	defer func() { keyStore = old }()
	m := setup(t)
	f := &caselleFinte{pass: "segreta", next: 100, box: map[string]map[int]string{"INBOX": {1: buona, 2: spamFinto, 3: dubbia}, "Sent": {}, "Junk": {}, "Cestino": {}}}
	m.mail.dial = f.serve(t)
	m.mail.try = func(ctx context.Context, h string) bool { return h == "imap.gestore.example" }
	m.dns.(*dnsFinto).set("mx example.com", "imap.gestore.example.")
	ctx := context.Background()
	view := func() mailView { m.wg.Wait(); m.mu.Lock(); defer m.mu.Unlock(); return m.mailViews()[0] }

	// Il server trovato per tentativi va confermato prima di mandare la password.
	r, err := m.connect(ctx, connectIn{Email: "Io@example.com", Password: "segreta"})
	if a, _ := r.(map[string]any); err != nil || a["ask"] != "confirm" || a["host"] != "imap.gestore.example" || len(f.sent()) != 0 {
		t.Fatal(r, err)
	}
	if _, err = m.connect(ctx, connectIn{Email: "io@example.com", Password: "no", Host: "imap.gestore.example"}); err == nil || err.Error() != T("m_e_login") || len(m.cfg.Mail) != 0 {
		t.Fatal(err)
	}
	if r, _ = m.connect(ctx, connectIn{Email: "a@outlook.com", Password: "x"}); r.(map[string]any)["ask"] != "site" {
		t.Fatal(r)
	}
	if r, _ = m.connect(ctx, connectIn{Email: "a@gmail.com"}); r.(map[string]any)["need"] != posta.NeedApp {
		t.Fatal(r)
	}
	if _, err = m.connect(ctx, connectIn{Email: "io@example.com", Password: "segreta", Host: "imap.gestore.example", Remember: true}); err != nil {
		t.Fatal(err)
	}
	v := view()
	if v.Err != "" || v.Seen != 3 || len(v.List) != 2 || v.List[0].Subject != "Conto sospeso" || v.List[0].Level != posta.Spam || v.List[1].Level != posta.Doubt || !v.Saved {
		t.Fatalf("%+v", v)
	}
	for _, c := range f.sent() {
		if strings.HasPrefix(c, "SELECT") || strings.Contains(c, "BODY[") || strings.Contains(c, "STORE") {
			t.Fatal("la ricerca può cambiare la casella: ", c)
		}
	}
	// La password non finisce nelle impostazioni né in ciò che riceve la finestra.
	b, _ := os.ReadFile(configPath())
	w, _ := json.Marshal(v)
	if strings.Contains(string(b)+string(w), "segreta") || k.m[keyID("io@example.com")] != "segreta" {
		t.Fatal("password fuori posto")
	}

	// Si spostano solo messaggi trovati dalla ricerca.
	if m.move("io@example.com", []int{idDi(m, "Pranzo")}, "", "trash") == nil {
		t.Fatal("spostato un messaggio che non era in elenco")
	}
	if err = m.move("io@example.com", []int{idDi(m, "Conto sospeso")}, "", "trash"); err != nil {
		t.Fatal(err)
	}
	if v = view(); v.Err != "" || len(v.List) != 1 || v.Moved != 1 || v.Undo != 1 || f.count("Cestino") != 1 || f.count("INBOX") != 2 {
		t.Fatalf("%+v", v)
	}
	if err = m.restore("io@example.com"); err != nil {
		t.Fatal(err)
	}
	if v = view(); v.Err != "" || v.Seen != -1 || f.count("Cestino") != 0 || f.count("INBOX") != 3 {
		t.Fatalf("%+v", v)
	}
	if s := m.types(); !strings.Contains(s, "mail_trash") || !strings.Contains(s, "mail_back") {
		t.Fatal(s)
	}

	// Chi l'utente dichiara fidato non torna fra i sospetti.
	if err = m.trust("info@negozio.example"); err != nil {
		t.Fatal(err)
	}
	m.scan("io@example.com", 7, "")
	if v = view(); len(v.List) != 1 || v.List[0].From != "x@truffa.example" {
		t.Fatalf("%+v", v)
	}

	// Password cambiata sul sito: quella salvata si dimentica e si richiede.
	f.mu.Lock()
	f.pass = "nuova"
	f.mu.Unlock()
	m.scan("io@example.com", 7, "")
	if v = view(); v.Err == "" || v.Ready || len(k.m) != 0 {
		t.Fatalf("%+v %v", v, k.m)
	}
	if err = m.scan("io@example.com", 7, ""); err == nil {
		t.Fatal("ricerca senza password")
	}
	if err = m.forget("io@example.com"); err != nil || len(m.cfg.Mail) != 0 {
		t.Fatal(err)
	}
	if !errors.Is(m.scan("io@example.com", 7, ""), errNotFound) {
		t.Fatal("casella scollegata ancora presente")
	}
}

func TestEmailSalvate(t *testing.T) {
	m := setup(t)
	l, err := m.openMails(context.Background(), []emlFile{{"a.eml", []byte(spamFinto)}, {"b.eml", []byte(buona)}, {"c.jpg", []byte{0xff, 0xd8, 0}}})
	if err != nil || l[0].Level != posta.Spam || l[1].Level != posta.Clean || !l[2].Bad {
		t.Fatal(l, err)
	}
	if _, err = m.openMails(context.Background(), make([]emlFile, maxEmls+1)); err == nil {
		t.Fatal("troppe email")
	}
}

// Il server si cerca da solo e si aggiorna quando il dominio cambia; quello scritto a mano non si tocca.
func TestServerAutomatico(t *testing.T) {
	m := setup(t)
	d := m.dns.(*dnsFinto)
	d.set("198.51.100.7", "")
	id, err := m.upsert(Box{Email: "a@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	m.check(id)
	m.wg.Wait()
	if b := m.box(id); !b.Auto || b.IP != "203.0.113.25" {
		t.Fatalf("%+v", b)
	}
	d.set("txt example.com", "v=spf1 ip4:203.0.113.25 ip4:198.51.100.7 -all")
	d.set("7.100.51.198.psbl.surriel.com", "127.0.0.2")
	now := m.now().AddDate(0, 0, 1)
	m.now = func() time.Time { return now }
	m.check(id)
	m.wg.Wait()
	b := m.box(id)
	if b.IP != "203.0.113.25" || !slices.Equal(b.More, []string{"198.51.100.7"}) || len(b.Findings) != 1 || b.Findings[0].IP != "198.51.100.7" {
		t.Fatalf("%+v", b)
	}
}

func TestCartelleEManuale(t *testing.T) {
	old := keyStore
	keyStore = &keysFinti{m: map[string]string{}}
	defer func() { keyStore = old }()
	m := setup(t)
	f := &caselleFinte{pass: "segreta", next: 100, box: map[string]map[int]string{"INBOX": {1: buona}, "Sent": {}, "Junk": {4: spamFinto, 5: buona}, "Cestino": {}, "Clienti": {9: spamFinto}}}
	dial, used := f.serve(t), MailAccount{}
	m.mail.dial = func(ctx context.Context, a MailAccount) (*posta.Client, error) { used = a; return dial(ctx, a) }
	m.mail.try = func(context.Context, string) bool { t.Error("ricerca automatica non richiesta"); return false }
	ctx, mail := context.Background(), "io@example.com"
	view := func() mailView { m.wg.Wait(); m.mu.Lock(); defer m.mu.Unlock(); return m.mailViews()[0] }

	in := connectIn{Email: mail, Password: "segreta", Manual: true, Host: "posta.gestore.example", StartTLS: true, User: " utente7 "}
	for _, p := range []int{0, -1, 65536} {
		if in.Port = p; true {
			if _, err := m.connect(ctx, in); err == nil || err.Error() != T("m_e_port") {
				t.Fatal(p, err)
			}
		}
	}
	in.Port = 1143
	if _, err := m.connect(ctx, connectIn{Email: mail, Password: "x", Manual: true, Port: 993}); err == nil || err.Error() != T("m_e_hostname") {
		t.Fatal(err)
	}
	if _, err := m.connect(ctx, in); err != nil {
		t.Fatal(err)
	}
	v := view()
	if used.Host != in.Host || used.Port != 1143 || !used.Start || used.User != "utente7" || !v.Man || v.Seen != 3 || len(v.List) != 3 || v.List[0].Dir != "junk" || len(v.Folders) != 3 || v.Folder != bothFolders || !v.Junk {
		t.Fatalf("%+v %+v", used, v)
	}
	if !slices.ContainsFunc(f.sent(), func(c string) bool { return strings.HasPrefix(c, `LOGIN "utente7"`) }) {
		t.Fatal(f.sent())
	}

	// Nello spam: un messaggio buono è solo un dubbio, non spam, e non si risposta nello spam.
	m.scan(mail, 30, "Junk")
	if v = view(); v.Err != "" || v.Seen != 2 || len(v.List) != 2 || v.List[0].Level != posta.Spam || v.List[1].Level != posta.Doubt || v.List[1].Dir != "junk" || v.Folder != "Junk" {
		t.Fatalf("%+v", v)
	}
	if m.move(mail, []int{v.List[0].ID}, "", "junk") == nil {
		t.Fatal("spostato nella stessa cartella")
	}
	// Ciò che si rimette a posto torna nella cartella da cui veniva. La cartella scelta resta quella.
	m.scan(mail, 30, "Clienti")
	if v = view(); len(v.List) != 1 || !v.Junk {
		t.Fatalf("%+v", v)
	}
	m.move(mail, []int{v.List[0].ID}, "", "trash")
	if view(); f.count("Clienti") != 0 || f.count("Cestino") != 1 {
		t.Fatal("non spostato")
	}
	m.restore(mail)
	if view(); f.count("Clienti") != 1 || f.count("INBOX") != 1 {
		t.Fatal("non tornato nella sua cartella")
	}
	m.scan(mail, 30, "")
	if v = view(); v.Folder != "Clienti" || len(v.List) != 1 {
		t.Fatalf("%+v", v)
	}
	m.scan(mail, 30, "Sparita")
	if v = view(); v.Err != T("m_e_folder") || v.Folder != "" {
		t.Fatalf("%+v", v)
	}
}
