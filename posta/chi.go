package posta

import (
	_ "embed"
	"net/url"
	"regexp"
	"strings"

	"wolmuti-blacklist-monitor/motore"
)

// Chi ha l'indirizzo dell'utente, letto dai messaggi: servizi a cui si è registrato, liste e newsletter.
const (
	KindNews    = "news"    // lista o newsletter: dice come uscire
	KindService = "service" // un sito con una registrazione
)

// Unsub è il modo di uscire da una lista, scritto da chi spedisce (RFC 2369 e RFC 8058).
type Unsub struct {
	One  string // indirizzo https che toglie con una sola richiesta, senza aprire pagine
	Mail string // mailto:
	Web  string // pagina da aprire
}

// Source è ciò che un messaggio dice di chi l'ha spedito.
type Source struct {
	Key     string // dominio, oppure l'indirizzo intero per i servizi di posta per tutti
	Kind    string // vuoto: una persona, o non si capisce
	Unsub   Unsub
	Signup  bool   // è il messaggio di una registrazione
	Contact string // indirizzo per la privacy trovato nel testo
	Tag     string // la parte dopo il + nell'indirizzo usato: dice a chi era stato dato
	Signed  bool   // la firma prova chi lo manda
}

//go:embed iscrizioni.txt
var signupFile string

var (
	signups = func() (out []string) {
		for _, w := range lines(signupFile) {
			out = append(out, " "+plain(w)+" ")
		}
		return
	}()
	reAngle   = regexp.MustCompile(`<\s*([^<>\s]+)\s*>`)
	rePrivacy = regexp.MustCompile(`^(privacy|dpo|gdpr|rgpd|lgpd|dataprotection|data-protection|data\.protection|dataprivacy|protezionedati|datenschutz)([._+-].*)?$`)
	reRobot   = regexp.MustCompile(`(?i)^(no-?_?\.?reply|do-?not-?reply|donotreply|non-?rispondere|nepasrepondre|news(letter)?|info|support|account|accounts|notifications?|notifiche|mailer|marketing|hello|team|service|servizio|offers?|promo(zioni)?|store|shop|ordini|orders?)([._+-].*)?$`)
)

// SenderKey raggruppa i messaggi dello stesso mittente.
func SenderKey(from string) string {
	_, d, err := motore.SplitEmail(from)
	if err != nil {
		return ""
	}
	if b := motore.BaseDomain(strings.ToLower(d)); !under(b, free) {
		return b
	}
	return strings.ToLower(from)
}

// unsub legge come si esce dalla lista. Un indirizzo scritto male si ignora.
func unsub(h map[string][]string) (u Unsub) {
	one := len(h["List-Unsubscribe-Post"]) > 0 && strings.EqualFold(strings.ReplaceAll(h["List-Unsubscribe-Post"][0], " ", ""), "List-Unsubscribe=One-Click")
	for _, l := range h["List-Unsubscribe"] {
		for _, x := range reAngle.FindAllStringSubmatch(l, 10) {
			p, err := url.Parse(x[1])
			switch {
			case err != nil || len(x[1]) > 4000:
			case strings.EqualFold(p.Scheme, "https") && p.Hostname() != "" && p.User == nil:
				if u.Web == "" {
					u.Web = p.String()
				}
				if one && u.One == "" {
					u.One = p.String()
				}
			case strings.EqualFold(p.Scheme, "mailto") && u.Mail == "":
				if to, _, _, ok := Mailto(p.String()); ok && to != "" {
					u.Mail = p.String()
				}
			}
		}
	}
	return
}

// Mailto divide un collegamento mailto: in destinatario, oggetto e testo. Un solo destinatario, nessuna copia nascosta.
func Mailto(s string) (to, subject, text string, ok bool) {
	p, err := url.Parse(s)
	if err != nil || !strings.EqualFold(p.Scheme, "mailto") {
		return
	}
	if to, err = url.PathUnescape(p.Opaque); err != nil {
		return
	}
	if _, _, err = motore.SplitEmail(to); err != nil {
		return
	}
	// In un mailto il + è un segno qualsiasi, non uno spazio.
	q, _ := url.ParseQuery(strings.ReplaceAll(p.RawQuery, "+", "%2B"))
	for k, v := range q {
		switch strings.ToLower(k) {
		case "subject":
			subject = cut(clean(v[0]), 900)
		case "body":
			text = cut(strings.ToValidUTF8(v[0], ""), 2000)
		}
	}
	return to, subject, text, true
}

// Who dice chi ha spedito un messaggio e come si può chiedere di essere tolti.
func Who(m *Mail, v Verdict, me string) Source {
	h := m.Header
	a := auth(h)
	s := Source{Key: SenderKey(v.From), Unsub: unsub(h), Signed: a["dmarc"] == "pass" || a["dkim"] == "pass"}
	if s.Key == "" {
		return s
	}
	subject := " " + plain(v.Subject) + " "
	for _, w := range signups {
		if strings.Contains(subject, w) {
			s.Signup = true
			break
		}
	}
	local, _, _ := strings.Cut(v.From, "@")
	switch {
	case s.Unsub != Unsub{} || h.Get("List-Id") != "":
		s.Kind = KindNews
	case !strings.Contains(s.Key, "@") && (s.Signup || reRobot.MatchString(local) || h.Get("Auto-Submitted") != "" && !strings.EqualFold(h.Get("Auto-Submitted"), "no")):
		s.Kind = KindService
	}
	for _, x := range append(reMail.FindAllString(cut(m.Text, 60000), 50), m.Mails...) {
		x = strings.ToLower(strings.Trim(x, ".-"))
		l, _, _ := strings.Cut(x, "@")
		if rePrivacy.MatchString(l) && SenderKey(x) == s.Key {
			s.Contact = x
			break
		}
	}
	if l, d, ok := strings.Cut(strings.ToLower(me), "@"); ok {
		for _, k := range []string{"To", "Delivered-To", "X-Original-To", "Cc"} {
			for _, a := range addresses(h, k) {
				if r, ok := strings.CutPrefix(strings.ToLower(a.Address), l+"+"); ok && strings.HasSuffix(r, "@"+d) {
					s.Tag = cut(clean(strings.TrimSuffix(r, "@"+d)), 40)
				}
			}
		}
	}
	return s
}

// Risk trasforma i punti degli indizi in una stima da 1 a 99: 50 è dove comincia il dubbio, 80 dove comincia lo spam.
func Risk(points int) int {
	scale := []int{3, 15, 30, 50, 65, 80, 85, 89, 92, 94, 96, 97, 98}
	if points >= len(scale) {
		return 99
	}
	return scale[max(0, points)]
}
