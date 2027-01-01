package posta

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
)

// Mail è un messaggio già letto. Può mancare la fine: basta l'inizio.
type Mail struct {
	Header mail.Header
	Text   string // testo visibile, anche quello ricavato dall'HTML
	Links  []Link
	Files  []string
	Mails  []string // indirizzi nei collegamenti mailto:
}

type Link struct {
	Host string // dove porta davvero
	Text string // che cosa mostra
}

var decoder = &mime.WordDecoder{CharsetReader: func(cs string, r io.Reader) (io.Reader, error) {
	b, err := io.ReadAll(r)
	return strings.NewReader(toUTF8(b, cs)), err
}}
var parser = &mail.AddressParser{WordDecoder: decoder}

func toUTF8(b []byte, cs string) string {
	var m encoding.Encoding
	switch strings.ToLower(strings.TrimSpace(cs)) {
	case "iso-8859-1", "latin1", "windows-1252", "cp1252", "us-ascii", "ascii":
		m = charmap.Windows1252
	case "iso-8859-15":
		m = charmap.ISO8859_15
	case "iso-8859-2":
		m = charmap.ISO8859_2
	case "windows-1250":
		m = charmap.Windows1250
	case "windows-1251":
		m = charmap.Windows1251
	case "koi8-r":
		m = charmap.KOI8R
	}
	if m != nil && !(utf8.Valid(b) && m == charmap.Windows1252) {
		if o, err := m.NewDecoder().Bytes(b); err == nil {
			return string(o)
		}
	}
	return strings.ToValidUTF8(string(b), "\ufffd")
}

// Decode legge un'intestazione codificata, su una riga e senza caratteri di controllo.
func Decode(s string) string {
	if d, err := decoder.DecodeHeader(s); err == nil {
		s = d
	}
	return clean(strings.ToValidUTF8(s, "\ufffd"))
}

// clean toglie ciò che non si vede ma può confondere, come i segni che invertono il verso del testo.
func clean(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		if hidden(r) {
			return -1
		}
		return r
	}, s)), " ")
}

func hidden(r rune) bool {
	return r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2060 && r <= 0x2069 || r == 0xfeff || r == 0xad || r == 0x34f || r == 0x61c
}

// split separa intestazioni e corpo. Lo spam è spesso scritto male: una riga sbagliata non ferma la lettura.
func split(raw []byte) (mail.Header, []byte) {
	h := mail.Header{}
	raw = bytes.TrimLeft(raw, "\ufeff\r\n \t")
	key, val := "", ""
	put := func() {
		if key != "" {
			h[key] = append(h[key], strings.TrimSpace(val))
		}
		key = ""
	}
	for len(raw) > 0 {
		l, rest, _ := bytes.Cut(raw, []byte("\n"))
		raw = rest
		l = bytes.TrimRight(l, "\r")
		if len(l) == 0 {
			break
		}
		if l[0] == ' ' || l[0] == '\t' {
			val += " " + strings.TrimSpace(string(l))
			continue
		}
		k, v, ok := strings.Cut(string(l), ":")
		if !ok || strings.ContainsAny(k, " \t") {
			continue // compresa la riga «From » delle caselle salvate in un file unico
		}
		put()
		key, val = textproto.CanonicalMIMEHeaderKey(k), v
	}
	put()
	return h, raw
}

// Parse legge un messaggio. Restituisce falso se non ha la forma di un'email.
func Parse(raw []byte) (*Mail, bool) {
	h, body := split(raw)
	m := &Mail{Header: h}
	if h.Get("From") == "" && h.Get("Received") == "" || !bytes.ContainsRune(raw, '\n') {
		return m, false
	}
	m.part(textproto.MIMEHeader(h), body, 0)
	return m, true
}

