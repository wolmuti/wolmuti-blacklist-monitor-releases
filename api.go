package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"wolmuti-blacklist-monitor/motore"
)

//go:embed web
var webFS embed.FS

//go:embed legal/LICENZA-??.txt
var legalFS embed.FS

// license: le condizioni d'uso nella lingua scelta.
func license(l string) string {
	b, _ := legalFS.ReadFile("legal/LICENZA-" + strings.ToUpper(l) + ".txt")
	return string(b)
}

//go:embed legal/THIRD-PARTY.txt
var thirdParty string

/* ---------- aggiornamenti in diretta verso le finestre ---------- */

type client struct{ ch chan []byte }
type hub struct {
	mu      sync.Mutex
	clients map[*client]bool
	empty   time.Time // da quando non c'è nessuna finestra aperta
	ever    bool
}

func newHub() *hub { return &hub{clients: map[*client]bool{}, empty: time.Now()} }

func (h *hub) send(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	msg := []byte("event: " + name + "\ndata: " + string(b) + "\n\n")
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.ch <- msg:
		default: // finestra bloccata: la si chiude e il browser si ricollega da solo
			delete(h.clients, c)
			close(c.ch)
		}
	}
}

func (h *hub) count() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.clients) }

func (h *hub) idleFor() time.Duration {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) > 0 {
		return 0
	}
	return time.Since(h.empty)
}

func (h *hub) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream", 500)
		return
	}
	c := &client{ch: make(chan []byte, 256)}
	h.mu.Lock()
	h.clients[c] = true
	h.ever = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		if h.clients[c] {
			delete(h.clients, c)
			close(c.ch)
		}
		if len(h.clients) == 0 {
			h.empty = time.Now()
		}
		h.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "retry: 1000\n\n")
	fl.Flush()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b, ok := <-c.ch:
			if !ok {
				return
			}
			w.Write(b)
		case <-ping.C:
			fmt.Fprint(w, ": ok\n\n")
		}
		fl.Flush()
	}
}

/* ---------- server locale ---------- */

type App struct {
	m     *Manager
	hub   *hub
	token string
	port  int
	quit  chan string
	upd   *updater
}

func (a *App) url() string { return fmt.Sprintf("http://127.0.0.1:%d/?k=%s", a.port, a.token) }

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

type handler func(w http.ResponseWriter, r *http.Request) (any, error)

