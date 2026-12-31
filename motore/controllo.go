package motore

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

// Resolver è ciò che serve del DNS: *net.Resolver va bene, nelle prove se ne usa uno finto.
type Resolver interface {
	LookupHost(ctx context.Context, name string) ([]string, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// Esito del controllo di una lista.
const (
	Free    = "free"
	Listed  = "listed"
	Unknown = "unknown" // nessuna risposta sicura: non vuol dire libera
)

// Perché non c'è una risposta sicura.
const (
	WhyRefused = "refused" // la lista non accetta domande da questa rete o da questo DNS
	WhySilent  = "silent"  // la lista non risponde
)

type Result struct {
	List     string    `json:"list"`
	IP       string    `json:"ip,omitempty"` // vuoto per le liste di domini
	State    string    `json:"state"`
	Why      string    `json:"why,omitempty"`
	Findings []Finding `json:"findings,omitempty"`
}

// Timeout di ogni domanda al DNS.
var Timeout = 8 * time.Second

func notFound(err error) bool {
	var d *net.DNSError
	return errors.As(err, &d) && d.IsNotFound
}

// host cerca gli indirizzi IPv4 di un nome completo; il punto finale evita i suffissi di ricerca della rete locale.
func host(ctx context.Context, r Resolver, name string) ([]netip.Addr, error) {
	ctx, stop := context.WithTimeout(ctx, Timeout)
	defer stop()
	as, err := r.LookupHost(ctx, strings.TrimSuffix(name, ".")+".")
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, s := range as {
		if a, e := netip.ParseAddr(s); e == nil && a.Unmap().Is4() {
			out = append(out, a.Unmap())
		}
	}
	return out, nil
}

// ask interroga una lista. ok è falso se la risposta non è sicura.
func ask(ctx context.Context, r Resolver, l *List, name string) (fs []Finding, why string) {
	as, err := host(ctx, r, name+"."+l.Zone)
	if err != nil {
		if notFound(err) {
			return nil, ""
		}
		return nil, WhySilent
	}
	seen := map[string]bool{}
	for _, a := range as {
		// Le liste rispondono solo con 127.x.x.x. Altro arriva da reti che dirottano i nomi inesistenti.
		if a.As4()[0] != 127 {
			return nil, WhySilent
		}
		if refused(a) {
			return nil, WhyRefused
		}
		f := Finding{ID: l.ID, Name: l.Name, Exit: l.Exit, URL: l.URL}
		if l.codes != nil {
			var ok bool
			if f, ok = l.codes(a); !ok {
				return nil, WhySilent
			}
			if f.ID == "" {
				continue // presente, ma con un codice che non vuol dire spam
			}
		}
		f.Domain = l.Domain
		if !seen[f.ID] {
			seen[f.ID] = true
			fs = append(fs, f)
		}
	}
	return fs, ""
}

// CheckList controlla una lista. «Libera» si dice solo se la lista risponde davvero alla sua voce di prova.
func CheckList(ctx context.Context, r Resolver, l *List, name string) Result {
	fs, why := ask(ctx, r, l, name)
	switch {
	case why != "":
		return Result{List: l.ID, State: Unknown, Why: why}
	case len(fs) > 0:
		// Una rete che risponde 127.x a qualsiasi nome farebbe sembrare tutto in lista.
		if bad, w := ask(ctx, r, l, control(l)); w != "" || len(bad) > 0 {
			return Result{List: l.ID, State: Unknown, Why: WhySilent}
		}
		if t, err := txt(ctx, r, name+"."+l.Zone); err == nil && len(t) > 0 {
			for i := range fs {
				fs[i].Reason = clip(t[min(i, len(t)-1)], 300)
			}
		}
		return Result{List: l.ID, State: Listed, Findings: fs}
	}
	if t, w := ask(ctx, r, l, l.test); w != "" {
		return Result{List: l.ID, State: Unknown, Why: w}
	} else if len(t) == 0 {
		return Result{List: l.ID, State: Unknown, Why: WhySilent}
	}
	return Result{List: l.ID, State: Free}
}

// control: una voce che per regola (RFC 5782) non è mai in lista.
func control(l *List) string {
	if l.Domain {
		return "invalid"
	}
	return "1.0.0.127"
}

func clip(s string, n int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < 32 || r == 127 }), " ")
	if x := []rune(s); len(x) > n {
		return string(x[:n]) + "…"
	}
	return s
}

// CheckLists controlla i server e il dominio in tutte le liste indicate, poche alla volta. I server possono mancare.
// Il primo server è quello principale: le sue presenze hanno il nome semplice della lista.
func CheckLists(ctx context.Context, r Resolver, ls []List, ips []netip.Addr, domain string) []Result {
	type job struct {
		l    *List
		ip   netip.Addr
		main bool
	}
	var todo []job
	for i := range ls {
		if ls[i].Domain {
			if domain != "" {
				todo = append(todo, job{l: &ls[i]})
			}
			continue
		}
		for n, ip := range ips {
			if ip.Is4() {
				todo = append(todo, job{&ls[i], ip, n == 0})
			}
		}
	}
	out := make([]Result, len(todo))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, j := range todo {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			if j.l.Domain {
				out[i] = CheckList(ctx, r, j.l, BaseDomain(domain))
				return
			}
			q := CheckList(ctx, r, j.l, reverse(j.ip))
			q.IP = j.ip.String()
			for k := range q.Findings {
				q.Findings[k].IP = q.IP
				if !j.main {
					q.Findings[k].ID += "@" + q.IP
				}
			}
			out[i] = q
		})
	}
	wg.Wait()
	return out
}

// BaseDomain: posta.example.co.uk diventa example.co.uk.
func BaseDomain(d string) string {
	if b, err := publicsuffix.EffectiveTLDPlusOne(d); err == nil {
		return b
	}
	return d
}

func txt(ctx context.Context, r Resolver, name string) ([]string, error) {
	ctx, stop := context.WithTimeout(ctx, Timeout)
	defer stop()
	return r.LookupTXT(ctx, strings.TrimSuffix(name, ".")+".")
}
