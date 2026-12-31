package posta

import (
	"context"
	"net"
	"strings"
	"testing"

	"wolmuti-blacklist-monitor/motore"
)

// dnsFinto: le prove non chiedono mai nulla alle liste vere.
type dnsFinto map[string]string

func (d dnsFinto) LookupHost(_ context.Context, n string) ([]string, error) {
	if v := d[strings.TrimSuffix(n, ".")]; v != "" {
		return []string{v}, nil
	}
	return nil, &net.DNSError{IsNotFound: true}
}
func (d dnsFinto) LookupTXT(context.Context, string) ([]string, error) {
	return nil, &net.DNSError{IsNotFound: true}
}
func (d dnsFinto) LookupAddr(context.Context, string) ([]string, error) {
	return nil, &net.DNSError{IsNotFound: true}
}
func (d dnsFinto) LookupMX(_ context.Context, n string) ([]*net.MX, error) {
	if v := d["mx "+strings.TrimSuffix(n, ".")]; v != "" {
		return []*net.MX{{Host: v + "."}}, nil
	}
	return nil, &net.DNSError{IsNotFound: true}
}

const (
	buona = "Authentication-Results: mx.example.net; spf=pass; dkim=pass header.d=example.com; dmarc=pass\r\n"
	falsa = "Authentication-Results: mx.example.net; spf=fail; dkim=none; dmarc=fail\r\n"
	testa = "To: Io <io@example.org>\r\nDate: Thu, 31 Dec 2026 10:00:00 +0100\r\n"
)

func TestGiudizi(t *testing.T) {
	d := dnsFinto{"2.0.0.127.bl.spamcop.net": "127.0.0.2", "9.113.0.203.bl.spamcop.net": "127.0.0.2", "test.dbl.nordspam.com": "127.0.0.2", "truffa.example.dbl.nordspam.com": "127.0.0.2"}
	for n, c := range map[string]struct{ raw, level, code string }{
		"normale":            {buona + testa + "From: Anna <anna@example.com>\r\nSubject: Domani\r\n\r\nCi vediamo alle 9? https://example.com/x", Clean, ""},
		"newsletter":         {buona + testa + "From: Negozio <news@example.com>\r\nList-Unsubscribe: <https://example.com/u>\r\nSubject: Saldi\r\nContent-Type: text/html\r\n\r\n<a href=\"https://clic.example.net/1\">www.example.com</a> hai vinto uno sconto", Clean, ""},
		"imitazione":         {falsa + testa + "From: Poste Italiane <a@example.com>\r\nSubject: Ultimo avviso\r\n\r\nPacco in giacenza", Spam, "brand"},
		"imitazione firmata": {buona + testa + "From: \"PayPal Service\" <a@example.com>\r\nSubject: x\r\n\r\nVerify your account", Doubt, "brand"},
		"nome vero":          {buona + testa + "From: Amazon <a@mail.amazon.it>\r\nSubject: x\r\n\r\nordine", Clean, ""},
		"nome comune":        {buona + testa + "From: Apple Martin <apple@example.com>\r\nSubject: x\r\n\r\nciao", Clean, ""},
		"gestore":            {"X-Spam-Flag: YES\r\n" + testa + "From: a@example.com\r\nSubject: x\r\n\r\nx", Spam, "provider"},
		"allegato":           {buona + testa + "From: a@example.com\r\nSubject: Fattura\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\n\r\nciao\r\n--B\r\nContent-Disposition: attachment; filename=\"fattura.pdf.exe\"\r\nContent-Transfer-Encoding: base64\r\n\r\nTVqQ", Spam, "file"},
		"server in lista":    {"Received: from x ([203.0.113.9]) by mx.example.net; x\r\n" + testa + "From: a@example.com\r\nSubject: x\r\n\r\nx", Doubt, "listed"},
		"link in lista":      {buona + testa + "From: a@example.com\r\nSubject: x\r\n\r\nvai su http://www.truffa.example/x", Spam, "domain"},
		"link finto":         {testa + "From: a@example.com\r\nSubject: x\r\nContent-Type: text/html\r\n\r\n<a href='http://altro.example/'>https://www.banca.example/login</a>", Doubt, "link"},
		"ricatto":            {testa + "From: a@example.com\r\nSubject: x\r\n\r\nHo registrato un video. Paga in bitcoin a bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq", Spam, "coin"},
		"elenco discussione": {falsa + "List-Id: <x.example.net>\r\n" + testa + "From: a@example.com\r\nSubject: x\r\n\r\nx", Clean, ""},
		"giudizio inventato": {"X: y\r\n" + buona + falsa + testa + "From: a@example.com\r\nSubject: x\r\n\r\nx", Clean, ""},
		"nascosti":           {testa + "From: a@example.com\r\nSubject: P\u200bre\u200bmio\r\n\r\nhai vinto, ritira il tuo premio", Spam, "hidden"},
		"scritto male":       {"From niente\r\nriga senza senso\r\n" + testa + "From: =?utf-8?Q?PayPal?= <<x@example.com\r\nSubject: =?utf-8?B?SGFpIHZpbnRv?=\r\n\r\n", Spam, "brand"},
	} {
		m, ok := Parse([]byte(c.raw))
		if !ok {
			t.Errorf("%s: non letta", n)
			continue
		}
		v := (&Checker{DNS: d, Lists: motore.Lists, Me: "io@example.org"}).Check(context.Background(), m)
		has := c.code == ""
		for _, r := range v.Reasons {
			has = has || r.Code == c.code
		}
		if v.Level != c.level || !has {
			t.Errorf("%s: %+v, atteso %s %s", n, v, c.level, c.code)
		}
	}
}

