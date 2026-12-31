// Package motore controlla le liste spam e le cause per cui un server ci finisce.
// Non conosce né la finestra né le lingue: restituisce codici. Così può servire anche un servizio web.
package motore

import (
	"net/netip"
	"strings"
)

// Come si esce da una lista.
const (
	ExitAuto     = "auto"     // si libera da sola
	ExitForm     = "form"     // richiesta sul sito della lista
	ExitProvider = "provider" // la può chiedere solo chi gestisce la rete
)

// List è una lista spam che si interroga con il DNS.
type List struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Zone    string `json:"zone"`
	Domain  bool   `json:"domain"`  // elenca domini e non server
	Consent bool   `json:"consent"` // il gestore pone condizioni: si interroga solo se l'utente le conferma
	Exit    string `json:"exit"`
	URL     string `json:"url"`   // pagina ufficiale per vedere o chiedere
	Terms   string `json:"terms"` // condizioni d'uso o pagina del gestore
	Mail    bool   `json:"-"`     // utile per riconoscere lo spam ricevuto
	test    string // voce che deve sempre risultare elencata
	codes   func(a netip.Addr) (Finding, bool)
}

// Finding è una presenza in lista. Una sola interrogazione può trovarne più di una (per esempio Spamhaus SBL e CSS).
type Finding struct {
	ID     string `json:"id"` // per un secondo server dello stesso dominio: "psbl@198.51.100.7"
	Name   string `json:"name"`
	IP     string `json:"ip,omitempty"`
	Exit   string `json:"exit"`
	URL    string `json:"url"`
	Domain bool   `json:"domain"`
	Reason string `json:"reason,omitempty"` // spiegazione data dalla lista, testo di altri
}

const (
	spamhausCheck = "https://check.spamhaus.org/"
	spamhausTerms = "https://www.spamhaus.org/blocklists/dnsbl-fair-use-policy/"
)

// Lists: quelle senza condizioni prima, poi quelle da confermare.
// Verificate il 31/12/2026: indirizzi, codici di risposta e modo di uscire. Non ci sono SpamRATS (vuole una chiave per ogni utente)
// e Spam Eating Monkey (condizioni non leggibili sul suo sito).
var Lists = []List{
	{ID: "spamcop", Name: "SpamCop", Mail: true, Zone: "bl.spamcop.net", Exit: ExitAuto, URL: "https://www.spamcop.net/bl.shtml", Terms: "https://www.spamcop.net/bl.shtml", test: "2.0.0.127"},
	{ID: "uceprotect1", Name: "UCEPROTECT 1", Zone: "dnsbl-1.uceprotect.net", Exit: ExitAuto, URL: "https://www.uceprotect.net/en/", Terms: "https://www.uceprotect.net/en/", test: "2.0.0.127"},
	{ID: "psbl", Name: "PSBL", Mail: true, Zone: "psbl.surriel.com", Exit: ExitForm, URL: "https://psbl.org/remove", Terms: "https://psbl.org/howto", test: "2.0.0.127"},
	{ID: "mailspike", Name: "Mailspike", Mail: true, Zone: "bl.mailspike.net", Exit: ExitForm, URL: "https://mailspike.io/ip_verify", Terms: "https://mailspike.io/", test: "2.0.0.127"},
	{ID: "dronebl", Name: "DroneBL", Zone: "dnsbl.dronebl.org", Exit: ExitForm, URL: "https://dronebl.org/lookup", Terms: "https://dronebl.org/docs/howtouse", test: "3.0.0.127"}, // 127.0.0.2 qui dà 127.0.0.1, che altrove vuol dire «rifiutata»
	{ID: "backscatterer", Name: "Backscatterer", Zone: "ips.backscatterer.org", Exit: ExitAuto, URL: "https://www.backscatterer.org/", Terms: "https://www.backscatterer.org/", test: "2.0.0.127"},
	{ID: "blocklistde", Name: "blocklist.de", Zone: "bl.blocklist.de", Exit: ExitAuto, URL: "https://www.blocklist.de/en/delist.html", Terms: "https://www.blocklist.de/en/rbldns.html", test: "2.0.0.127"},
	{ID: "s5h", Name: "s5h.net", Zone: "all.s5h.net", Exit: ExitForm, URL: "https://www.usenix.org.uk/content/rblremovehelp", Terms: "http://www.usenix.org.uk/rbl.html", test: "2.0.0.127"},
	{ID: "nordspam", Name: "NordSpam", Zone: "bl.nordspam.com", Exit: ExitProvider, URL: "https://www.nordspam.com/delist/", Terms: "https://www.nordspam.com/usage/", test: "2.0.0.127"},
	{ID: "nordspam-dbl", Name: "NordSpam DBL", Mail: true, Zone: "dbl.nordspam.com", Domain: true, Exit: ExitForm, URL: "https://www.nordspam.com/delist/", Terms: "https://www.nordspam.com/usage/", test: "test"},
	{ID: "spamhaus", Name: "Spamhaus", Mail: true, Zone: "zen.spamhaus.org", Consent: true, Exit: ExitForm, URL: spamhausCheck, Terms: spamhausTerms, test: "2.0.0.127", codes: zen},
	{ID: "spamhaus-dbl", Name: "Spamhaus DBL", Mail: true, Zone: "dbl.spamhaus.org", Domain: true, Consent: true, Exit: ExitForm, URL: spamhausCheck, Terms: spamhausTerms, test: "test", codes: dbl},
	{ID: "surbl", Name: "SURBL", Mail: true, Zone: "multi.surbl.org", Domain: true, Consent: true, Exit: ExitForm, URL: "https://surbl.org/surbl-analysis", Terms: "https://surbl.org/usage-policy", test: "test.surbl.org"},
	{ID: "uribl", Name: "URIBL", Mail: true, Zone: "multi.uribl.com", Domain: true, Consent: true, Exit: ExitForm, URL: "https://admin.uribl.com/", Terms: "https://uribl.com/about.shtml", test: "test.uribl.com", codes: uribl},
	{ID: "barracuda", Name: "Barracuda", Zone: "b.barracudacentral.org", Consent: true, Exit: ExitForm, URL: "https://www.barracudacentral.org/rbl/removal-request", Terms: "https://www.barracudacentral.org/account/register", test: "2.0.0.127"},
}

