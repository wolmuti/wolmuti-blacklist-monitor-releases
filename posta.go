package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"wolmuti-blacklist-monitor/motore"
	"wolmuti-blacklist-monitor/posta"
)

const (
	maxMails = 2000 // messaggi guardati per volta
	maxEmls  = 20   // email aperte insieme
)

// MailAccount è una casella collegata. La password non sta mai qui.
type MailAccount struct {
	Email string `json:"email"`
	Host  string `json:"host"`
	User  string `json:"user"`
	Web   string `json:"web,omitempty"`      // entrato dalla pagina del provider, senza password
	Port  int    `json:"port,omitempty"`     // 0 = 993
	Start bool   `json:"starttls,omitempty"` // cifratura dopo il saluto del server
	Man   bool   `json:"manual,omitempty"`   // dati scritti a mano dall'utente
	Saved bool   `json:"saved"`              // password o permesso nel portachiavi del sistema
	Last  int64  `json:"last"`

	Folder  string         `json:"folder,omitempty"` // dove si è cercato l'ultima volta; vuoto = posta in arrivo
	Folders []posta.Folder `json:"folders,omitempty"`

	Reqs  []MailReq `json:"reqs,omitempty"`  // richieste di essere tolti, già partite
	Block []string  `json:"block,omitempty"` // mittenti che vanno da soli nello spam
	Guard int64     `json:"guard,omitempty"` // ultima volta in cui si sono cercati
}

const bothFolders = "*" // posta in arrivo e spam insieme

type found struct {
	posta.Verdict
	ID  int    `json:"id"`
	Dir string `json:"dir"` // junk se sta già nello spam
}

// where dice dove sta un messaggio guardato dall'ultima ricerca.
type where struct {
	dir string
	uid uint32
}

type undoStep struct {
	mv   posta.Moved
	back string // cartella da cui venivano
}

// session è ciò che si sa di una casella finché il programma resta aperto.
type session struct {
	pass  string // password, oppure permesso del provider
	busy  bool
	step  string // connect, read, move
	done  int
	total int
	err   string
	seen  int               // messaggi guardati, -1 se la ricerca non è ancora stata fatta
	valid map[string]uint32 // per ogni cartella guardata
	at    map[int]where
	list  []found
	who   []*sender // chi ha l'indirizzo
	trash string
	junk  string
	undo  []undoStep
	undoN int
	where string // trash o junk: dove sono andati gli ultimi
}

type mailBox struct {
	mu   sync.Mutex
	ses  map[string]*session
	dial func(ctx context.Context, a MailAccount) (*posta.Client, error)
	try  func(ctx context.Context, host string) bool
	post func(ctx context.Context, a MailAccount, pass, token string, l posta.Letter) error
}

