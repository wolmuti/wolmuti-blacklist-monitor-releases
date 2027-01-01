package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"wolmuti-blacklist-monitor/motore"
	"wolmuti-blacklist-monitor/posta"
)

// Chi ha l'indirizzo dell'utente, letto dai messaggi dell'ultima ricerca, e le richieste per farsi togliere.
// Parte solo ciò che l'utente ha scelto e confermato. Agli spammer non si scrive mai: saprebbero che l'indirizzo è usato.

const (
	howOne  = "one"  // una richiesta al sito della lista, senza aprire pagine (RFC 8058)
	howMail = "mail" // un'email dalla casella dell'utente
	howWeb  = "web"  // una pagina da aprire nel browser

	unsubWait = 10 * 24 * time.Hour // dopo questi giorni chi scrive ancora non ha rispettato la richiesta
	guardGap  = 6 * time.Hour
	maxReqs   = 1000
	maxBlock  = 500
	maxLites  = 10 // messaggi mostrati per ogni mittente
)

// MailReq è una richiesta inviata.
type MailReq struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Type string `json:"type"` // unsub | erase
	How  string `json:"how"`
	To   string `json:"to,omitempty"`
	At   int64  `json:"at"`
}

type mailLite struct {
	ID      int    `json:"id"`
	Subject string `json:"subject"`
	At      int64  `json:"at"`
	Risk    int    `json:"risk"`
}

// sender è qualcuno che ha l'indirizzo: una lista oppure un sito con una registrazione.
type sender struct {
	Key     string     `json:"key"`
	Name    string     `json:"name"`
	From    string     `json:"from"`
	Kind    string     `json:"kind"`
	How     string     `json:"how"`  // vuoto: non dice come uscire
	Host    string     `json:"host"` // sito che riceve la richiesta
	Risk    int        `json:"risk"`
	Count   int        `json:"count"`
	First   int64      `json:"first"`
	Last    int64      `json:"last"`
	Signup  string     `json:"signup"` // oggetto del messaggio di registrazione
	Since   int64      `json:"since"`  // quando è arrivato
	Tag     string     `json:"tag"`
	Contact string     `json:"contact"`
	Mails   []mailLite `json:"mails"`
	Blocked bool       `json:"blocked"`

	unsub posta.Unsub
	sum   int
	spam  int
	ids   []int
}

// sources raccoglie i mittenti di una ricerca.
type sources map[string]*sender

func (x sources) add(id int, g *posta.Mail, v posta.Verdict, me string) {
	w := posta.Who(g, v, me)
	if w.Key == "" || strings.EqualFold(v.From, me) {
		return
	}
	s := x[w.Key]
	if s == nil {
		s = &sender{Key: w.Key, First: v.At, Mails: []mailLite{}}
		x[w.Key] = s
	}
	s.Count++
	s.sum += v.Risk
	s.ids = append(s.ids, id)
	if v.Level == posta.Spam {
		s.spam++
	}
	if v.At >= s.Last || s.From == "" {
		s.Last, s.From = v.At, v.From
		if v.Name != "" {
			s.Name = v.Name
		}
	}
	s.First = min(s.First, v.At)
	if w.Kind == posta.KindNews || s.Kind == "" {
		s.Kind = w.Kind
	}
	// Vale il modo di uscire più recente: gli indirizzi vecchi spesso non rispondono più. I messaggi falsi non contano.
	if fake := slices.ContainsFunc(v.Reasons, func(r posta.Reason) bool { return r.Code == "fake" || r.Code == "brand" }); !fake && w.Unsub != (posta.Unsub{}) && v.At >= s.Last {
		s.unsub = w.Unsub
		if !w.Signed { // senza firma non si sa chi c'è dietro: si apre solo la pagina, la guarda l'utente
			s.unsub.One = ""
		}
	}
	if w.Signup && (s.Since == 0 || v.At < s.Since) {
		s.Signup, s.Since = v.Subject, v.At
	}
	if w.Contact != "" {
		s.Contact = w.Contact
	}
	if w.Tag != "" {
		s.Tag = w.Tag
	}
	s.Mails = append(s.Mails, mailLite{id, v.Subject, v.At, v.Risk})
}

