package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"wolmuti-blacklist-monitor/motore"
)

// dnsFinto: le prove non fanno mai domande vere alle liste.
type dnsFinto struct {
	mu  sync.Mutex
	a   map[string]string
	off bool
}

func (d *dnsFinto) set(n, v string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if v == "" {
		delete(d.a, n)
	} else {
		d.a[n] = v
	}
}
func (d *dnsFinto) get(n string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.a[strings.TrimSuffix(n, ".")]
	if d.off || !ok {
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	if v == "!" {
		return nil, &net.DNSError{Err: "timeout", IsTimeout: true}
	}
	return []string{v}, nil
}
func (d *dnsFinto) LookupHost(_ context.Context, n string) ([]string, error) { return d.get(n) }
func (d *dnsFinto) LookupTXT(_ context.Context, n string) ([]string, error)  { return d.get("txt " + n) }
func (d *dnsFinto) LookupAddr(_ context.Context, n string) ([]string, error) {
	return d.get("ptr " + n)
}
func (d *dnsFinto) LookupMX(_ context.Context, n string) ([]*net.MX, error) {
	v, err := d.get("mx " + n)
	if err != nil {
		return nil, err
	}
	return []*net.MX{{Host: v[0]}}, nil
}

func finto() *dnsFinto {
	d := &dnsFinto{a: map[string]string{"srv.example.com": "203.0.113.25", "ptr 203.0.113.25": "srv.example.com.", "mx example.com": "srv.example.com.", "txt example.com": "v=spf1 ip4:203.0.113.25 -all", "txt _dmarc.example.com": "v=DMARC1; p=reject", "txt mail._domainkey.example.com": "v=DKIM1; p=TUlJQg=="}}
	for _, l := range motore.Lists {
		if !l.Domain {
			d.a["2.0.0.127."+l.Zone] = "127.0.0.2"
			d.a["3.0.0.127."+l.Zone] = "127.0.0.3" // voce di prova di DroneBL
		}
		if l.ID == "nordspam-dbl" {
			d.a["test."+l.Zone] = "127.0.0.2"
		}
	}
	return d
}

var giorno0 = time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local)

func setup(t *testing.T) *Manager {
	t.Helper()
	dataDir = t.TempDir()
	langSetting.Store("it")
	m := newManager(defaultConfig(), configPath(), newHub())
	m.dns = finto()
	t.Cleanup(func() { m.shutdown() })
	return m
}

var reHold = regexp.MustCompile(`\{\w+\}`)

// Chiavi composte nel codice: «how_» più il nome della lista e così via.
var rePrefix = regexp.MustCompile(`^v_\w+_x$|^(w_t|w_h|w_tab|st|ev|nav|how|cx|t|k|act|own|why|rs|use|r|lv|ev)_`)

const zona = "25.113.0.203."

func (m *Manager) box(id string) boxView {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.views() {
		if v.ID == id {
			return v
		}
	}
	return boxView{}
}

func (m *Manager) types() (s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.events {
		s += e.Type + " "
	}
	return
}

