package motore

import (
	"bytes"
	"context"
	"errors"
	"net/mail"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/net/idna"
)

var (
	ErrEmail  = errors.New("email")  // indirizzo email non valido
	ErrFormat = errors.New("format") // il file non è un'email
	ErrNoHop  = errors.New("nohop")  // l'email non è passata da nessun server: è la copia inviata, non quella ricevuta
	ErrOther  = errors.New("other")  // l'email è di un altro dominio
)

// Server è un possibile server che spedisce.
type Server struct {
	IP   string `json:"ip"`
	Name string `json:"name,omitempty"`
	From string `json:"from"` // eml, spf, mx
}

type Found struct {
	Domain    string   `json:"domain"`
	Servers   []Server `json:"servers"`
	Providers []string `json:"providers"`          // servizi di posta autorizzati dal dominio
	Selector  string   `json:"selector,omitempty"` // nome della firma DKIM visto nell'email
}

var reDomain = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9])?\.)+[a-z0-9-]{2,63}$`)

// SplitEmail controlla un indirizzo e ne restituisce la forma pulita e il dominio.
func SplitEmail(s string) (email, domain string, err error) {
	a, e := mail.ParseAddress(strings.TrimSpace(s))
	if e != nil {
		return "", "", ErrEmail
	}
	i := strings.LastIndexByte(a.Address, '@')
	if domain, err = CleanDomain(a.Address[i+1:]); err != nil || i < 1 || len(a.Address) > 254 {
		return "", "", ErrEmail
	}
	return a.Address[:i] + "@" + domain, domain, nil
}

func CleanDomain(s string) (string, error) {
	d, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "."))
	if err != nil || len(d) > 253 || !reDomain.MatchString(d) {
		return "", ErrEmail
	}
	return d, nil
}

// Public dice se un indirizzo IPv4 può essere quello di un server su Internet.
func Public(a netip.Addr) bool {
	if a = a.Unmap(); !a.Is4() || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	b := a.As4()
	return !(b[0] == 0 || b[0] >= 224 || b[0] == 100 && b[1]&0xc0 == 64)
}

// FromDNS cerca i server nei dati pubblici del dominio: SPF, poi i server che ricevono la posta.
func FromDNS(ctx context.Context, r Resolver, domain string) (Found, error) {
	f := Found{Domain: domain, Servers: []Server{}, Providers: []string{}}
	seen := map[string]bool{}
	add := func(a netip.Addr, from string) {
		if a = a.Unmap(); Public(a) && !seen[a.String()] && len(f.Servers) < 12 {
			seen[a.String()] = true
			f.Servers = append(f.Servers, Server{IP: a.String(), From: from})
		}
	}
	addHost := func(n, from string) {
		as, _ := host(ctx, r, n)
		for _, a := range as {
			add(a, from)
		}
	}
	addMX := func(d, from string) error {
		ms, err := mx(ctx, r, d)
		for _, m := range ms {
			addHost(m.Host, from)
		}
		return err
	}
	rec, err := spfRecord(ctx, r, domain)
	if err == nil {
		for _, t := range strings.Fields(rec)[1:] {
			t = strings.TrimLeft(t, "+?~")
			if strings.HasPrefix(t, "-") || strings.Contains(t, "%{") {
				continue
			}
			if v, ok := strings.CutPrefix(strings.ToLower(t), "redirect="); ok {
				f.Providers = append(f.Providers, v)
				continue
			}
			k, arg, _ := strings.Cut(t, ":")
			k, _, _ = strings.Cut(strings.ToLower(k), "/")
			if arg == "" {
				arg = domain
			}
			switch k {
			case "ip4":
				if p, e := netip.ParsePrefix(arg); e == nil && p.Bits() >= 29 {
					for a := p.Masked().Addr(); p.Contains(a); a = a.Next() {
						add(a, "spf")
					}
				} else if a, e := netip.ParseAddr(arg); e == nil {
					add(a, "spf")
				}
			case "a":
				n, _, _ := strings.Cut(arg, "/")
				addHost(n, "spf")
			case "mx":
				n, _, _ := strings.Cut(arg, "/")
				addMX(n, "spf")
			case "include":
				f.Providers = append(f.Providers, arg)
			}
		}
	}
	var mxErr error
	if len(f.Servers) == 0 && len(f.Providers) == 0 {
		mxErr = addMX(domain, "mx")
	}
	names(ctx, r, &f)
	if err != nil && !errors.Is(err, errSPFNone) && !errors.Is(err, errSPFTwo) {
		return f, err
	}
	if mxErr != nil && !notFound(mxErr) {
		return f, mxErr
	}
	return f, nil
}

func names(ctx context.Context, r Resolver, f *Found) {
	for i := range f.Servers {
		if a, err := netip.ParseAddr(f.Servers[i].IP); err == nil {
			if ns, err := ptr(ctx, r, a); err == nil && len(ns) > 0 {
				f.Servers[i].Name = clip(strings.TrimSuffix(ns[0], "."), 120)
			}
		}
	}
}

var (
	reClient = regexp.MustCompile(`(?i)(?:client-ip=|designates |smtp\.remote-ip=)\[?(\d{1,3}(?:\.\d{1,3}){3})\b`)
	reIP     = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	reBy     = regexp.MustCompile(`(?i)\sby\s`)
)

// FromMessage cerca il server in un'email ricevuta da un'altra casella. Legge solo le intestazioni.
func FromMessage(ctx context.Context, r Resolver, raw []byte, domain string) (Found, error) {
	f := Found{Domain: domain, Servers: []Server{}, Providers: []string{}}
	m, err := mail.ReadMessage(bytes.NewReader(bytes.TrimLeft(raw, "\ufeff\r\n \t")))
	if err != nil || m.Header.Get("From") == "" {
		return f, ErrFormat
	}
	h := m.Header
	if as, e := h.AddressList("From"); e == nil && len(as) > 0 {
		if _, d, e := SplitEmail(as[0].Address); e == nil && BaseDomain(d) != BaseDomain(domain) {
			return f, ErrOther
		}
	}
	for _, s := range h["Dkim-Signature"] {
		t := tagsOf(s)
		if d := strings.ToLower(t["d"]); d == domain || d == BaseDomain(domain) {
			if x := strings.ToLower(t["s"]); reDomain.MatchString(x + "." + d) {
				f.Selector = x
				break
			}
		}
	}
	a, ok := LastHop(h)
	if !ok {
		return f, ErrNoHop
	}
	f.Servers = append(f.Servers, Server{IP: a.String(), From: "eml"})
	names(ctx, r, &f)
	return f, nil
}

// LastHop: il server che ha consegnato l'email a chi l'ha ricevuta.
func LastHop(h mail.Header) (netip.Addr, bool) {
	ip := func(s string) (netip.Addr, bool) { a, e := netip.ParseAddr(s); return a, e == nil && Public(a) }
	// Chi ha ricevuto l'email scrive qui l'indirizzo che gli ha parlato davvero.
	for _, k := range []string{"Received-Spf", "Authentication-Results", "Arc-Authentication-Results"} {
		for _, s := range h[k] {
			if x := reClient.FindStringSubmatch(s); x != nil {
				if a, ok := ip(x[1]); ok {
					return a, true
				}
			}
		}
	}
	// Altrimenti il primo passaggio, dal più recente, con un indirizzo pubblico.
	for _, s := range h["Received"] {
		s = " " + strings.Join(strings.Fields(s), " ")
		if i := reBy.FindStringIndex(s); i != nil {
			s = s[:i[0]]
		}
		if !strings.HasPrefix(strings.ToLower(s), " from ") {
			continue
		}
		l := reIP.FindAllString(s, -1)
		sort.SliceStable(l, func(i, j int) bool { return strings.Contains(s, "["+l[i]+"]") && !strings.Contains(s, "["+l[j]+"]") })
		for _, x := range l {
			if a, ok := ip(x); ok {
				return a, true
			}
		}
	}
	return netip.Addr{}, false
}