// list restituisce chi ha l'indirizzo, da chi scrive di più. Restano fuori le persone e chi manda soprattutto spam.
func (x sources) list(known map[string]bool) []*sender {
	out := []*sender{}
	for _, s := range x {
		if s.Kind == "" || 2*s.spam > s.Count || s.Kind == posta.KindService && s.Signup == "" && known[s.From] {
			continue
		}
		s.Risk = (s.sum + s.Count/2) / s.Count
		switch {
		case s.unsub.One != "":
			s.How, s.Host = howOne, hostOf(s.unsub.One)
		case s.unsub.Mail != "":
			s.How = howMail
			s.Host, _, _, _ = posta.Mailto(s.unsub.Mail)
		case s.unsub.Web != "":
			s.How, s.Host = howWeb, hostOf(s.unsub.Web)
		}
		slices.SortStableFunc(s.Mails, func(a, b mailLite) int { return int(min(1, max(-1, b.At-a.At))) })
		s.Mails = s.Mails[:min(maxLites, len(s.Mails))]
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b *sender) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

func hostOf(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func (m *Manager) source(email, key string) (sender, bool) {
	m.mail.mu.Lock()
	defer m.mail.mu.Unlock()
	if s := m.mail.ses[email]; s != nil {
		for _, x := range s.who {
			if x.Key == key {
				return *x, true
			}
		}
	}
	return sender{}, false
}

/* ---------- togliersi da una lista ---------- */

// outIP: l'indirizzo per uscire lo scrive chi spedisce. Non deve poter portare dentro la rete dell'utente. Le prove lo cambiano.
var outIP = func(a netip.Addr) bool {
	a = a.Unmap()
	return motore.Public(a) || a.Is6() && a.IsGlobalUnicast() && !a.IsPrivate()
}

var oneClient = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // RFC 8058: nessun rinvio
	Transport: &http.Transport{
		TLSHandshakeTimeout: 15 * time.Second,
		DialContext: (&net.Dialer{Timeout: 15 * time.Second, Control: func(_, addr string, _ syscall.RawConn) error {
			a, err := netip.ParseAddrPort(addr)
			if err != nil || !outIP(a.Addr()) {
				return errors.New("indirizzo non ammesso")
			}
			return nil
		}}).DialContext,
	},
}

func oneClick(ctx context.Context, u string) error {
	q, err := http.NewRequestWithContext(ctx, "POST", u, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return err
	}
	q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	q.Header.Set("User-Agent", agent())
	r, err := oneClient.Do(q)
	if err != nil {
		return errors.New("disiscrizione: collegamento non riuscito") // l'errore vero contiene l'indirizzo, che è personale
	}
	io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
	r.Body.Close()
	if r.StatusCode/100 != 2 {
		return fmt.Errorf("disiscrizione: HTTP %d", r.StatusCode)
	}
	return nil
}

// unsubscribe chiede a una lista di togliere l'utente. Se non può farlo da solo restituisce la pagina o l'email da aprire.
func (m *Manager) unsubscribe(ctx context.Context, email, key string) (any, error) {
	s, ok := m.source(email, key)
	if !ok || s.How == "" {
		return nil, errors.New(T("w_e_gone"))
	}
	ctx, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	if s.unsub.One != "" {
		err := oneClick(ctx, s.unsub.One)
		if err == nil {
			return m.asked(email, MailReq{Key: key, Name: s.Name, Type: "unsub", How: howOne, To: s.Host})
		}
		logf("%v", err)
	}
	if to, subject, text, ok := posta.Mailto(s.unsub.Mail); ok {
		if subject == "" {
			subject = "unsubscribe"
		}
		if text == "" {
			text = "unsubscribe"
		}
		if m.canSend(email) {
			err := m.send(ctx, email, posta.Letter{To: to, Subject: subject, Text: text})
			if err == nil {
				return m.asked(email, MailReq{Key: key, Name: s.Name, Type: "unsub", How: howMail, To: to})
			}
			logf("disiscrizione con un'email: %v", errKind(err))
		}
		if s.unsub.Web == "" {
			return map[string]any{"open": mailtoURL(to, subject, text), "how": howMail}, nil
		}
	}
	if s.unsub.Web != "" {
		return map[string]any{"open": s.unsub.Web, "how": howWeb}, nil
	}
	return nil, errors.New(T("w_e_ko"))
}

func mailtoURL(to, subject, text string) string {
	q := func(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
	return "mailto:" + url.PathEscape(to) + "?subject=" + q(subject) + "&body=" + q(strings.ReplaceAll(text, "\n", "\r\n"))
}

// asked annota una richiesta partita, o che l'utente dice di aver completato nel sito.
func (m *Manager) asked(email string, r MailReq) (any, error) {
	m.mu.Lock()
	a := m.account(email)
	if a == nil {
		m.mu.Unlock()
		return nil, errNotFound
	}
	r.At = m.now().UnixMilli()
	a.Reqs = slices.DeleteFunc(a.Reqs, func(x MailReq) bool { return x.Key == r.Key && x.Type == r.Type })
	if a.Reqs = append(a.Reqs, r); len(a.Reqs) > maxReqs {
		a.Reqs = a.Reqs[1:]
	}
	m.event(&Box{Email: email}, "mail_"+r.Type, r.Key)
	m.save()
	m.mu.Unlock()
	m.mailPush()
	return map[string]any{"ok": true, "how": r.How}, nil
}

// done: l'utente ha completato la richiesta da sé, nel sito o nel suo programma di posta.
func (m *Manager) done(email, key, typ, how string) error {
	s, ok := m.source(email, key)
	if !ok || typ != "unsub" && typ != "erase" || how != howWeb && how != howMail {
		return errors.New(T("w_e_gone"))
	}
	_, err := m.asked(email, MailReq{Key: key, Name: s.Name, Type: typ, How: how})
	return err
}

/* ---------- cancellazione dei dati ---------- */

// eraseLetter prepara la richiesta di cancellazione (GDPR, articoli 17 e 21). Dice solo ciò che risulta dai messaggi.
func (m *Manager) eraseLetter(email, key, l string) (map[string]any, error) {
	s, ok := m.source(email, key)
	if !ok {
		return nil, errors.New(T("w_e_gone"))
	}
	if !slices.Contains(langs, l) {
		l = curLang()
	}
	who := key
	if s.Name != "" {
		who = s.Name + " (" + key + ")"
	}
	return map[string]any{"to": s.Contact, "subject": TL(l, "er_subject"), "text": TL(l, "er_text", "who", who, "email", email, "date", m.now().Format("2006-01-02")), "send": m.canSend(email)}, nil
}

func (m *Manager) erase(ctx context.Context, email, key, to, l string) (any, error) {
	t, err := m.eraseLetter(email, key, l)
	if err != nil {
		return nil, err
	}
	if to, _, err = motore.SplitEmail(to); err != nil {
		return nil, errors.New(T("er_e_to"))
	}
	n := posta.Letter{To: to, Subject: t["subject"].(string), Text: t["text"].(string)}
	if !m.canSend(email) {
		return map[string]any{"open": mailtoURL(n.To, n.Subject, n.Text), "how": howMail}, nil
	}
	ctx, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	if err = m.send(ctx, email, n); err != nil {
		logf("richiesta di cancellazione: %v", errKind(err))
		return nil, errors.New(T("w_e_send"))
	}
	s, _ := m.source(email, key)
	return m.asked(email, MailReq{Key: key, Name: s.Name, Type: "erase", How: howMail, To: to})
}

/* ---------- spedizione dalla casella dell'utente ---------- */

// errKind toglie dal registro ciò che ha scritto il server, che può ripetere indirizzi e testi.
func errKind(err error) string {
	var no *posta.NoErr
	if errors.As(err, &no) {
		return "il server non ha accettato il messaggio"
	}
	return err.Error()
}

func (m *Manager) canSend(email string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.account(email)
	return a != nil && canSend(*a)
}

// canSend: a Microsoft servirebbe un permesso in più, che il programma non chiede.
func canSend(a MailAccount) bool { return a.Web != posta.WebMicrosoft && posta.Outgoing(a.Host) != "" }

func (m *Manager) send(ctx context.Context, email string, l posta.Letter) error {
	m.mu.Lock()
	p := m.account(email)
	if p == nil {
		m.mu.Unlock()
		return errNotFound
	}
	a := *p
	m.mu.Unlock()
	m.mail.mu.Lock()
	pass := m.mail.get(email).pass
	m.mail.mu.Unlock()
	if pass == "" {
		var err error
		if pass, err = keyStore.get(keyID(email)); err != nil {
			return errPass
		}
	}
	token := ""
	if a.Web != "" {
		w, ok := webLogins(a.Web)
		if !ok {
			return posta.ErrLogin
		}
		t, err := w.renew(ctx, pass)
		if err != nil {
			return err
		}
		token = t.Access
	}
	l.From = email
	return m.mail.post(ctx, a, pass, token, l)
}

func postLetter(ctx context.Context, a MailAccount, pass, token string, l posta.Letter) error {
	h := posta.Outgoing(a.Host)
	return posta.Send(ctx, h, []int{465, 587}, &tls.Config{ServerName: h, MinVersion: tls.VersionTLS12}, a.User, pass, token, l)
}

/* ---------- mittenti bloccati ---------- */

// block: i prossimi messaggi di questo mittente vanno da soli nello spam, finché il programma è aperto.
func (m *Manager) block(email, key string, on bool) error {
	m.mu.Lock()
	a := m.account(email)
	if a == nil {
		m.mu.Unlock()
		return errNotFound
	}
	a.Block = slices.DeleteFunc(a.Block, func(k string) bool { return k == key })
	if on {
		if _, ok := m.source(email, key); !ok || len(a.Block) >= maxBlock {
			m.mu.Unlock()
			return errors.New(T("w_e_gone"))
		}
		a.Block, a.Guard = append(a.Block, key), 0
	}
	m.save()
	m.mu.Unlock()
	m.mailPush()
	return nil
}

// guard cerca nella posta arrivata da poco i mittenti bloccati e li sposta nello spam.
func (m *Manager) guard() {
	m.mu.Lock()
	now, pick := m.now(), ""
	if m.cfg.Terms >= termsVersion {
		for _, a := range m.cfg.Mail {
			if len(a.Block) > 0 && a.Saved && now.UnixMilli()-a.Guard > guardGap.Milliseconds() {
				a.Guard, pick = now.UnixMilli(), a.Email
				m.save()
				break
			}
		}
	}
	m.mu.Unlock()
	if pick == "" {
		return
	}
	err := m.job(pick, "guard", func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error {
		f, err := c.Folders()
		if err != nil || f.Junk == "" {
			return err
		}
		if _, err = c.Open("INBOX", true, 0); err != nil {
			return err
		}
		ids, err := c.Recent(m.now().AddDate(0, 0, -3), maxMails)
		if err != nil {
			return err
		}
		var out []uint32
		if err = c.From(ids, func(u uint32, from string) {
			if slices.Contains(a.Block, posta.SenderKey(from)) {
				out = append(out, u)
			}
		}); err != nil || len(out) == 0 {
			return err
		}
		if _, _, err = c.Move(out, f.Junk); err != nil {
			return err
		}
		m.mu.Lock()
		m.event(&Box{Email: a.Email}, "mail_block", TN("m_mails", len(out)))
		m.mu.Unlock()
		return nil
	})
	if err != nil {
		logf("mittenti bloccati: %v", err)
	}
}
