package posta

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// outs: server di spedizione dei gestori che non seguono la regola «imap.» diventa «smtp.».
// Verificati il 01/01/2027 su Thunderbird ISPDB. Vuoto: da qui non si può spedire.
var outs = map[string]string{
	"outlook.office365.com": "", "imaps.tin.it": "", // Microsoft vuole un permesso in più, Tin non è nell'elenco
	"imapmail.libero.it": "smtp.libero.it", "in.virgilio.it": "out.virgilio.it", "in.alice.it": "out.alice.it", "in.email.it": "out.email.it",
	"imap.gmx.com": "mail.gmx.com", "imap.gmx.net": "mail.gmx.net", "secureimap.t-online.de": "securesmtp.t-online.de",
	"imap.uol.com.br": "smtps.uol.com.br", "imap.bol.com.br": "smtps.bol.com.br", "imap.one.com": "send.one.com",
	"imaps.pec.aruba.it": "smtps.pec.aruba.it", "imaps.aruba.it": "smtps.aruba.it",
}

// Outgoing dice da quale server si spedisce, sempre dello stesso dominio di quello della posta in arrivo.
func Outgoing(host string) string {
	if o, ok := outs[host]; ok {
		return o
	}
	for _, p := range []string{"imap.", "imaps.", "imap-", "imap4."} {
		if r, ok := strings.CutPrefix(host, p); ok {
			return "smtp" + p[len(p)-1:] + r
		}
	}
	return host
}

type xoauth struct{ user, token string }

func (a xoauth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, ErrSecure
	}
	return "XOAUTH2", []byte("user=" + a.user + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

// Next: il server spiega il rifiuto e aspetta una riga vuota.
func (a xoauth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return []byte{}, nil
	}
	return nil, nil
}

type login struct{ user, pass string }

func (a login) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, ErrSecure
	}
	for _, m := range s.Auth {
		if strings.EqualFold(m, "PLAIN") {
			return "PLAIN", []byte("\x00" + a.user + "\x00" + a.pass), nil
		}
	}
	return "LOGIN", nil, nil
}

func (a login) Next(q []byte, more bool) ([]byte, error) {
	switch p := strings.ToLower(string(q)); {
	case !more:
		return nil, nil
	case strings.HasPrefix(p, "user"):
		return []byte(a.user), nil
	case strings.HasPrefix(p, "pass"):
		return []byte(a.pass), nil
	}
	return nil, ErrLogin
}

// Letter è un messaggio di solo testo a un solo destinatario.
type Letter struct{ From, To, Subject, Text string }

func (l Letter) bytes(now time.Time) ([]byte, error) {
	if strings.ContainsAny(l.From+l.To, "\r\n<> ,;\"") || l.From == "" || l.To == "" {
		return nil, ErrReply
	}
	_, dom, _ := strings.Cut(l.From, "@")
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: <%s>\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n",
		l.From, l.To, mime.QEncoding.Encode("utf-8", clean(l.Subject)), now.Format(time.RFC1123Z), strings.ToLower(rand.Text()), dom)
	t := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(strings.ReplaceAll(l.Text, "\r\n", "\n"), "\n", "\r\n")))
	for len(t) > 76 {
		b.WriteString(t[:76] + "\r\n")
		t = t[76:]
	}
	b.WriteString(t + "\r\n")
	return b.Bytes(), nil
}

// Send spedisce dalla casella dell'utente, sempre con un collegamento cifrato e con il certificato controllato.
// Con token entra con il permesso del provider, altrimenti con la password.
func Send(ctx context.Context, host string, ports []int, conf *tls.Config, user, pass, token string, l Letter) error {
	msg, err := l.bytes(time.Now())
	if err != nil {
		return err
	}
	for _, p := range ports {
		var c net.Conn
		if c, err = (&net.Dialer{Timeout: 12 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(host, fmt.Sprint(p))); err != nil {
			continue // alcuni gestori aprono una sola delle due porte
		}
		c.SetDeadline(time.Now().Add(stepTime))
		err = deliver(ctx, c, p != 587, conf, user, pass, token, l, msg)
		c.Close()
		break
	}
	return err
}

func deliver(ctx context.Context, c net.Conn, direct bool, conf *tls.Config, user, pass, token string, l Letter, msg []byte) error {
	if direct {
		s := tls.Client(c, conf)
		if err := s.HandshakeContext(ctx); err != nil {
			return err
		}
		c = s
	}
	x, err := smtp.NewClient(c, conf.ServerName)
	if err != nil {
		return err
	}
	if !direct {
		if ok, _ := x.Extension("STARTTLS"); !ok {
			return ErrSecure
		}
		if err = x.StartTLS(conf); err != nil {
			return err
		}
	}
	var a smtp.Auth = login{user, pass}
	if token != "" {
		a = xoauth{user, token}
	}
	if err = x.Auth(a); err != nil {
		var te *textproto.Error
		if errors.As(err, &te) && te.Code/100 == 5 {
			return ErrLogin
		}
		return err
	}
	if err = cmp.Or(x.Mail(l.From), x.Rcpt(l.To)); err != nil {
		return &NoErr{err.Error()}
	}
	w, err := x.Data()
	if err != nil {
		return &NoErr{err.Error()}
	}
	if _, err = w.Write(msg); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return &NoErr{err.Error()}
	}
	x.Quit() // il messaggio è già accettato: un errore qui non conta
	return nil
}