var okReply = map[string]bool{"ok": true}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	j := func(pat string, h handler) {
		mux.HandleFunc(pat, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
			v, err := h(w, r)
			// un corpo non letto farebbe troncare la connessione (su Windows la risposta si perde)
			io.Copy(io.Discard, r.Body)
			if err != nil {
				code := 400
				if errors.Is(err, errNotFound) {
					code, err = 404, errors.New(T("e_notfound"))
				}
				fail(w, code, err.Error())
				return
			}
			if v != nil {
				reply(w, v)
			}
		})
	}
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/stream", func(w http.ResponseWriter, r *http.Request) {
		if a.upd != nil && a.m.accepted() { // si è aperta una finestra
			go a.upd.peek()
		}
		a.hub.stream(w, r)
	})
	j("GET /api/state", func(w http.ResponseWriter, r *http.Request) (any, error) { return a.state(), nil })
	j("POST /api/find", a.find)
	j("POST /api/boxes", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b Box
		if err := body(r, &b); err != nil {
			return nil, err
		}
		id, err := a.m.upsert(b)
		if err != nil {
			return nil, err
		}
		if e := a.m.check(id); e != nil { // salvata comunque: il controllo può dover aspettare
			logf("controllo dopo il salvataggio: %v", e)
		}
		return map[string]string{"id": id}, nil
	})
	j("DELETE /api/boxes/{id}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return okReply, a.m.remove(r.PathValue("id"))
	})
	j("POST /api/boxes/{id}/{do}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct {
			Key, Finding, Note string
			On                 bool
		}
		if err := body(r, &b); err != nil {
			return nil, err
		}
		id := r.PathValue("id")
		switch r.PathValue("do") {
		case "check":
			return okReply, a.m.check(id)
		case "confirm":
			return okReply, a.m.confirm(id, b.Key, b.On)
		case "letter":
			return a.m.letter(id, b.Finding, b.Note)
		case "sent":
			return okReply, a.m.sent(id, b.Finding, b.Note, b.On)
		}
		return nil, errNotFound
	})
	j("POST /api/mail/{do}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct {
			connectIn
			IDs    []int
			Key    string
			To     string
			Type   string
			How    string
			Lang   string
			On     bool
			Folder string
			Files  []emlFile
		}
		if err := body(r, &b); err != nil {
			return nil, err
		}
		switch r.PathValue("do") {
		case "connect":
			return a.m.connect(r.Context(), b.connectIn)
		case "web":
			return a.m.enterBox(r.Context(), b.connectIn)
		case "scan":
			return okReply, a.m.scan(b.Email, b.Days, b.Folder)
		case "move":
			return okReply, a.m.move(b.Email, b.IDs, b.Key, b.To)
		case "undo":
			return okReply, a.m.restore(b.Email)
		case "unsub":
			return a.m.unsubscribe(r.Context(), b.Email, b.Key)
		case "asked":
			return okReply, a.m.done(b.Email, b.Key, b.Type, b.How)
		case "letter":
			return a.m.eraseLetter(b.Email, b.Key, b.Lang)
		case "erase":
			return a.m.erase(r.Context(), b.Email, b.Key, b.To, b.Lang)
		case "block":
			return okReply, a.m.block(b.Email, b.Key, b.On)
		case "trust":
			return okReply, a.m.trust(b.Email)
		case "forget":
			return okReply, a.m.forget(b.Email)
		case "open":
			return a.m.openMails(r.Context(), b.Files)
		}
		return nil, errNotFound
	})
	j("GET /api/boxes.csv", func(w http.ResponseWriter, r *http.Request) (any, error) {
		download(w, T("fn_boxes")+"-"+time.Now().Format("2006-01-02")+".csv", "text/csv; charset=utf-8")
		a.m.boxesCSV(w)
		return nil, nil
	})
	j("POST /api/settings", a.setSettings)
	j("POST /api/lists", a.setList)
	j("POST /api/license", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var b struct{ Daily bool }
		if err := body(r, &b); err != nil {
			return nil, err
		}
		a.m.mu.Lock()
		a.m.cfg.Terms, a.m.cfg.Settings.DailyStats = termsVersion, b.Daily
		a.m.save()
		a.m.mu.Unlock()
		go a.m.telemetry()
		return okReply, nil
	})
	j("POST /api/test/{what}", func(w http.ResponseWriter, r *http.Request) (any, error) {
		if r.PathValue("what") != "desktop" {
			return nil, errNotFound
		}
		if err := desktopNotify(appName, T("notif_ok")); err != nil {
			return nil, errors.New(T("notif_ko", "e", err))
		}
		return okReply, nil
	})
	j("GET /api/events.csv", func(w http.ResponseWriter, r *http.Request) (any, error) {
		download(w, T("fn_events")+"-"+time.Now().Format("2006-01-02")+".csv", "text/csv; charset=utf-8")
		writeEventsCSV(w)
		return nil, nil
	})
	j("GET /api/thirdparty", func(w http.ResponseWriter, r *http.Request) (any, error) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, thirdParty)
		return nil, nil
	})
	j("GET /api/manual", func(w http.ResponseWriter, r *http.Request) (any, error) {
		p := manualPath()
		if p == "" {
			http.Redirect(w, r, pageURL(), http.StatusFound)
			return nil, nil
		}
		http.ServeFile(w, r, p)
		return nil, nil
	})
	j("GET /api/applog", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]string{"text": appLogTail(60 << 10)}, nil
	})
	j("POST /api/feedback", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var f Feedback
		if err := body(r, &f); err != nil {
			return nil, err
		}
		return okReply, sendFeedback(f)
	})
	j("POST /api/feedback/text", func(w http.ResponseWriter, r *http.Request) (any, error) {
		var f Feedback
		if err := body(r, &f); err != nil {
			return nil, err
		}
		s, t := buildReport(f)
		return map[string]string{"subject": s, "text": t}, nil
	})
	j("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) (any, error) { return a.upd.check() })
	j("POST /api/update/install", func(w http.ResponseWriter, r *http.Request) (any, error) {
		go a.upd.install(a)
		return okReply, nil
	})
	j("POST /api/show", func(w http.ResponseWriter, r *http.Request) (any, error) {
		go openWindow(a.url())
		return okReply, nil
	})
	j("POST /api/wipe", func(w http.ResponseWriter, r *http.Request) (any, error) {
		time.AfterFunc(300*time.Millisecond, func() { a.quit <- "cancella" })
		return okReply, nil
	})
	j("POST /api/quit", func(w http.ResponseWriter, r *http.Request) (any, error) {
		time.AfterFunc(300*time.Millisecond, func() { a.quit <- "richiesta" })
		return okReply, nil
	})
	return a.guard(mux)
}

func download(w http.ResponseWriter, name, typ string) {
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)+`"`)
}

func body(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return errors.New(T("e_data"))
	}
	return nil
}

