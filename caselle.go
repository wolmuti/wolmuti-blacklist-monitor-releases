package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"wolmuti-blacklist-monitor/motore"
	"wolmuti-blacklist-monitor/posta"
)

const (
	maxBoxes   = 20               // le liste sono gratuite per poche domande: più caselle sarebbero un uso da servizio a pagamento
	manualGap  = 10 * time.Minute // pausa fra due controlli chiesti a mano per la stessa casella
	maxServers = 4                // server controllati per ogni dominio
	ownerMe    = "me"
	ownerProv  = "provider"
)

var errNotFound = errors.New("not found")

// Conferme che può dare solo chi usa la casella.
var confirms = []string{"pass", "av", "news"}

// Request è una richiesta che l'utente dice di aver inviato.
type Request struct {
	At   int64  `json:"at"`
	Note string `json:"note"` // che cosa è successo, scritto dall'utente
}

type Box struct {
	ID        string             `json:"id"`
	Email     string             `json:"email"`
	Domain    string             `json:"domain"`
	IP        string             `json:"ip"`
	Auto      bool               `json:"auto"`     // server trovati dal programma e cercati di nuovo a ogni controllo
	More      []string           `json:"more"`     // altri server che spediscono per il dominio
	Services  []string           `json:"services"` // servizi di posta autorizzati dal dominio
	Owner     string             `json:"owner"`    // me | provider: chi gestisce il server
	Selector  string             `json:"selector"` // nome della firma DKIM, se si conosce
	LastCheck int64              `json:"lastCheck"`
	Retry     int                `json:"retry"`
	Results   []motore.Result    `json:"results"`
	Causes    []motore.Cause     `json:"causes"`
	Since     map[string]int64   `json:"since"` // da quando è in ogni lista
	Confirm   map[string]bool    `json:"confirm"`
	FixedAt   int64              `json:"fixedAt"`
	Requests  map[string]Request `json:"requests"`
}

func (b *Box) addr() netip.Addr { a, _ := netip.ParseAddr(b.IP); return a }

func (b *Box) servers() (out []netip.Addr) {
	for _, s := range append([]string{b.IP}, b.More...) {
		if a, err := netip.ParseAddr(s); err == nil {
			out = append(out, a)
		}
	}
	return
}

func (b *Box) findings() []motore.Finding {
	var out []motore.Finding
	for _, r := range b.Results {
		out = append(out, r.Findings...)
	}
	return out
}

func (b *Box) finding(id string) *motore.Finding {
	for _, f := range b.findings() {
		if f.ID == id {
			return &f
		}
	}
	return nil
}

// actor dice chi deve muoversi: nessuno se la lista si libera da sola, l'utente, oppure il gestore del server.
func (b *Box) actor(f *motore.Finding) string {
	switch {
	case f.Exit == motore.ExitAuto:
		return "auto"
	case f.Domain:
		return ownerMe // il dominio è di chi lo usa, anche quando il server è del gestore
	case f.Exit == motore.ExitProvider, b.Owner == ownerProv:
		return ownerProv
	}
	return ownerMe
}

// missing elenca ciò che manca per poter chiedere la rimozione.
func (b *Box) missing() []string {
	out := []string{}
	if len(b.Causes) == 0 {
		out = append(out, "check")
	}
	for _, c := range b.Causes {
		if c.ID == "ptr" && b.Owner == ownerProv {
			continue // il nome del server lo cambia solo il gestore
		}
		if c.State == motore.Bad || c.State == motore.Unknown {
			out = append(out, c.ID)
		}
	}
	for _, k := range confirms {
		if !b.Confirm[k] {
			out = append(out, k)
		}
	}
	return out
}

type Manager struct {
	mu      sync.Mutex
	cfg     Config
	path    string
	hub     *hub
	events  []Event
	busy    map[string]bool
	dns     motore.Resolver
	mail    *mailBox
	desktop func(title, text string)
	ctx     context.Context
	stop    context.CancelFunc
	wg      sync.WaitGroup
	now     func() time.Time
}

func newManager(c Config, path string, h *hub) *Manager {
	ctx, stop := context.WithCancel(context.Background())
	m := &Manager{cfg: c, path: path, hub: h, busy: map[string]bool{}, mail: newMailBox(), dns: net.DefaultResolver, desktop: func(string, string) {}, ctx: ctx, stop: stop, now: time.Now}
	m.events = readEvents()
	return m
}

