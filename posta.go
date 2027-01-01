package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"wolmuti-blacklist-monitor/motore"
	"wolmuti-blacklist-monitor/posta"
)

const (
	maxMails = 500 // messaggi guardati per volta
	maxEmls  = 20  // email aperte insieme
)

// MailAccount è una casella collegata. La password non sta mai qui.
type MailAccount struct {
	Email string `json:"email"`
	Host  string `json:"host"`
	User  string `json:"user"`
	Web   string `json:"web,omitempty"` // entrato dalla pagina del provider, senza password
	Saved bool   `json:"saved"`         // password o permesso nel portachiavi del sistema
	Last  int64  `json:"last"`
}

type found struct {
	posta.Verdict
	UID uint32 `json:"uid"`
}

// session è ciò che si sa di una casella finché il programma resta aperto.
type session struct {
	pass  string // password, oppure permesso del provider
	busy  bool
	step  string // connect, read, move
	done  int
	total int
	err   string
	seen  int // messaggi guardati, -1 se la ricerca non è ancora stata fatta
	valid uint32
	list  []found
	trash string
	junk  string
	undo  posta.Moved
	undoN int
	where string // trash o junk: dove sono andati gli ultimi
}

type mailBox struct {
	mu   sync.Mutex
	ses  map[string]*session
	dial func(ctx context.Context, host string) (*posta.Client, error)
	try  func(ctx context.Context, host string) bool
}

func newMailBox() *mailBox {
	return &mailBox{ses: map[string]*session{}, try: posta.Try, dial: func(ctx context.Context, host string) (*posta.Client, error) {
		return posta.Dial(ctx, net.JoinHostPort(host, "993"), &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	}}
}

func (p *mailBox) get(email string) *session {
	s := p.ses[email]
	if s == nil {
		s = &session{seen: -1}
		p.ses[email] = s
	}
	return s
}

type mailView struct {
	MailAccount
	Ready bool    `json:"ready"` // la password c'è: si può cercare senza chiederla
	Busy  bool    `json:"busy"`
	Step  string  `json:"step"`
	Done  int     `json:"done"`
	Total int     `json:"total"`
	Err   string  `json:"err"`
	Seen  int     `json:"seen"`
	List  []found `json:"list"`
	Undo  int     `json:"undo"`
	Moved int     `json:"moved"`
	Where string  `json:"where"`
	Junk  bool    `json:"junk"`
}

// mailViews si chiama con m.mu bloccato.
func (m *Manager) mailViews() []mailView {
	out := []mailView{}
	m.mail.mu.Lock()
	defer m.mail.mu.Unlock()
	for _, a := range m.cfg.Mail {
		s := m.mail.get(a.Email)
		v := mailView{*a, s.pass != "" || a.Saved, s.busy, s.step, s.done, s.total, s.err, s.seen, append([]found{}, s.list...), len(s.undo.UIDs), s.undoN, s.where, s.junk != ""}
		out = append(out, v)
	}
	return out
}

func (m *Manager) mailPush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hub.send("mail", m.mailViews())
}

func (m *Manager) account(email string) *MailAccount {
	for _, a := range m.cfg.Mail {
		if a.Email == email {
			return a
		}
	}
	return nil
}

func mailErr(err error) string {
	var de *net.DNSError
	var no *posta.NoErr
	var ne net.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, posta.ErrLogin):
		return T("m_e_login")
	case errors.Is(err, posta.ErrChanged):
		return T("m_e_changed")
	case errors.As(err, &de):
		return T("m_e_host")
	case errors.As(err, new(*tls.CertificateVerificationError)):
		return T("m_e_cert")
	case errors.As(err, &no):
		return T("m_e_server")
	case errors.As(err, &ne) && ne.Timeout():
		return T("m_e_time")
	}
	return T("m_e_net")
}

type connectIn struct {
	Email    string
	Password string
	Host     string // scritto dall'utente, oppure confermato
	Remember bool
	Days     int
}

