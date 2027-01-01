package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

const appID = "wolmuti-blacklist-monitor"
const appName = "Wolmuti Blacklist Monitor"

// siteURL è il sito wolmuti; nelle prove si cambia in compilazione con -ldflags "-X main.siteURL=...".
var siteURL = "https://wolmuti.com"

func pageURL() string {
	l := curLang()
	if l == "it" {
		return siteURL + "/it/wolmuti-blacklist-monitor/"
	}
	return siteURL + "/" + l + "/wolmuti-blacklist-monitor-" + l + "/"
}

func apiURL(p string) string { return siteURL + "/wp-json/wolmuti/v1" + p }

// agent è il nome con cui il programma si presenta. Quello generico di Go è rifiutato da wolmuti.com (HTTP 403): per
// questo le versioni fino alla 0.3.0-beta.1 non riuscivano ad aggiornarsi.
func agent() string { return "WolmutiBlacklistMonitor/" + version }

type named struct{ http.RoundTripper }

func (n named) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get("User-Agent") == "" {
		r = r.Clone(r.Context())
		r.Header.Set("User-Agent", agent())
	}
	return n.RoundTripper.RoundTrip(r)
}

var httpc = &http.Client{Timeout: 20 * time.Second, Transport: named{http.DefaultTransport}}

func osName() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}

func arch() string {
	return map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
}

func postJSON(p string, v any) error {
	b, _ := json.Marshal(v)
	req, err := http.NewRequest("POST", apiURL(p), bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	r, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return nil
}

/* ---------- segnalazioni ---------- */

type Feedback struct {
	Tipo      string `json:"tipo"`
	Nome      string `json:"nome"`
	Email     string `json:"email"`
	Messaggio string `json:"messaggio"`
	Log       bool   `json:"log"`
}

func buildReport(f Feedback) (subject, text string) {
	subject = fmt.Sprintf("[Wolmuti Blacklist Monitor %s BETA] %s", version, f.Tipo)
	text = fmt.Sprintf("Tipo: %s\nNome: %s\nEmail di risposta: %s\nVersione: %s (beta)\nSistema: %s %s\nLingua: %s\n\n%s\n", f.Tipo, f.Nome, f.Email, version, osName(), arch(), curLang(), strings.TrimSpace(f.Messaggio))
	if f.Log {
		if l := appLogTail(60 << 10); l != "" {
			text += "\n----- LOG -----\n" + l
		}
	}
	return
}

func sendFeedback(f Feedback) error {
	if len([]rune(strings.TrimSpace(f.Messaggio))) < 5 {
		return errors.New(T("f_short"))
	}
	if f.Tipo != "feedback" && f.Tipo != "idea" {
		f.Tipo = "problema"
	}
	s, t := buildReport(f)
	err := postJSON("/feedback", map[string]string{"app": appID, "versione": version, "os": osName(), "arch": arch(), "lingua": curLang(), "tipo": f.Tipo, "nome": f.Nome, "email": f.Email, "messaggio": strings.TrimSpace(f.Messaggio), "oggetto": s, "testo": t})
	if err != nil {
		logf("segnalazione non inviata: %v", err)
		return errors.New(errText(err))
	}
	return nil
}

/* ---------- statistiche: niente parte prima dell'accettazione della licenza ---------- */

func (m *Manager) telemetry() {
	m.mu.Lock()
	c := m.cfg
	m.mu.Unlock()
	if c.Terms < termsVersion {
		return
	}
	if c.SentVersion != version && c.Settings.InstallStats {
		ev := "installazione"
		if c.SentVersion != "" {
			ev = "aggiornamento"
		}
		if postJSON("/installazione", map[string]string{"app": appID, "evento": ev, "versione": version, "versione_precedente": c.SentVersion, "os": osName(), "arch": arch(), "lingua": curLang(), "paese": region()}) == nil {
			m.mu.Lock()
			m.cfg.SentVersion = version
			m.save()
			m.mu.Unlock()
		}
	}
	today := time.Now().Format("2006-01-02")
	if c.Settings.DailyStats && c.LastDaily != today {
		if postJSON("/ping", map[string]string{"app": appID, "id": c.InstallID, "versione": version, "os": osName(), "arch": arch(), "paese": region(), "modalita": "locale"}) == nil {
			m.mu.Lock()
			m.cfg.LastDaily = today
			m.save()
			m.mu.Unlock()
		}
	}
}

func forgetStats(id string) {
	req, err := http.NewRequest("DELETE", apiURL("/ping?id="+url.QueryEscape(id)), nil)
	if err != nil {
		return
	}
	if r, err := httpc.Do(req); err == nil {
		r.Body.Close()
	}
}