func (m *Manager) shutdown() { m.stop(); m.wg.Wait() }

func (m *Manager) settings() Settings { m.mu.Lock(); defer m.mu.Unlock(); return m.cfg.Settings }
func (m *Manager) count() int         { m.mu.Lock(); defer m.mu.Unlock(); return len(m.cfg.Boxes) }
func (m *Manager) accepted() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Terms >= termsVersion
}

// save si chiama con m.mu bloccato.
func (m *Manager) save() {
	b, err := json.MarshalIndent(m.cfg, "", " ")
	if err == nil {
		err = writeAtomic(m.path, b)
	}
	if err != nil {
		logf("salvataggio: %v", err)
		m.hub.send("toast", T("save_ko", "e", err))
	}
}

func (m *Manager) find(id string) *Box {
	for _, b := range m.cfg.Boxes {
		if b.ID == id {
			return b
		}
	}
	return nil
}

// event si chiama con m.mu bloccato.
func (m *Manager) event(b *Box, typ, text string) {
	e := Event{T: m.now().UnixMilli(), Name: b.Email, Host: b.IP, Type: typ, Text: text}
	m.events = append(m.events, e)
	if len(m.events) > 2000 {
		m.events = m.events[len(m.events)-2000:]
	}
	appendEvent(e)
	m.hub.send("event", e)
}

/* ---------- liste scelte ---------- */

// enabled: le liste senza condizioni sono attive se non vengono spente; le altre solo se l'utente ha confermato le condizioni.
func enabled(s Settings, l *motore.List) bool {
	v, ok := s.Lists[l.ID]
	return ok && v || !ok && !l.Consent
}

func activeLists(s Settings) []motore.List {
	var out []motore.List
	for i := range motore.Lists {
		if enabled(s, &motore.Lists[i]) {
			out = append(out, motore.Lists[i])
		}
	}
	return out
}

/* ---------- caselle ---------- */

func (m *Manager) upsert(in Box) (string, error) {
	email, domain, err := motore.SplitEmail(in.Email)
	if err != nil {
		return "", errors.New(T("e_email"))
	}
	ip := strings.TrimSpace(in.IP)
	if ip != "" {
		a, e := netip.ParseAddr(ip)
		if e == nil && a.Is6() && !a.Is4In6() {
			return "", errors.New(T("e_ipv6"))
		}
		if e != nil || !motore.Public(a) {
			return "", errors.New(T("e_ip"))
		}
		ip = a.Unmap().String()
	}
	if in.Owner != ownerMe {
		in.Owner = ownerProv
	}
	sel := strings.ToLower(strings.TrimSpace(in.Selector))
	if sel != "" {
		if _, e := motore.CleanDomain(sel + "." + domain); e != nil {
			return "", errors.New(T("e_selector"))
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.cfg.Boxes {
		if strings.EqualFold(b.Email, email) && b.ID != in.ID {
			return "", errors.New(T("e_dup"))
		}
	}
	b := m.find(in.ID)
	if b == nil {
		if in.ID != "" {
			return "", errNotFound
		}
		if len(m.cfg.Boxes) >= maxBoxes {
			return "", errors.New(T("e_max", "m", maxBoxes))
		}
		b = &Box{ID: newID(6), Confirm: map[string]bool{}, Requests: map[string]Request{}, Since: map[string]int64{}}
		m.cfg.Boxes = append(m.cfg.Boxes, b)
		b.Email, b.IP = email, ip
		m.event(b, "added", "")
	} else if m.busy[b.ID] {
		return "", errors.New(T("e_busy"))
	} else if b.IP != ip || b.Domain != domain {
		b.Auto, b.More, b.Services = false, nil, nil
		// Un altro server o un altro dominio: i risultati di prima non valgono più.
		b.Results, b.Causes, b.LastCheck, b.FixedAt, b.Requests, b.Since = nil, nil, 0, 0, map[string]Request{}, map[string]int64{}
	}
	b.Email, b.Domain, b.IP, b.Owner, b.Selector = email, domain, ip, in.Owner, sel
	if ip == "" {
		b.Auto = true
	}
	m.save()
	return b.ID, nil
}

func (m *Manager) remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, b := range m.cfg.Boxes {
		if b.ID == id {
			m.event(b, "removed", "")
			m.cfg.Boxes = append(m.cfg.Boxes[:i:i], m.cfg.Boxes[i+1:]...)
			m.save()
			m.push()
			return nil
		}
	}
	return errNotFound
}

func (m *Manager) confirm(id, key string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.find(id)
	if b == nil {
		return errNotFound
	}
	for _, k := range confirms {
		if k == key {
			b.Confirm[k] = on
			m.fixed(b)
			m.save()
			m.push()
			return nil
		}
	}
	return errNotFound
}

// fixed segna quando le cause risultano sistemate. m.mu è bloccato.
func (m *Manager) fixed(b *Box) {
	ok := len(b.missing()) == 0
	switch {
	case ok && b.FixedAt == 0:
		b.FixedAt = m.now().UnixMilli()
		m.event(b, "fixed", "")
	case !ok:
		b.FixedAt = 0
	}
}

func (m *Manager) sent(id, finding, note string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.find(id)
	if b == nil || b.finding(finding) == nil {
		return errNotFound
	}
	f := b.finding(finding)
	if on {
		if b.actor(f) == ownerMe && len(b.missing()) > 0 {
			return errors.New(T("e_locked"))
		}
		b.Requests[finding] = Request{m.now().UnixMilli(), clipText(note)}
		m.event(b, "sent", f.Name)
	} else {
		delete(b.Requests, finding)
	}
	m.save()
	m.push()
	return nil
}

func clipText(s string) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > 1500 {
		return string(r[:1500])
	} else {
		return string(r)
	}
}