func fileName(s string) string {
	if _, v, ok := strings.Cut(s, "''"); ok {
		if d, e := url.PathUnescape(v); e == nil {
			s = d
		}
	}
	s = Decode(s)
	return path.Base(strings.ReplaceAll(s, `\`, "/"))
}

func (m *Mail) part(h textproto.MIMEHeader, body []byte, deep int) {
	typ, pr, _ := mime.ParseMediaType(h.Get("Content-Type"))
	disp, dp, _ := mime.ParseMediaType(h.Get("Content-Disposition"))
	for _, n := range []string{dp["filename"], pr["name"]} {
		if n != "" {
			if len(m.Files) < 50 {
				m.Files = append(m.Files, fileName(n))
			}
			break
		}
	}
	switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
	case "base64":
		b := bytes.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' {
				return -1
			}
			return r
		}, body)
		o := make([]byte, base64.StdEncoding.DecodedLen(len(b)))
		n, _ := base64.StdEncoding.Decode(o, b) // il messaggio può essere tagliato: vale ciò che si è letto
		body = o[:n]
	case "quoted-printable":
		body, _ = io.ReadAll(quotedprintable.NewReader(bytes.NewReader(body)))
	}
	switch {
	case strings.HasPrefix(typ, "multipart/") && pr["boundary"] != "" && deep < 8:
		r := multipart.NewReader(bytes.NewReader(body), pr["boundary"])
		for i := 0; i < 100; i++ {
			p, err := r.NextRawPart()
			if err != nil {
				return
			}
			b, _ := io.ReadAll(p)
			m.part(p.Header, b, deep+1)
		}
	case typ == "message/rfc822" && deep < 8 && disp != "attachment":
		h, b := split(body)
		m.part(textproto.MIMEHeader(h), b, deep+1)
	case disp == "attachment":
	case typ == "text/html":
		m.html(toUTF8(body, pr["charset"]))
	case typ == "" || strings.HasPrefix(typ, "text/"):
		m.add(toUTF8(body, pr["charset"]))
	}
}

func (m *Mail) add(s string) {
	if len(m.Text) < 200<<10 {
		m.Text += s + "\n"
	}
	for _, x := range reURL.FindAllString(s, 200) {
		m.link(x, "")
	}
}

func (m *Mail) link(u, text string) {
	p, err := url.Parse(strings.TrimSpace(u))
	if err == nil && strings.EqualFold(p.Scheme, "mailto") && len(m.Mails) < 50 {
		m.Mails = append(m.Mails, p.Opaque)
		return
	}
	if err != nil || p.Scheme != "http" && p.Scheme != "https" || len(m.Links) >= 300 {
		return
	}
	if h := strings.ToLower(strings.TrimSuffix(p.Hostname(), ".")); h != "" {
		m.Links = append(m.Links, Link{h, clean(text)})
	}
}

func (m *Mail) html(s string) {
	z := html.NewTokenizer(strings.NewReader(s))
	var b, a strings.Builder
	href, skip := "", 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			if href != "" {
				m.link(href, a.String())
			}
			if len(m.Text) < 200<<10 {
				m.Text += b.String() + "\n"
			}
			return
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			switch t.Data {
			case "style", "script", "title":
				if t.Type == html.StartTagToken {
					skip++
				}
			case "a", "form", "area":
				for _, x := range t.Attr {
					if x.Key == "href" || x.Key == "action" {
						if t.Data == "a" {
							href = x.Val
							a.Reset()
						} else {
							m.link(x.Val, "")
						}
					}
				}
			case "br", "p", "div", "td", "tr", "li":
				b.WriteByte(' ')
			}
		case html.EndTagToken:
			switch t := z.Token(); t.Data {
			case "style", "script", "title":
				skip = max(0, skip-1)
			case "a":
				if href != "" {
					m.link(href, a.String())
				}
				href = ""
			}
		case html.TextToken:
			if skip == 0 {
				t := string(z.Text())
				t = html.UnescapeString(t)
				b.WriteString(t)
				if href != "" {
					a.WriteString(t)
				}
			}
		}
	}
}