func zen(a netip.Addr) (Finding, bool) {
	b := a.As4()
	if b[1] != 0 || b[2] != 0 {
		return Finding{}, false
	}
	f := Finding{Exit: ExitForm, URL: spamhausCheck}
	switch c := b[3]; {
	case c == 2:
		f.ID, f.Name, f.Exit = "spamhaus-sbl", "Spamhaus SBL", ExitProvider
	case c == 3:
		f.ID, f.Name = "spamhaus-css", "Spamhaus CSS"
	case c >= 4 && c <= 7:
		f.ID, f.Name = "spamhaus-xbl", "Spamhaus XBL"
	case c == 9:
		f.ID, f.Name, f.Exit = "spamhaus-drop", "Spamhaus DROP", ExitProvider
	case c == 10 || c == 11:
		f.ID, f.Name = "spamhaus-pbl", "Spamhaus PBL"
	default:
		return Finding{}, false
	}
	return f, true
}

func dbl(a netip.Addr) (Finding, bool) {
	b := a.As4()
	return Finding{ID: "spamhaus-dbl", Name: "Spamhaus DBL", Exit: ExitForm, URL: spamhausCheck}, b[1] == 0 && b[2] == 1 && b[3] < 255
}

// uribl: conta solo l'elenco nero (2). Il grigio e il rosso segnalano domini nuovi o pubblicità, non spam certo.
func uribl(a netip.Addr) (Finding, bool) {
	b := a.As4()
	if b[1] != 0 || b[2] != 0 {
		return Finding{}, false
	}
	if b[3]&2 == 0 {
		return Finding{}, true
	}
	return Finding{ID: "uribl", Name: "URIBL", Exit: ExitForm, URL: "https://admin.uribl.com/"}, true
}

// refused: la lista ha risposto, ma per dire che non accetta la domanda. Non è mai una presenza in lista.
func refused(a netip.Addr) bool {
	b := a.As4()
	return a == netip.AddrFrom4([4]byte{127, 0, 0, 1}) || (b[1] == 255 && b[2] == 255) || a == netip.AddrFrom4([4]byte{127, 0, 1, 255})
}

// reverse: 203.0.113.25 diventa 25.113.0.203, come vogliono le liste.
func reverse(ip netip.Addr) string {
	p := strings.Split(ip.String(), ".")
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
	return strings.Join(p, ".")
}