// letter prepara il testo: in inglese per le liste, nella lingua dell'utente per il gestore del server.
// Dice solo ciò che l'utente ha scritto o confermato e ciò che il programma ha verificato.
func (m *Manager) letter(id, finding, note string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.find(id)
	if b == nil {
		return nil, errNotFound
	}
	f := b.finding(finding)
	if f == nil {
		return nil, errNotFound
	}
	who := b.actor(f)
	what := b.IP
	if f.IP != "" {
		what = f.IP
	}
	if f.Domain {
		what = motore.BaseDomain(b.Domain)
	}
	note = clipText(note)
	if who == ownerProv {
		l := curLang()
		t := TL(l, "pv_text", "ip", what, "list", f.Name, "url", f.URL, "email", b.Email)
		if note != "" {
			t += "\n\n" + note
		}
		return map[string]string{"what": what, "subject": TL(l, "pv_subject", "ip", what, "list", f.Name), "text": t}, nil
	}
	if len(b.missing()) > 0 {
		return nil, errors.New(T("e_locked"))
	}
	if note == "" {
		return nil, errors.New(T("e_note"))
	}
	done := []string{TL("en", "rq_pass"), TL("en", "rq_av"), TL("en", "rq_news")}
	good := []string{}
	for _, c := range b.Causes {
		if c.State == motore.OK && c.ID != "ptr" && c.ID != "mx" {
			good = append(good, strings.ToUpper(c.ID))
		}
	}
	if len(good) > 0 {
		done = append(done, TL("en", "rq_auth", "what", strings.Join(good, ", "), "domain", b.Domain))
	}
	return map[string]string{"what": what, "subject": TL("en", "rq_subject", "ip", what, "list", f.Name),
		"text": TL("en", "rq_text", "ip", what, "list", f.Name, "domain", b.Domain, "note", note, "done", "- "+strings.Join(done, "\n- "))}, nil
}

/* ---------- controllo ---------- */

func (m *Manager) check(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.find(id)
	if b == nil {
		return errNotFound
	}
	if m.busy[id] {
		return nil
	}
	if left := manualGap - m.now().Sub(time.UnixMilli(b.LastCheck)); b.LastCheck > 0 && left > 0 && left <= manualGap && online(b.Results) {
		return errors.New(TN("e_wait", int(left/time.Minute)+1))
	}
	b.Retry = 0
	m.launch(id)
	return nil
}

// launch si chiama con m.mu bloccato.
func (m *Manager) launch(id string) {
	m.busy[id] = true
	m.push()
	m.wg.Go(func() { m.run(id) })
}