// connect trova il server, prova l'accesso e fa partire la ricerca. Se serve qualcosa dall'utente lo dice nella risposta.
func (m *Manager) connect(ctx context.Context, in connectIn) (any, error) {
	email, domain, err := motore.SplitEmail(in.Email)
	if err != nil {
		return nil, errors.New(T("e_email"))
	}
	email = strings.ToLower(email)
	h, ok := posta.ByDomain(domain)
	if in.Host = strings.ToLower(strings.TrimSpace(in.Host)); in.Host != "" {
		n, e := motore.CleanDomain(in.Host)
		if e != nil {
			return nil, errors.New(T("m_e_hostname"))
		}
		if h.Name != n {
			h = posta.Host{Name: n}
		}
		h.Sure, ok = true, true
	} else if !ok {
		h, ok = posta.Find(ctx, m.dns, domain, m.mail.try)
	}
	_, web := webLogins(h.Web)
	switch {
	case !ok:
		return map[string]any{"ask": "host"}, nil
	case web && in.Password == "":
		return map[string]any{"ask": "web", "web": h.Web, "need": h.Need, "help": h.Help}, nil
	case h.Need == posta.NeedSite:
		return map[string]any{"ask": "site"}, nil
	case !h.Sure:
		return map[string]any{"ask": "confirm", "host": h.Name}, nil
	case in.Password == "":
		return map[string]any{"ask": "password", "need": h.Need, "help": h.Help}, nil
	}
	user := email
	if h.User == "local" {
		user = email[:strings.LastIndexByte(email, '@')]
	}
	pass := in.Password
	if h.Need == posta.NeedApp { // i siti le mostrano a gruppi di quattro lettere
		pass = strings.Join(strings.Fields(pass), "")
	}
	ctx, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	c, err := m.mail.dial(ctx, h.Name)
	if err == nil {
		err = c.Login(user, pass)
		c.Close()
	}
	if err != nil {
		logf("posta: accesso non riuscito: %v", err)
		if errors.Is(err, posta.ErrLogin) && h.Need == posta.NeedApp {
			return nil, errors.New(T("m_e_app"))
		}
		return nil, errors.New(mailErr(err))
	}
	return m.join(MailAccount{Email: email, Host: h.Name, User: user}, pass, in)
}

// join ricorda una casella in cui si è appena entrati e fa partire la ricerca.
func (m *Manager) join(n MailAccount, pass string, in connectIn) (any, error) {
	email, saved := n.Email, false
	if in.Remember {
		if err := keyStore.set(keyID(email), pass); err != nil {
			logf("password non salvata: %v", err)
			m.hub.send("toast", T("m_e_keys"))
		} else {
			saved = true
		}
	} else {
		keyStore.del(keyID(email))
	}
	m.mu.Lock()
	a := m.account(email)
	if a == nil {
		if len(m.cfg.Mail) >= maxBoxes {
			m.mu.Unlock()
			return nil, errors.New(T("e_max", "m", maxBoxes))
		}
		a = &MailAccount{Email: email}
		m.cfg.Mail = append(m.cfg.Mail, a)
	}
	a.Host, a.User, a.Web, a.Saved = n.Host, n.User, n.Web, saved
	m.save()
	m.mu.Unlock()
	m.mail.mu.Lock()
	m.mail.get(email).pass = pass
	m.mail.mu.Unlock()
	return map[string]any{"email": email}, m.scan(email, in.Days)
}

var errPass = errors.New("password")

// job apre il collegamento e fa un lavoro alla volta per casella, senza fermare la finestra.
func (m *Manager) job(email, step string, work func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error) error {
	m.mu.Lock()
	p := m.account(email)
	if p == nil {
		m.mu.Unlock()
		return errNotFound
	}
	a := *p
	m.mu.Unlock()
	m.mail.mu.Lock()
	s := m.mail.get(email)
	if s.busy {
		m.mail.mu.Unlock()
		return errors.New(T("e_busy"))
	}
	pass := s.pass
	if pass == "" && !a.Saved {
		m.mail.mu.Unlock()
		return errors.New(T("m_e_pass"))
	}
	s.busy, s.step, s.err, s.done, s.total = true, step, "", 0, 0
	m.mail.mu.Unlock()
	m.mailPush()
	m.wg.Go(func() {
		ctx, stop := context.WithTimeout(m.ctx, 15*time.Minute)
		defer stop()
		err := func() error {
			if pass == "" {
				var e error
				if pass, e = keyStore.get(keyID(email)); e != nil {
					return errPass
				}
			}
			c, err := m.mail.dial(ctx, a.Host)
			if err != nil {
				return err
			}
			defer c.Close()
			old := pass
			if pass, err = enterMail(ctx, c, a, pass); err != nil {
				return err
			}
			if a.Saved && pass != old { // il provider ha cambiato il permesso
				if e := keyStore.set(keyID(email), pass); e != nil {
					logf("permesso non salvato: %v", e)
				}
			}
			m.mail.mu.Lock()
			s.pass = pass
			m.mail.mu.Unlock()
			return work(ctx, c, a, s)
		}()
		m.mail.mu.Lock()
		s.busy, s.step = false, ""
		if err != nil {
			logf("posta (%s): %v", step, err)
			if s.err = mailErr(err); errors.Is(err, errPass) {
				s.err = T("m_e_pass")
			}
			if a.Web != "" && (errors.Is(err, errPass) || errors.Is(err, posta.ErrLogin)) {
				s.err = T("m_e_again")
			}
			if errors.Is(err, errPass) || errors.Is(err, posta.ErrLogin) {
				s.pass = ""
			}
		}
		m.mail.mu.Unlock()
		if errors.Is(err, errPass) || errors.Is(err, posta.ErrLogin) { // la password salvata non vale più: si richiede
			keyStore.del(keyID(email))
			m.mu.Lock()
			if p := m.account(email); p != nil {
				p.Saved = false
				m.save()
			}
			m.mu.Unlock()
		}
		m.mailPush()
	})
	return nil
}