// Chi l'utente conosce non viene proposto da eliminare, salvo che il mittente sia falso o l'allegato pericoloso.
func TestConosciuti(t *testing.T) {
	c := &Checker{Known: map[string]bool{"a@example.com": true}, Safe: map[string]bool{"b@example.com": true}, Junk: map[string]bool{"cattivo.example": true}}
	for raw, want := range map[string]string{
		buona + "From: a@example.com\r\nSubject: hai vinto\r\n\r\nritira il tuo premio, clicca qui per confermare, agisci subito": Clean,
		falsa + "From: a@example.com\r\nSubject: hai vinto\r\n\r\nritira il tuo premio, clicca qui per confermare, agisci subito": Spam,
		buona + "From: a@example.com\r\nContent-Type: application/x; name=foto.scr\r\n\r\nx":                                      Doubt,
		falsa + "From: b@example.com\r\nSubject: hai vinto\r\n\r\nx":                                                              Clean,
		buona + "From: x@posta.cattivo.example\r\nSubject: ciao\r\n\r\nx":                                                         Doubt,
	} {
		m, _ := Parse([]byte(raw))
		if v := c.Check(context.Background(), m); v.Level != want {
			t.Errorf("%q: %+v, atteso %s", raw, v, want)
		}
	}
}

func TestServer(t *testing.T) {
	d := dnsFinto{"mx azienda.example": "mx.aruba.it", "mx altra.example": "srv7.hosting.example", "mx ms.example": "ms-example.mail.protection.outlook.com"}
	try := func(ok string) func(context.Context, string) bool {
		return func(_ context.Context, n string) bool { return n == ok }
	}
	for _, c := range []struct {
		dom, live, host, need string
		sure, found           bool
	}{
		{"gmail.com", "", "imap.gmail.com", NeedApp, true, true}, {"hotmail.it", "", "outlook.office365.com", NeedSite, true, true}, {"ms.example", "", "outlook.office365.com", NeedSite, true, true},
		{"azienda.example", "", "imaps.aruba.it", "", true, true}, {"altra.example", "mail.altra.example", "mail.altra.example", "", true, true},
		{"altra.example", "srv7.hosting.example", "srv7.hosting.example", "", false, true}, {"altra.example", "", "", "", false, false},
	} {
		h, ok := Find(context.Background(), d, c.dom, try(c.live))
		if ok != c.found || h.Name != c.host || h.Need != c.need || h.Sure != c.sure {
			t.Errorf("%+v: %+v %v", c, h, ok)
		}
	}
}

func FuzzMail(f *testing.F) {
	f.Add([]byte("From: a@example.com\r\nContent-Type: multipart/mixed; boundary=B\r\n\r\n--B\r\nContent-Type: text/html\r\n\r\n<a href=x>y</a>\r\n--B--"))
	f.Fuzz(func(t *testing.T, b []byte) {
		m, _ := Parse(b)
		(&Checker{Me: "io@example.org"}).Check(context.Background(), m)
	})
}