// Il percorso intero: entra in lista, sistema le cause, chiede, esce.
func TestPercorso(t *testing.T) {
	m := setup(t)
	d := m.dns.(*dnsFinto)
	now := giorno0
	m.now = func() time.Time { return now }
	var seen []string
	var mu sync.Mutex
	m.desktop = func(a, b string) { mu.Lock(); seen = append(seen, a+": "+b); mu.Unlock() }
	d.set(zona+"psbl.surriel.com", "127.0.0.2")
	d.set(zona+"bl.spamcop.net", "127.0.0.2")
	d.set("txt _dmarc.example.com", "")
	id, err := m.upsert(Box{Email: "Info <info@Example.com>", IP: " 203.0.113.25 ", Owner: "me"})
	if err != nil {
		t.Fatal(err)
	}
	go_ := func() {
		t.Helper()
		now = now.Add(time.Hour)
		if err := m.check(id); err != nil {
			t.Fatal(err)
		}
		m.wg.Wait()
	}
	go_()
	b := m.box(id)
	if len(b.Findings) != 2 || b.Findings[0].Actor != "auto" || b.Findings[1].Actor != "me" || strings.Join(b.Missing, " ") != "dmarc pass av news" {
		t.Fatalf("%+v", b)
	}
	if _, err = m.letter(id, "psbl", "x"); err == nil {
		t.Fatal("richiesta permessa prima di sistemare le cause")
	}
	if m.sent(id, "psbl", "x", true) == nil {
		t.Fatal("segnata come inviata prima di sistemare le cause")
	}
	d.set("txt _dmarc.example.com", "v=DMARC1; p=reject")
	go_()
	for _, k := range confirms {
		if err := m.confirm(id, k, true); err != nil {
			t.Fatal(err)
		}
	}
	if b = m.box(id); b.FixedAt == 0 || len(b.Missing) != 0 {
		t.Fatalf("%+v", b)
	}
	if _, err = m.letter(id, "psbl", " "); err == nil {
		t.Fatal("richiesta senza spiegazione")
	}
	l, err := m.letter(id, "psbl", "A password was stolen.")
	if err != nil || !strings.Contains(l["text"], "A password was stolen.") || !strings.Contains(l["text"], "SPF, DKIM, DMARC") || strings.Contains(l["text"], "{") {
		t.Fatal(l, err)
	}
	if err = m.sent(id, "psbl", "A password was stolen.", true); err != nil {
		t.Fatal(err)
	}
	// Una lista che non risponde non fa credere di esserne usciti.
	d.set(zona+"psbl.surriel.com", "!")
	go_()
	if b = m.box(id); len(b.Findings) != 2 || !b.Findings[1].Stale || b.Findings[1].Sent == nil {
		t.Fatalf("%+v", b)
	}
	// Senza rete ogni nome sembra inesistente: nulla deve cambiare.
	d.mu.Lock()
	d.off = true
	d.mu.Unlock()
	go_()
	if b = m.box(id); len(b.Findings) != 2 || b.FixedAt == 0 || online(b.Results) {
		t.Fatalf("%+v", b)
	}
	d.mu.Lock()
	d.off = false
	d.mu.Unlock()
	d.set(zona+"psbl.surriel.com", "")
	d.set(zona+"bl.spamcop.net", "")
	go_()
	if b = m.box(id); len(b.Findings) != 0 || len(b.Requests) != 0 || len(b.Since) != 0 {
		t.Fatalf("%+v", b)
	}
	if s := m.types(); s != "added listed listed fixed sent offline gone gone " {
		t.Fatal(s)
	}
	for i := 0; ; i++ {
		mu.Lock()
		n := len(seen)
		mu.Unlock()
		if n == 2 {
			break
		}
		if i > 200 {
			t.Fatal("avvisi: ", seen)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Tutto resta dopo la riapertura.
	c, err := loadConfig(configPath())
	if err != nil || len(c.Boxes) != 1 || !c.Boxes[0].Confirm["av"] || len(readEvents()) != 8 {
		t.Fatal(c, err)
	}
}

// Con il server del gestore la richiesta spetta a lui, tranne per il dominio.
func TestGestore(t *testing.T) {
	b := &Box{Owner: ownerProv, IP: "203.0.113.25"}
	for _, c := range []struct {
		f    motore.Finding
		want string
	}{{motore.Finding{Exit: motore.ExitForm}, "provider"}, {motore.Finding{Exit: motore.ExitForm, Domain: true}, "me"}, {motore.Finding{Exit: motore.ExitAuto}, "auto"}} {
		if g := b.actor(&c.f); g != c.want {
			t.Error(c, g)
		}
	}
	if b.Owner = ownerMe; b.actor(&motore.Finding{Exit: motore.ExitProvider}) != "provider" {
		t.Error("una lista che accetta solo il gestore non può toccare all'utente")
	}
	m := setup(t)
	m.dns.(*dnsFinto).set(zona+"psbl.surriel.com", "127.0.0.2")
	id, _ := m.upsert(Box{Email: "a@example.com", IP: "203.0.113.25"})
	m.check(id)
	m.wg.Wait()
	if l, err := m.letter(id, "psbl", ""); err != nil || !strings.Contains(l["text"], "Buongiorno") || strings.Contains(l["text"], "{") {
		t.Error(l, err)
	}
}

func TestCaselle(t *testing.T) {
	m := setup(t)
	id, err := m.upsert(Box{Email: "a@example.com", IP: "203.0.113.25"})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []Box{{Email: "A@example.com"}, {Email: "x"}, {Email: "b@example.com", IP: "10.0.0.1"}, {Email: "b@example.com", IP: "2001:db8::1"}, {Email: "b@example.com", IP: "x"}, {Email: "b@example.com", Selector: "a b"}, {ID: "niente", Email: "b@example.com"}} {
		if _, err := m.upsert(b); err == nil {
			t.Error("accettata:", b)
		}
	}
	if err = m.check(id); err != nil {
		t.Fatal(err)
	}
	m.wg.Wait()
	if m.check(id) == nil {
		t.Error("due controlli a mano di seguito")
	}
	// Con un altro server i risultati di prima non valgono.
	if _, err = m.upsert(Box{ID: id, Email: "a@example.com", IP: "203.0.113.26"}); err != nil || m.box(id).LastCheck != 0 {
		t.Error(err, m.box(id))
	}
	for i := 1; i < maxBoxes; i++ {
		if _, err := m.upsert(Box{Email: fmt.Sprintf("u%d@example.com", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.upsert(Box{Email: "troppo@example.com"}); err == nil {
		t.Error("limite non rispettato")
	}
	if m.remove(id) != nil || m.remove(id) == nil || m.count() != maxBoxes-1 {
		t.Error("rimozione")
	}
}

func TestOrario(t *testing.T) {
	m := setup(t)
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.Local)
	m.now = func() time.Time { return now }
	id, _ := m.upsert(Box{Email: "a@example.com", IP: "203.0.113.25"})
	if m.due() != "" {
		t.Fatal("controllo prima di accettare le condizioni")
	}
	m.cfg.Terms = termsVersion
	step := func(want bool, what string) {
		t.Helper()
		got := m.due() == id
		m.wg.Wait()
		if got != want {
			t.Error(what)
		}
	}
	step(true, "mai controllata: parte subito")
	step(false, "già fatta")
	now = now.Add(59 * time.Minute)
	step(false, "manca un minuto alle 9")
	now = now.Add(2 * time.Minute)
	step(true, "sono le 9")
	now = now.Add(5 * time.Hour)
	step(false, "stesso giorno")
	now = now.Add(48 * time.Hour)
	step(true, "computer spento per due giorni")
	m.dns.(*dnsFinto).set(zona+"psbl.surriel.com", "!")
	now = time.Date(2027, 1, 5, 9, 1, 0, 0, time.Local)
	step(true, "giorno dopo")
	for _, w := range []bool{true, true, false} { // una lista muta si riprova due volte e poi si aspetta domani
		step(false, "troppo presto")
		now = now.Add(61 * time.Minute)
		step(w, "nuovo tentativo")
	}
	m.cfg.Settings.Auto = false
	now = now.Add(48 * time.Hour)
	step(false, "controllo spento")
}

func TestConfigRovinata(t *testing.T) {
	setup(t)
	os.WriteFile(configPath(), []byte(`{"boxes":[null,{"id":"a","email":"a@example.com"}]}`), 0o600)
	if c, err := loadConfig(configPath()); err != nil || len(c.Boxes) != 1 || c.Boxes[0].Confirm == nil {
		t.Fatal(c, err)
	}
	os.WriteFile(configPath(), []byte(`{rotto`), 0o600)
	if _, err := loadConfig(configPath()); err == nil {
		t.Fatal("doveva fallire")
	}
	if l, _ := filepath.Glob(configPath() + ".rovinato-*"); len(l) != 1 {
		t.Fatal("il file rovinato non è stato conservato")
	}
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		w    bool
	}{{"0.1.0-beta.2", "0.1.0-beta.1", true}, {"0.1.0-beta.10", "0.1.0-beta.9", true}, {"0.1.0", "0.1.0-beta.9", true}, {"0.1.0-beta.1", "0.1.0", false}, {"0.1.0", "0.1.0", false}, {"0.2.0-beta.1", "0.1.9", true}, {"x", "0.1.0", false}} {
		if newer(c.a, c.b) != c.w {
			t.Error(c)
		}
	}
}

func TestSignature(t *testing.T) {
	langSetting.Store("it")
	pub, priv, _ := ed25519.GenerateKey(nil)
	key := base64.StdEncoding.EncodeToString(pub)
	mk := func(p string) []byte {
		b, _ := json.Marshal(map[string]string{"payload": p, "signature": base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(p)))})
		return b
	}
	good := mk(`{"app":"wolmuti-blacklist-monitor","version":"1.0.0","files":{"macos":{"name":"a"}}}`)
	if f, err := verify(good, key, "1.0.0"); err != nil || f["macos"].Name != "a" {
		t.Fatal(err)
	}
	if _, err := verify(good, key, "1.0.1"); err == nil {
		t.Fatal("versione diversa accettata")
	}
	if _, err := verify(bytes.Replace(good, []byte("macos"), []byte("linux"), 1), key, "1.0.0"); err == nil {
		t.Fatal("contenuto alterato accettato")
	}
	if _, err := verify(mk(`{"app":"altro","version":"1.0.0"}`), key, "1.0.0"); err == nil {
		t.Fatal("altro programma accettato")
	}
}

func TestAPIGuard(t *testing.T) {
	m := setup(t)
	a := &App{m: m, hub: m.hub, token: newID(24), quit: make(chan string, 1), upd: &updater{hub: m.hub}}
	s := httptest.NewServer(nil)
	defer s.Close()
	a.port = s.Listener.Addr().(*net.TCPAddr).Port
	s.Config.Handler = a.handler()
	do := func(method, path, body string, h map[string]string) (int, string) {
		r, _ := http.NewRequest(method, s.URL+path, strings.NewReader(body))
		for k, v := range h {
			if k == "Host" {
				r.Host = v
			} else {
				r.Header.Set(k, v)
			}
		}
		x, err := (&http.Transport{}).RoundTrip(r)
		if err != nil {
			t.Fatal(err)
		}
		defer x.Body.Close()
		b, _ := io.ReadAll(x.Body)
		return x.StatusCode, string(b)
	}
	js := "application/json"
	if c, _ := do("GET", "/api/state", "", nil); c != 403 {
		t.Fatal("senza codice: ", c)
	}
	if c, _ := do("GET", "/api/state", "", map[string]string{"X-WBM-Token": a.token, "Host": "evil.com"}); c != 403 {
		t.Fatal("host estraneo: ", c)
	}
	if c, _ := do("POST", "/api/quit", "{}", map[string]string{"X-WBM-Token": a.token, "Content-Type": js, "Origin": "https://evil.com"}); c != 403 {
		t.Fatal("origine estranea: ", c)
	}
	ok := map[string]string{"X-WBM-Token": a.token, "Content-Type": js}
	if c, b := do("POST", "/api/boxes", `{"email":"info@example.com","ip":"203.0.113.25","owner":"me"}`, ok); c != 200 {
		t.Fatal(c, b)
	}
	m.wg.Wait()
	if c, b := do("GET", "/api/state", "", ok); c != 200 || !strings.Contains(b, `"info@example.com"`) || !strings.Contains(b, `"findings":[]`) {
		t.Fatal(c, b)
	}
	if c, _ := do("POST", "/api/boxes", `{"email":"b@example.com","ip":"192.168.1.1"}`, ok); c != 400 {
		t.Fatal("indirizzo privato accettato")
	}
	if c, _ := do("POST", "/api/boxes/niente/check", `{}`, ok); c != 404 {
		t.Fatal("casella inesistente: ", c)
	}
	if c, _ := do("POST", "/api/settings", `{"checkAt":"25:00"}`, ok); c != 400 {
		t.Fatal("ora sbagliata accettata")
	}
	if c, b := do("POST", "/api/settings", `{"lists":{"spamhaus":true}}`, ok); c != 200 || strings.Contains(b, `"spamhaus":true`) {
		t.Fatal("lista con condizioni attivata senza conferma: ", c, b)
	}
	if c, b := do("POST", "/api/lists", `{"id":"spamhaus","on":true}`, ok); c != 200 || !enabled(m.settings(), &motore.Lists[slices.IndexFunc(motore.Lists, func(l motore.List) bool { return l.ID == "spamhaus" })]) {
		t.Fatal(c, b)
	}
	eml := "From: info@example.com\r\nReceived: from x ([203.0.113.25]) by mx.example.net; x\r\n\r\nciao"
	if c, b := do("POST", "/api/find", `{"email":"info@example.com","data":"`+base64.StdEncoding.EncodeToString([]byte(eml))+`"}`, ok); c != 200 || !strings.Contains(b, `"ip":"203.0.113.25"`) {
		t.Fatal(c, b)
	}
	if c, b := do("GET", "/api/boxes.csv", "", ok); c != 200 || !strings.Contains(b, "info@example.com;203.0.113.25") {
		t.Fatal(c, b)
	}
}

func TestTranslations(t *testing.T) {
	src := ""
	files, _ := filepath.Glob("*.go")
	for _, f := range append(files, "web/app.js") {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src += string(b)
	}
	it := texts["it"]
	for _, m := range regexp.MustCompile(`\b(TN|T|E|N|testa)\("([a-z][A-Za-z0-9_]*)"([),])`).FindAllStringSubmatch(src, -1) {
		keys := []string{m[2]}
		if m[1] == "TN" || m[1] == "N" {
			keys = []string{m[2] + "_1", m[2] + "_n"}
		}
		for _, k := range keys {
			if _, ok := it[k]; !ok {
				t.Errorf("chiave usata ma assente: %s", k)
			}
		}
	}
	for k := range it {
		base := strings.TrimSuffix(strings.TrimSuffix(k, "_1"), "_n")
		if !strings.Contains(src, `"`+base+`"`) && !strings.Contains(src, `"`+k+`"`) && !rePrefix.MatchString(k) && len(k) != 2 && k != "news_text" && k != "lang_name" {
			t.Errorf("chiave non usata: %s", k)
		}
	}
	for _, l := range langs {
		if len(texts[l]) != len(it) {
			t.Errorf("%s: %d testi invece di %d", l, len(texts[l]), len(it))
		}
		for k, v := range it {
			x := texts[l][k]
			a, b := reHold.FindAllString(v, -1), reHold.FindAllString(x, -1)
			sort.Strings(a)
			sort.Strings(b)
			if strings.TrimSpace(x) == "" || strings.Join(a, "") != strings.Join(b, "") {
				t.Errorf("%s: testo %s mancante o con segnaposto diversi", l, k)
			}
		}
		lic := license(l)
		if strings.Count(lic, "\n\n") < 14 || !strings.Contains(lic, "Fly System di Toto Alex") || !strings.Contains(lic, fmt.Sprintf(": %d - ", termsVersion)) {
			t.Errorf("%s: condizioni d'uso incomplete", l)
		}
		if n := texts[l]["news_text"]; !strings.Contains(n, version) {
			t.Errorf("%s: mancano le novità della versione %s", l, version)
		}
	}
	// Un testo per ogni codice che il motore può restituire.
	for _, l := range motore.Lists {
		ids := []string{l.ID}
		if l.ID == "spamhaus" {
			ids = []string{"spamhaus-sbl", "spamhaus-css", "spamhaus-xbl", "spamhaus-drop", "spamhaus-pbl"}
		}
		for _, id := range ids {
			if k := "how_" + strings.ReplaceAll(id, "-", "_"); it[k] == "" {
				t.Errorf("manca %s", k)
			}
		}
		if k := "use_" + strings.Split(l.ID, "-")[0]; l.Consent && it[k] == "" {
			t.Errorf("manca %s", k)
		}
	}
	b, _ := os.ReadFile("motore/cause.go")
	for _, m := range regexp.MustCompile(`"((?:spf|dkim|dmarc|ptr|mx)_[a-z]+)"`).FindAllStringSubmatch(string(b), -1) {
		if it["cx_"+m[1]] == "" {
			t.Errorf("manca cx_%s", m[1])
		}
	}
	b, _ = os.ReadFile("posta/analisi.go")
	for _, m := range regexp.MustCompile(`(?:add|once)\([^"\n]+, "([a-z]+)"`).FindAllStringSubmatch(string(b), -1) {
		if it["r_"+m[1]] == "" {
			t.Errorf("manca r_%s", m[1])
		}
	}
	for _, l := range langs {
		for k, v := range texts[l] {
			if strings.Contains(v, "Wolmuti Ping") || strings.HasSuffix(v, "|") {
				t.Errorf("%s: %s sbagliato", l, k)
			}
		}
	}
}

func TestLanguageChoice(t *testing.T) {
	setup(t)
	langSetting.Store("")
	defer func(s string) { sysLocale = s }(sysLocale)
	for loc, want := range map[string]string{"it_IT.UTF-8": "it", "fr-CA": "fr", "pt_BR": "pt", "es": "es", "de_DE": "en", "": "en"} {
		if sysLocale = loc; curLang() != want {
			t.Errorf("%q: %s", loc, curLang())
		}
	}
}

// Il programma portatile rinominato tiene il suo nome e, se la copia fallisce, torna tutto com'era.
func TestSwapFiles(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(src, "WolmutiBlacklistMonitor.exe"), []byte("nuovo"), 0o755)
	os.WriteFile(filepath.Join(dst, "Rinominato.exe"), []byte("vecchio"), 0o755)
	if err := swapFiles(src, dst, "WolmutiBlacklistMonitor.exe", "Rinominato.exe"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "Rinominato.exe")); string(b) != "nuovo" {
		t.Fatal(string(b))
	}
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dst, "a.txt"), []byte("prima"), 0o644)
	os.Symlink(filepath.Join(src, "manca"), filepath.Join(src, "z.txt")) // la copia di questo fallisce
	if swapFiles(src, dst, "WolmutiBlacklistMonitor.exe", "Rinominato.exe") == nil {
		t.Fatal("doveva fallire")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a.txt")); string(b) != "prima" {
		t.Fatal("versione precedente non ripristinata")
	}
}