// guard: risponde solo a questo computer, solo a chi ha il codice della finestra e mai a pagine di altri siti.
func (a *App) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				logf("PANIC %v %s", e, debug.Stack())
				fail(w, 500, "internal error")
			}
		}()
		host := fmt.Sprintf("127.0.0.1:%d", a.port)
		if r.Host != host {
			http.Error(w, "host", http.StatusForbidden)
			return
		}
		same := func(s string) bool { return subtle.ConstantTimeCompare([]byte(s), []byte(a.token)) == 1 }
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if k := r.URL.Query().Get("k"); k != "" && r.URL.Path == "/" && r.Method == "GET" {
			if !same(k) {
				http.Error(w, "token", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "wbm", Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 86400 * 365})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		c, err := r.Cookie("wbm")
		if !(err == nil && same(c.Value)) && !same(r.Header.Get("X-WBM-Token")) {
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, T("open_icon"))
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			o := r.Header.Get("Origin")
			if (o != "" && o != "http://"+host) || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				fail(w, http.StatusForbidden, "origin")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type listView struct {
	motore.List
	On bool `json:"on"`
}

func listViews(s Settings) []listView {
	out := []listView{}
	for i := range motore.Lists {
		out = append(out, listView{motore.Lists[i], enabled(s, &motore.Lists[i])})
	}
	return out
}

func (a *App) state() any {
	m := a.m
	upd := a.upd.info()
	m.mu.Lock()
	defer m.mu.Unlock()
	ev := m.events
	if len(ev) > 500 {
		ev = ev[len(ev)-500:]
	}
	b, err := json.Marshal(map[string]any{"version": version, "lang": curLang(), "terms": m.cfg.Terms, "accepted": m.cfg.Terms >= termsVersion, "license": license(curLang()),
		"boxes": m.views(), "mail": m.mailViews(), "maxMails": maxMails, "canSave": keyStore.ready(), "events": append([]Event{}, ev...), "settings": m.cfg.Settings, "lists": listViews(m.cfg.Settings), "maxBoxes": maxBoxes, "dataDir": dataDir, "portable": portable, "update": upd})
	if err != nil {
		logf("stato: %v", err)
	}
	return json.RawMessage(b)
}

// find cerca il server che spedisce: da un'email ricevuta, se c'è, altrimenti dai dati pubblici del dominio.
func (a *App) find(w http.ResponseWriter, r *http.Request) (any, error) {
	var b struct {
		Email string
		Data  []byte // base64
	}
	if err := body(r, &b); err != nil {
		return nil, err
	}
	email, domain, err := motore.SplitEmail(b.Email)
	if err != nil {
		return nil, errors.New(T("e_email"))
	}
	var f motore.Found
	if len(b.Data) > 0 {
		f, err = motore.FromMessage(r.Context(), a.m.dns, b.Data, domain)
	} else {
		f, err = motore.FromDNS(r.Context(), a.m.dns, domain)
	}
	switch {
	case errors.Is(err, motore.ErrFormat):
		return nil, errors.New(T("e_eml"))
	case errors.Is(err, motore.ErrNoHop):
		return nil, errors.New(T("e_eml_sent"))
	case errors.Is(err, motore.ErrOther):
		return nil, errors.New(T("e_eml_other"))
	case err != nil:
		logf("ricerca del server: %v", err)
		return nil, errors.New(T("e_find", "e", errText(err)))
	}
	return map[string]any{"email": email, "found": f}, nil
}

func (a *App) setSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	m := a.m
	m.mu.Lock()
	old := m.cfg.Settings
	m.mu.Unlock()
	n := old
	n.Lists = nil // altrimenti la lettura scriverebbe nella mappa in uso
	if err := body(r, &n); err != nil {
		return nil, err
	}
	in := func(v string, ok ...string) bool {
		for _, o := range ok {
			if v == o {
				return true
			}
		}
		return false
	}
	if !in(n.Lang, append([]string{""}, langs...)...) || !in(n.Theme, "auto", "light", "dark") {
		return nil, errors.New(T("e_data"))
	}
	if _, err := time.Parse("15:04", n.CheckAt); err != nil {
		return nil, errors.New(T("e_time"))
	}
	if n.Autostart != old.Autostart {
		if err := setAutostart(n.Autostart); err != nil {
			logf("avvio automatico: %v", err)
			return nil, errors.New(T("auto_ko", "e", err))
		}
	}
	langSetting.Store(n.Lang)
	m.mu.Lock()
	n.Lists = m.cfg.Settings.Lists // si cambia solo da /api/lists
	m.cfg.Settings = n
	id := m.cfg.InstallID
	m.save()
	m.push()
	m.mu.Unlock()
	if old.DailyStats && !n.DailyStats {
		go forgetStats(id)
	}
	return map[string]any{"settings": n}, nil
}

// setList accende o spegne una lista. Per quelle con condizioni, accenderla vuol dire averle confermate.
func (a *App) setList(w http.ResponseWriter, r *http.Request) (any, error) {
	var b struct {
		ID string
		On bool
	}
	if err := body(r, &b); err != nil {
		return nil, err
	}
	for _, l := range motore.Lists {
		if l.ID == b.ID {
			a.m.mu.Lock()
			defer a.m.mu.Unlock()
			x := maps.Clone(a.m.cfg.Settings.Lists)
			if x == nil {
				x = map[string]bool{}
			}
			x[b.ID] = b.On
			a.m.cfg.Settings.Lists = x
			a.m.save()
			return map[string]any{"lists": listViews(a.m.cfg.Settings)}, nil
		}
	}
	return nil, errNotFound
}

func listen(port int) (net.Listener, error) {
	if port > 0 {
		for range 10 {
			if l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
				return l, nil
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	return net.Listen("tcp4", "127.0.0.1:0")
}
