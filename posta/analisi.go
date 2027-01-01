package posta

import (
	"context"
	_ "embed"
	"net/mail"
	"net/netip"
	"path"
	"regexp"
	"strings"
	"unicode"

	"wolmuti-blacklist-monitor/motore"
)

// Giudizio su un messaggio.
const (
	Spam  = "spam"  // quasi certo: proposto già scelto
	Doubt = "doubt" // sospetto: lo guarda l'utente
	Clean = "clean"

	spamAt, doubtAt = 5, 3
)

// Reason è un indizio. Code lo spiega chi mostra il risultato, Info è ciò che si è visto (testo di altri).
type Reason struct {
	Code   string `json:"code"`
	Info   string `json:"info,omitempty"`
	Points int    `json:"-"`
}

type Verdict struct {
	Level   string   `json:"level"`
	From    string   `json:"from"` // indirizzo
	Name    string   `json:"name"`
	Subject string   `json:"subject"`
	Reasons []Reason `json:"reasons"`
	At      int64    `json:"at"`
	Risk    int      `json:"risk"` // stima da 1 a 99
}

// Checker conosce l'utente: le liste attive, a chi ha scritto e di chi si fida.
type Checker struct {
	DNS   motore.Resolver
	Lists []motore.List
	Me    string // indirizzo della casella; può mancare
	Known map[string]bool
	Safe  map[string]bool
	Junk  map[string]bool // indirizzi e domini che stanno già nella cartella dello spam

	InJunk bool // i messaggi stanno già nella cartella dello spam

	seen map[string][]string // risposte delle liste già avute
	asks int
}

const maxAsks = 600 // domande alle liste per ogni ricerca: sono servizi gratuiti, da usare poco

//go:embed parole.txt
var wordsFile string

//go:embed nomi.txt
var namesFile string

func lines(s string) (out []string) {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" && l[0] != '#' {
			out = append(out, l)
		}
	}
	return
}

var words = func() (out []string) {
	for _, w := range lines(wordsFile) {
		out = append(out, " "+plain(w)+" ")
	}
	return
}()

type brand struct {
	name    string
	only    bool // nome comune: conta solo se è tutto il nome del mittente
	domains []string
}

var brands = func() (out []brand) {
	for _, l := range lines(namesFile) {
		n, d, _ := strings.Cut(l, "|")
		m, only := strings.CutPrefix(strings.TrimSpace(n), "=")
		out = append(out, brand{plain(m), only, strings.Fields(d)})
	}
	return
}()

