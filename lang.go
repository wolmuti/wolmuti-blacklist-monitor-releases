package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
)

// I testi stanno solo in web/lang/<lingua>.json, uguali per finestra, avvisi e richieste.
// Una lingua nuova: aggiungerla qui, in web/lang, in legal, in tools/manuale e nell'installer. I test controllano che non manchi nulla.
var langs = []string{"it", "en", "fr", "pt", "es"}

var texts = func() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, l := range langs {
		b, err := webFS.ReadFile("web/lang/" + l + ".json")
		m := map[string]string{}
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		if err != nil {
			panic(err)
		}
		out[l] = m
	}
	return out
}()

var langSetting atomic.Value // "" = quella del computer
var sysLocale = "en_US"      // es. it_IT, letto all'avvio

func curLang() string {
	if v, _ := langSetting.Load().(string); texts[v] != nil {
		return v
	}
	l, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(sysLocale), "-", "_"), "_")
	if l, _, _ = strings.Cut(l, "."); texts[l] != nil {
		return l
	}
	return "en"
}

// T restituisce il testo nella lingua scelta; kv sono coppie nome-valore per i segnaposto {nome}.
func T(key string, kv ...any) string { return TL(curLang(), key, kv...) }

// TL è come T in una lingua precisa: le richieste alle liste si scrivono sempre in inglese.
func TL(l, key string, kv ...any) string {
	s, ok := texts[l][key]
	if !ok {
		return key
	}
	r := make([]string, 0, len(kv))
	for i := 0; i+1 < len(kv); i += 2 {
		r = append(r, fmt.Sprintf("{%v}", kv[i]), fmt.Sprint(kv[i+1]))
	}
	return strings.NewReplacer(r...).Replace(s)
}

// TN sceglie fra singolare (chiave_1) e plurale (chiave_n).
func TN(key string, n int) string {
	if n == 1 {
		return T(key+"_1", "n", n)
	}
	return T(key+"_n", "n", n)
}

func region() string {
	s := strings.FieldsFunc(sysLocale, func(r rune) bool { return r == '_' || r == '-' || r == '.' || r == '@' })
	for _, p := range s[min(1, len(s)):] {
		if len(p) == 2 {
			return strings.ToUpper(p)
		}
	}
	return ""
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return T("e_dns")
	}
	s := err.Error()
	switch {
	case strings.Contains(s, "refused"):
		return T("e_refused")
	case strings.Contains(s, "no route to host"), strings.Contains(s, "unreachable"):
		return T("e_unreach")
	}
	return s
}