func newMailBox() *mailBox {
	return &mailBox{ses: map[string]*session{}, try: posta.Try, post: postLetter, dial: func(ctx context.Context, a MailAccount) (*posta.Client, error) {
		return posta.Dial(ctx, net.JoinHostPort(a.Host, strconv.Itoa(cmp.Or(a.Port, 993))), a.Start, &tls.Config{ServerName: a.Host, MinVersion: tls.VersionTLS12})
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

	Who     []sender       `json:"who"`
	Reqs    []MailReq      `json:"reqs"` // sempre presente, anche vuoto: la finestra lo conta
	Folders []posta.Folder `json:"folders"`
	Send    bool           `json:"send"`   // può spedire le richieste da questa casella
	Waited  int64          `json:"waited"` // millisecondi dopo cui chi scrive ancora non ha rispettato la richiesta
}

// mailViews si chiama con m.mu bloccato.
func (m *Manager) mailViews() []mailView {
	out := []mailView{}
	m.mail.mu.Lock()
	defer m.mail.mu.Unlock()
	for _, a := range m.cfg.Mail {
		s := m.mail.get(a.Email)
		v := mailView{MailAccount: *a, Ready: s.pass != "" || a.Saved, Busy: s.busy && s.step != "guard", Step: s.step, Done: s.done, Total: s.total, Err: s.err, Seen: s.seen,
			List: append([]found{}, s.list...), Moved: s.undoN, Where: s.where, Junk: s.junk != "", Who: []sender{}, Send: canSend(*a), Waited: unsubWait.Milliseconds()}
		v.Reqs, v.Folders, v.Block = append([]MailReq{}, a.Reqs...), append([]posta.Folder{}, a.Folders...), nil
		for _, u := range s.undo {
			v.Undo += len(u.mv.UIDs)
		}
		if v.Busy { // mentre si lavora l'elenco non si mostra: non si rimanda a ogni passo
			out = append(out, v)
			out[len(out)-1].List = []found{}
			continue
		}
		for _, w := range s.who {
			x := *w
			x.Blocked = slices.Contains(a.Block, x.Key)
			v.Who = append(v.Who, x)
		}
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
	case errors.Is(err, errFolder):
		return T("m_e_folder")
	case errors.Is(err, posta.ErrSecure):
		return T("m_e_sec")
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
	Manual   bool // configurazione manuale: valgono solo i dati scritti dall'utente
	Port     int
	StartTLS bool
	User     string
	Web      string // provider scelto dall'utente, per i domini personalizzati
}

// connect trova il server, prova l'accesso e fa partire la ricerca. Se serve qualcosa dall'utente lo dice nella risposta.
func (m *Manager) connect(ctx context.Context, in connectIn) (any, error) {
	email, domain, err := motore.SplitEmail(in.Email)
	if err != nil {
		return nil, errors.New(T("e_email"))
	}
	email = strings.ToLower(email)
	h, ok := posta.ByDomain(domain)
	if in.Manual && (in.Port < 1 || in.Port > 65535) {
		return nil, errors.New(T("m_e_port"))
	}
	if in.Host = strings.ToLower(strings.TrimSpace(in.Host)); in.Host != "" {
		n, e := motore.CleanDomain(in.Host)
		if e != nil {
			return nil, errors.New(T("m_e_hostname"))
		}
		if in.Manual {
			h = posta.Host{Name: n, Port: in.Port, StartTLS: in.StartTLS}
		} else if h.Name != n {
			h = posta.Host{Name: n}
		}
		h.Sure, ok = true, true
	} else if in.Manual {
		return nil, errors.New(T("m_e_hostname"))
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
	if u := strings.TrimSpace(in.User); in.Manual && u != "" {
		user = u
	}
	n := MailAccount{Email: email, Host: h.Name, User: user, Port: h.Port, Start: h.StartTLS, Man: in.Manual}
	pass := in.Password
	if h.Need == posta.NeedApp { // i siti le mostrano a gruppi di quattro lettere
		pass = strings.Join(strings.Fields(pass), "")
	}
	ctx, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	c, err := m.mail.dial(ctx, n)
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
	return m.join(n, pass, in)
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
	n.Saved, n.Last, n.Folder, n.Folders, n.Reqs, n.Block = saved, a.Last, a.Folder, a.Folders, a.Reqs, a.Block
	*a = n
	m.save()
	m.mu.Unlock()
	m.mail.mu.Lock()
	m.mail.get(email).pass = pass
	m.mail.mu.Unlock()
	return map[string]any{"email": email}, m.scan(email, in.Days, "")
}

var (
	errPass   = errors.New("password")
	errFolder = errors.New("cartella non trovata")
)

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
			c, err := m.mail.dial(ctx, a)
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
			if s.err = mailErr(err); step == "guard" && !errors.Is(err, errPass) && !errors.Is(err, posta.ErrLogin) {
				s.err = "" // un controllo che l'utente non ha chiesto: si riprova più tardi
			} else if errors.Is(err, errPass) {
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
// folder è una cartella della casella; vuoto = quella dell'ultima volta.
func (m *Manager) scan(email string, days int, folder string) error {
	if !slices.Contains([]int{7, 30, 90, 365}, days) {
		days = 30
	}
	return m.job(email, "read", func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error {
		k := m.checker(email)
		f, err := c.Folders()
		if err != nil {
			return err
		}
		from := cmp.Or(folder, a.Folder, bothFolders)
		ok := from == "INBOX" || from == bothFolders || slices.ContainsFunc(f.All, func(g posta.Folder) bool { return g.ID == from })
		m.mu.Lock()
		if p := m.account(email); p != nil {
			if p.Folders, p.Folder = f.All, from; !ok {
				p.Folder = ""
			}
			m.save()
		}
		m.mu.Unlock()
		if !ok {
			return errFolder
		}
		year := m.now().AddDate(-1, 0, 0)
		if err = c.Known(f.Sent, year, 1000, k.Known); err != nil { // senza queste notizie si va avanti lo stesso
			logf("posta inviata non letta: %v", err)
		}
		junked := map[string]bool{}
		if from != f.Junk { // dentro lo spam questo indizio varrebbe per tutti
			if err = c.Junked(f.Junk, year, 300, junked); err != nil {
				logf("cartella dello spam non letta: %v", err)
			}
		}
		dirs := []string{from}
		if from == bothFolders {
			if dirs = []string{"INBOX"}; f.Junk != "" {
				dirs = append(dirs, f.Junk)
			}
		}
		valid, at, who := map[string]uint32{}, map[int]where{}, sources{}
		var out []found
		n, id, total := 0, 0, 0
		for _, dir := range dirs {
			k.InJunk, k.Junk = dir == f.Junk, junked
			if k.InJunk {
				k.Junk = nil
			}
			if valid[dir], err = c.Open(dir, false, 0); err != nil {
				return err
			}
			ids, err := c.Recent(m.now().AddDate(0, 0, -days), maxMails-total)
			if err != nil {
				return err
			}
			total += len(ids)
			m.mail.mu.Lock()
			s.total = total
			m.mail.mu.Unlock()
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
					id++
					at[id] = where{dir, r.UID}
					who.add(id, g, v, email)
					if v.Level != posta.Clean {
						x := found{Verdict: v, ID: id}
						if k.InJunk {
							x.Dir = "junk"
						}
						out = append(out, x)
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
		}
		slices.SortStableFunc(out, func(a, b found) int {
			if a.Risk != b.Risk {
				return b.Risk - a.Risk
			}
			return int(min(1, max(-1, b.At-a.At)))
		})
		m.mail.mu.Lock()
		s.seen, s.valid, s.at, s.list, s.trash, s.junk = total, valid, at, out, f.Trash, f.Junk
		s.who, s.undo, s.undoN, s.where = who.list(k.Known), nil, 0, ""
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

// move sposta nel cestino, o nella cartella dello spam, solo messaggi guardati dall'ultima ricerca e scelti dall'utente:
// quelli dell'elenco (ids) e quelli di un mittente (key).
func (m *Manager) move(email string, ids []int, key, to string) error {
	m.mail.mu.Lock()
	s := m.mail.get(email)
	ok := map[int]bool{}
	for _, f := range s.list {
		ok[f.ID] = slices.Contains(ids, f.ID)
	}
	for _, w := range s.who {
		if key != "" && w.Key == key {
			for _, i := range w.ids {
				ok[i] = true
			}
		}
	}
	dest := s.trash
	if to == "junk" {
		dest = s.junk
	} else {
		to = "trash"
	}
	pick, moved := map[string][]uint32{}, map[int]bool{}
	for i, y := range ok {
		if w, in := s.at[i]; y && in && w.dir != dest {
			pick[w.dir], moved[i] = append(pick[w.dir], w.uid), true
		}
	}
	valid := s.valid
	m.mail.mu.Unlock()
	if len(pick) == 0 || dest == "" {
		return errors.New(T("m_e_pick"))
	}
	return m.job(email, "move", func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error {
		m.mail.mu.Lock()
		s.undo, s.undoN, s.where = nil, 0, to
		m.mail.mu.Unlock()
		for dir, uids := range pick {
			if _, err := c.Open(dir, true, valid[dir]); err != nil {
				return err
			}
			mv, _, err := c.Move(uids, dest)
			if err != nil {
				return err
			}
			gone := func(i int) bool { return moved[i] && s.at[i].dir == dir }
			m.mail.mu.Lock()
			s.undo, s.undoN = append(s.undo, undoStep{mv, dir}), s.undoN+len(uids)
			s.list = slices.DeleteFunc(s.list, func(f found) bool { return gone(f.ID) })
			for _, w := range s.who {
				w.ids = slices.DeleteFunc(w.ids, gone)
				w.Mails = slices.DeleteFunc(slices.Clone(w.Mails), func(l mailLite) bool { return gone(l.ID) })
				w.Count = len(w.ids)
			}
			m.mail.mu.Unlock()
			m.mu.Lock()
			m.event(&Box{Email: email}, "mail_"+to, TN("m_mails", len(uids)))
			m.mu.Unlock()
		}
		return nil
	})
}

// restore rimette nella loro cartella gli ultimi messaggi spostati.
func (m *Manager) restore(email string) error {
	m.mail.mu.Lock()
	s := m.mail.get(email)
	steps, n := slices.Clone(s.undo), 0
	m.mail.mu.Unlock()
	for _, u := range steps {
		n += len(u.mv.UIDs)
	}
	if n == 0 {
		return errors.New(T("m_e_undo"))
	}
	return m.job(email, "move", func(ctx context.Context, c *posta.Client, a MailAccount, s *session) error {
		for _, u := range steps {
			if len(u.mv.UIDs) == 0 {
				continue
			}
			if _, err := c.Open(u.mv.Folder, true, u.mv.Valid); err != nil {
				return err
			}
			if _, _, err := c.Move(u.mv.UIDs, u.back); err != nil {
				return err
			}
			m.mail.mu.Lock()
			s.undo = s.undo[1:] // se ci si ferma a metà, il resto si può ancora rimettere a posto
			m.mail.mu.Unlock()
		}
		m.mail.mu.Lock()
		s.undo, s.undoN, s.where, s.seen, s.list, s.who, s.at = nil, 0, "", -1, nil, nil, nil // i numeri dei messaggi sono cambiati
		m.mail.mu.Unlock()
		m.mu.Lock()
		m.event(&Box{Email: email}, "mail_back", TN("m_mails", n))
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