var (
	reURL   = regexp.MustCompile(`https?://[^\s<>"'()\[\]]+`)
	reShown = regexp.MustCompile(`(?i)^(?:https?://)?((?:[a-z0-9-]+\.)+[a-z]{2,24})(?:[/?#:].*)?$`)
	reMail  = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@((?:[a-z0-9-]+\.)+[a-z]{2,24})`)
	reCoin  = regexp.MustCompile(`\b(?:bc1[a-z0-9]{25,60}|[13][1-9A-HJ-NP-Za-km-z]{25,34})\b`)
	reScore = regexp.MustCompile(`(?i)\bSCL:([5-9])\b`)
	// Programmi e collegamenti che partono da soli, documenti con macro, pagine che imitano un sito.
	reRun   = regexp.MustCompile(`(?i)\.(exe|scr|com|pif|bat|cmd|ps1|vbs|vbe|js|jse|wsf|wsh|hta|lnk|msi|jar|iso|img|vhdx?|cpl|chm|reg|url|scf|appx|msix|one)$`)
	reMacro = regexp.MustCompile(`(?i)\.(docm|xlsm|pptm|dotm|xlam|xll)$`)
	reHTML  = regexp.MustCompile(`(?i)\.(s?html?|xhtml|svg)$`)
)

var (
	free      = "gmail.com googlemail.com outlook.com hotmail.com hotmail.it live.com yahoo.com yahoo.it aol.com gmx.com gmx.net mail.com mail.ru yandex.com yandex.ru proton.me protonmail.com libero.it virgilio.it zohomail.com icloud.com tutanota.com"
	shortener = "bit.ly tinyurl.com t.ly is.gd ow.ly cutt.ly rebrand.ly rb.gy shorturl.at tiny.cc goo.su"
)

// plain riduce un testo a parole minuscole senza accenti, così le frasi si confrontano in ogni lingua.
func plain(s string) string {
	var b strings.Builder
	gap := true
	for _, r := range strings.ToLower(s) {
		if hidden(r) {
			continue
		}
		if x, ok := bare[r]; ok {
			r = x
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			gap = false
		} else if !gap {
			b.WriteByte(' ')
			gap = true
		}
	}
	return strings.TrimSpace(b.String())
}

var bare = func() map[rune]rune {
	m := map[rune]rune{}
	for _, g := range []string{"aàáâãäå", "eèéêë", "iìíîï", "oòóôõö", "uùúûü", "cç", "nñ"} {
		r := []rune(g)
		for _, x := range r[1:] {
			m[x] = r[0]
		}
	}
	return m
}()

// auth legge il giudizio di chi ha ricevuto il messaggio. Vale solo la prima riga: le altre può averle scritte chi spedisce.
func auth(h mail.Header) map[string]string {
	out := map[string]string{}
	if l := h["Authentication-Results"]; len(l) > 0 {
		for _, x := range reAuth.FindAllStringSubmatch(strings.ToLower(l[0]), -1) {
			if k := x[1]; out[k] == "" || x[2] == "pass" {
				out[k] = x[2]
			}
		}
	}
	return out
}

var reAuth = regexp.MustCompile(`\b(spf|dkim|dmarc|arc)\s*=\s*([a-z]+)`)

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// Check giudica un messaggio. Ogni indizio vale dei punti; chi l'utente conosce non viene mai proposto da eliminare.
func (c *Checker) Check(ctx context.Context, m *Mail) Verdict {
	h := m.Header
	v := Verdict{Level: Clean, Subject: cut(Decode(h.Get("Subject")), 200), Reasons: []Reason{}}
	if d, err := h.Date(); err == nil {
		v.At = d.UnixMilli()
	}
	add := func(p int, code, info string) { v.Reasons = append(v.Reasons, Reason{code, cut(info, 160), p}) }

	raw := h.Get("From")
	dom := ""
	if l, err := parser.ParseList(raw); err == nil && len(l) > 0 {
		v.From, v.Name = strings.ToLower(l[0].Address), clean(l[0].Name)
	} else if x := reMail.FindAllString(raw, -1); len(x) > 0 { // mittente scritto male
		v.From, v.Name = strings.ToLower(x[len(x)-1]), Decode(raw)
	} else {
		v.Name = Decode(raw)
		add(2, "nofrom", "")
	}
	v.From, v.Name = cut(clean(v.From), 254), cut(v.Name, 120)
	if i := strings.LastIndexByte(v.From, '@'); i >= 0 {
		dom = v.From[i+1:]
	}
	base := motore.BaseDomain(dom)

	/* chi ha ricevuto il messaggio ha già un'opinione */
	flag := strings.ToLower(strings.TrimSpace(h.Get("X-Spam-Flag")))
	st, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(h.Get("X-Spam-Status"))), ",")
	subj := strings.ToLower(v.Subject)
	if strings.HasPrefix(flag, "yes") || strings.HasPrefix(flag, "true") || st == "yes" || reScore.MatchString(h.Get("X-Forefront-Antispam-Report")) ||
		strings.HasPrefix(subj, "[spam]") || strings.HasPrefix(subj, "*****spam") || strings.HasPrefix(subj, "***spam") {
		add(5, "provider", "")
	} else if c.InJunk {
		add(3, "injunk", "")
	}

	a := auth(h)
	list := h.Get("List-Id") != "" || a["arc"] == "pass" // gli elenchi di discussione rompono le firme senza colpa
	pass := a["dmarc"] == "pass" || a["dkim"] == "pass" && a["dmarc"] == ""
	me := c.Me != "" && strings.EqualFold(v.From, c.Me)
	fake := false
	switch {
	case a["dmarc"] == "fail" && !list:
		fake = true
		add(4, "fake", dom)
	case a["dmarc"] == "fail":
		add(1, "unsigned", dom)
	case a["dmarc"] == "pass" || a["dkim"] == "pass":
	case a["spf"] == "fail" && !list:
		fake = true
		add(3, "fake", dom)
	case a["spf"] == "softfail", a["spf"] == "none" && a["dkim"] == "none", a["dkim"] == "fail" && a["spf"] != "pass":
		add(1, "unsigned", dom)
	}
	if me && fake {
		add(2, "self", "")
	}

	if c.Junk[v.From] || base != "" && !under(base, free) && c.Junk[base] {
		add(4, "junked", v.From)
	}

	/* il nome dice una cosa, l'indirizzo un'altra */
	name := plain(v.Name)
	for _, b := range brands {
		if b.only && name != b.name || !strings.Contains(" "+name+" ", " "+b.name+" ") || dom == "" {
			continue
		}
		label, _, _ := strings.Cut(base, ".")
		if ok := label == strings.ReplaceAll(b.name, " ", ""); !ok && !under(dom, strings.Join(b.domains, " ")) {
			add(4, "brand", v.Name+" <"+v.From+">")
		}
		break
	}
	if x := reMail.FindStringSubmatch(v.Name); x != nil && motore.BaseDomain(strings.ToLower(x[1])) != base {
		add(3, "name", v.Name)
	}
	if l := addresses(h, "Reply-To"); len(l) > 0 && !list {
		if _, d, err := motore.SplitEmail(l[0].Address); err == nil && motore.BaseDomain(d) != base && under(d, free) {
			add(2, "reply", l[0].Address)
		}
	}

	/* le liste spam */
	if ip, ok := motore.LastHop(h); ok {
		if in := c.lists(ctx, ip, ""); len(in) > 0 {
			add(min(5, 2+2*len(in)), "listed", ip.String()+" ("+strings.Join(in, ", ")+")")
		}
	}
	doms := map[string]bool{}
	if base != "" && !under(base, free) {
		doms[base] = true
	}
	for _, l := range m.Links {
		if _, err := netip.ParseAddr(l.Host); err != nil && len(doms) < 8 {
			doms[motore.BaseDomain(l.Host)] = true
		}
	}
	for d := range doms {
		if in := c.lists(ctx, netip.Addr{}, d); len(in) > 0 {
			add(5, "domain", d+" ("+strings.Join(in, ", ")+")")
			break
		}
	}

	/* i collegamenti */
	did := map[string]bool{}
	once := func(p int, code, info string) {
		if !did[code] {
			did[code] = true
			add(p, code, info)
		}
	}
	for _, l := range m.Links {
		if _, err := netip.ParseAddr(l.Host); err == nil {
			once(3, "iplink", l.Host)
			continue
		}
		if x := reShown.FindStringSubmatch(l.Text); x != nil && !pass && !list && h.Get("List-Unsubscribe") == "" {
			if s := motore.BaseDomain(strings.ToLower(x[1])); s != motore.BaseDomain(l.Host) && strings.Contains(s, ".") {
				once(3, "link", x[1]+" → "+l.Host)
			}
		}
		if strings.Contains(l.Host, "xn--") && !pass {
			once(2, "odd", l.Host)
		}
		if under(l.Host, shortener) {
			once(1, "short", l.Host)
		}
	}

	/* gli allegati */
	danger := false
	for _, f := range m.Files {
		switch f = strings.TrimSpace(f); {
		case reRun.MatchString(f):
			danger = true
			once(5, "file", f)
		case reMacro.MatchString(f):
			danger = true
			once(3, "macro", f)
		case reHTML.MatchString(f) && !strings.EqualFold(path.Ext(f), ".svg"):
			once(3, "page", f)
		}
	}

	/* le parole */
	text := " " + plain(v.Subject+" "+cut(m.Text, 20000)) + " "
	var hit []string
	for _, w := range words {
		if strings.Contains(text, w) {
			if hit = append(hit, strings.TrimSpace(w)); len(hit) == 4 {
				break
			}
		}
	}
	coin := reCoin.MatchString(m.Text) && strings.Contains(text, "bitcoin")
	switch n := len(hit); {
	case coin && n > 0:
		add(5, "coin", "")
	case n == 1 && pass:
	case n > 0:
		add(min(4, n+n/2), "words", strings.Join(hit, ", "))
	}
	if n := strings.IndexFunc(h.Get("Subject"), hidden); n >= 0 || strings.IndexFunc(first(decoder.DecodeHeader(h.Get("Subject"))), hidden) >= 0 {
		add(2, "hidden", "")
	}
	up, low := 0, 0
	for _, r := range v.Subject {
		if unicode.IsUpper(r) {
			up++
		} else if unicode.IsLower(r) {
			low++
		}
	}
	if up > 12 && low == 0 {
		add(1, "caps", "")
	}
	if c.Me != "" && !list && h.Get("List-Unsubscribe") == "" {
		to := strings.ToLower(strings.Join(append(append([]string{}, h["To"]...), h["Cc"]...), " "))
		if !strings.Contains(to, strings.ToLower(c.Me)) && !strings.Contains(strings.ToLower(strings.Join(append(h["Delivered-To"], h["X-Original-To"]...), " ")), "+") {
			add(1, "notme", "")
		}
	}

	sum := 0
	for _, r := range v.Reasons {
		sum += r.Points
	}
	v.Risk = Risk(sum)
	switch {
	case c.Safe[v.From]:
		v.Risk = min(v.Risk, Risk(0))
	case c.Known[v.From] && !me && !fake:
		if danger && sum >= doubtAt { // anche la casella di un amico può essere rubata
			v.Level, v.Risk = Doubt, min(v.Risk, 75)
		} else {
			v.Risk = min(v.Risk, Risk(1))
		}
	case sum >= spamAt:
		v.Level = Spam
	case sum >= doubtAt:
		v.Level = Doubt
	}
	return v
}

func first(s string, _ error) string { return s }

// lists chiede alle liste utili per la posta ricevuta. Le risposte non sicure non contano mai contro nessuno.
func (c *Checker) lists(ctx context.Context, ip netip.Addr, domain string) []string {
	if c.DNS == nil {
		return nil
	}
	key := domain
	var ips []netip.Addr
	if ip.IsValid() {
		key, ips = ip.String(), []netip.Addr{ip}
	}
	if v, ok := c.seen[key]; ok {
		return v
	}
	var use []motore.List
	for _, l := range c.Lists {
		if l.Mail && l.Domain == (domain != "") {
			use = append(use, l)
		}
	}
	if c.asks += len(use); c.asks > maxAsks {
		return nil
	}
	var in []string
	for _, r := range motore.CheckLists(ctx, c.DNS, use, ips, domain) {
		for _, f := range r.Findings {
			if f.ID != "spamhaus-pbl" { // dice solo che è una connessione di casa
				in = append(in, f.Name)
			}
		}
	}
	if c.seen == nil {
		c.seen = map[string][]string{}
	}
	c.seen[key] = in
	return in
}
