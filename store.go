package main

import (
	"bufio"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type Settings struct {
	Lang         string          `json:"lang"`
	Theme        string          `json:"theme"`
	Auto         bool            `json:"auto"`    // controllo ogni giorno
	CheckAt      string          `json:"checkAt"` // ora del controllo, HH:MM
	Notify       bool            `json:"notify"`
	Background   bool            `json:"background"`
	Autostart    bool            `json:"autostart"`
	InstallStats bool            `json:"installStats"`
	DailyStats   bool            `json:"dailyStats"`
	Lists        map[string]bool `json:"lists"` // solo le scelte dell'utente
}

type Config struct {
	Terms       int      `json:"terms"`
	AppVersion  string   `json:"appVersion"` // versione che ha scritto il file: quando cambia se ne fa una copia
	InstallID   string   `json:"installId"`
	SentVersion string   `json:"sentVersion"` // ultima versione per cui è partito il messaggio di installazione
	LastDaily   string   `json:"lastDaily"`
	Settings    Settings `json:"settings"`
	Boxes       []*Box   `json:"boxes"`

	Mail []*MailAccount `json:"mail"` // caselle collegate, senza password
	Safe []string       `json:"safe"` // mittenti di cui l'utente si fida
}

const defaultCheckAt = "09:00"

func defaultConfig() Config {
	return Config{Settings: Settings{Theme: "auto", Auto: true, CheckAt: defaultCheckAt, Notify: true, Background: true, InstallStats: true, Lists: map[string]bool{}}}
}

func newID(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

// writeAtomic evita file a metà se il computer si spegne durante il salvataggio.
func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadConfig(path string) (Config, error) {
	c := defaultConfig()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		// Il file rovinato si conserva, per poterlo recuperare.
		os.Rename(path, path+".rovinato-"+time.Now().Format("20060102-150405"))
		return defaultConfig(), err
	}
	if c.Settings.Lists == nil {
		c.Settings.Lists = map[string]bool{}
	}
	var boxes []*Box
	for _, b := range c.Boxes {
		if b == nil || b.ID == "" {
			continue
		}
		if b.Confirm == nil {
			b.Confirm = map[string]bool{}
		}
		if b.Requests == nil {
			b.Requests = map[string]Request{}
		}
		boxes = append(boxes, b)
	}
	c.Boxes = boxes
	c.Mail = slices.DeleteFunc(c.Mail, func(a *MailAccount) bool { return a == nil || a.Email == "" || a.Host == "" })
	return c, nil
}

// wipeData cancella tutto ciò che il programma ha creato, e solo quello.
func wipeData() {
	setAutostart(false)
	id := ""
	if c, err := loadConfig(configPath()); err == nil {
		if c.Settings.DailyStats {
			id = c.InstallID
		}
		for _, a := range c.Mail {
			keyStore.del(keyID(a.Email))
		}
	}
	if id != "" {
		forgetStats(id)
	}
	names := []string{"finestra", "aggiornamento", "eventi.jsonl", "eventi.jsonl.1", logName, logName + ".1", "istanza.json", "password.json"}
	old, _ := filepath.Glob(configPath() + "*")
	for _, p := range old {
		os.Remove(p)
	}
	for _, n := range names {
		for range 10 { // la finestra può tenere aperti i suoi file ancora per un momento
			if os.RemoveAll(filepath.Join(dataDir, n)) == nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	if !portable {
		os.Remove(dataDir) // riesce solo se è vuota
	}
}

/* ---------- registro tecnico del programma ---------- */

const logName = "wolmuti-blacklist-monitor.log"

var appLogMu sync.Mutex

func logf(format string, a ...any) {
	appLogMu.Lock()
	defer appLogMu.Unlock()
	if dataDir == "" {
		return
	}
	p := filepath.Join(dataDir, logName)
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), strings.ReplaceAll(fmt.Sprintf(format, a...), "\n", " | "))
}

func appLogTail(max int64) string {
	f, err := os.Open(filepath.Join(dataDir, logName))
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, _ := f.Stat(); st != nil && st.Size() > max {
		f.Seek(-max, io.SeekEnd)
	}
	b, _ := io.ReadAll(f)
	return strings.ToValidUTF8(string(b), "")
}

// csvSafe impedisce che un nome che inizia con = + - @ sia letto da Excel come formula.
func csvSafe(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ", ";", ",", `"`, "'").Replace(s)
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}

/* ---------- eventi ---------- */

type Event struct {
	T    int64  `json:"t"`
	Name string `json:"name"`
	Host string `json:"host"`
	Type string `json:"type"`
	Text string `json:"text"`
}

func eventsPath() string { return filepath.Join(dataDir, "eventi.jsonl") }

func appendEvent(e Event) {
	if st, err := os.Stat(eventsPath()); err == nil && st.Size() > 5<<20 {
		os.Rename(eventsPath(), eventsPath()+".1")
	}
	f, err := os.OpenFile(eventsPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		logf("eventi: %v", err)
		return
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	f.Write(append(b, '\n'))
}

func readEvents() []Event {
	var out []Event
	for _, p := range []string{eventsPath() + ".1", eventsPath()} {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var e Event
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.T > 0 {
				out = append(out, e)
			}
		}
		f.Close()
	}
	return out
}

func writeEventsCSV(w io.Writer) {
	io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	c.Comma, c.UseCRLF = ';', true
	c.Write(strings.Split(T("csv_events"), ";"))
	for _, e := range readEvents() {
		t := time.UnixMilli(e.T)
		c.Write([]string{t.Format("2006-01-02"), t.Format("15:04:05"), csvSafe(e.Name), csvSafe(e.Host), T("ev_" + e.Type), csvSafe(e.Text)})
	}
	c.Flush()
}

func configPath() string { return filepath.Join(dataDir, "impostazioni.json") }
