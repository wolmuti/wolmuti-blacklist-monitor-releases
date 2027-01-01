// Package posta legge una casella con IMAP e riconosce lo spam. Non conosce né la finestra né le lingue: restituisce codici.
// Legge senza segnare i messaggi come letti e non cancella mai per sempre: sposta soltanto.
package posta

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"wolmuti-blacklist-monitor/motore"
)

var (
	ErrLogin   = errors.New("login")   // indirizzo o password rifiutati
	ErrChanged = errors.New("changed") // la casella è stata ricreata: i numeri dei messaggi non valgono più
	ErrReply   = errors.New("reply")   // risposta non comprensibile
	ErrSecure  = errors.New("secure")  // il server non accetta la protezione chiesta
)

const (
	stepTime = 60 * time.Second
	maxLit   = 32 << 20 // un messaggio intero non si chiede mai: oltre è un errore del server
	batch    = 20
	headSize = 64 << 10 // di ogni messaggio basta l'inizio; i nomi degli allegati si chiedono a parte
)

// Client è un collegamento a un server IMAP. Si usa da una sola parte alla volta.
type Client struct {
	c    net.Conn
	r    *bufio.Reader
	tag  int
	caps map[string]bool
	val  uint32 // UIDVALIDITY della cartella aperta
}

// Dial apre il collegamento, sempre cifrato e con il certificato controllato. Con start la cifratura comincia dopo il
// saluto del server (STARTTLS): se il server non la offre ci si ferma, senza mandare nulla in chiaro.
func Dial(ctx context.Context, addr string, start bool, conf *tls.Config) (*Client, error) {
	c, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { c.Close() })
	c.SetDeadline(time.Now().Add(20 * time.Second))
	if start {
		if err = startTLS(c); err != nil {
			c.Close()
			return nil, err
		}
	}
	s := tls.Client(c, conf)
	if err = s.HandshakeContext(ctx); err != nil {
		c.Close()
		if errors.As(err, new(tls.RecordHeaderError)) {
			err = ErrSecure
		}
		return nil, err
	}
	x := &Client{c: s, r: bufio.NewReaderSize(s, 64<<10)}
	if start { // il saluto è già arrivato
		return x, nil
	}
	l, err := x.line()
	if err != nil || !strings.HasPrefix(l, "* OK") {
		c.Close()
		if err == nil {
			err = ErrReply
		}
		return nil, err
	}
	return x, nil
}

// startTLS chiede di cifrare un collegamento appena aperto. Ciò che arriva in chiaro oltre alla risposta attesa è un errore:
// potrebbe averlo aggiunto qualcuno in mezzo.
func startTLS(c net.Conn) error {
	x := &Client{c: c, r: bufio.NewReaderSize(c, 4<<10)}
	l, err := x.line()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(l, "* OK") {
		return ErrSecure
	}
	if _, err = io.WriteString(c, "s STARTTLS\r\n"); err != nil {
		return err
	}
	for range 20 {
		if l, err = x.line(); err != nil {
			return err
		}
		if strings.HasPrefix(l, "* ") {
			continue
		}
		if s, ok := strings.CutPrefix(l, "s "); ok && x.r.Buffered() == 0 {
			if _, ok = cutFold(s, "OK"); ok {
				return nil
			}
		}
		break
	}
	return ErrSecure
}

func (x *Client) Close() {
	x.c.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(x.c, "z LOGOUT\r\n")
	x.c.Close()
}

