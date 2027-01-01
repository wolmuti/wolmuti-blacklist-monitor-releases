package posta

import (
	"context"
	"crypto/tls"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"wolmuti-blacklist-monitor/motore"
)

// Che cosa serve per entrare.
const (
	NeedApp  = "app"  // serve una password per app, non quella normale
	NeedSite = "site" // accetta solo l'accesso dal suo sito: da qui non si può
)

// Provider che fanno entrare altri programmi dalla loro pagina, con la loro verifica in due passaggi.
const (
	WebGoogle    = "google"
	WebMicrosoft = "microsoft"
)

// Host è il server della posta di un dominio.
type Host struct {
	Name string `json:"host"`
	User string `json:"-"`    // "" = indirizzo intero, "local" = solo la parte prima della chiocciola
	Need string `json:"need"` // NeedApp, NeedSite o vuoto
	Help string `json:"help"` // pagina ufficiale che spiega come si crea la password
	Web  string `json:"web"`  // WebGoogle, WebMicrosoft o vuoto
	Big  bool   `json:"big"`  // servizio di posta per tutti: il dominio non è dell'utente
	Port int    `json:"-"`    // 0 = 993
	// StartTLS: la cifratura comincia dopo il saluto del server. Di solito è la porta 143.
	StartTLS bool `json:"-"`
	Sure     bool `json:"-"` // si può mandare la password senza chiedere conferma
}

// known: i servizi più usati. Indirizzi dei server verificati il 31/12/2026 su Thunderbird ISPDB e sulle guide dei gestori.
var known = []struct {
	h       Host
	domains string // indirizzi di posta di quel servizio
	mx      string // server di ricezione dei domini ospitati lì
}{
	{Host{Name: "imap.gmail.com", Need: NeedApp, Web: WebGoogle, Help: "https://support.google.com/accounts/answer/185833"}, "gmail.com googlemail.com", "google.com googlemail.com"},
	{Host{Name: "outlook.office365.com", Need: NeedSite, Web: WebMicrosoft}, "outlook.com outlook.it outlook.fr outlook.pt outlook.es hotmail.com hotmail.it hotmail.fr hotmail.es hotmail.co.uk live.com live.it live.fr live.com.pt msn.com", "outlook.com office365.com"},
	{Host{Name: "imap.mail.yahoo.com", Need: NeedApp, Help: "https://help.yahoo.com/kb/SLN15241.html"}, "yahoo.com yahoo.it yahoo.fr yahoo.es yahoo.co.uk yahoo.com.br yahoo.de ymail.com rocketmail.com", "yahoodns.net"},
	{Host{Name: "imap.aol.com", Need: NeedApp}, "aol.com aol.it aol.fr aol.es", ""},
	{Host{Name: "imap.mail.me.com", Need: NeedApp, Help: "https://support.apple.com/102654"}, "icloud.com me.com mac.com", "icloud.com"},
	{Host{Name: "imapmail.libero.it", Help: "https://aiuto.libero.it/articolo/sicurezza/password-sicura-specifica-applicazioni-client/"}, "libero.it iol.it blu.it inwind.it giallo.it", ""},
	{Host{Name: "in.virgilio.it", Help: "https://aiuto.virgilio.it/articolo/sicurezza/password-sicura-specifica-applicazioni-client/"}, "virgilio.it", ""},
	{Host{Name: "imap.tim.it", Port: 143, StartTLS: true}, "tim.it", ""},
	{Host{Name: "in.alice.it", Port: 143, StartTLS: true}, "alice.it", ""},
	{Host{Name: "imaps.tin.it", Port: 143, StartTLS: true}, "tin.it", ""},
	{Host{Name: "imap.tiscali.it"}, "tiscali.it", ""},
	{Host{Name: "in.email.it"}, "email.it", ""},
	{Host{Name: "imap.fastwebnet.it"}, "fastwebnet.it", ""},
	{Host{Name: "imap.gmx.com", Help: "https://support.gmx.com/security/2fa/application-specific-passwords.html"}, "gmx.com gmx.fr gmx.es gmx.it gmx.pt gmx.co.uk gmx.us", ""},
	{Host{Name: "imap.gmx.net"}, "gmx.net gmx.de gmx.at gmx.ch", ""},
	{Host{Name: "imap.web.de", User: "local"}, "web.de", ""},
	{Host{Name: "secureimap.t-online.de"}, "t-online.de magenta.de", ""},
	{Host{Name: "imap.orange.fr"}, "orange.fr wanadoo.fr", ""},
	{Host{Name: "imap.free.fr", User: "local"}, "free.fr", ""},
	{Host{Name: "imap.laposte.net", User: "local"}, "laposte.net", ""},
	{Host{Name: "imap.sfr.fr"}, "sfr.fr neuf.fr club-internet.fr", ""},
	{Host{Name: "imap.sapo.pt"}, "sapo.pt meo.pt", ""},
	{Host{Name: "imap.uol.com.br", User: "local"}, "uol.com.br", ""},
	{Host{Name: "imap.bol.com.br", User: "local"}, "bol.com.br", ""},
	{Host{Name: "imap.zoho.com", Need: NeedApp}, "zoho.com zohomail.com", "zoho.com"},
	{Host{Name: "imap.mail.com"}, "mail.com email.com", ""},
	{Host{Name: "ssl0.ovh.net"}, "", "ovh.net"},
	{Host{Name: "mail.gandi.net"}, "", "gandi.net"},
	{Host{Name: "imap.one.com"}, "", "one.com"},
	{Host{Name: "imaps.pec.aruba.it"}, "pec.it arubapec.it", "pec.aruba.it"},
	{Host{Name: "imaps.aruba.it"}, "aruba.it", "aruba.it"},
}

