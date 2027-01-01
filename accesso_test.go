package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"wolmuti-blacklist-monitor/posta"
)

// providerFinto fa la parte della pagina di accesso: nelle prove non si contatta mai un provider vero.
type providerFinto struct {
	mu        sync.Mutex
	challenge string
	back      string
	refresh   string
	access    string
	revoked   string
	asked     int
}

func (p *providerFinto) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r.ParseForm()
	f := r.PostForm
	if r.URL.Path == "/revoke" {
		p.revoked = f.Get("token")
		return
	}
	p.asked++
	sum := sha256.Sum256([]byte(f.Get("code_verifier")))
	good := f.Get("client_id") == "prova" && (f.Get("grant_type") == "authorization_code" && f.Get("code") == "codice" && f.Get("redirect_uri") == p.back && base64.RawURLEncoding.EncodeToString(sum[:]) == p.challenge ||
		f.Get("grant_type") == "refresh_token" && f.Get("refresh_token") == p.refresh)
	if !good {
		w.WriteHeader(400)
		io.WriteString(w, `{"error":"invalid_grant"}`)
		return
	}
	p.refresh += "+" // il permesso lungo cambia a ogni uso, come da Microsoft
	json.NewEncoder(w).Encode(map[string]string{"access_token": p.access, "refresh_token": p.refresh})
}

func TestAccessoDalSito(t *testing.T) {
	p := &providerFinto{refresh: "lungo", access: "breve"}
	s := httptest.NewServer(p)
	defer s.Close()
	oldKeys, oldWeb, oldLogins, k := keyStore, openWeb, webLogins, &keysFinti{m: map[string]string{}}
	keyStore = k
	defer func() { keyStore, openWeb, webLogins = oldKeys, oldWeb, oldLogins }()
	m := setup(t)
	f := &caselleFinte{pass: "breve", next: 100, box: map[string]map[int]string{"INBOX": {1: buona, 2: spamFinto}, "Sent": {}, "Junk": {}, "Cestino": {}}}
	m.mail.dial = f.serve(t)
	ctx, mail := context.Background(), "io@gmail.com"
	view := func() mailView { m.wg.Wait(); m.mu.Lock(); defer m.mu.Unlock(); return m.mailViews()[0] }

	// Senza registrazione presso il provider resta tutto com'era.
	if r, _ := m.connect(ctx, connectIn{Email: mail}); r.(map[string]any)["ask"] != "password" {
		t.Fatal(r)
	}
	if _, err := m.enterBox(ctx, connectIn{Email: mail}); err == nil {
		t.Fatal("accesso senza ID client")
	}
	webLogins = func(n string) (webLogin, bool) {
		return webLogin{id: "prova", auth: s.URL + "/auth", token: s.URL + "/token", scope: "posta", local: "127.0.0.1", revoke: s.URL + "/revoke"}, n == posta.WebGoogle
	}
	if r, _ := m.connect(ctx, connectIn{Email: mail}); r.(map[string]any)["ask"] != "web" {
		t.Fatal(r)
	}
	// answer fa la parte dell'utente nel browser.
	answer := func(v url.Values) func(string) error {
		return func(u string) error {
			a, _ := url.Parse(u)
			q := a.Query()
			p.mu.Lock()
			p.challenge, p.back = q.Get("code_challenge"), q.Get("redirect_uri")
			p.mu.Unlock()
			if q.Get("login_hint") != mail || q.Get("code_challenge_method") != "S256" || !strings.HasPrefix(p.back, "http://127.0.0.1:") {
				t.Error(u)
			}
			go func() {
				// Una pagina estranea che prova a indovinare non conta.
				if r, err := http.Get(p.back + "/?state=falso&code=codice"); err != nil || r.StatusCode != 404 {
					t.Error("accettato un ritorno estraneo")
				}
				v.Set("state", q.Get("state"))
				r, err := http.Get(p.back + "/?" + v.Encode())
				if err != nil {
					t.Error(err)
					return
				}
				b, _ := io.ReadAll(r.Body)
				if r.StatusCode != 200 || !strings.Contains(string(b), T("m_web_okx")) {
					t.Error(string(b))
				}
			}()
			return nil
		}
	}
	openWeb = answer(url.Values{"error": {"access_denied"}})
	if _, err := m.enterBox(ctx, connectIn{Email: mail}); err == nil || err.Error() != T("m_e_refused") {
		t.Fatal(err)
	}
	openWeb = func(string) error { return nil }
	c, stop := context.WithCancel(ctx)
	stop()
	if _, err := m.enterBox(c, connectIn{Email: mail}); err == nil || err.Error() != T("m_e_late") || p.asked != 0 {
		t.Fatal(err)
	}
	openWeb = answer(url.Values{"code": {"codice"}})
	p.access = "di un altro"
	if _, err := m.enterBox(ctx, connectIn{Email: mail}); err == nil || err.Error() != T("m_e_other", "e", mail) || len(m.cfg.Mail) != 0 {
		t.Fatal(err)
	}
	p.access = "breve"
	if _, err := m.enterBox(ctx, connectIn{Email: mail, Remember: true}); err != nil {
		t.Fatal(err)
	}
	v := view()
	if v.Err != "" || v.Seen != 2 || len(v.List) != 1 || v.Web != posta.WebGoogle || !v.Saved || k.m[keyID(mail)] != p.refresh {
		t.Fatalf("%+v %v %s", v, k.m, p.refresh)
	}
	b, _ := os.ReadFile(configPath())
	w, _ := json.Marshal(v)
	if strings.Contains(string(b)+string(w), "lungo") || strings.Contains(string(b)+string(w), "breve") {
		t.Fatal("permesso fuori posto")
	}
	// Permesso tolto dall'utente sul sito: si richiede l'accesso.
	old := p.refresh
	p.refresh = "altro"
	m.scan(mail, 7, "")
	if v = view(); v.Err != T("m_e_again") || v.Ready || len(k.m) != 0 {
		t.Fatalf("%+v", v)
	}
	p.refresh = old
	m.enterBox(ctx, connectIn{Email: mail, Remember: true})
	view()
	last := p.refresh
	if err := m.forget(mail); err != nil || len(k.m) != 0 {
		t.Fatal(err)
	}
	m.wg.Wait()
	if p.mu.Lock(); p.revoked != last {
		t.Fatal("permesso non tolto: ", p.revoked)
	}
	p.mu.Unlock()
}
