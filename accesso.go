package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"wolmuti-blacklist-monitor/motore"
	"wolmuti-blacklist-monitor/posta"
)

// L'accesso dalla pagina del provider (OAuth 2.0 con PKCE, RFC 8252): password e verifica in due passaggi restano fra
// l'utente e il provider, nel suo browser. Il programma riceve solo un permesso, che l'utente può togliere quando vuole.
//
// Gli ID client sono pubblici e si ottengono registrando il programma presso il provider. Finché un ID è vuoto quel
// provider funziona come prima. Mai usare l'ID di un altro programma.
var (
	microsoftID = "c75cf2e1-200b-4441-a5df-f1323e055c99"
	googleID    = "796420300640-amqp4t6hbiknr2011vgbeiumg5poqsnk.apps.googleusercontent.com"
	// Google chiede anche questo valore ai programmi da installare, pur dichiarando che non è riservato.
	// Non sta nel codice: arriva da tools/build.py (GOOGLE_SECRET). Se manca, Gmail usa la password per app.
	googleSecret = ""
)

type webLogin struct {
	id, secret  string
	auth, token string
	scope       string
	local       string // nome con cui il provider accetta questo computer nell'indirizzo di ritorno
	revoke      string
	extra       map[string]string
}

// webLogins si cambia nelle prove.
var webLogins = func(name string) (webLogin, bool) {
	var w webLogin
	switch name {
	case posta.WebMicrosoft:
		const u = "https://login.microsoftonline.com/common/oauth2/v2.0/"
		w = webLogin{id: microsoftID, auth: u + "authorize", token: u + "token", scope: "https://outlook.office.com/IMAP.AccessAsUser.All offline_access", local: "localhost", extra: map[string]string{"prompt": "select_account"}}
	case posta.WebGoogle:
		w = webLogin{id: googleID, secret: googleSecret, auth: "https://accounts.google.com/o/oauth2/v2/auth", token: "https://oauth2.googleapis.com/token", scope: "https://mail.google.com/", local: "127.0.0.1", revoke: "https://oauth2.googleapis.com/revoke", extra: map[string]string{"access_type": "offline", "prompt": "consent"}}
	}
	return w, w.id != "" && (name != posta.WebGoogle || w.secret != "")
}

var (
	errRefused = errors.New("accesso rifiutato dall'utente") // ha premuto Annulla nella pagina del provider
	errExpired = errors.New("permesso non più valido")
	openWeb    = openPath // browser predefinito: lì l'utente di solito è già entrato
)

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Error   string `json:"error"`
}

// ask parla con il provider. Codici e permessi non finiscono mai negli errori.
func (w webLogin) ask(ctx context.Context, f url.Values) (tokens, error) {
	var t tokens
	f.Set("client_id", w.id)
	if w.secret != "" {
		f.Set("client_secret", w.secret)
	}
	q, err := http.NewRequestWithContext(ctx, "POST", w.token, strings.NewReader(f.Encode()))
	if err != nil {
		return t, err
	}
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r, err := httpc.Do(q)
	if err != nil {
		return t, err
	}
	defer r.Body.Close()
	json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&t)
	if t.Error == "invalid_grant" || t.Error == "interaction_required" {
		return t, errExpired
	}
	if r.StatusCode != 200 || t.Access == "" {
		return t, fmt.Errorf("accesso dal sito: HTTP %d %.40q", r.StatusCode, t.Error)
	}
	return t, nil
}

