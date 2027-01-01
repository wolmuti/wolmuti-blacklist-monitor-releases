package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"wolmuti-blacklist-monitor/posta"
)

// idDi trova il numero dato a un messaggio guardato, anche se non è in elenco.
func idDi(m *Manager, subject string) int {
	m.mail.mu.Lock()
	defer m.mail.mu.Unlock()
	for _, s := range m.mail.ses {
		for _, f := range s.list {
			if f.Subject == subject {
				return f.ID
			}
		}
		for _, w := range s.who {
			for _, l := range w.Mails {
				if l.Subject == subject {
					return l.ID
				}
			}
		}
		for i := range s.at { // non mostrato: quello che non sta in elenco
			if !func() bool {
				for _, f := range s.list {
					if f.ID == i {
						return true
					}
				}
				return false
			}() {
				return i
			}
		}
	}
	return 0
}

func messaggio(from, subject, extra, text string) string {
	return "From: " + from + "\r\nTo: io@example.com\r\nSubject: " + subject + "\r\nAuthentication-Results: mx; dmarc=pass; dkim=pass; spf=pass\r\nDate: " + time.Now().Format(time.RFC1123Z) + "\r\n" + extra + "\r\n" + text + "\r\n"
}

func TestRimozione(t *testing.T) {
	old, oip, oc := keyStore, outIP, oneClient.Transport.(*http.Transport).TLSClientConfig
	keyStore = &keysFinti{m: map[string]string{}}
	tr := oneClient.Transport.(*http.Transport)
	defer func() { keyStore, outIP, tr.TLSClientConfig = old, oip, oc; tr.CloseIdleConnections() }()
	m := setup(t)

	var got []string
	web := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+string(b))
		if strings.HasPrefix(r.Header.Get("User-Agent"), "Go-http-client") {
			w.WriteHeader(403)
		} else if r.URL.Path == "/via" {
			http.Redirect(w, r, "/u", http.StatusFound)
		}
	}))
	defer web.Close()
	pool := x509.NewCertPool()
	pool.AddCert(web.Certificate())
	tr.TLSClientConfig = &tls.Config{RootCAs: pool}

	uno := "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\nList-Unsubscribe: <" + web.URL
	f := &caselleFinte{pass: "segreta", next: 100, box: map[string]map[int]string{"INBOX": {
		1: messaggio("Negozio <news@negozio.example>", "Novità", uno+"/u?x=1>\r\n", "Scrivi a privacy@negozio.example"),
		2: messaggio("Negozio <news@negozio.example>", "Benvenuto nel Negozio", "", "ciao"),
		3: messaggio("Lista <news@lista.example>", "Notizie", "List-Unsubscribe: <mailto:fuori@lista.example?subject=via>\r\n", "ciao"),
		4: messaggio("Pagina <news@pagina.example>", "Offerte", "List-Unsubscribe: <https://pagina.example/esci>\r\n", "ciao"),
		5: messaggio("Rinvio <news@rinvio.example>", "Offerte", uno+"/via>\r\n", "ciao"),
		6: messaggio("Anna <anna@persona.example>", "Pranzo", "", "ci vediamo?"),
		7: spamFinto,
	}, "Sent": {}, "Junk": {}, "Cestino": {}}}
	m.mail.dial = f.serve(t)
	var sent []posta.Letter
	fail := false
	m.mail.post = func(_ context.Context, a MailAccount, pass, token string, l posta.Letter) error {
		if fail {
			return errors.New("no")
		}
		if pass != "segreta" || token != "" {
			t.Errorf("accesso sbagliato: %q %q", pass, token)
		}
		sent = append(sent, l)
		return nil
	}
	ctx, me := context.Background(), "io@example.com"
	view := func() mailView { m.wg.Wait(); m.mu.Lock(); defer m.mu.Unlock(); return m.mailViews()[0] }
	if _, err := m.connect(ctx, connectIn{Email: me, Password: "segreta", Manual: true, Host: "imap.example.com", Port: 993, Remember: true}); err != nil {
		t.Fatal(err)
	}
	v, who := view(), map[string]sender{}
	for _, w := range v.Who {
		who[w.Key] = w
	}
	n := who["negozio.example"]
	if len(who) != 4 || !v.Send || n.How != howOne || n.Count != 2 || n.Signup != "Benvenuto nel Negozio" || n.Contact != "privacy@negozio.example" || n.Risk <= 0 || n.Risk >= 50 || who["lista.example"].How != howMail || who["pagina.example"].How != howWeb {
		t.Fatalf("%+v", v.Who)
	}
	// L'indirizzo per uscire identifica l'utente: alla finestra arriva solo il sito, finché non si chiede di uscire.
	if b, _ := json.Marshal(v); strings.Contains(string(b), "x=1") {
		t.Fatal("indirizzo personale nella finestra")
	}

	// Il programma non contatta mai un indirizzo dentro la rete dell'utente: può solo aprire la pagina chi usa il programma.
	if r, err := m.unsubscribe(ctx, me, "negozio.example"); err != nil || r.(map[string]any)["how"] != howWeb || len(got) != 0 {
		t.Fatal(r, err, got)
	}
	outIP = func(netip.Addr) bool { return true }
	if r, err := m.unsubscribe(ctx, me, "negozio.example"); err != nil || r.(map[string]any)["ok"] != true || len(got) != 1 || got[0] != "POST /u?x=1 List-Unsubscribe=One-Click" {
		t.Fatal(r, err, got)
	}
	// Un rinvio non è una conferma: si apre la pagina.
	if r, err := m.unsubscribe(ctx, me, "rinvio.example"); err != nil || r.(map[string]any)["how"] != howWeb || len(got) != 2 {
		t.Fatal(r, err, got)
	}
	if r, err := m.unsubscribe(ctx, me, "pagina.example"); err != nil || r.(map[string]any)["open"] != "https://pagina.example/esci" {
		t.Fatal(r, err)
	}
	if err := m.done(me, "pagina.example", "unsub", howWeb); err != nil {
		t.Fatal(err)
	}
	if r, err := m.unsubscribe(ctx, me, "lista.example"); err != nil || r.(map[string]any)["ok"] != true || len(sent) != 1 || sent[0] != (posta.Letter{From: me, To: "fuori@lista.example", Subject: "via", Text: "unsubscribe"}) {
		t.Fatal(r, err, sent)
	}
	fail = true // se non si riesce a spedire, l'email pronta si apre nel programma di posta
	if r, err := m.unsubscribe(ctx, me, "lista.example"); err != nil || !strings.HasPrefix(r.(map[string]any)["open"].(string), "mailto:fuori@lista.example?subject=via") {
		t.Fatal(r, err)
	}
	if _, err := m.erase(ctx, me, "negozio.example", "privacy@negozio.example", "it"); err == nil || err.Error() != T("w_e_send") {
		t.Fatal(err)
	}
	fail = false
	// Agli spammer non si scrive: non compaiono e non si possono chiedere.
	if _, err := m.unsubscribe(ctx, me, "truffa.example"); err == nil {
		t.Fatal("richiesta a uno spammer")
	}

	if _, err := m.erase(ctx, me, "negozio.example", "non valido", "it"); err == nil || err.Error() != T("er_e_to") {
		t.Fatal(err)
	}
	if _, err := m.erase(ctx, me, "negozio.example", "privacy@negozio.example", "fr"); err != nil || len(sent) != 2 || !strings.Contains(sent[1].Text, me) || !strings.Contains(sent[1].Text, "RGPD") || strings.Contains(sent[1].Text, "{") {
		t.Fatal(err, sent)
	}
	if v = view(); len(v.Reqs) != 4 {
		t.Fatalf("%+v", v.Reqs)
	}

	// Bloccato: ciò che arriva dopo va nello spam, senza toccare il resto. Le richieste restano scritte nelle impostazioni.
	if m.block(me, "altro.example", true) == nil {
		t.Fatal("bloccato uno sconosciuto")
	}
	if err := m.block(me, "pagina.example", true); err != nil {
		t.Fatal(err)
	}
	m.cfg.Terms = termsVersion - 1 // finché non si accettano le condizioni nuove non si tocca la posta
	if m.guard(); f.count("Junk") != 0 {
		t.Fatal("posta spostata senza condizioni accettate")
	}
	m.cfg.Terms = termsVersion
	m.guard()
	if v = view(); v.Err != "" || f.count("Junk") != 1 || f.count("INBOX") != 6 {
		t.Fatal(v.Err, f.count("Junk"))
	}
	m.guard() // non prima di sei ore
	m.wg.Wait()
	if b, _ := os.ReadFile(configPath()); !strings.Contains(string(b), "lista.example") || strings.Contains(string(b), "x=1") {
		t.Fatal(string(b))
	}
	if s := m.types(); !strings.Contains(s, "mail_unsub") || !strings.Contains(s, "mail_erase") || !strings.Contains(s, "mail_block") {
		t.Fatal(s)
	}
	m.scan(me, 30, "")
	v = view()
	// Tutti i messaggi di un mittente, da due cartelle, poi di nuovo al loro posto.
	if err := m.move(me, nil, "negozio.example", "trash"); err != nil {
		t.Fatal(err)
	}
	if v = view(); v.Moved != 2 || f.count("Cestino") != 2 {
		t.Fatalf("%+v", v)
	}
	m.restore(me)
	if view(); f.count("Cestino") != 0 || f.count("INBOX") != 6 {
		t.Fatal("non tornati")
	}
	m.scan(me, 30, "")
	view()
	m.move(me, []int{idDi(m, "Conto sospeso")}, "pagina.example", "trash")
	if v = view(); v.Moved != 2 || f.count("Junk") != 0 || f.count("INBOX") != 5 {
		t.Fatalf("%+v", v)
	}
	m.restore(me)
	if v = view(); v.Err != "" || f.count("Junk") != 1 || f.count("INBOX") != 6 {
		t.Fatal(v.Err, "non tornati nelle due cartelle")
	}
}