func TestWipe(t *testing.T) {
	m := setup(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	m.upsert(Box{Email: "a@example.com"})
	logf("prova")
	m.shutdown()
	os.WriteFile(filepath.Join(dataDir, "altro.txt"), nil, 0o600)
	wipeData()
	es, _ := os.ReadDir(dataDir)
	if len(es) != 1 || es[0].Name() != "altro.txt" {
		t.Fatal(es)
	}
}

// Il corpo arriva dopo le intestazioni: la risposta deve aspettarlo, altrimenti la connessione si tronca e su Windows si perde.
func TestCorpoInRitardo(t *testing.T) {
	m := setup(t)
	a := &App{m: m, hub: m.hub, token: newID(24), quit: make(chan string, 1), upd: &updater{hub: m.hub}}
	s := httptest.NewServer(nil)
	defer s.Close()
	a.port = s.Listener.Addr().(*net.TCPAddr).Port
	s.Config.Handler = a.handler()
	c, err := net.Dial("tcp", s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "POST /api/update/install HTTP/1.1\r\nHost: %s\r\nX-WBM-Token: %s\r\nContent-Type: application/json\r\nContent-Length: 2\r\nConnection: close\r\n\r\n", s.Listener.Addr(), a.token)
	c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	if n, _ := c.Read(make([]byte, 1)); n > 0 {
		t.Fatal("risposta prima del corpo")
	}
	fmt.Fprint(c, "{}")
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if b, err := io.ReadAll(c); err != nil || !strings.HasPrefix(string(b), "HTTP/1.1 200") {
		t.Fatal(string(b), err)
	}
}
