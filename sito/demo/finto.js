"use strict";
// Demo della pagina del programma: la vera finestra con dati inventati e risposte finte.
// Nessuna domanda alle liste e nessun invio: tutto resta in questa pagina e si perde chiudendola.
// DATI (liste, versione, testi, licenze) arriva da dati.js, creato da tools/demo.py.
{
  const H = 36e5, now = () => Date.now(), nove = new Date().setHours(9, 0, 0, 0), ultimo = nove < now() ? nove : nove - 24 * H, lingue = Object.keys(DATI.lingue);
  const cerca = (l, id) => DATI.liste.find((x) => x.id === id);
  const chiesta = location.hash.slice(1), browser = (navigator.language || "en").slice(0, 2);
  const set = { lang: lingue.includes(chiesta) ? chiesta : lingue.includes(browser) ? browser : "en", theme: "auto", auto: true, checkAt: "09:00", notify: true, background: true, autostart: true, installStats: true, dailyStats: false };
  const T = (l, k, v = {}) => (DATI.lingue[l][k] || k).replace(/\{(\w+)\}/g, (m, n) => v[n] ?? m);
  const attive = () => DATI.liste.filter((l) => l.on);
  const trovata = (id, nome, exit, list, chi, giorni) => ({ id, name: nome, exit, list, actor: chi, url: "#", domain: false, ip: "203.0.113.25", since: ultimo - giorni * 24 * H, stale: false, sent: null });
  const cause = (ok) => [{ id: "spf", state: "ok", code: "spf_ok", info: "v=spf1 ip4:203.0.113.25 -all" }, { id: "dkim", state: ok ? "ok" : "bad", code: ok ? "dkim_ok" : "dkim_none", info: "mail" }, { id: "dmarc", state: "warn", code: "dmarc_watch", info: "v=DMARC1; p=none" }, { id: "mx", state: "ok", code: "mx_ok", info: "mail.studiorossi.example" }, { id: "ptr", state: "ok", code: "ptr_ok", info: "mail.studiorossi.example" }];
  const casella = (id, email, ip, owner, findings, ok) => ({ id, email, domain: email.split("@")[1], ip, owner, selector: "mail", lastCheck: ultimo, causes: cause(ok), confirm: {}, fixedAt: 0, busy: false, findings });
  let caselle = [
    casella("a", "info@studiorossi.example", "203.0.113.25", "me", [trovata("psbl", "PSBL", "form", "psbl", "me", 1), trovata("spamcop", "SpamCop", "auto", "spamcop", "auto", 0), trovata("uceprotect1", "UCEPROTECT 1", "auto", "uceprotect1", "auto", 2)], false),
    casella("b", "ordini@cartolerianeri.example", "198.51.100.40", "provider", [trovata("mailspike", "Mailspike", "form", "mailspike", "provider", 0)], true),
    casella("c", "posta@officinabianchi.example", "198.51.100.7", "me", [], true)];
  caselle[0].confirm = { pass: true, av: true };
  const eventi = [["added", 72, ""], ["listed", 48, "UCEPROTECT 1"], ["listed", 24, "PSBL"]].map(([type, h, text]) => ({ t: now() - h * H, name: caselle[0].email, host: caselle[0].ip, type, text }));
  const manca = (b) => [...b.causes.filter((c) => c.state === "bad").map((c) => c.id), ...["pass", "av", "news"].filter((k) => !b.confirm[k])];
  const vista = () => caselle.map((b) => ({ ...b, missing: manca(b), next: set.auto ? ultimo + 24 * H : 0, results: attive().filter((l) => !l.domain).map((l) => ({ list: l.id, state: b.findings.some((f) => f.list === l.id) ? "listed" : "free" })) }));
  // Trova lo spam: messaggi inventati, nella lingua scelta.
  const OGGETTI = { it: ["Il tuo pacco è fermo: paga 1,99 €", "Fattura in allegato", "Offerta riservata a te", "pacco bloccato"], en: ["Your parcel is on hold: pay £1.99", "Invoice attached", "An offer just for you", "parcel on hold"], fr: ["Ton colis est bloqué : paie 1,99 €", "Facture en pièce jointe", "Une offre réservée pour toi", "colis bloqué"], pt: ["A tua encomenda está retida: paga 1,99 €", "Fatura em anexo", "Uma oferta só para ti", "encomenda retida"], es: ["Tu paquete está retenido: paga 1,99 €", "Factura adjunta", "Una oferta solo para ti", "paquete retenido"] };
  let poste = [];
  const perche = (code, info = "") => ({ code, info, points: 1 });
  const messaggi = () => { const o = OGGETTI[set.lang]; return [
    { uid: 1, level: "spam", from: "avvisi@consegne-rapide.example", name: "Express", subject: o[0], at: now() - 5 * H, reasons: [perche("fake", "consegne-rapide.example"), perche("words", o[3])] },
    { uid: 2, level: "spam", from: "contabile@forniture.example", name: "", subject: o[1], at: now() - 30 * H, reasons: [perche("listed", "198.51.100.99 (SpamCop, PSBL)"), perche("file", "fattura.pdf.exe")] },
    { uid: 3, level: "doubt", from: "news@negozio.example", name: "Shop", subject: o[2], at: now() - 50 * H, reasons: [perche("unsigned", "negozio.example"), perche("notme")] }]; };
  const posta = () => manda("mail", poste);
  const cercaSpam = (a) => { Object.assign(a, { busy: true, step: "read", done: 0, total: 214, moved: 0, undo: 0 }); posta(); let n = 0; const g = setInterval(() => { a.done = Math.min(214, (n += 54)); if (a.done === 214) { clearInterval(g); Object.assign(a, { busy: false, seen: 214, last: now(), list: messaggi().filter((m) => !fidati.includes(m.from)) }); } posta(); }, 350); };
  const fidati = [];
  const nuova = (email) => { let x = poste.find((p) => p.email === email); if (!x) { x = { email, host: "mail.example.com", saved: false, ready: true, list: [], err: "", where: "", junk: true, seen: -1, folder: "INBOX", folders: [{ id: "INBOX", name: "INBOX", kind: "inbox" }, { id: "Spam", name: "Spam", kind: "junk" }] }; poste.push(x); } return x; };
  const provaPosta = (fai, b) => {
    const email = (b.email || "").trim().toLowerCase(), a = poste.find((x) => x.email === email);
    if (fai === "open") return b.files.map((f) => ({ file: f.name, ...messaggi()[1] }));
    if (!/^\S+@\S+\.\S+$/.test(email)) no("e_email");
    if (fai === "connect") {
      if (/@(outlook|hotmail|live)\./.test(email) && !b.manual) return { ask: "web", web: "microsoft", need: "", help: "" };
      if (/@(gmail|googlemail)\./.test(email) && !b.manual && !b.password) return { ask: "web", web: "google", need: "app", help: "" };
      if (!b.password) return { ask: "password", need: /@(gmail|yahoo|icloud)\./.test(email) ? "app" : "", help: "" };
      if (b.manual && !b.host) no("m_e_hostname");
      cercaSpam(nuova(email)); return { email };
    }
    if (fai === "web") return new Promise((f) => setTimeout(() => { const x = nuova(email); x.web = /@g/.test(email) ? "google" : "microsoft"; cercaSpam(x); f({ email }); }, 1500)); // nella demo non si apre nessuna pagina
    if (fai === "trust") { fidati.push(email); poste.forEach((x) => { x.list = x.list.filter((m) => m.from !== email); }); posta(); return {}; }
    if (!a) return {};
    if (fai === "scan") { a.folder = b.folder || a.folder; a.junk = a.folder !== "Spam"; cercaSpam(a); }
    if (fai === "forget") { poste = poste.filter((x) => x !== a); posta(); }
    if (fai === "move") { a.via = a.list; a.list = a.list.filter((m) => !b.uids.includes(m.uid)); Object.assign(a, { moved: b.uids.length, undo: b.uids.length, where: b.to }); evento({ email, ip: "" }, "mail_" + b.to, T(set.lang, b.uids.length === 1 ? "m_mails_1" : "m_mails_n", { n: b.uids.length })); posta(); }
    if (fai === "undo") { a.list = a.via; Object.assign(a, { moved: 0, undo: 0 }); evento({ email, ip: "" }, "mail_back"); posta(); }
    return {};
  };
  const ascolta = {};
  const manda = (tipo, dati) => (ascolta[tipo] || []).forEach((f) => f({ data: JSON.stringify(dati) }));
  const mostra = () => manda("boxes", vista());
  const evento = (b, type, text = "") => { const e = { t: now(), name: b.email, host: b.ip, type, text }; eventi.push(e); manda("event", e); };
  const sistemate = (b) => { const ok = !manca(b).length; if (ok && !b.fixedAt) { b.fixedAt = now(); evento(b, "fixed"); } else if (!ok) b.fixedAt = 0; };
  const controlla = (b) => { b.busy = true; mostra(); setTimeout(() => { b.busy = false; b.lastCheck = now(); b.causes = cause(true); sistemate(b); mostra(); }, 1200); };
  const no = (k, v) => { throw new Error(T(set.lang, k, v)); };

  function rispondi(p, b, metodo) {
    const [a, id, fai] = p.split("/"), x = caselle.find((c) => c.id === id);
    if (a === "mail") return provaPosta(id, b);
    if (p === "state") return { version: DATI.versione, lang: set.lang, terms: 1, accepted: true, license: DATI.licenze[set.lang], boxes: vista(), events: eventi, lists: DATI.liste, maxBoxes: 20, maxMails: 500, mail: poste, canSave: true, dataDir: "demo", portable: true, update: {}, settings: set };
    if (p === "find") { if (!/^\S+@\S+\.\S+$/.test(b.email || "")) no("e_email"); return { email: b.email, found: { domain: b.email.split("@")[1], servers: [{ ip: "203.0.113.80", name: "", from: b.data ? "eml" : "spf" }], providers: [], selector: "mail" } }; }
    if (p === "boxes") {
      if (!/^\S+@\S+\.\S+$/.test(b.email || "")) no("e_email");
      if (caselle.some((c) => c.email === b.email && c.id !== b.id)) no("e_dup");
      let c = caselle.find((c) => c.id === b.id);
      if (!c) { c = casella("n" + now(), b.email, b.ip || "203.0.113.80", b.owner || "provider", [], true); c.lastCheck = 0; c.auto = !b.ip; caselle.push(c); evento(c, "added"); }
      Object.assign(c, { email: b.email, domain: b.email.split("@")[1], ip: b.ip || c.ip, owner: b.owner || c.owner }); controlla(c); return { id: c.id };
    }
    if (a === "boxes" && x) {
      const f = x.findings.find((f) => f.id === b.finding);
      if (metodo === "DELETE") { evento(x, "removed"); caselle = caselle.filter((c) => c !== x); mostra(); return {}; }
      if (fai === "check") { controlla(x); return {}; }
      if (fai === "confirm") { x.confirm[b.key] = b.on; sistemate(x); mostra(); return {}; }
      if (fai === "sent") { f.sent = b.on ? { at: now(), note: b.note || "" } : null; if (b.on) evento(x, "sent", f.name); mostra(); return {}; }
      if (fai === "letter") {
        const v = { ip: x.ip, list: f.name, url: "https://example.com", email: x.email, domain: x.domain, note: (b.note || "").trim() };
        if (f.actor === "provider") return { what: x.ip, subject: T(set.lang, "pv_subject", v), text: T(set.lang, "pv_text", v) + (v.note ? "\n\n" + v.note : "") };
        if (manca(x).length) no("e_locked"); if (!v.note) no("e_note");
        v.done = ["rq_pass", "rq_av", "rq_news"].map((k) => "- " + T("en", k)).concat("- " + T("en", "rq_auth", { what: "SPF, DKIM", domain: x.domain })).join("\n");
        return { what: x.ip, subject: T("en", "rq_subject", v), text: T("en", "rq_text", v) };
      }
    }
    if (p === "settings") { Object.assign(set, b); mostra(); return { settings: set }; }
    if (p === "lists") { cerca(0, b.id).on = b.on; mostra(); return { lists: DATI.liste }; }
    if (p === "applog") return { text: "" };
    if (p === "feedback/text") return { subject: `[Wolmuti Blacklist Monitor ${DATI.versione} BETA] ${b.tipo}`, text: b.messaggio };
    if (p === "update/check") return { available: false, message: T(set.lang, "upd_latest") };
    return {};
  }
  const vero = window.fetch.bind(window);
  window.fetch = async (u, o = {}) => {
    const s = String(u), l = /^lang\/(\w+)\.json$/.exec(s);
    if (l) return Response.json(DATI.lingue[l[1]]);
    if (s === "api/thirdparty") return new Response(DATI.componenti);
    if (!s.startsWith("api/")) return vero(u, o);
    await new Promise((r) => setTimeout(r, 120));
    try { return Response.json(await rispondi(s.slice(4), o.body ? JSON.parse(o.body) : {}, o.method)); } catch (e) { return Response.json({ error: e.message }, { status: 400 }); }
  };
  window.EventSource = class { addEventListener(t, f) { (ascolta[t] ||= []).push(f); } };
  window.open = () => null; // i siti delle liste non si aprono dalla demo
  // Manuale, esportazioni e siti delle liste non fanno parte della demo.
  document.addEventListener("click", (e) => { const a = e.target.closest("a[href]"); if (a && (/^api\//.test(a.getAttribute("href")) || a.target === "_blank" || a.protocol === "mailto:")) e.preventDefault(); }, true);
}