// Microsoft non fa spedire senza un permesso in più: l'email si prepara soltanto.
func TestSpedizionePossibile(t *testing.T) {
	if canSend(MailAccount{Host: "outlook.office365.com", Web: posta.WebMicrosoft}) || !canSend(MailAccount{Host: "imap.gmail.com", Web: posta.WebGoogle}) {
		t.Fatal("spedizione")
	}
	u, err := url.Parse(mailtoURL("a+b@example.com", "Ciao & via", "riga 1\nriga 2"))
	if err != nil || u.Query().Get("subject") != "Ciao & via" || u.Query().Get("body") != "riga 1\r\nriga 2" {
		t.Fatal(u, err)
	}
}

// Lo spazio web rifiuta i programmi che non dicono chi sono: fino alla 0.3 nessun aggiornamento poteva riuscire.
func TestAggiornamentoDaDentro(t *testing.T) {
	m, old := setup(t), siteURL
	n := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n++; !strings.HasPrefix(r.Header.Get("User-Agent"), "Wolmuti") {
			w.WriteHeader(403)
			return
		}
		io.WriteString(w, `{"versione":"99.0.0"}`)
	}))
	defer s.Close()
	siteURL = s.URL
	defer func() { siteURL = old }()
	u := &updater{hub: m.hub}
	u.peek()
	u.peek() // riaprire la finestra non ripete la domanda
	if i := u.info(); !i.Available || i.Version != "99.0.0" || n != 1 {
		t.Fatalf("%+v %d", i, n)
	}
}

// La finestra conta questi elenchi: devono arrivare anche vuoti. Nella 0.4.0 mancava «reqs» e la pagina non si apriva.
func TestElenchiSemprePresenti(t *testing.T) {
	m := setup(t)
	m.cfg.Mail = []*MailAccount{{Email: "io@example.com", Host: "imap.example.com"}}
	m.mu.Lock()
	b, _ := json.Marshal(m.mailViews()[0])
	m.mu.Unlock()
	var v map[string]any
	json.Unmarshal(b, &v)
	for _, k := range []string{"list", "who", "reqs", "folders"} {
		if _, ok := v[k].([]any); !ok {
			t.Errorf("manca l'elenco %s: %s", k, b)
		}
	}
}

func TestProviderScelto(t *testing.T) {
	m := setup(t)
	if h, ok := posta.ByWeb(posta.WebGoogle); !ok || h.Name != "imap.gmail.com" {
		t.Fatal(h)
	}
	if _, ok := posta.ByWeb(""); ok {
		t.Fatal("provider vuoto")
	}
	if _, err := m.enterBox(context.Background(), connectIn{Email: "a@outlook.com", Web: posta.WebGoogle}); err == nil || err.Error() != T("m_e_prov") {
		t.Fatal(err)
	}
}