func (m *Manager) checker(me string) *posta.Checker {
	m.mu.Lock()
	defer m.mu.Unlock()
	safe := map[string]bool{}
	for _, s := range m.cfg.Safe {
		safe[s] = true
	}
	return &posta.Checker{DNS: m.dns, Lists: activeLists(m.cfg.Settings), Me: me, Safe: safe, Known: map[string]bool{}, Junk: map[string]bool{}}
}

// scan guarda i messaggi arrivati negli ultimi giorni. Non segna nulla come letto e non sposta nulla.
func (m *Manager) scan(email string, days int) error {
	if !slices.Contains([]int{7, 30, 90, 365}, days) {
		days = 30
	}
	return m.job(email, "read", func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error {
		k := m.checker(email)
		f, err := c.Folders()
		if err != nil {
			return err
		}
		year := m.now().AddDate(-1, 0, 0)
		if err = c.Known(f.Sent, year, 1000, k.Known); err != nil { // senza queste notizie si va avanti lo stesso
			logf("posta inviata non letta: %v", err)
		}
		if err = c.Junked(f.Junk, year, 300, k.Junk); err != nil {
			logf("cartella dello spam non letta: %v", err)
		}
		valid, err := c.Open("INBOX", false, 0)
		if err != nil {
			return err
		}
		ids, err := c.Recent(m.now().AddDate(0, 0, -days), maxMails)
		if err != nil {
			return err
		}
		m.mail.mu.Lock()
		s.total = len(ids)
		m.mail.mu.Unlock()
		var out []found
		n := 0
		// Le domande alle liste non devono tenere fermo il collegamento: prima si legge un gruppo, poi lo si giudica.
		for part := range slices.Chunk(ids, 20) {
			var raws []posta.Raw
			if err = c.Read(part, func(r posta.Raw) { raws = append(raws, r) }); err != nil {
				return err
			}
			for _, r := range raws {
				g, _ := posta.Parse(r.Data)
				for _, x := range r.Files {
					if !slices.Contains(g.Files, x) {
						g.Files = append(g.Files, x)
					}
				}
				v := k.Check(ctx, g)
				if !r.At.IsZero() {
					v.At = r.At.UnixMilli()
				}
				if v.Level != posta.Clean {
					out = append(out, found{v, r.UID})
				}
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			n += len(part)
			m.mail.mu.Lock()
			s.done = n
			m.mail.mu.Unlock()
			m.mailPush()
		}
		slices.SortStableFunc(out, func(a, b found) int {
			if a.Level != b.Level {
				return strings.Compare(b.Level, a.Level) // spam prima di doubt
			}
			return int(min(1, max(-1, b.At-a.At)))
		})
		m.mail.mu.Lock()
		s.seen, s.valid, s.list, s.trash, s.junk = len(ids), valid, out, f.Trash, f.Junk
		s.undo, s.undoN, s.where = posta.Moved{}, 0, ""
		m.mail.mu.Unlock()
		m.mu.Lock()
		if p := m.account(email); p != nil {
			p.Last = m.now().UnixMilli()
			m.save()
		}
		m.mu.Unlock()
		return nil
	})
}

// move sposta nel cestino, o nella cartella dello spam, solo messaggi trovati dall'ultima ricerca e scelti dall'utente.
func (m *Manager) move(email string, uids []uint32, to string) error {
	m.mail.mu.Lock()
	s := m.mail.get(email)
	var pick []uint32
	for _, f := range s.list {
		if slices.Contains(uids, f.UID) {
			pick = append(pick, f.UID)
		}
	}
	dest := s.trash
	if to == "junk" {
		dest = s.junk
	} else {
		to = "trash"
	}
	valid := s.valid
	m.mail.mu.Unlock()
	if len(pick) == 0 || dest == "" {
		return errors.New(T("m_e_pick"))
	}
	return m.job(email, "move", func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error {
		if _, err := c.Open("INBOX", true, valid); err != nil {
			return err
		}
		mv, _, err := c.Move(pick, dest)
		if err != nil {
			return err
		}
		m.mail.mu.Lock()
		s.list = slices.DeleteFunc(s.list, func(f found) bool { return slices.Contains(pick, f.UID) })
		s.undo, s.undoN, s.where = mv, len(pick), to
		m.mail.mu.Unlock()
		m.mu.Lock()
		m.event(&Box{Email: email}, "mail_"+to, TN("m_mails", len(pick)))
		m.mu.Unlock()
		return nil
	})
}

// restore rimette nella posta in arrivo gli ultimi messaggi spostati.
func (m *Manager) restore(email string) error {
	m.mail.mu.Lock()
	mv := m.mail.get(email).undo
	m.mail.mu.Unlock()
	if len(mv.UIDs) == 0 {
		return errors.New(T("m_e_undo"))
	}
	return m.job(email, "move", func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error {
		if _, err := c.Open(mv.Folder, true, mv.Valid); err != nil {
			return err
		}
		if _, _, err := c.Move(mv.UIDs, "INBOX"); err != nil {
			return err
		}
		m.mail.mu.Lock()
		s.undo, s.undoN, s.where, s.seen, s.list = posta.Moved{}, 0, "", -1, nil // i numeri dei messaggi sono cambiati
		m.mail.mu.Unlock()
		m.mu.Lock()
		m.event(&Box{Email: email}, "mail_back", TN("m_mails", len(mv.UIDs)))
		m.mu.Unlock()
		m.hub.send("done", T("ev_mail_back"))
		return nil
	})
}

// trust ricorda un mittente di cui l'utente si fida e toglie i suoi messaggi dai sospetti.
func (m *Manager) trust(from string) error {
	from = strings.ToLower(strings.TrimSpace(from))
	if _, _, err := motore.SplitEmail(from); err != nil {
		return errors.New(T("e_email"))
	}
	m.mu.Lock()
	if !slices.Contains(m.cfg.Safe, from) {
		m.cfg.Safe = append(m.cfg.Safe, from)
		if len(m.cfg.Safe) > 5000 {
			m.cfg.Safe = m.cfg.Safe[1:]
		}
		m.save()
	}
	m.mu.Unlock()
	m.mail.mu.Lock()
	for _, s := range m.mail.ses {
		s.list = slices.DeleteFunc(s.list, func(f found) bool { return f.From == from })
	}
	m.mail.mu.Unlock()
	m.mailPush()
	return nil
}

// forget scollega una casella e cancella la password.
func (m *Manager) forget(email string) error {
	m.mail.mu.Lock()
	if s := m.mail.ses[email]; s != nil && s.busy {
		m.mail.mu.Unlock()
		return errors.New(T("e_busy"))
	}
	pass := ""
	if s := m.mail.ses[email]; s != nil {
		pass = s.pass
	}
	delete(m.mail.ses, email)
	m.mail.mu.Unlock()
	m.mu.Lock()
	if a := m.account(email); a != nil && a.Web != "" {
		if pass == "" {
			pass, _ = keyStore.get(keyID(email))
		}
		n := *a
		m.wg.Go(func() { leave(n, pass) })
	}
	m.mu.Unlock()
	keyStore.del(keyID(email))
	m.mu.Lock()
	m.cfg.Mail = slices.DeleteFunc(m.cfg.Mail, func(a *MailAccount) bool { return a.Email == email })
	m.save()
	m.mu.Unlock()
	m.mailPush()
	return nil
}

type emlFile struct {
	Name string
	Data []byte // base64
}

type emlView struct {
	posta.Verdict
	File string `json:"file"`
	Bad  bool   `json:"bad"` // non è un'email
}

// openMails giudica email salvate su file. Restano sul computer e non si conservano.
func (m *Manager) openMails(ctx context.Context, l []emlFile) ([]emlView, error) {
	if len(l) == 0 || len(l) > maxEmls {
		return nil, errors.New(T("m_e_many", "m", maxEmls))
	}
	k := m.checker("")
	out := []emlView{}
	for _, f := range l {
		g, ok := posta.Parse(f.Data)
		if !ok {
			out = append(out, emlView{File: f.Name, Bad: true})
			continue
		}
		out = append(out, emlView{Verdict: k.Check(ctx, g), File: f.Name})
	}
	return out, nil
}