// renew chiede un permesso breve. Alcuni provider cambiano anche quello lungo: in quel caso vale il nuovo.
func (w webLogin) renew(ctx context.Context, refresh string) (tokens, error) {
	t, err := w.ask(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	if err == nil && t.Refresh == "" {
		t.Refresh = refresh
	}
	return t, err
}

// enter apre la pagina del provider e aspetta il ritorno su una porta di questo computer, aperta solo per questo.
func (w webLogin) enter(ctx context.Context, email string) (tokens, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return tokens{}, err
	}
	state, verifier := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	back := fmt.Sprintf("http://%s:%d", w.local, l.Addr().(*net.TCPAddr).Port)
	q := url.Values{"client_id": {w.id}, "redirect_uri": {back}, "response_type": {"code"}, "scope": {w.scope}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "login_hint": {email}}
	for k, v := range w.extra {
		q.Set(k, v)
	}
	got := make(chan url.Values, 1)
	s := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		if r.URL.Path != "/" || subtle.ConstantTimeCompare([]byte(v.Get("state")), []byte(state)) != 1 {
			http.NotFound(rw, r)
			return
		}
		title, text := T("m_web_ok"), T("m_web_okx")
		if v.Get("code") == "" {
			title = T("m_web_no")
		}
		h := rw.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		fmt.Fprintf(rw, `<!doctype html><html lang="%s"><meta name="viewport" content="width=device-width"><title>%s</title><style>body{font:17px/1.5 system-ui,sans-serif;max-width:32em;margin:15vh auto;padding:0 20px;color:#0c1f3c;background:#fff}</style><h1>%[2]s</h1><p>%s</p></html>`, curLang(), html.EscapeString(title), html.EscapeString(text))
		select {
		case got <- v:
		default:
		}
	})}
	go s.Serve(l)
	defer func() { // la pagina di risposta deve arrivare prima della chiusura
		c, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		s.Shutdown(c)
		s.Close()
	}()
	if err = openWeb(w.auth + "?" + q.Encode()); err != nil {
		return tokens{}, err
	}
	select {
	case <-ctx.Done():
		return tokens{}, ctx.Err()
	case v := <-got:
		if v.Get("code") == "" {
			logf("accesso dal sito: %.40q", v.Get("error"))
			return tokens{}, errRefused
		}
		t, err := w.ask(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {v.Get("code")}, "redirect_uri": {back}, "code_verifier": {verifier}})
		if err == nil && t.Refresh == "" {
			err = errors.New("accesso dal sito: manca il permesso duraturo")
		}
		return t, err
	}
}

// enterBox collega una casella dalla pagina del provider. Risponde quando l'utente ha finito, annulla o passano dieci minuti.
func (m *Manager) enterBox(ctx context.Context, in connectIn) (any, error) {
	email, domain, err := motore.SplitEmail(in.Email)
	if err != nil {
		return nil, errors.New(T("e_email"))
	}
	email = strings.ToLower(email)
	h, known := posta.ByDomain(domain)
	if g, ok := posta.ByWeb(in.Web); ok {
		if known && h.Web != in.Web {
			return nil, errors.New(T("m_e_prov"))
		}
		h = g
	} else if !known {
		h, _ = posta.Find(ctx, m.dns, domain, m.mail.try)
	}
	w, ok := webLogins(h.Web)
	if !ok {
		return nil, errors.New(T("m_e_login"))
	}
	ctx, stop := context.WithTimeout(ctx, 10*time.Minute)
	defer stop()
	t, err := w.enter(ctx, email)
	switch {
	case errors.Is(err, errRefused):
		return nil, errors.New(T("m_e_refused"))
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return nil, errors.New(T("m_e_late"))
	case err != nil:
		logf("%v", err)
		return nil, errors.New(T("m_e_web"))
	}
	c, err := m.mail.dial(ctx, MailAccount{Host: h.Name})
	if err == nil {
		err = c.LoginToken(email, t.Access)
		c.Close()
	}
	if err != nil {
		logf("posta: accesso dal sito non riuscito: %v", err)
		if errors.Is(err, posta.ErrLogin) {
			return nil, errors.New(T("m_e_other", "e", email))
		}
		return nil, errors.New(mailErr(err))
	}
	return m.join(MailAccount{Email: email, Host: h.Name, User: email, Web: h.Web}, t.Refresh, in)
}

// enterMail entra nella casella con ciò che la casella usa: password o permesso. Restituisce il segreto da ricordare.
func enterMail(ctx context.Context, c *posta.Client, a MailAccount, secret string) (string, error) {
	if a.Web == "" {
		return secret, c.Login(a.User, secret)
	}
	w, ok := webLogins(a.Web)
	if !ok {
		return "", posta.ErrLogin
	}
	t, err := w.renew(ctx, secret)
	if errors.Is(err, errExpired) {
		return "", posta.ErrLogin
	}
	if err != nil {
		return "", err
	}
	return t.Refresh, c.LoginToken(a.User, t.Access)
}

// leave toglie il permesso anche presso il provider, dove si può.
func leave(a MailAccount, secret string) {
	w, ok := webLogins(a.Web)
	if !ok || w.revoke == "" || secret == "" {
		return
	}
	if r, err := httpc.PostForm(w.revoke, url.Values{"token": {secret}}); err != nil {
		logf("permesso non tolto: collegamento non riuscito")
	} else {
		r.Body.Close()
	}
}