func (x *Client) line() (string, error) {
	var b []byte
	for {
		p, err := x.r.ReadSlice('\n')
		b = append(b, p...)
		if err == nil {
			return strings.TrimRight(string(b), "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) || len(b) > 1<<20 {
			return "", err
		}
	}
}

// NoErr è il rifiuto di un comando da parte del server.
type NoErr struct{ Text string }

func (e *NoErr) Error() string { return "imap: " + e.Text }

// quote scrive un testo fra virgolette. Ritorni a capo e caratteri non ASCII non sono ammessi.
func quote(s string) (string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] < 32 || s[i] > 126 {
			return "", false
		}
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`, true
}

// cmd manda un comando e legge le risposte: each riceve quelle con dati, il ritorno è il testo finale.
func (x *Client) cmd(line string, each func(v []any)) (string, error) {
	x.tag++
	t := "a" + strconv.Itoa(x.tag)
	x.c.SetDeadline(time.Now().Add(stepTime))
	if _, err := io.WriteString(x.c, t+" "+line+"\r\n"); err != nil {
		return "", err
	}
	codes := ""
	for {
		x.c.SetDeadline(time.Now().Add(stepTime))
		p, err := x.r.Peek(2)
		if err != nil {
			return "", err
		}
		if string(p) != "* " {
			l, err := x.line()
			if err != nil {
				return "", err
			}
			if strings.HasPrefix(l, "+") {
				return "", ErrReply
			}
			l, ok := strings.CutPrefix(l, t+" ")
			if !ok {
				return "", ErrReply
			}
			if s, y := cutFold(l, "OK"); y {
				return codes + s, nil
			}
			return "", &NoErr{l}
		}
		x.r.Discard(2)
		// Le risposte di stato sono testo libero: non hanno la forma di un elenco.
		if p, _ = x.r.Peek(4); slices.Contains([]string{"OK ", "NO ", "BAD", "BYE", "PRE"}, strings.ToUpper(string(p[:min(3, len(p))]))) {
			l, err := x.line()
			if err != nil {
				return "", err
			}
			codes += l + "\n"
			continue
		}
		v, err := x.values('\n', 0)
		if err != nil {
			return "", err
		}
		if len(v) > 0 && strings.EqualFold(str(v[0]), "CAPABILITY") {
			x.setCaps(v[1:])
		}
		if each != nil {
			each(v)
		}
	}
}

func cutFold(s, p string) (string, bool) {
	if len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
		return s[len(p):], true
	}
	return s, false
}

func str(v any) string { s, _ := v.(string); return s }

// values legge una lista fino alla parentesi chiusa o alla fine della riga. NIL diventa nil.
func (x *Client) values(end byte, deep int) ([]any, error) {
	if deep > 60 {
		return nil, ErrReply
	}
	out := []any{}
	for {
		b, err := x.r.ReadByte()
		if err != nil {
			return nil, err
		}
		if len(out) > 1<<16 {
			return nil, ErrReply
		}
		switch b {
		case end:
			return out, nil
		case ' ', '\r':
		case '\n', ')':
			return nil, ErrReply
		case '(':
			v, err := x.values(')', deep+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		case '"':
			var s []byte
			for {
				c, err := x.r.ReadByte()
				if err != nil {
					return nil, err
				}
				if c == '"' {
					break
				}
				if c == '\\' {
					if c, err = x.r.ReadByte(); err != nil {
						return nil, err
					}
				}
				if s = append(s, c); len(s) > 1<<20 {
					return nil, ErrReply
				}
			}
			out = append(out, string(s))
		case '{':
			l, err := x.line()
			if err != nil {
				return nil, err
			}
			n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(l, "}"), "+"))
			if err != nil || n < 0 || n > maxLit {
				return nil, ErrReply
			}
			s := make([]byte, n)
			if _, err = io.ReadFull(x.r, s); err != nil {
				return nil, err
			}
			out = append(out, string(s))
		default:
			s, in := []byte{b}, b == '['
			for {
				p, err := x.r.Peek(1)
				if err != nil {
					return nil, err
				}
				if c := p[0]; c == '\r' || c == '\n' || !in && (c == ' ' || c == ')' || c == '(') {
					break
				} else if c == '[' {
					in = true
				} else if c == ']' {
					in = false
				}
				if s = append(s, p[0]); len(s) > 1<<16 {
					return nil, ErrReply
				}
				x.r.Discard(1)
			}
			if strings.EqualFold(string(s), "NIL") {
				out = append(out, nil)
			} else {
				out = append(out, string(s))
			}
		}
	}
}

func (x *Client) setCaps(v []any) {
	x.caps = map[string]bool{}
	for _, s := range v {
		x.caps[strings.ToUpper(str(s))] = true
	}
}

// Login entra con indirizzo e password. La password non compare mai negli errori.
func (x *Client) Login(user, pass string) error {
	if _, err := x.cmd("CAPABILITY", nil); err != nil {
		return err
	}
	var err error
	u, ok1 := quote(user)
	p, ok2 := quote(pass)
	if ok1 && ok2 && !x.caps["LOGINDISABLED"] {
		_, err = x.cmd("LOGIN "+u+" "+p, nil)
	} else {
		x.tag++
		t := "a" + strconv.Itoa(x.tag)
		x.c.SetDeadline(time.Now().Add(stepTime))
		fmt.Fprintf(x.c, "%s AUTHENTICATE PLAIN\r\n", t)
		var l string
		if l, err = x.line(); err == nil && strings.HasPrefix(l, "+") {
			fmt.Fprintf(x.c, "%s\r\n", base64.StdEncoding.EncodeToString([]byte("\x00"+user+"\x00"+pass)))
			for l, err = x.line(); err == nil && strings.HasPrefix(l, "*"); l, err = x.line() {
			}
		}
		if _, ok := cutFold(l, t+" OK"); err == nil && !ok {
			err = &NoErr{"AUTHENTICATE"}
		}
	}
	var no *NoErr
	if errors.As(err, &no) {
		if strings.Contains(strings.ToUpper(no.Text), "[UNAVAILABLE]") {
			return err
		}
		return ErrLogin
	}
	if err != nil {
		return err
	}
	_, err = x.cmd("CAPABILITY", nil) // dopo l'accesso il server può offrire di più
	return err
}

// LoginToken entra con un permesso dato dal provider (SASL XOAUTH2). Il permesso non compare mai negli errori.
func (x *Client) LoginToken(user, token string) error {
	if strings.ContainsAny(user+token, "\x01\r\n") || user == "" || token == "" {
		return ErrLogin
	}
	x.tag++
	t := "a" + strconv.Itoa(x.tag)
	x.c.SetDeadline(time.Now().Add(stepTime))
	fmt.Fprintf(x.c, "%s AUTHENTICATE XOAUTH2 %s\r\n", t, base64.StdEncoding.EncodeToString([]byte("user="+user+"\x01auth=Bearer "+token+"\x01\x01")))
	for {
		l, err := x.line()
		switch {
		case err != nil:
			return err
		case strings.HasPrefix(l, "+"): // il motivo del rifiuto: si risponde vuoto e arriva il NO
			fmt.Fprint(x.c, "\r\n")
			continue
		case strings.HasPrefix(l, "*"):
			continue
		}
		if _, ok := cutFold(l, t+" OK"); ok {
			_, err = x.cmd("CAPABILITY", nil)
			return err
		}
		if strings.Contains(strings.ToUpper(l), "[UNAVAILABLE]") {
			return &NoErr{"AUTHENTICATE"}
		}
		return ErrLogin
	}
}

// Folders sono le cartelle che servono; vuote se non si trovano.
type Folders struct {
	Trash, Junk, Sent string
	All               []Folder // dove si può cercare: posta in arrivo, spam e le cartelle dell'utente
}

// Folder è una cartella della casella.
type Folder struct {
	ID   string `json:"id"`   // nome come lo scrive il server
	Name string `json:"name"` // nome da mostrare
	Kind string `json:"kind"` // inbox, junk o vuoto
}

const maxFolders = 300

// clearName traduce i nomi delle cartelle: le lettere non inglesi arrivano in una forma propria di IMAP (RFC 3501, 5.1.3).
func clearName(s string) string {
	var out strings.Builder
	for {
		a, b, ok := strings.Cut(s, "&")
		out.WriteString(a)
		if !ok {
			return out.String()
		}
		c, rest, ok := strings.Cut(b, "-")
		if !ok {
			return out.String() + "&" + b
		}
		if c == "" {
			out.WriteByte('&')
		} else if d, err := base64.RawStdEncoding.DecodeString(strings.ReplaceAll(c, ",", "/")); err == nil {
			u := make([]uint16, len(d)/2)
			for i := range u {
				u[i] = uint16(d[2*i])<<8 | uint16(d[2*i+1])
			}
			out.WriteString(string(utf16.Decode(u)))
		}
		s = rest
	}
}

var folderNames = map[string][]string{
	"trash": {"trash", "deleted", "deleted items", "deleted messages", "cestino", "posta eliminata", "elementi eliminati", "eliminati", "corbeille", "&awk-l&aok-ments supprim&aok-s", "lixo", "itens eliminados", "papelera", "elementos eliminados", "bin"},
	"junk":  {"junk", "spam", "junk email", "junk e-mail", "bulk mail", "posta indesiderata", "courrier ind&aok-sirable", "ind&aok-sirables", "correo no deseado", "lixo eletr&apm-nico"},
	"sent":  {"sent", "sent items", "sent messages", "sent mail", "posta inviata", "inviata", "inviati", "envoy&aok-s", "&awk-l&aok-ments envoy&aok-s", "enviados", "itens enviados", "elementos enviados"},
}

// Folders cerca cestino, spam e posta inviata: prima dai segni messi dal server, poi dai nomi più comuni.
func (x *Client) Folders() (Folders, error) {
	q := `LIST "" "*"`
	if x.caps["SPECIAL-USE"] && x.caps["LIST-EXTENDED"] {
		q += " RETURN (SPECIAL-USE)"
	}
	f, byName, prefix := map[string]string{}, map[string]string{}, ""
	var all []Folder
	skip := map[string]bool{}
	_, err := x.cmd(q, func(v []any) {
		if len(v) < 4 || !strings.EqualFold(str(v[0]), "LIST") {
			return
		}
		attr, _ := v[1].([]any)
		n, sep := str(v[3]), str(v[2])
		leaf := n
		if sep != "" {
			leaf = n[strings.LastIndex(n, sep)+1:]
			if strings.HasPrefix(strings.ToUpper(n), "INBOX"+sep) {
				prefix = n[:6]
			}
		}
		for _, a := range attr {
			switch strings.ToLower(str(a)) {
			case `\noselect`, `\nonexistent`:
				return
			case `\trash`:
				f["trash"] = n
			case `\junk`:
				f["junk"] = n
			case `\sent`:
				f["sent"] = n
			case `\drafts`:
				skip[n] = true
			}
		}
		if n == "[Gmail]" || n == "[Google Mail]" { // contiene le altre: non si può aprire, anche se non sempre è segnata così
			return
		}
		if _, ok := quote(n); ok && len(all) < maxFolders {
			name := strings.TrimPrefix(n, prefix)
			for _, p := range []string{"[Gmail]/", "[Google Mail]/"} {
				name = strings.TrimPrefix(name, p)
			}
			g := Folder{ID: n, Name: clearName(strings.ReplaceAll(name, cmp.Or(sep, "/"), " / "))}
			if strings.EqualFold(n, "INBOX") {
				g = Folder{"INBOX", "INBOX", "inbox"}
			}
			all = append(all, g)
		}
		for k, l := range folderNames {
			if byName[k] == "" && slices.Contains(l, strings.ToLower(leaf)) {
				byName[k] = n
			}
		}
	})
	for k, n := range byName {
		if f[k] == "" {
			f[k] = n
		}
	}
	if err == nil && f["trash"] == "" { // senza cestino se ne crea uno: mai cancellare e basta
		n, _ := quote(prefix + "Trash")
		if _, err = x.cmd("CREATE "+n, nil); err == nil {
			f["trash"] = prefix + "Trash"
			x.cmd("SUBSCRIBE "+n, nil)
		}
	}
	// Nel cestino, nella posta inviata e nelle bozze non c'è nulla da cercare.
	all = slices.DeleteFunc(all, func(g Folder) bool { return skip[g.ID] || g.ID == f["trash"] || g.ID == f["sent"] })
	for i := range all {
		if all[i].ID == f["junk"] {
			all[i].Kind = "junk"
		}
	}
	rank := map[string]int{"inbox": 0, "junk": 1, "": 2}
	slices.SortStableFunc(all, func(a, b Folder) int {
		return cmp.Or(rank[a.Kind]-rank[b.Kind], strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return Folders{f["trash"], f["junk"], f["sent"], all}, err
}

// Open apre una cartella. Con valid diverso da zero controlla che i numeri dei messaggi siano ancora gli stessi.
func (x *Client) Open(name string, write bool, valid uint32) (uint32, error) {
	n, ok := quote(name)
	if !ok {
		return 0, ErrReply
	}
	c := "EXAMINE "
	if write {
		c = "SELECT "
	}
	t, err := x.cmd(c+n, nil)
	if err != nil {
		return 0, err
	}
	x.val = uint32(codeNum(t, "[UIDVALIDITY "))
	if x.val == 0 || valid != 0 && valid != x.val {
		return x.val, ErrChanged
	}
	return x.val, nil
}

func codeNum(t, k string) uint64 {
	i := strings.Index(strings.ToUpper(t), k)
	if i < 0 {
		return 0
	}
	t = t[i+len(k):]
	if j := strings.IndexAny(t, "] \r\n"); j >= 0 {
		t = t[:j]
	}
	n, _ := strconv.ParseUint(t, 10, 32)
	return n
}

// Recent restituisce i numeri dei messaggi arrivati da una data, dal più nuovo, al massimo top.
func (x *Client) Recent(since time.Time, top int) ([]uint32, error) {
	var out []uint32
	_, err := x.cmd("UID SEARCH UNDELETED SINCE "+since.Format("2-Jan-2006"), func(v []any) {
		if len(v) > 0 && strings.EqualFold(str(v[0]), "SEARCH") {
			for _, s := range v[1:] {
				if n, e := strconv.ParseUint(str(s), 10, 32); e == nil && n > 0 {
					out = append(out, uint32(n))
				}
			}
		}
	})
	slices.Sort(out)
	slices.Reverse(out)
	return out[:min(top, len(out))], err
}

// Raw è l'inizio di un messaggio, come lo dà il server.
type Raw struct {
	UID   uint32
	At    time.Time
	Data  []byte
	Files []string
}

func set(uids []uint32) string {
	s := make([]string, len(uids))
	for i, u := range uids {
		s[i] = strconv.FormatUint(uint64(u), 10)
	}
	return strings.Join(s, ",")
}

// fetch chiede a gruppi e consegna una riga per messaggio, come coppie nome-valore.
func (x *Client) fetch(uids []uint32, what string, each func(uid uint32, m map[string]any)) error {
	for part := range slices.Chunk(uids, batch) {
		if _, err := x.cmd("UID FETCH "+set(part)+" (UID "+what+")", func(v []any) {
			if len(v) < 3 || !strings.EqualFold(str(v[1]), "FETCH") {
				return
			}
			l, _ := v[2].([]any)
			m := map[string]any{}
			for i := 0; i+1 < len(l); i += 2 {
				k, _, _ := strings.Cut(strings.ToUpper(str(l[i])), "[")
				m[k] = l[i+1]
			}
			if n, e := strconv.ParseUint(str(m["UID"]), 10, 32); e == nil && slices.Contains(part, uint32(n)) {
				each(uint32(n), m)
			}
		}); err != nil {
			return err
		}
	}
	return nil
}

// Read legge l'inizio dei messaggi senza segnarli come letti.
func (x *Client) Read(uids []uint32, each func(Raw)) error {
	return x.fetch(uids, fmt.Sprintf("INTERNALDATE BODYSTRUCTURE BODY.PEEK[]<0.%d>", headSize), func(uid uint32, m map[string]any) {
		if m["BODY"] == nil {
			return // solo un cambio di stato, non il messaggio
		}
		at, _ := time.Parse("_2-Jan-2006 15:04:05 -0700", strings.TrimSpace(str(m["INTERNALDATE"])))
		r := Raw{UID: uid, At: at, Data: []byte(str(m["BODY"]))}
		names(m["BODYSTRUCTURE"], &r.Files)
		each(r)
	})
}

// names raccoglie i nomi dei file dalla struttura del messaggio.
func names(v any, out *[]string) {
	l, _ := v.([]any)
	for i, x := range l {
		if k := strings.ToLower(str(x)); i+1 < len(l) && (k == "name" || k == "filename" || k == "name*" || k == "filename*") {
			if n := fileName(str(l[i+1])); n != "" && !slices.Contains(*out, n) && len(*out) < 50 {
				*out = append(*out, n)
			}
		}
		names(x, out)
	}
}

// Known restituisce gli indirizzi a cui l'utente ha scritto: chi è qui non è uno sconosciuto.
func (x *Client) Known(sent string, since time.Time, top int, out map[string]bool) error {
	if sent == "" {
		return nil
	}
	if _, err := x.Open(sent, false, 0); err != nil {
		return err
	}
	u, err := x.Recent(since, top)
	if err != nil {
		return err
	}
	return x.fetch(u, "BODY.PEEK[HEADER.FIELDS (TO CC)]", func(_ uint32, m map[string]any) {
		h, _ := split([]byte(str(m["BODY"])))
		for _, a := range append(addresses(h, "To"), addresses(h, "Cc")...) {
			out[strings.ToLower(a.Address)] = true
		}
	})
}

// Junked restituisce mittenti e domini dei messaggi che il gestore o l'utente hanno già messo nello spam.
func (x *Client) Junked(junk string, since time.Time, top int, out map[string]bool) error {
	if junk == "" {
		return nil
	}
	if _, err := x.Open(junk, false, 0); err != nil {
		return err
	}
	u, err := x.Recent(since, top)
	if err != nil {
		return err
	}
	return x.fetch(u, "BODY.PEEK[HEADER.FIELDS (FROM)]", func(_ uint32, m map[string]any) {
		h, _ := split([]byte(str(m["BODY"])))
		for _, a := range addresses(h, "From") {
			if _, d, err := motore.SplitEmail(a.Address); err == nil {
				out[strings.ToLower(a.Address)] = true
				out[motore.BaseDomain(d)] = true
			}
		}
	})
}

// From consegna il mittente di ogni messaggio della cartella aperta.
func (x *Client) From(uids []uint32, each func(uid uint32, from string)) error {
	return x.fetch(uids, "BODY.PEEK[HEADER.FIELDS (FROM)]", func(uid uint32, m map[string]any) {
		h, _ := split([]byte(str(m["BODY"])))
		for _, a := range addresses(h, "From") {
			each(uid, strings.ToLower(a.Address))
			break
		}
	})
}

func addresses(h mail.Header, k string) (out []*mail.Address) {
	for _, s := range h[k] {
		if l, err := parser.ParseList(s); err == nil {
			out = append(out, l...)
		}
	}
	return
}

// Moved dice dove sono finiti i messaggi spostati, per poterli rimettere a posto. UIDs è vuoto se il server non lo dice.
type Moved struct {
	Folder string
	Valid  uint32
	UIDs   []uint32
}

// Move sposta i messaggi della cartella aperta. Restituisce done=false se il server li ha solo copiati e segnati come eliminati.
func (x *Client) Move(uids []uint32, to string) (Moved, bool, error) {
	mv := Moved{Folder: to}
	n, ok := quote(to)
	if !ok || len(uids) == 0 {
		return mv, false, ErrReply
	}
	done := true
	for part := range slices.Chunk(uids, 200) {
		s := set(part)
		c := "UID COPY "
		if x.caps["MOVE"] {
			c = "UID MOVE "
		}
		t, err := x.cmd(c+s+" "+n, nil)
		if err != nil {
			return mv, false, err
		}
		if i := strings.Index(strings.ToUpper(t), "[COPYUID "); i >= 0 {
			if f := strings.Fields(strings.SplitN(t[i+9:], "]", 2)[0]); len(f) == 3 {
				v, _ := strconv.ParseUint(f[0], 10, 32)
				mv.Valid = uint32(v)
				mv.UIDs = append(mv.UIDs, ranges(f[2])...)
			}
		}
		if !x.caps["MOVE"] {
			if _, err = x.cmd("UID STORE "+s+` +FLAGS.SILENT (\Deleted)`, nil); err != nil {
				return mv, false, err
			}
			// Un EXPUNGE semplice toglierebbe anche messaggi che non abbiamo scelto noi.
			if x.caps["UIDPLUS"] {
				_, err = x.cmd("UID EXPUNGE "+s, nil)
			}
			if done = x.caps["UIDPLUS"]; err != nil {
				return mv, false, err
			}
		}
	}
	return mv, done, nil
}

// ranges: «3:5,9» diventa 3 4 5 9.
func ranges(s string) (out []uint32) {
	for _, p := range strings.Split(s, ",") {
		a, b, ok := strings.Cut(p, ":")
		x, e1 := strconv.ParseUint(a, 10, 32)
		y := x
		var e2 error
		if ok {
			y, e2 = strconv.ParseUint(b, 10, 32)
		}
		if x > y {
			x, y = y, x
		}
		if e1 != nil || e2 != nil || y-x > 10000 {
			return nil
		}
		for ; x <= y; x++ {
			out = append(out, uint32(x))
		}
	}
	return
}
