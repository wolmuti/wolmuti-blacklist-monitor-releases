package motore

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
)

// dnsFinto risponde solo con ciò che c'è scritto; il resto non esiste. Un valore "!" è un errore di rete.
type dnsFinto struct {
	a, t map[string][]string
	m    map[string][]*net.MX
	p    map[string][]string
}

func get(m map[string][]string, k string) ([]string, error) {
	v := m[strings.TrimSuffix(k, ".")]
	if len(v) == 1 && v[0] == "!" {
		return nil, &net.DNSError{Err: "timeout", IsTimeout: true}
	}
	if len(v) == 0 {
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	return v, nil
}
func (d *dnsFinto) LookupHost(_ context.Context, n string) ([]string, error) { return get(d.a, n) }
func (d *dnsFinto) LookupTXT(_ context.Context, n string) ([]string, error)  { return get(d.t, n) }
func (d *dnsFinto) LookupAddr(_ context.Context, n string) ([]string, error) { return get(d.p, n) }
func (d *dnsFinto) LookupMX(_ context.Context, n string) ([]*net.MX, error) {
	if v := d.m[strings.TrimSuffix(n, ".")]; v != nil {
		return v, nil
	}
	return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
}

func finto() *dnsFinto {
	d := &dnsFinto{a: map[string][]string{}, t: map[string][]string{}, m: map[string][]*net.MX{}, p: map[string][]string{}}
	for _, l := range Lists {
		d.a[l.test+"."+l.Zone] = []string{"127.0.0.2"}
		if l.ID == "spamhaus-dbl" {
			d.a[l.test+"."+l.Zone] = []string{"127.0.1.2"}
		}
	}
	return d
}

var srv = netip.MustParseAddr("203.0.113.25")

const rev = "25.113.0.203."

func one(t *testing.T, d *dnsFinto, id string) Result {
	t.Helper()
	for _, r := range CheckLists(context.Background(), d, Lists, []netip.Addr{srv}, "posta.example.com") {
		if r.List == id {
			return r
		}
	}
	t.Fatal("lista assente: " + id)
	return Result{}
}

// DroneBL per 127.0.0.2 risponde 127.0.0.1: preso per un rifiuto, la lista restava sempre «senza risposta».
func TestDroneBL(t *testing.T) {
	d := finto()
	d.a["2.0.0.127.dnsbl.dronebl.org"] = []string{"127.0.0.1"}
	d.a["3.0.0.127.dnsbl.dronebl.org"] = []string{"127.0.0.3"}
	if r := one(t, d, "dronebl"); r.State != Free {
		t.Errorf("%+v", r)
	}
	d.a[rev+"dnsbl.dronebl.org"] = []string{"127.0.0.8"}
	if r := one(t, d, "dronebl"); r.State != Listed {
		t.Errorf("%+v", r)
	}
}

func TestListe(t *testing.T) {
	d := finto()
	for _, r := range CheckLists(context.Background(), d, Lists, []netip.Addr{srv}, "posta.example.com") {
		if r.State != Free {
			t.Errorf("%s: %+v, attesa libera", r.List, r)
		}
	}
	d.a[rev+"bl.spamcop.net"] = []string{"127.0.0.2"}
	d.t[rev+"bl.spamcop.net"] = []string{"Blocked - see\nhttps://example.com"}
	if r := one(t, d, "spamcop"); r.State != Listed || r.Findings[0].Exit != ExitAuto || r.Findings[0].Reason != "Blocked - see https://example.com" {
		t.Errorf("%+v", r)
	}
	// Una sola domanda a Spamhaus può dire più cose.
	d.a[rev+"zen.spamhaus.org"] = []string{"127.0.0.2", "127.0.0.3", "127.0.0.4", "127.0.0.5", "127.0.0.10"}
	r := one(t, d, "spamhaus")
	ids := ""
	for _, f := range r.Findings {
		ids += f.ID + ":" + f.Exit + " "
	}
	if ids != "spamhaus-sbl:provider spamhaus-css:form spamhaus-xbl:form spamhaus-pbl:form " {
		t.Error(ids)
	}
	// Le liste di domini si interrogano con il dominio registrato, non con il sottodominio.
	d.a["example.com.dbl.spamhaus.org"] = []string{"127.0.1.4"}
	if r := one(t, d, "spamhaus-dbl"); r.State != Listed || !r.Findings[0].Domain {
		t.Errorf("%+v", r)
	}
}

// Un dominio può spedire da più server: si guardano tutti e le presenze non si confondono.
func TestPiuServer(t *testing.T) {
	d := finto()
	d.a["7.100.51.198.psbl.surriel.com"] = []string{"127.0.0.2"}
	d.a["example.com.multi.uribl.com"] = []string{"127.0.0.8"} // elenco rosso: non è spam certo
	n := 0
	for _, r := range CheckLists(context.Background(), d, Lists, []netip.Addr{srv, netip.MustParseAddr("198.51.100.7")}, "example.com") {
		if r.State == Listed {
			n++
			if f := r.Findings[0]; f.ID != "psbl@198.51.100.7" || f.IP != "198.51.100.7" || r.IP != f.IP {
				t.Errorf("%+v", r)
			}
		}
	}
	if n != 1 {
		t.Error("presenze:", n)
	}
}

// Nessuno di questi casi deve diventare «libera» o «in lista».
func TestRisposteNonSicure(t *testing.T) {
	for n, c := range map[string]struct {
		prep func(d *dnsFinto)
		id   string
		why  string
	}{
		"dns pubblico":      {func(d *dnsFinto) { d.a[rev+"zen.spamhaus.org"] = []string{"127.255.255.254"} }, "spamhaus", WhyRefused},
		"troppe domande":    {func(d *dnsFinto) { d.a[rev+"zen.spamhaus.org"] = []string{"127.255.255.255"} }, "spamhaus", WhyRefused},
		"surbl bloccata":    {func(d *dnsFinto) { d.a["example.com.multi.surbl.org"] = []string{"127.0.0.1"} }, "surbl", WhyRefused},
		"tempo scaduto":     {func(d *dnsFinto) { d.a[rev+"bl.spamcop.net"] = []string{"!"} }, "spamcop", WhySilent},
		"prova senza esito": {func(d *dnsFinto) { delete(d.a, "2.0.0.127.bl.spamcop.net") }, "spamcop", WhySilent},
		"rete che dirotta":  {func(d *dnsFinto) { d.a[rev+"bl.spamcop.net"] = []string{"198.51.100.1"} }, "spamcop", WhySilent},
		"lista che dice tutto": {func(d *dnsFinto) {
			d.a[rev+"psbl.surriel.com"] = []string{"127.0.0.2"}
			d.a["1.0.0.127.psbl.surriel.com"] = []string{"127.0.0.2"}
		}, "psbl", WhySilent},
		"codice sconosciuto": {func(d *dnsFinto) { d.a[rev+"zen.spamhaus.org"] = []string{"127.0.0.99"} }, "spamhaus", WhySilent},
	} {
		d := finto()
		c.prep(d)
		if r := one(t, d, c.id); r.State != Unknown || r.Why != c.why {
			t.Errorf("%s: %+v", n, r)
		}
	}
}

func TestCause(t *testing.T) {
	d := finto()
	chk := func(id, state, code string) {
		t.Helper()
		for _, c := range Causes(context.Background(), d, "example.com", srv, "") {
			if c.ID == id && (c.State != state || c.Code != code) {
				t.Errorf("%s: %+v, atteso %s %s", id, c, state, code)
			}
		}
	}
	chk("spf", Bad, "spf_none")
	chk("dkim", Warn, "dkim_guess")
	chk("dmarc", Bad, "dmarc_none")
	chk("ptr", Bad, "ptr_none")
	for rec, want := range map[string][2]string{
		"v=spf1 ip4:203.0.113.0/24 -all": {OK, "spf_ok"}, "v=spf1 ip4:198.51.100.1 -all": {Bad, "spf_out"}, "v=spf1 +all": {Bad, "spf_all"},
		"v=spf1 a:srv.example.com ~all": {OK, "spf_ok"}, "v=spf1 mx -all": {OK, "spf_ok"}, "v=spf1 include:p.example.net -all": {OK, "spf_ok"},
		"v=spf1 redirect=p.example.net": {OK, "spf_ok"}, "v=spf1 -ip4:203.0.113.25 ip4:203.0.113.0/24 -all": {Bad, "spf_out"},
		"v=spf1 include:loop.example.net -all": {Bad, "spf_many"}, "v=spf1 ipv4:203.0.113.25 -all": {Bad, "spf_wrong"}, "v=spf1 include:niente.example.net -all": {Bad, "spf_wrong"},
		"v=spf1 a:fermo.example.com -all": {Unknown, "dns"},
	} {
		d.a["srv.example.com"], d.a["fermo.example.com"] = []string{"203.0.113.25", "2001:db8::1"}, []string{"!"}
		d.m["example.com"] = []*net.MX{{Host: "srv.example.com."}}
		d.t["p.example.net"] = []string{"v=spf1 ip4:203.0.113.25 -all"}
		d.t["loop.example.net"] = []string{"v=spf1 include:loop.example.net -all"}
		d.t["example.com"] = []string{"altro=1", rec}
		t.Log(rec)
		chk("spf", want[0], want[1])
	}
	d.t["example.com"] = []string{"v=spf1 -all", "v=spf1 mx -all"}
	chk("spf", Bad, "spf_two")
	for rec, want := range map[string][2]string{"v=DMARC1; p=none": {Warn, "dmarc_watch"}, "v=DMARC1; p=reject": {OK, "dmarc_ok"}, "v=DMARC1; p=boh": {Bad, "dmarc_wrong"}, "!": {Unknown, "dns"}} {
		d.t["_dmarc.example.com"] = []string{rec}
		chk("dmarc", want[0], want[1])
	}
	d.a["srv.example.com"] = []string{"203.0.113.25"}
	chk("mx", OK, "mx_ok")
	d.m["example.com"] = []*net.MX{{Host: "."}}
	chk("mx", Bad, "mx_none")
	d.t["corta._domainkey.example.com"] = []string{"v=DKIM1; p=MFwwDQYJKoZIhvcNAQEBBQADSwAwSAJBAL5DTQ+EkuGc2HMhL7/7ySvwuFLiWYk4sQLg1yTGKxLK9e8XgRExMTKTvmfHwxnUvCPAYeKtcXsLfYp8qdJkVn8CAwEAAQ=="}
	if c := dkimCause(context.Background(), d, "example.com", "corta"); c.Code != "dkim_weak" {
		t.Error("chiave corta:", c)
	}
	d.t["mail._domainkey.example.com"] = []string{"v=DKIM1; k=rsa; p=TUlJQg=="}
	chk("dkim", OK, "dkim_ok")
	if c := dkimCause(context.Background(), d, "example.com", "nuovo"); c.Code != "dkim_none" {
		t.Error(c)
	}
	d.t["vuota._domainkey.example.com"] = []string{"v=DKIM1; p="}
	if c := dkimCause(context.Background(), d, "example.com", "vuota"); c.Code != "dkim_none" {
		t.Error("chiave revocata:", c)
	}
	d.p["203.0.113.25"] = []string{"altro.example.com."}
	chk("ptr", Bad, "ptr_other")
	d.p["203.0.113.25"] = []string{"srv.example.com."}
	chk("ptr", OK, "ptr_ok")
	// La regola DMARC del dominio principale vale per i sottodomini.
	d.t["_dmarc.example.com"] = []string{"v=DMARC1; p=reject; sp=none"}
	if c := dmarcCause(context.Background(), d, "posta.example.com"); c.Code != "dmarc_watch" {
		t.Error(c)
	}
}

func TestEmail(t *testing.T) {
	for in, want := range map[string]string{" Info <info@Example.com> ": "info@example.com", "a@città.example": "a@xn--citt-3na.example", "a@b": "", "a": "", "a@-b.com": "", "a@example.com; rm": ""} {
		got, _, err := SplitEmail(in)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}

func TestTrova(t *testing.T) {
	d, ctx := finto(), context.Background()
	d.a["posta.example.com"] = []string{"203.0.113.9"}
	d.p["203.0.113.25"] = []string{"srv.example.com."}
	d.t["example.com"] = []string{"v=spf1 ip4:203.0.113.25 ip4:10.0.0.1 ip4:198.51.100.0/24 a:posta.example.com include:_spf.provider.example -all"}
	f, err := FromDNS(ctx, d, "example.com")
	if err != nil || len(f.Servers) != 2 || f.Servers[0] != (Server{"203.0.113.25", "srv.example.com", "spf"}) || f.Servers[1].IP != "203.0.113.9" || len(f.Providers) != 1 {
		t.Errorf("%+v %v", f, err)
	}
	delete(d.t, "example.com")
	d.m["example.com"] = []*net.MX{{Host: "posta.example.com."}}
	if f, err = FromDNS(ctx, d, "example.com"); err != nil || len(f.Servers) != 1 || f.Servers[0].From != "mx" {
		t.Errorf("%+v %v", f, err)
	}
	d.t["example.com"] = []string{"!"}
	if _, err = FromDNS(ctx, d, "example.com"); err == nil {
		t.Error("senza rete deve dare errore")
	}

	h := "From: Info <info@example.com>\r\nSubject: x\r\n"
	rec := "Received: from inside.example.net (inside [10.1.1.1]) by a.example.net; x\r\nReceived: from srv.example.com (srv 198.51.100.200 [203.0.113.25])\r\n\tby mx.example.net with ESMTPS id 1.2.3.4; Wed\r\nReceived: from pc ([198.51.100.77]) by srv.example.com; x\r\n"
	for n, c := range map[string]struct {
		raw, ip string
		err     error
	}{
		"passaggi":  {rec + h + "\r\nciao", "203.0.113.25", nil},
		"spf":       {rec + "Received-SPF: pass (x: domain of info@example.com designates 203.0.113.26 as permitted sender) client-ip=203.0.113.26;\r\n" + h + "\r\n", "203.0.113.26", nil},
		"inviata":   {h + "\r\nciao", "", ErrNoHop},
		"altro":     {strings.Replace(rec+h, "info@example.com", "a@altro.example", 1) + "\r\n", "", ErrOther},
		"non email": {"PK\x03\x04 boh", "", ErrFormat},
		"vuoto":     {"", "", ErrFormat},
	} {
		f, err := FromMessage(ctx, d, []byte(c.raw), "example.com")
		if !errors.Is(err, c.err) || (c.ip != "") != (len(f.Servers) == 1) || c.ip != "" && f.Servers[0].IP != c.ip {
			t.Errorf("%s: %+v %v", n, f, err)
		}
	}
	f, _ = FromMessage(ctx, d, []byte("DKIM-Signature: v=1; a=rsa-sha256; d=provider.example; s=no;\r\nDKIM-Signature: v=1; d=example.com;\r\n s=Posta1; b=x\r\n"+rec+h+"\r\n"), "example.com")
	if f.Selector != "posta1" {
		t.Error("selettore:", f.Selector)
	}
}

func FuzzMessage(f *testing.F) {
	f.Add([]byte("From: a@example.com\r\nReceived: from x ([1.2.3.4]) by y\r\n\r\n"))
	f.Fuzz(func(t *testing.T, b []byte) { FromMessage(context.Background(), finto(), b, "example.com") })
}