func under(name string, list string) bool {
	return slices.ContainsFunc(strings.Fields(list), func(d string) bool { return name == d || strings.HasSuffix(name, "."+d) })
}

// ByDomain riconosce i grandi servizi dal solo dominio dell'indirizzo.
func ByDomain(domain string) (Host, bool) {
	for _, k := range known {
		if slices.Contains(strings.Fields(k.domains), domain) {
			k.h.Big, k.h.Sure = true, true
			return k.h, true
		}
	}
	return Host{}, false
}

type srvResolver interface {
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
}

// Find cerca il server della posta di un dominio, dal più affidabile. try prova se un nome risponde con un certificato valido.
func Find(ctx context.Context, r motore.Resolver, domain string, try func(ctx context.Context, name string) bool) (Host, bool) {
	if h, ok := ByDomain(domain); ok {
		return h, true
	}
	ctx, stop := context.WithTimeout(ctx, 25*time.Second)
	defer stop()
	ms, _ := r.LookupMX(ctx, domain+".")
	var mxs []string
	for _, m := range ms {
		if n := strings.ToLower(strings.TrimSuffix(m.Host, ".")); n != "" {
			mxs = append(mxs, n)
			for _, k := range known {
				if under(n, k.mx) {
					k.h.Sure = true
					return k.h, true
				}
			}
		}
	}
	var l []string
	if s, ok := r.(srvResolver); ok {
		if _, as, err := s.LookupSRV(ctx, "imaps", "tcp", domain+"."); err == nil {
			for _, a := range as {
				if n := strings.ToLower(strings.TrimSuffix(a.Target, ".")); n != "" && a.Port == 993 {
					l = append(l, n)
				}
			}
		}
	}
	l = append(l, "imap."+domain, "mail."+domain, "imaps."+domain, domain)
	l = append(l, mxs[:min(2, len(mxs))]...)
	ok := make([]bool, len(l))
	var wg sync.WaitGroup
	for i, n := range l {
		if _, e := motore.CleanDomain(n); e == nil {
			wg.Go(func() { ok[i] = try(ctx, n) })
		}
	}
	wg.Wait()
	for i, n := range l {
		if ok[i] {
			// Il DNS può essere alterato: verso un altro dominio la password parte solo dopo la conferma dell'utente.
			return Host{Name: n, Sure: under(n, motore.BaseDomain(domain))}, true
		}
	}
	return Host{}, false
}

// Try prova se un nome risponde sulla porta della posta cifrata con un certificato valido.
func Try(ctx context.Context, name string) bool {
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	c, err := (&tls.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(name, "993"))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// ByWeb dà il server di un provider in cui si entra dalla sua pagina: serve ai domini personalizzati.
func ByWeb(web string) (Host, bool) {
	for _, h := range known {
		if web != "" && h.h.Web == web {
			g := h.h
			g.Sure = true
			return g, true
		}
	}
	return Host{}, false
}