// online: almeno una lista ha dato una risposta sicura, quindi la rete e il DNS funzionano.
func online(rs []motore.Result) bool {
	for _, r := range rs {
		if r.State != motore.Unknown {
			return true
		}
	}
	return false
}

func (m *Manager) run(id string) {
	m.mu.Lock()
	b := m.find(id)
	if b == nil {
		delete(m.busy, id)
		m.mu.Unlock()
		return
	}
	in, set := *b, m.cfg.Settings
	m.mu.Unlock()

	if in.Auto {
		m.locate(&in)
	}
	res := motore.CheckLists(m.ctx, m.dns, activeLists(set), in.servers(), in.Domain)
	var causes []motore.Cause
	// Senza rete ogni nome sembra inesistente: le cause si guardano solo se la rete c'è.
	if online(res) {
		causes = motore.Causes(m.ctx, m.dns, in.Domain, in.addr(), in.Selector)
	}
	if m.ctx.Err() != nil {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.busy, id)
	b = m.find(id)
	if b == nil {
		return
	}
	if in.Auto && b.Auto && b.Domain == in.Domain {
		b.IP, b.More, b.Services = in.IP, in.More, in.Services
	}
	added, gone := m.merge(b, res, causes)
	m.save()
	m.push()
	if set.Notify {
		switch {
		case len(added) > 0:
			go m.desktop(T("n_listed", "n", b.Email), strings.Join(added, ", "))
		case len(gone) > 0:
			go m.desktop(T("n_gone", "n", b.Email), strings.Join(gone, ", "))
		}
	}
}

// locate cerca di nuovo i server del dominio nei dati pubblici. Se la rete non risponde restano quelli di prima.
func (m *Manager) locate(b *Box) {
	f, err := motore.FromDNS(m.ctx, m.dns, b.Domain)
	if err != nil || len(f.Servers)+len(f.Providers) == 0 {
		return
	}
	ips := []string{}
	for _, s := range f.Servers {
		if s.IP == b.IP {
			ips = append([]string{s.IP}, ips...) // il principale resta lo stesso anche se il DNS cambia l'ordine
		} else {
			ips = append(ips, s.IP)
		}
	}
	b.IP, b.More, b.Services = "", nil, f.Providers
	if len(ips) > 0 {
		b.IP, b.More = ips[0], ips[1:min(maxServers, len(ips))]
	}
}

func resKey(r *motore.Result) string { return r.List + " " + r.IP }

// merge unisce i risultati nuovi a quelli di prima e restituisce i nomi delle liste in cui è entrata e da cui è uscita.
// Se una lista non risponde resta valido ciò che si sapeva: non rispondere non vuol dire essere fuori.
func (m *Manager) merge(b *Box, res []motore.Result, causes []motore.Cause) (added, gone []string) {
	old := map[string]motore.Finding{}
	oldRes := map[string]motore.Result{}
	for _, r := range b.Results {
		oldRes[resKey(&r)] = r
		for _, f := range r.Findings {
			old[f.ID] = f
		}
	}
	now := m.now().UnixMilli()
	b.LastCheck = now
	if b.Since == nil {
		b.Since = map[string]int64{}
	}
	checked := map[string]bool{}
	for i := range res {
		r := &res[i]
		if r.State == motore.Unknown {
			r.Findings = oldRes[resKey(r)].Findings
			continue
		}
		for _, f := range oldRes[resKey(r)].Findings {
			checked[f.ID] = true
		}
		for _, f := range r.Findings {
			delete(checked, f.ID)
			if _, was := old[f.ID]; !was {
				b.Since[f.ID] = now
				added = append(added, f.Name)
				m.event(b, "listed", f.Name)
			}
		}
	}
	for id := range checked {
		gone = append(gone, old[id].Name)
	}
	sort.Strings(gone)
	for _, n := range gone {
		m.event(b, "gone", n)
	}
	b.Results = res
	if causes != nil {
		b.Causes = causes
	} else {
		m.event(b, "offline", "")
	}
	for id := range old {
		if b.finding(id) == nil {
			delete(b.Since, id)
			delete(b.Requests, id)
		}
	}
	m.fixed(b)
	return
}

// lastDue: l'ultima volta in cui il controllo di ogni giorno doveva partire.
func lastDue(now time.Time, at string) time.Time {
	t, err := time.Parse("15:04", at)
	if err != nil {
		t, _ = time.Parse("15:04", defaultCheckAt)
	}
	d := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if d.After(now) {
		d = time.Date(now.Year(), now.Month(), now.Day()-1, t.Hour(), t.Minute(), 0, 0, now.Location())
	}
	return d
}

