package motore

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Stato di un controllo sulle cause.
const (
	OK   = "ok"
	Warn = "warn" // si può migliorare, non blocca le richieste
	Bad  = "bad"  // da sistemare prima di chiedere la rimozione
)

// Cause è il risultato di un controllo. Code dice che cosa si è visto: il testo lo sceglie chi mostra il risultato.
type Cause struct {
	ID    string `json:"id"` // spf, dkim, dmarc, mx, ptr
	State string `json:"state"`
	Code  string `json:"code"`
	Info  string `json:"info,omitempty"` // il record o il nome trovato
}

// Selettori DKIM più usati: si provano quando non si conosce quello vero.
var selectors = []string{"default", "mail", "dkim", "google", "selector1", "selector2", "k1", "k2", "s1", "s2", "smtp", "email", "key1", "mx", "x"}

// Causes controlla come è configurata la posta del dominio. selector può mancare.
func Causes(ctx context.Context, r Resolver, domain string, ip netip.Addr, selector string) []Cause {
	out := []Cause{spfCause(ctx, r, domain, ip), dkimCause(ctx, r, domain, selector), dmarcCause(ctx, r, domain), mxCause(ctx, r, domain)}
	if ip.IsValid() {
		out = append(out, ptrCause(ctx, r, ip))
	}
	return out
}

func pick(rs []string, tag string) (out []string) {
	for _, s := range rs {
		l := strings.ToLower(strings.TrimSpace(s))
		if l == tag || strings.HasPrefix(l, tag+" ") || strings.HasPrefix(l, tag+";") {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return
}

/* ---------- SPF ---------- */

var (
	errSPFMany  = errors.New("spf: più di 10 ricerche")
	errSPFTwo   = errors.New("spf: più record")
	errSPFNone  = errors.New("spf: manca")
	errSPFWrong = errors.New("spf: record sbagliato")
)

type spf struct {
	r     Resolver
	ctx   context.Context
	ip    netip.Addr
	looks int
}

func spfRecord(ctx context.Context, r Resolver, d string) (string, error) {
	rs, err := txt(ctx, r, d)
	if err != nil {
		if notFound(err) {
			return "", errSPFNone
		}
		return "", err
	}
	v := pick(rs, "v=spf1")
	switch len(v) {
	case 0:
		return "", errSPFNone
	case 1:
		return v[0], nil
	}
	return "", errSPFTwo
}

// eval restituisce il segno del primo termine che corrisponde: + - ~ ? oppure 0 se nessuno.
func (s *spf) eval(d string) (byte, error) {
	rec, err := spfRecord(s.ctx, s.r, d)
	if err != nil {
		return 0, err
	}
	redirect := ""
	for _, t := range strings.Fields(rec)[1:] {
		q := byte('+')
		if strings.IndexByte("+-~?", t[0]) >= 0 {
			q, t = t[0], t[1:]
		}
		name, arg, _ := strings.Cut(t, ":")
		if v, ok := strings.CutPrefix(strings.ToLower(t), "redirect="); ok {
			redirect = v
			continue
		}
		if strings.Contains(name, "=") {
			continue // exp= e altri modificatori
		}
		name = strings.ToLower(name)
		bits := 32
		if name != "ip4" && name != "ip6" {
			if a, b, ok := strings.Cut(t, "/"); ok { // a/24, mx:dominio/24
				n, _, _ := strings.Cut(b, "/")
				if x, e := strconv.Atoi(n); e == nil && x >= 0 && x <= 32 {
					bits = x
				}
				name, arg, _ = strings.Cut(a, ":")
				name = strings.ToLower(name)
			}
		}
		if arg == "" {
			arg = d
		}
		switch name {
		case "all":
			return q, nil
		case "ip4", "ip6", "a", "mx", "include", "exists", "ptr":
		default:
			return 0, errSPFWrong
		}
		if name != "ip4" && name != "ip6" {
			if s.looks++; s.looks > 10 {
				return 0, errSPFMany
			}
			if strings.Contains(arg, "%{") {
				continue // le macro non si valutano: raro nei domini piccoli
			}
		}
		hit := false
		switch name {
		case "ip4", "ip6":
			hit = inNet(arg, s.ip)
		case "a":
			hit, err = s.hostHas(arg, bits)
		case "mx":
			var ms []*net.MX
			if ms, err = mx(s.ctx, s.r, arg); err == nil {
				for _, m := range ms {
					if hit, err = s.hostHas(m.Host, bits); hit || err != nil {
						break
					}
				}
			}
		case "include":
			var k byte
			k, err = s.eval(arg)
			hit = k == '+'
			if errors.Is(err, errSPFNone) {
				err = errSPFWrong
			}
		}
		if err != nil && !notFound(err) {
			return 0, err
		}
		if hit {
			return q, nil
		}
	}
	if redirect != "" {
		if s.looks++; s.looks > 10 {
			return 0, errSPFMany
		}
		return s.eval(redirect)
	}
	return 0, nil
}

func (s *spf) hostHas(name string, bits int) (bool, error) {
	as, err := host(s.ctx, s.r, name)
	for _, a := range as {
		if p, e := a.Prefix(bits); e == nil && p.Contains(s.ip) {
			return true, nil
		}
	}
	return false, err
}

func inNet(s string, ip netip.Addr) bool {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Contains(ip)
	}
	a, err := netip.ParseAddr(s)
	return err == nil && a == ip
}

func mx(ctx context.Context, r Resolver, d string) ([]*net.MX, error) {
	ctx, stop := context.WithTimeout(ctx, Timeout)
	defer stop()
	return r.LookupMX(ctx, strings.TrimSuffix(d, ".")+".")
}

func spfCause(ctx context.Context, r Resolver, d string, ip netip.Addr) Cause {
	c := Cause{ID: "spf", State: Bad}
	rec, err := spfRecord(ctx, r, d)
	c.Info = clip(rec, 450)
	switch {
	case errors.Is(err, errSPFNone):
		c.Code = "spf_none"
		return c
	case errors.Is(err, errSPFTwo):
		c.Code = "spf_two"
		return c
	case err != nil:
		return Cause{ID: "spf", State: Unknown, Code: "dns"}
	}
	for _, t := range strings.Fields(strings.ToLower(rec))[1:] {
		if t == "all" || t == "+all" {
			c.Code = "spf_all"
			return c
		}
	}
	if !ip.IsValid() {
		c.State, c.Code = OK, "spf_ok"
		return c
	}
	s := &spf{r: r, ctx: ctx, ip: ip}
	q, err := s.eval(d)
	switch {
	case errors.Is(err, errSPFMany):
		c.Code = "spf_many"
	case errors.Is(err, errSPFWrong), errors.Is(err, errSPFTwo), errors.Is(err, errSPFNone):
		c.Code = "spf_wrong"
	case err != nil:
		return Cause{ID: "spf", State: Unknown, Code: "dns"}
	case q == '+':
		c.State, c.Code = OK, "spf_ok"
	default:
		c.Code = "spf_out"
	}
	return c
}

/* ---------- DKIM, DMARC, nome del server ---------- */

// tagsOf legge i record nella forma «a=1; b=2».
func tagsOf(s string) map[string]string {
	m := map[string]string{}
	for _, p := range strings.Split(s, ";") {
		if k, v, ok := strings.Cut(p, "="); ok {
			m[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return m
}

func dkimKey(ctx context.Context, r Resolver, d, sel string) (string, error) {
	rs, err := txt(ctx, r, sel+"._domainkey."+d)
	if err != nil {
		return "", err
	}
	for _, s := range rs {
		t := tagsOf(s)
		if p, ok := t["p"]; ok {
			if b, e := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(p), "")); e == nil && p != "" {
				if k, e := x509.ParsePKIXPublicKey(b); e == nil {
					if k, ok := k.(*rsa.PublicKey); ok && k.N.BitLen() < 1024 {
						return "weak", nil
					}
				}
				return "ok", nil
			}
			return "", nil // chiave revocata o rovinata
		}
	}
	return "", nil
}

func dkimCause(ctx context.Context, r Resolver, d, sel string) Cause {
	if sel != "" {
		k, err := dkimKey(ctx, r, d, sel)
		switch {
		case err != nil && !notFound(err):
			return Cause{ID: "dkim", State: Unknown, Code: "dns"}
		case k == "":
			return Cause{ID: "dkim", State: Bad, Code: "dkim_none", Info: sel}
		case k == "weak":
			return Cause{ID: "dkim", State: Bad, Code: "dkim_weak", Info: sel}
		}
		return Cause{ID: "dkim", State: OK, Code: "dkim_ok", Info: sel}
	}
	for _, s := range selectors {
		if k, err := dkimKey(ctx, r, d, s); err == nil && k == "weak" {
			return Cause{ID: "dkim", State: Bad, Code: "dkim_weak", Info: s}
		} else if err == nil && k != "" {
			return Cause{ID: "dkim", State: OK, Code: "dkim_ok", Info: s}
		} else if err != nil && !notFound(err) {
			return Cause{ID: "dkim", State: Unknown, Code: "dns"}
		}
	}
	// Il nome della firma si conosce solo da un'email vera: non trovarla per tentativi non prova che manchi.
	return Cause{ID: "dkim", State: Warn, Code: "dkim_guess"}
}

func dmarcCause(ctx context.Context, r Resolver, d string) Cause {
	for _, n := range []string{d, BaseDomain(d)} {
		rs, err := txt(ctx, r, "_dmarc."+n)
		if err != nil && !notFound(err) {
			return Cause{ID: "dmarc", State: Unknown, Code: "dns"}
		}
		v := pick(rs, "v=dmarc1")
		if len(v) == 0 {
			continue
		}
		c := Cause{ID: "dmarc", State: OK, Code: "dmarc_ok", Info: clip(v[0], 450)}
		t := tagsOf(v[0])
		p := strings.ToLower(t["p"])
		if sp := strings.ToLower(t["sp"]); n != d && sp != "" {
			p = sp
		}
		switch {
		case len(v) > 1:
			c.State, c.Code = Bad, "dmarc_two"
		case p == "none":
			c.State, c.Code = Warn, "dmarc_watch"
		case p != "quarantine" && p != "reject":
			c.State, c.Code = Bad, "dmarc_wrong"
		}
		return c
	}
	return Cause{ID: "dmarc", State: Bad, Code: "dmarc_none"}
}

// mxCause: un dominio che spedisce ma non può ricevere risposte sembra finto a molti filtri.
func mxCause(ctx context.Context, r Resolver, d string) Cause {
	ms, err := mx(ctx, r, d)
	if err != nil && !notFound(err) {
		return Cause{ID: "mx", State: Unknown, Code: "dns"}
	}
	for _, m := range ms {
		if n := strings.TrimSuffix(m.Host, "."); n != "" {
			if as, e := r.LookupHost(ctx, n+"."); e == nil && len(as) > 0 {
				return Cause{ID: "mx", State: OK, Code: "mx_ok", Info: n}
			} else if e != nil && !notFound(e) {
				return Cause{ID: "mx", State: Unknown, Code: "dns"}
			}
		}
	}
	return Cause{ID: "mx", State: Bad, Code: "mx_none"}
}

func ptrCause(ctx context.Context, r Resolver, ip netip.Addr) Cause {
	ns, err := ptr(ctx, r, ip)
	if err != nil && !notFound(err) {
		return Cause{ID: "ptr", State: Unknown, Code: "dns"}
	}
	if len(ns) == 0 {
		return Cause{ID: "ptr", State: Bad, Code: "ptr_none"}
	}
	for _, n := range ns {
		as, e := host(ctx, r, n)
		if e != nil && !notFound(e) {
			return Cause{ID: "ptr", State: Unknown, Code: "dns"}
		}
		for _, a := range as {
			if a == ip {
				return Cause{ID: "ptr", State: OK, Code: "ptr_ok", Info: strings.TrimSuffix(n, ".")}
			}
		}
	}
	return Cause{ID: "ptr", State: Bad, Code: "ptr_other", Info: strings.TrimSuffix(ns[0], ".")}
}

func ptr(ctx context.Context, r Resolver, ip netip.Addr) ([]string, error) {
	ctx, stop := context.WithTimeout(ctx, Timeout)
	defer stop()
	return r.LookupAddr(ctx, ip.String())
}