func nextDue(now time.Time, at string) time.Time {
	d := lastDue(now, at)
	return time.Date(d.Year(), d.Month(), d.Day()+1, d.Hour(), d.Minute(), 0, 0, d.Location())
}

// due sceglie una casella da controllare adesso, vuoto se nessuna. Un computer spento all'ora fissata recupera appena si accende.
func (m *Manager) due() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cfg.Terms < termsVersion || !m.cfg.Settings.Auto || len(m.busy) > 0 {
		return ""
	}
	now := m.now()
	d := lastDue(now, m.cfg.Settings.CheckAt).UnixMilli()
	for _, b := range m.cfg.Boxes {
		if b.LastCheck < d {
			b.Retry = 0
			m.launch(b.ID)
			return b.ID
		}
		silent := false
		for _, r := range b.Results {
			silent = silent || r.Why == motore.WhySilent
		}
		if silent && b.Retry < 2 && now.UnixMilli()-b.LastCheck > time.Hour.Milliseconds() {
			b.Retry++
			m.launch(b.ID)
			return b.ID
		}
	}
	return ""
}

func (m *Manager) background() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
			m.due()
			m.guard()
		}
	}
}

/* ---------- ciò che vede la finestra ---------- */

type findingView struct {
	motore.Finding
	List  string   `json:"list"`
	Actor string   `json:"actor"`
	Since int64    `json:"since"`
	Stale bool     `json:"stale"` // la lista oggi non ha risposto: vale il risultato di prima
	Sent  *Request `json:"sent"`
}

type boxView struct {
	*Box
	Busy     bool          `json:"busy"`
	Findings []findingView `json:"findings"`
	Missing  []string      `json:"missing"`
	Next     int64         `json:"next"`
	Big      bool          `json:"big"` // casella di un servizio per tutti: server e dominio non sono dell'utente
}

// views si chiama con m.mu bloccato.
func (m *Manager) views() []boxView {
	out := []boxView{}
	next := int64(0)
	if m.cfg.Settings.Auto {
		next = nextDue(m.now(), m.cfg.Settings.CheckAt).UnixMilli()
	}
	for _, p := range m.cfg.Boxes {
		b := *p
		if b.Causes == nil {
			b.Causes = []motore.Cause{}
		}
		if b.Results == nil {
			b.Results = []motore.Result{}
		}
		_, big := posta.ByDomain(b.Domain)
		v := boxView{Box: &b, Busy: m.busy[b.ID], Findings: []findingView{}, Missing: b.missing(), Next: next, Big: big}
		for _, r := range b.Results {
			for _, f := range r.Findings {
				x := findingView{Finding: f, List: r.List, Actor: b.actor(&f), Since: b.Since[f.ID], Stale: r.State == motore.Unknown}
				if q, ok := b.Requests[f.ID]; ok {
					x.Sent = &q
				}
				v.Findings = append(v.Findings, x)
			}
		}
		out = append(out, v)
	}
	return out
}

// push si chiama con m.mu bloccato.
func (m *Manager) push() { m.hub.send("boxes", m.views()) }

func (m *Manager) boxesCSV(w io.Writer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	c.Comma, c.UseCRLF = ';', true
	c.Write(strings.Split(T("csv_boxes"), ";"))
	for _, b := range m.cfg.Boxes {
		at := ""
		if b.LastCheck > 0 {
			at = time.UnixMilli(b.LastCheck).Format("2006-01-02 15:04")
		}
		if len(b.Results) == 0 {
			c.Write([]string{csvSafe(b.Email), b.IP, at, "", ""})
		}
		for _, r := range b.Results {
			n := r.List
			for _, l := range motore.Lists {
				if l.ID == r.List {
					n = l.Name
				}
			}
			var fs []string
			for _, f := range r.Findings {
				fs = append(fs, f.Name)
			}
			c.Write([]string{csvSafe(b.Email), r.IP, at, n, T("rs_"+r.State) + strings.TrimSuffix(fmt.Sprintf(" (%s)", strings.Join(fs, ", ")), " ()")})
		}
	}
	c.Flush()
}
