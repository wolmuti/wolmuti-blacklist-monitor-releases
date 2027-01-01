"use strict";
// Wolmuti Blacklist Monitor - interfaccia. Nessuna dipendenza esterna. I testi sono solo in web/lang/*.json.
let S = null, D = {}, page = "home", sel = null, lang = "en";
const LANGS = [["it", "Italiano"], ["en", "English"], ["fr", "Français"], ["pt", "Português"], ["es", "Español"]];
// Quando i video sono pronti: aggiungere qui gli indirizzi, uno per lingua, es. { it: "https://…" }.
const VIDEO = [{ k: "video_intro", url: {} }, { k: "video_start", url: {} }];
const $ = (q, r = document) => r.querySelector(q), $$ = (q, r = document) => [...r.querySelectorAll(q)];
const T = (k, v) => (D[k] ?? k).replace(/\{(\w+)\}/g, (m, n) => (v && n in v ? v[n] : m));
const N = (k, n, v) => T(k + (n === 1 ? "_1" : "_n"), { n: num(n), ...v });
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const E = (k, v) => esc(T(k, v));
const P = {
  home: "M4 11l8-7 8 7v9h-5v-6H9v6H4z", mail: "M3 5h18v14H3zM3 7l9 6 9-6", log: "M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6",
  video: "M3 5h18v14H3zM10 9l5 3-5 3z", gear: "M4 7h10m4 0h2M4 17h2m4 0h10M16 5v4M8 15v4", chat: "M4 5h16v11H10l-5 4v-4H4z", power: "M12 3v9M6 6a8 8 0 1 0 12 0",
  plus: "M12 5v14M5 12h14", up: "M12 16V4M7 9l5-5 5 5M4 21h16", down: "M12 3v12M7 11l5 5 5-5M4 21h16", redo: "M20 11a8 8 0 1 0-2 6M20 5v6h-6", edit: "M4 20h4L19 9l-4-4L4 16z", trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13",
};
const ic = (n) => `<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="${P[n]}"/></svg>`;

async function api(path, body, method, signal) {
  let r;
  try { r = await fetch("api/" + path, body !== undefined || method ? { method: method || "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body ?? {}), signal } : {}); } catch { throw new Error(T("err_app_gone")); }
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || "HTTP " + r.status);
  return j;
}
const SEGNO = { ok: "✓ ", av: "! ", er: "× " };
const box = (c, h) => `<div class="x ${c}" role="${c === "er" ? "alert" : "status"}">${SEGNO[c]}${h}</div>`;
const tag = (c, h) => `<span class="tag ${c}">${SEGNO[c] || ""}${h}</span>`;
function toast(m, c = "av") { const d = document.createElement("div"); d.className = "x " + c; d.textContent = SEGNO[c] + m; $("#toasts").append(d); setTimeout(() => d.remove(), 5000); }
const act = async (fn) => { try { return await fn(); } catch (e) { toast(e.message, "er"); } };

/* ---------- formati ---------- */
const loc = () => ({ it: "it-IT", en: "en-GB", fr: "fr-FR", pt: "pt-PT", es: "es-ES" })[lang];
const num = (v) => Number(v).toLocaleString(loc());
const dt = (x) => new Date(x).toLocaleString(loc(), { day: "2-digit", month: "2-digit", year: "2-digit", hour: "2-digit", minute: "2-digit" });
const hour = (x) => new Date(x).toLocaleTimeString(loc(), { hour: "2-digit", minute: "2-digit" });
const midnight = (x) => new Date(x).setHours(0, 0, 0, 0);
// Oggi, ieri e domani si leggono meglio di una data.
function when(x) {
  const g = Math.round((midnight(x) - midnight(Date.now())) / 864e5), k = { 0: "today_at", 1: "tomorrow_at", "-1": "yesterday_at" }[g];
  return k ? T(k, { h: hour(x) }) : dt(x);
}
const opts = (a, v) => a.map(([k, l]) => `<option value="${esc(k)}"${String(k) === String(v) ? " selected" : ""}>${esc(l)}</option>`).join("");
const link = (u, t) => (/^https:\/\//.test(u) ? `<a href="${esc(u)}" target="_blank" rel="noopener">${esc(t)}</a>` : esc(t));

/* ---------- struttura ---------- */
const NAV = [["home", "home"], ["mail", "mail"], ["log", "log"], ["guide", "video"], ["settings", "gear"], ["support", "chat"], ["quit", "power"]];
const SUB = { edit: "home", box: "home" }; // pagine che stanno sotto una voce del menu
const dark = () => document.documentElement.dataset.theme === "dark";
const mark = () => "img/wolmuti-simbolo-" + (dark() ? "scuro" : "chiaro") + ".png";
function shell() {
  document.documentElement.lang = lang === "pt" ? "pt-PT" : lang;
  $("#app").innerHTML = `<div class="app"><div id="upd"></div><div class="cor"><aside><div class="nome"><img class="logo" src="${mark()}" alt="Wolmuti"><b class="m">Wolmuti Blacklist Monitor</b></div>
  <nav aria-label="${E("menu")}">${NAV.map((n) => (n ? `<button data-nav="${n[0]}"${n[0] === "support" ? ' class="fine"' : ""}>${ic(n[1])}<span>${E("nav_" + n[0])}</span>${n[0] === "home" ? '<span class="cnt" id="cnt" hidden></span>' : ""}</button>` : "<hr>")).join("")}</nav></aside><main id="main" tabindex="-1"></main></div>
  <footer class="pie"><span>${E("version")} ${esc(S.version)} · <span id="fu"></span></span><label>${E("language")}: <select id="flang">${opts(LANGS, lang)}</select></label></footer></div>`;
  $("#flang").onchange = (e) => setLang(e.target.value);
  updBar();
}
async function setLang(v) { if (await save({ lang: v })) { await reload(); shell(); go(page); } }
let later = "";
function updBar() {
  const u = S.update, e = $("#upd"); if (!e) return;
  const on = u && u.available;
  $("#fu").textContent = T(on ? "upd_ready_short" : u && u.version ? "upd_latest_short" : "beta_short");
  e.innerHTML = on && (u.busy || later !== u.version) ? `<div class="upd"><span>${E("upd_ready", { v: u.version })}</span><button class="btn" data-a="upd-install"${u.busy ? " disabled" : ""}>${u.busy ? esc(u.status || "…") : E("upd_now")}</button>${u.busy ? "" : `<button class="btn s" data-a="upd-later">${E("upd_later")}</button>`}</div>` : "";
}
const PAG = {};
function go(p) {
  if (p === "quit") return confirmBox(T("quit_t"), T("quit_x"), T("nav_quit"), async () => { await act(() => api("quit", {})); closed(); });
  page = p; $$("nav [data-nav]").forEach((b) => (b.dataset.nav === (SUB[p] || p) ? b.setAttribute("aria-current", "page") : b.removeAttribute("aria-current")));
  PAG[p](); $("#main").scrollTop = 0;
}
function closed() { document.body.innerHTML = `<div class="vuoto"><h1>Wolmuti Blacklist Monitor</h1><p>${E("closed")}</p></div>`; window.close(); }
const testa = (k, r = "") => `<div class="cima"><h1>${E(k)}</h1>${r}</div>`;
const card = (h, x) => `<section class="card">${h ? `<h2>${h}</h2>` : ""}${x}</section>`;
function confirmBox(title, text, yes, fn, danger) {
  modal(`<h1>${esc(title)}</h1><p>${esc(text)}</p><div class="az destra"><button class="btn s" data-a="close">${E("cancel")}</button><button class="btn${danger ? " r" : ""}" id="yes">${esc(yes)}</button></div>`, "picc");
  $("#yes").onclick = () => { closeModal(); fn(); };
  if (danger) $("#modal [data-a=close]").focus();
}
let back = null;
function modal(h, cls = "") {
  back = document.activeElement; $("#app").inert = true;
  $("#modal").innerHTML = `<div class="ov ${cls}"><div class="box ${cls}" role="dialog" aria-modal="true" aria-labelledby="mt">${h.replace("<h1", '<h1 id="mt"')}</div></div>`;
  const f = $("#modal input:not([type=checkbox]),#modal textarea,#modal .btn:not(.s):not(.r)"); f && f.focus();
}
function closeModal() { $("#modal").innerHTML = ""; $("#app").inert = false; back && back.isConnected && back.focus(); }

/* ---------- caselle: dati comuni alle pagine ---------- */
const byId = (id) => S.boxes.find((b) => b.id === id);
const known = (b) => b.results.filter((r) => r.state !== "unknown").length;
const listName = (id) => (S.lists.find((l) => l.id === id) || { name: id }).name;
// Una lista può rispondere per più server: in elenco compare una volta sola.
const listNames = (rs) => [...new Set(rs.map((r) => listName(r.list)))];
// Stato di una casella in una riga: classe del colore, testo.
function status(b) {
  if (b.busy) return ["nn", T("checking")];
  if (!b.lastCheck) return ["nn", T("never")];
  if (b.findings.length) return ["er", N("in_lists", b.findings.length)];
  if (!b.results.length) return ["av", T("no_active")];
  if (!known(b)) return ["av", T("no_answer_all")];
  return ["ok", T("clean")];
}
const stTag = (b) => { const [c, t] = status(b); return tag(c, esc(t)); };

/* ---------- inizio ---------- */
let mailTyped = "";
PAG.home = () => {
  const L = S.boxes, bad = L.filter((b) => b.findings.length);
  $("#main").innerHTML = `<div class="stretto"><div class="cima"><h1>${E("nav_home")} <span class="beta">BETA</span></h1></div>
  ${L.length ? (bad.length ? box("er", N("home_bad", bad.length)) : L.every((b) => known(b)) ? box("ok", E("home_ok")) : box("av", E("home_wait"))) : ""}
  <section class="card"><h2>${E(L.length ? "add_t" : "start_t")}</h2><form id="fh" class="linea" novalidate><input name="email" type="email" aria-label="${E("email")}" placeholder="${E("ph_mail")}" value="${esc(mailTyped)}" autocomplete="off" spellcheck="false"><button class="btn">${E("check_now")}</button></form><div id="fm"></div><p class="t">${E("start_x")}</p></section>
  ${L.length ? card(E("your_boxes"), L.map(riga).join("") + `<p class="t">${L[0].next ? E("next_check", { t: when(L[0].next) }) : E("s_off")}</p>`) : ""}
  <div class="card nota"><div class="chi"><h2>${E("mail_card_t")}</h2><p>${E("mail_card_x")}</p></div><button class="btn s" data-nav="mail">${ic("mail")}${E("mail_card_go")}</button></div>
  ${L.length ? offNote() : ""}</div>`;
  const f = $("#fh"); f.oninput = () => { mailTyped = f.email.value; };
  f.onsubmit = async (e) => {
    e.preventDefault(); const b = $(".btn", f); b.disabled = true;
    try { const r = await api("boxes", { email: f.email.value }); mailTyped = ""; sel = r.id; await reload(); go("box"); } catch (x) { b.disabled = false; $("#fm").innerHTML = box("er", esc(x.message)); f.email.focus(); }
  };
};
const riga = (b) => { const t = E(b.findings.length ? "see_todo" : "details"); return `<div class="riga"><div class="chi"><b>${esc(b.email)}</b>${b.lastCheck ? `<small class="b">${E("checked", { t: when(b.lastCheck) })}</small>` : ""}</div>${stTag(b)}<button class="btn s" data-a="open" data-id="${b.id}" aria-label="${t}: ${esc(b.email)}">${t}</button></div>`; };
// Le liste con condizioni restano spente finché l'utente non le conferma: va detto, altrimenti «libera» sembra dire di più.
const offNote = () => { const o = S.lists.filter((l) => !l.on); return o.length ? `<div class="card nota"><span class="chi">${E("off_note", { l: o.map((l) => l.name).join(", ") })}</span><button class="btn s" data-a="lists">${E("off_go")}</button></div>` : ""; };

/* ---------- una casella: risultato e che cosa fare ---------- */
const CONF = ["pass", "av", "news"];
const how = (f) => E("how_" + f.id.split("@")[0].replace(/-/g, "_"));
const actTag = (f, lock) => (f.sent ? tag("ok", E("st_sent")) : f.actor === "provider" ? tag("av", E("st_provider")) : lock ? tag("nn", E("st_locked")) : tag("av", E("st_ready")));
const fName = (b, f) => esc(f.name) + `<small class="b">${esc(f.domain ? T("the_domain", { d: b.domain }) : T("server", { ip: f.ip || b.ip }))}, ${E("since", { t: when(f.since) })}${f.stale ? ". " + E("stale") : ""}</small>`;
function causeRow(b, c) {
  const C = { ok: ["ok", "c_ok"], warn: ["av", "c_warn"], bad: ["er", "c_bad"], unknown: ["av", "c_unk"] };
  const prov = c.id === "ptr" && b.owner === "provider" && c.state !== "ok", [k, t] = prov ? ["av", "c_prov"] : C[c.state];
  return `<div class="riga alta"><div class="chi"><h3>${E("t_" + c.id)}</h3><p class="t">${E("cx_" + c.code, { ip: b.ip, d: b.domain, i: c.info || "" })}</p>${c.info && ["spf", "dmarc"].includes(c.id) ? `<code>${esc(c.info)}</code>` : ""}</div>${tag(k, E(t))}</div>`;
}
let reqSel = null; const notes = {}; // testo scritto per ogni lista, tenuto finché la finestra è aperta
const step = (n, k, ok, x) => `<section class="card passo"><h2><span class="n${ok ? " ok" : ""}">${ok ? "✓" : n}</span>${E(k)}</h2>${x}</section>`;
PAG.box = () => {
  const b = byId(sel); if (!b) return go("home");
  const F = b.findings, ask = F.filter((f) => f.actor !== "auto"), auto = F.filter((f) => f.actor === "auto"), lock = b.missing.length > 0, unk = b.results.filter((r) => r.state === "unknown"), free = b.results.filter((r) => r.state === "free");
  let msg = "";
  if (F.length) msg = box("er", N("res_bad", F.length) + " " + E("res_bad_x"));
  else if (b.busy) msg = `<div class="x nn" role="status">${E("checking_x")}</div>`;
  else if (b.lastCheck && b.results.length && known(b)) msg = box("ok", E("res_ok", { t: when(b.lastCheck) }));
  else if (b.lastCheck) msg = box("av", E(b.results.length ? "res_none" : "no_active"));
  const bad = b.causes.filter((c) => c.state !== "ok"), good = b.causes.filter((c) => c.state === "ok");
  const goodBox = good.length ? `<details><summary>${N("good", good.length)}</summary>${good.map((c) => causeRow(b, c)).join("")}</details>` : "";
  const dns = bad.some((c) => c.id !== "ptr") ? `<p class="t spazio">${E("dns_x")} <button class="testo" data-nav="guide">${E("dns_go")}</button></p>` : "";
  let todo = "";
  if (ask.length) {
    if (!ask.some((f) => f.id === reqSel)) reqSel = (ask.find((f) => !f.sent) || ask[0]).id;
    const own = ask.some((f) => !f.domain && f.exit !== "provider") || b.owner === "me" && ask.some((f) => !f.domain);
    todo = step(1, "s1_t", !lock, `<p class="t">${E("s1_x")}</p>${bad.map((c) => causeRow(b, c)).join("")}${dns}<div class="spazio">${CONF.map((k) => `<label class="c"><input type="checkbox" data-conf="${k}"${b.confirm[k] ? " checked" : ""}><span><b>${E("k_" + k)}</b><small class="b">${E("k_" + k + "_x")}</small></span></label>`).join("")}</div>${goodBox}`)
    + step(2, "s2_t", ask.every((f) => f.sent), `${own ? `<label class="campo scelta">${E("owner_l")}<select id="own">${opts([["provider", T("own_provider")], ["me", T("own_me")]], b.owner)}</select></label><p class="t">${E("owner_x")}</p>` : ""}${ask.map((f) => `<div class="richiesta"><button class="voce" data-req="${esc(f.id)}" aria-expanded="${f.id === reqSel}"><span class="chi"><b>${fName(b, f)}</b></span>${actTag(f, lock && f.actor === "me")}</button>${f.id === reqSel ? reqForm(b, f, lock) : ""}</div>`).join("")}`);
  }
  if (auto.length) todo += step(ask.length ? 3 : 1, "s3_t", false, `<p class="t">${E("auto_x")}</p>${auto.map((f) => `<div class="riga alta"><div class="chi"><b>${fName(b, f)}</b><p class="t">${how(f)}</p></div>${tag("av", E("st_wait"))}</div>`).join("")}`);
  if (!ask.length && b.causes.length && !b.big) todo += card(E(bad.length ? "prevent_t" : "prevent_ok"), `${bad.map((c) => causeRow(b, c)).join("")}${dns}${goodBox}`);
  const ips = [b.ip, ...(b.more || [])].filter(Boolean);
  const oth = b.results.length ? card("", `<details${unk.length && !free.length ? " open" : ""}><summary>${E("lists_t")}: ${N("free", listNames(free).length)}${unk.length ? ", " + N("silent", listNames(unk).length) : ""}</summary>${free.length ? `<p class="t">${esc(listNames(free).join(", "))}</p>` : ""}${[...new Map(unk.map((r) => [r.list, r])).values()].map((r) => `<p class="t"><b>${esc(listName(r.list))}</b>: ${E("why_" + r.why)}</p>`).join("")}${unk.length ? `<p class="t">${E("unknown_x")}</p>` : ""}</details><details><summary>${E("servers_t")}: ${ips.length ? esc(ips.join(", ")) : E("no_server")}</summary><p class="t">${E(b.auto ? "servers_auto" : "servers_hand")}</p>${(b.services || []).length ? `<p class="t">${E("services_x", { p: b.services.join(", ") })}</p>` : ""}<div class="az"><button class="btn s" data-a="edit">${ic("edit")}${E("edit_server")}</button></div></details>`) : "";
  $("#main").innerHTML = `<div class="stretto"><button class="testo" data-nav="home">← ${E("nav_home")}</button><div class="cima"><h1 class="mail">${esc(b.email)}</h1><button class="btn s" data-a="check" data-id="${b.id}"${b.busy ? " disabled" : ""}>${ic("redo")}${E(b.busy ? "checking" : "recheck")}</button></div>${msg}${b.big ? `<div class="card nota"><span class="chi">${E("big_x", { d: b.domain })}</span><button class="btn s" data-nav="mail">${E("mail_card_go")}</button></div>` : ""}${todo}${oth}${b.lastCheck ? offNote() : ""}<div class="az"><button class="btn r" data-a="del">${ic("trash")}${E("remove")}</button></div></div>`;
  $$("[data-conf]").forEach((x) => (x.onchange = () => act(async () => { try { await api(`boxes/${b.id}/confirm`, { key: x.dataset.conf, on: x.checked }); } catch (e) { x.checked = !x.checked; throw e; } })));
  $$("[data-req]").forEach((x) => (x.onclick = () => { reqSel = x.dataset.req; const y = $("#main").scrollTop; PAG.box(); $("#main").scrollTop = y; $(`[data-req="${CSS.escape(reqSel)}"]`).focus({ preventScroll: true }); }));
  const o = $("#own"); if (o) o.onchange = () => act(async () => { await api("boxes", { id: b.id, email: b.email, ip: b.ip, selector: b.selector, owner: o.value }); await reload(); PAG.box(); });
  wireReq(b, ask.find((f) => f.id === reqSel));
};
function reqForm(b, f, lock) {
  const why = f.reason ? `<p class="t">${E("reason")}: ${esc(f.reason)}</p>` : "", top = `<p>${how(f)} ${link(f.url, T("official"))}</p>${why}`;
  if (f.actor === "me" && lock) return `<div class="dentro">${top}${box("av", E("rq_locked"))}</div>`;
  const prov = f.actor === "provider", n = notes[b.id + f.id] ?? (f.sent ? f.sent.note : "");
  return `<form id="rf" class="dentro">${top}<label class="campo">${E(prov ? "note_prov" : "note_l")}<textarea name="note" rows="3" maxlength="1500">${esc(n)}</textarea></label><p class="t">${E(prov ? "note_prov_x" : "note_x")}</p><div id="rt"></div>
  ${prov ? "" : `<p class="t">${E("once")}</p>`}<div class="az"><button class="btn">${E(prov ? "copy_only" : "copy_open")}</button><button type="button" class="btn s" data-a="seereq">${E("see_text")}</button>${f.sent ? `<button type="button" class="btn s" data-a="unsent">${E("not_sent")}</button><small>${E("sent_at", { t: when(f.sent.at) })}</small>` : `<button type="button" class="btn s" data-a="sent">${E("i_sent")}</button>`}</div></form>`;
}
function wireReq(b, f) {
  const e = $("#rf"); if (!e || !f) return; const id = f.id, note = () => e.note.value;
  e.note.oninput = () => { notes[b.id + id] = note(); };
  const get = () => api(`boxes/${b.id}/letter`, { finding: id, note: note() });
  const show = (r, x) => { $("#rt").innerHTML = (x || "") + `<div class="lettera" tabindex="0">${esc(r.subject + "\n\n" + r.text)}</div>`; };
  const ko = (x) => { $("#rt").innerHTML = box("er", esc(x.message)); };
  A.seereq = async () => { try { show(await get()); } catch (x) { ko(x); } };
  A.sent = async () => { try { await api(`boxes/${b.id}/sent`, { finding: id, note: note(), on: true }); toast(T("marked"), "ok"); } catch (x) { ko(x); } };
  A.unsent = () => act(() => api(`boxes/${b.id}/sent`, { finding: id, on: false }));
  e.onsubmit = async (v) => {
    v.preventDefault();
    try {
      const r = await get(); let ok = true;
      try { await navigator.clipboard.writeText(r.subject + "\n\n" + r.text); } catch { ok = false; } // prima di aprire il sito: dopo, la finestra non è più in primo piano
      show(r, box(ok ? "ok" : "av", E(ok ? "copied" : "copy_ko", { s: r.what }))); if (f.actor === "me") window.open(f.url, "_blank", "noopener");
    } catch (x) { ko(x); }
  };
}

/* ---------- server scelto a mano ---------- */
let form = null; // { id, email, ip, owner, selector, found }
PAG.edit = () => {
  const f = form; if (!f) return go("home"); const F = f.found;
  $("#main").innerHTML = `<div class="stretto">${testa("edit_server")}<form id="fa" novalidate>
  ${card(E("find_eml"), `<p class="t">${E("find_eml_x")}</p><div class="az"><button type="button" class="btn s" data-a="pickeml">${ic("up")}${E("choose_eml")}</button></div><input type="file" id="eml" accept=".eml,.txt,message/rfc822" hidden><div id="fm">${F ? box("ok", E("from_eml") + ": " + esc(F.servers[0].ip)) : ""}</div>`)}
  ${card(E("by_hand"), `<div class="campi"><label class="campo">${E("ip_l")}<input name="ip" value="${esc(f.ip)}" placeholder="203.0.113.25" inputmode="decimal" autocomplete="off" spellcheck="false"></label><label class="campo">${E("sel_l")}<input name="selector" value="${esc(f.selector)}" placeholder="default" autocomplete="off" spellcheck="false"></label></div><p class="t">${E("ip_x")} ${E("sel_x")}</p>`)}
  <div id="fe"></div><div class="az"><button class="btn">${E("save_check")}</button><button type="button" class="btn s" data-a="canceledit">${E("cancel")}</button></div></form></div>`;
  const e = $("#fa"); e.oninput = () => { for (const k of ["ip", "selector"]) form[k] = e[k].value; };
  $("#eml").onchange = async (v) => {
    const x = v.target.files[0]; if (!x) return; v.target.value = "";
    try { const r = await api("find", { email: f.email, data: await b64(x) }); Object.assign(f, { found: r.found, ip: r.found.servers[0].ip, selector: r.found.selector || f.selector }); if (form === f && page === "edit") PAG.edit(); } catch (x) { $("#fm").innerHTML = box("er", esc(x.message)); }
  };
  e.onsubmit = async (v) => {
    v.preventDefault(); const b = $(".az:last-child .btn", e); b.disabled = true;
    try { await api("boxes", { id: f.id, email: f.email, ip: f.ip, owner: f.owner, selector: f.selector }); form = null; await reload(); go("box"); } catch (x) { b.disabled = false; $("#fe").innerHTML = box("er", esc(x.message)); }
  };
};
// b64 legge l'inizio di un file: basta per giudicare un'email, anche con allegati grandi.
async function b64(f) { const b = new Uint8Array(await f.slice(0, 1 << 20).arrayBuffer()); let s = ""; for (let i = 0; i < b.length; i += 32768) s += String.fromCharCode(...b.subarray(i, i + 32768)); return btoa(s) || "IA=="; }

/* ---------- trova lo spam ---------- */
let mf = { email: "", password: "", host: "", manual: false, port: "993", sec: "tls", user: "", remember: false, need: "", help: "", web: "", pw: false, site: false, days: "30", open: false, via: "" }, emls = null, mailMsg = "";
let mbox = "", mtab = "spam", run = null; // casella mostrata, scheda aperta, richieste in corso { a, b }
const dove = {}; // cartella scelta per ogni casella, prima di cercare
const FOLD = (a) => [["*", T("w_both")], ...(a.folders && a.folders.length ? a.folders : [{ id: "INBOX", kind: "inbox" }]).map((f) => [f.id, f.kind === "inbox" ? T("m_inbox") : f.kind === "junk" ? T("m_spamdir") : f.name])];
const DAYS = () => [["7", T("d_7")], ["30", T("d_30")], ["90", T("d_90")], ["365", T("d_365")]];
const curMail = () => S.mail.find((m) => m.email === mbox) || S.mail[0];
// Scelte dell'utente, valide fino alla ricerca successiva: i messaggi (già spuntato solo lo spam) e le liste (nessuna).
const picks = {}, wpicks = {}, aperti = new Set();
const pickOf = (o, a, first) => { const k = a.email + " " + a.last; return o[k] || (o[k] = new Set(first(a))); };
const picked = (a) => pickOf(picks, a, () => a.list.filter((m) => m.level === "spam").map((m) => m.id));
const wpicked = (a) => pickOf(wpicks, a, () => []);
const chosen = (a) => a.list.filter((m) => picked(a).has(m.id)).map((m) => m.id);
const wchosen = (a) => a.who.filter((w) => wpicked(a).has(w.key) && w.how).map((w) => w.key);
const reasons = (l) => `<ul class="motivi">${l.map((r) => `<li>${E("r_" + r.code, { i: r.info || "" })}</li>`).join("")}</ul>`;
// Il rischio si legge dal numero, dal segno e dalla parola: il colore da solo non basta.
function rischio(n) { const [c, k] = n >= 80 ? ["er", "w_high"] : n >= 50 ? ["av", "w_mid"] : ["ok", "w_low"]; return `<span class="rischio ${c}" role="img" aria-label="${E("w_risk", { n })}, ${E(k)}" title="${E("w_risk_x")}"><b>${E("w_pc", { n })}</b><small>${SEGNO[c]}${E(k)}</small></span>`; }
const SCH = ["spam", "who", "req"];
PAG.mail = () => {
  const a = curMail(), add = !a || mf.open, l = $("#elenco"), y = l && l.dataset.di === (a && a.email + mtab) ? l.scrollTop : 0;
  $("#main").innerHTML = `<div class="stretto">${testa("nav_mail", add || S.mail.length >= S.maxBoxes ? "" : `<button class="btn s" data-a="mailadd">${ic("plus")}${E("m_other")}</button>`)}
  ${add ? connectCard(!!a) : mailCard(a)}
  <section class="card" id="drop"><h2>${E("m_eml_t")}</h2><p>${E("m_eml_x")}</p><div class="az"><button class="btn s" data-a="pickmails">${ic("up")}${E("m_eml_go")}</button></div><input type="file" id="emls" accept=".eml,.txt,message/rfc822" multiple hidden><div id="er">${emls || ""}</div><details><summary>${E("m_eml_how")}</summary><p>${E("m_eml_how_x")}</p></details></section>
  <section class="card"><h2>${E("w_tips_t")}</h2><p class="righe">${E("w_tips_x")}</p><p class="t">${E("w_leak")}</p><div class="az"><a class="btn s" href="https://haveibeenpwned.com/" target="_blank" rel="noopener noreferrer">${E("w_leak_go")}</a></div></section>
  <p class="t">${E("m_privacy")}</p></div>`;
  if (y) $("#elenco") && ($("#elenco").scrollTop = y);
  wireMail();
};
const PROV = { google: "Google", microsoft: "Microsoft" };
let waiting = null; // accesso in corso nel browser
function connectCard(more) {
  const web = mf.web && !mf.pw && !mf.manual, man = mf.manual, via = man ? "manual" : mf.web || mf.via;
  const tipi = `<p>${E("m_con_x")}</p><div class="tipi" role="group" aria-label="${E("m_con_t")}">${[["google", "v_google"], ["microsoft", "v_ms"], ["other", "v_other"], ["manual", "v_man"]].map(([v, k]) => `<button type="button" class="tipo" data-a="tipo" data-via="${v}" aria-pressed="${via === v}"><b class="m">${via === v ? SEGNO.ok : ""}${E(k)}</b><small>${E(k + "_x")}</small></button>`).join("")}</div>`;
  if (!via) return `<section class="card"><h2>${E("m_con_t")}</h2>${tipi}${more ? `<div class="az"><button type="button" class="btn s" data-a="mailcancel">${E("cancel")}</button></div>` : ""}</section>`;
  return `<section class="card"><h2>${E("m_con_t")}</h2>${tipi}<form id="mc" autocomplete="off" novalidate class="spazio"><div class="campi"><label class="campo">${E("email")}<input name="email" type="email" value="${esc(mf.email)}" placeholder="${E("ph_mail")}" list="mie" autocomplete="off" spellcheck="false"></label>${web ? "" : `<label class="campo">${E(mf.need === "app" && !man ? "m_pass_app" : "m_pass")}<input name="password" type="password" value="${esc(mf.password)}" autocomplete="new-password"></label>`}<label class="campo">${E("m_days")}<select name="days">${opts(DAYS(), mf.days)}</select></label></div><datalist id="mie">${S.boxes.map((b) => `<option value="${esc(b.email)}">`).join("")}</datalist>
  ${man ? `<div class="campi spazio"><label class="campo">${E("m_host")}<input name="host" value="${esc(mf.host)}" placeholder="imap.example.com" autocomplete="off" spellcheck="false"></label><label class="campo">${E("m_sec")}<select name="sec">${opts([["tls", T("m_sec_tls")], ["starttls", T("m_sec_start")]], mf.sec)}</select></label><label class="campo">${E("m_port")}<input name="port" inputmode="numeric" maxlength="5" value="${esc(mf.port)}" autocomplete="off"></label><label class="campo">${E("m_user")}<input name="user" value="${esc(mf.user)}" placeholder="${E("m_user_x")}" autocomplete="off" spellcheck="false"></label></div><p class="t">${E("m_host_x")}</p>` : ""}
  ${web ? `<p class="spazio">${E("m_web_x", { p: PROV[mf.web] })}</p>${mf.web === "google" ? box("av", E("m_web_google")) : ""}` : man ? "" : mf.site ? box("av", E("m_site")) : mf.need === "app" ? box("av", E("m_app") + (mf.help ? " " + link(mf.help, T("m_app_how")) : "")) : `<p class="t">${E("m_2fa")}${mf.help ? " " + link(mf.help, T("m_app_how")) : ""}</p>`}
  ${S.canSave ? `<label class="c"><input type="checkbox" name="remember"${mf.remember ? " checked" : ""}><span>${E(web ? "m_keep" : "m_remember")}<small class="b">${E(web ? "m_keep_x" : "m_remember_x")}</small></span></label>` : ""}<div id="me">${mailMsg}</div><div class="az"><button class="btn"${mf.site && !web && !man ? " disabled" : ""}>${web ? E("m_web_go", { p: PROV[mf.web] }) : E("m_go")}</button>${mf.web && mf.need === "app" && !man ? `<button type="button" class="btn s" data-a="mailpw">${web ? E("m_web_pw") : E("m_web_go", { p: PROV[mf.web] })}</button>` : ""}${more ? `<button type="button" class="btn s" data-a="mailcancel">${E("cancel")}</button>` : ""}</div></form></section>`;
}
function mailCard(a) {
  for (const k of ["list", "who", "reqs"]) a[k] = a[k] || [];
  const q = (n) => `data-a="${n}" data-mail="${esc(a.email)}"`, full = a.seen >= 0 && !a.busy;
  let h = "";
  if (a.err) h += box("er", esc(a.err));
  if (a.busy) h += `<div class="x nn" role="status">${a.step === "move" ? E("m_moving") : a.total ? E("m_reading", { a: num(a.done), b: num(a.total) }) : E("m_opening")}</div>${a.total ? `<progress max="${a.total}" value="${a.done}" aria-label="${E("m_opening")}"></progress>` : ""}`;
  else {
    if (a.moved) h += `<div class="x ok nota" role="status"><span class="chi">${SEGNO.ok}${N(a.where === "junk" ? "m_junked" : "m_trashed", a.moved)}</span>${a.undo ? `<button class="btn s" ${q("mailundo")}>${E("m_undo")}</button>` : ""}</div>`;
    if (!full && !a.err) h += `<p class="spazio">${E("w_scan_first")}</p>`;
  }
  if (run) h += `<div class="x nn" role="status">${E("w_working", { a: num(run.a), b: num(run.b) })}</div><progress max="${run.b}" value="${run.a}" aria-label="${E("w_tab_req")}"></progress>`;
  if (full || a.reqs.length && !a.busy) {
    const cont = { spam: a.list.length, who: a.who.length, req: a.reqs.length };
    h += `<div class="schede" role="tablist">${SCH.map((t) => `<button role="tab" id="t-${t}" data-tab="${t}" aria-selected="${t === mtab}" aria-controls="pan" tabindex="${t === mtab ? 0 : -1}">${E("w_tab_" + t)}${full || t === "req" ? ` <span class="num">${num(cont[t])}</span>` : ""}</button>`).join("")}</div><div id="pan" role="tabpanel" aria-labelledby="t-${mtab}">${mtab === "req" ? reqTab(a) : full ? (mtab === "who" ? whoTab : spamTab)(a) : ""}</div>`;
  }
  const search = a.ready ? `<label class="campo">${E("m_where")}<select data-folder="${esc(a.email)}"${a.busy ? " disabled" : ""}>${opts(FOLD(a), dove[a.email] || a.folder || "*")}</select></label><label class="campo">${E("m_days")}<select data-days="${esc(a.email)}"${a.busy ? " disabled" : ""}>${opts(DAYS(), mf.days)}</select></label>` : "";
  const go = a.ready ? `<button class="btn${full ? " s" : ""}" ${q("mailscan")}${a.busy ? " disabled" : ""}>${ic("redo")}${E("m_go")}</button>` : `<button class="btn" ${q("mailpass")}${a.busy ? " disabled" : ""}>${E(a.web ? "m_web_re" : "m_enter")}</button>`;
  return `<section class="card" aria-busy="${a.busy}"><div class="campi"><label class="campo">${E("w_box")}<select id="mbox">${opts(S.mail.map((m) => [m.email, m.email]), a.email)}</select></label>${search}</div><div class="az">${go}<button class="btn s" ${q("mailforget")}${a.busy ? " disabled" : ""}>${E("m_forget")}</button></div>${h}</section>`;
}
const capNote = (a) => (a.seen >= S.maxMails ? ` ${E("m_cap", { m: num(S.maxMails) })}` : "");
const scorri = (a, label, h) => `<div class="elenco" id="elenco" data-di="${esc(a.email + mtab)}" tabindex="0" role="group" aria-label="${E(label)}">${h}</div>`;
function spamTab(a) {
  const P = picked(a), n = chosen(a).length, sp = a.list.filter((m) => m.level === "spam").length;
  if (!a.list.length) return `<p>${N("m_none", a.seen)}${capNote(a)}</p>`;
  const row = (m) => `<div class="riga alta"><label class="c chi"><input type="checkbox" data-uid="${m.id}"${P.has(m.id) ? " checked" : ""}>${rischio(m.risk)}<span><b>${esc(m.subject || T("m_nosub"))}</b><small class="b">${esc(m.name && m.name !== m.from ? m.name + " <" + m.from + ">" : m.from)}${m.at ? ", " + when(m.at) : ""}${m.dir === "junk" ? ", " + E("m_spamdir") : ""}</small>${reasons(m.reasons)}</span></label>${m.from ? `<button class="btn s" data-a="trust" data-from="${esc(m.from)}">${E("m_not")}</button>` : ""}</div>`;
  const inbox = a.list.some((m) => P.has(m.id) && m.dir !== "junk");
  return `<p>${N("m_seen", a.seen)} ${E("w_found", { a: num(sp), b: num(a.list.length - sp) })}${capNote(a)}</p><p class="t">${E("w_risk_x")} ${E("m_doubt_x")}</p><label class="c"><input type="checkbox" id="tutti"${n === a.list.length ? " checked" : ""}><span>${E("w_all")}</span></label>${scorri(a, "w_tab_spam", a.list.map(row).join(""))}
  <div class="az"><button class="btn r" data-a="mailmove" data-to="trash"${n ? "" : " disabled"}>${ic("trash")}${E("m_trash", { n: num(n) })}</button>${a.junk ? `<button class="btn s" data-a="mailmove" data-to="junk"${inbox ? "" : " disabled"}>${E("m_junk")}</button>` : ""}</div>`;
}
// Ultima richiesta fatta a un mittente, e se dopo il tempo concesso scrive ancora.
const reqOf = (a, k) => a.reqs.filter((r) => r.key === k).sort((x, y) => y.at - x.at)[0];
const ancora = (a, w, r) => r && w && w.last > r.at + a.waited;
function whoTab(a) {
  if (!a.who.length) return `<p>${E("w_who_none")}</p>`;
  const P = wpicked(a), n = wchosen(a).length, off = run ? " disabled" : "";
  const row = (w) => {
    const r = reqOf(a, w.key), no = ancora(a, w, r), k = `data-key="${esc(w.key)}"`, nome = w.name && w.name !== w.key ? w.name : w.key;
    const info = [E(w.kind === "news" ? "w_news" : "w_service"), w.count ? N("w_count", w.count) : "", w.last ? E("w_last", { t: when(w.last) }) : ""].filter(Boolean).join(", ");
    return `<div class="riga alta"><div class="chi"><div class="testa">${w.how ? `<input type="checkbox" data-who="${esc(w.key)}" aria-label="${esc(nome)}"${P.has(w.key) ? " checked" : ""}>` : ""}${rischio(w.risk)}<div><b>${esc(nome)}</b><small class="b">${nome !== w.key ? esc(w.key) + ". " : ""}${info}</small>${w.signup ? `<small class="b">${E("w_signup", { s: w.signup, t: dt(w.since) })}</small>` : ""}${w.tag ? `<small class="b">${E("w_tag", { t: w.tag })}</small>` : ""}${w.how ? "" : `<small class="b">${E("w_noway")}</small>`}</div></div>
    ${r ? `<p class="stato">${no ? tag("er", E("w_again")) : tag("ok", E("w_sent", { t: dt(r.at) }))}${no ? ` <small>${E("w_again_x")}</small>` : ""}</p>` : ""}${w.blocked ? `<p class="stato">${tag("nn", E("w_blocked"))}</p>` : ""}
    <details data-det="${esc(w.key)}"${aperti.has(w.key) ? " open" : ""}><summary>${E("w_more")}</summary><div class="az"><button class="btn s" data-a="werase" ${k}>${E("w_erase")}</button><button class="btn s" data-a="wblock" ${k}>${E(w.blocked ? "w_unblock" : "w_block")}</button>${w.count ? `<button class="btn s" data-a="wtrash" ${k}>${ic("trash")}${E("w_trash", { n: num(w.count) })}</button>` : ""}</div>${w.mails.map((m) => `<div class="riga piccola">${rischio(m.risk)}<span class="chi">${esc(m.subject || T("m_nosub"))}<small class="b">${m.at ? when(m.at) : ""}</small></span></div>`).join("")}</details></div>${w.how ? `<button class="btn s" data-a="wout" ${k}${off}>${E("w_out")}</button>` : ""}</div>`;
  };
  const can = a.who.filter((w) => w.how).length;
  return `<p>${E("w_who_x")}</p>${can ? `<label class="c"><input type="checkbox" id="tutte"${n === can ? " checked" : ""}><span>${E("w_all")}</span></label>` : ""}${scorri(a, "w_tab_who", a.who.map(row).join(""))}${can ? `<div class="az"><button class="btn" data-a="wouts"${n && !run ? "" : " disabled"}>${E("w_out_n", { n: num(n) })}</button></div>` : ""}`;
}
function reqTab(a) {
  if (!a.reqs.length) return `<p>${E("w_req_none")}</p>`;
  const st = (r) => { const w = a.who.find((x) => x.key === r.key); return ancora(a, w, r) ? tag("er", E("w_s_again")) : a.seen >= 0 && a.last > r.at + a.waited && ["*", "INBOX"].includes(a.folder || "*") ? tag("ok", E("w_s_quiet")) : tag("nn", E("w_s_wait")); };
  return `<p class="t">${E("w_req_x")}</p>${scorri(a, "w_tab_req", `<table><thead><tr><th>${E("w_col_who")}</th><th>${E("w_col_what")}</th><th>${E("w_col_when")}</th><th>${E("w_col_state")}</th></tr></thead><tbody>${[...a.reqs].sort((x, y) => y.at - x.at).map((r) => `<tr><td class="largo">${esc(r.name || r.key)}${r.name && r.name !== r.key ? `<small class="b">${esc(r.key)}</small>` : ""}</td><td class="largo">${E("w_t_" + r.type)}<small class="b">${E("w_h_" + r.how)}</small></td><td>${dt(r.at)}</td><td>${st(r)}</td></tr>`).join("")}</tbody></table>`)}`;
}
// Chiede alle liste scelte di togliere l'utente, una alla volta. Ciò che il programma non può fare da solo lo mostra alla fine.
function rimuovimi(a, keys) {
  if (!keys.length || run) return;
  confirmBox(keys.length === 1 ? T("w_out_q_1", { n: 1 }) : N("w_out_q", keys.length), T("w_out_x"), T("w_out"), async () => {
    const todo = [], ko = [], name = (k) => { const w = a.who.find((x) => x.key === k); return (w && w.name) || k; }; let ok = 0;
    run = { a: 0, b: keys.length };
    for (const k of keys) {
      run.a++; if (page === "mail" && !$("#modal .ov")) redraw();
      try { const r = await api("mail/unsub", { email: a.email, key: k }); if (r.open) todo.push({ k, how: r.how, open: r.open, name: name(k) }); else ok++; wpicked(a).delete(k); } catch (e) { ko.push(name(k) + ": " + e.message); }
    }
    run = null; if (page === "mail") PAG.mail();
    if (!todo.length && !ko.length) return toast(ok === 1 ? T("w_out_ok", { n: name(keys[0]) }) : T("w_some", { n: num(ok) }), "ok");
    if ($("#modal .ov")) return toast(T("w_rest_x")); // l'utente sta facendo altro: trova tutto ancora nell'elenco
    finisci(a, todo, (ok ? box("ok", ok === 1 && keys.length === 1 ? E("w_out_ok", { n: name(keys[0]) }) : E("w_some", { n: num(ok) })) : "") + ko.map((t) => box("er", esc(t))).join(""));
  });
}
const sicuro = (u) => /^(https:\/\/|mailto:)/i.test(u);
function finisci(a, todo, sopra, tipo = "unsub") {
  const one = todo.length === 1 && !sopra, t = todo[0];
  const host = (u) => { try { return new URL(u).hostname; } catch { return ""; } };
  modal(`<h1>${E(!one ? "w_rest_t" : t.how === "web" ? "w_web_t" : "w_mail_t")}</h1>${sopra}${todo.length ? `<p>${!one ? E("w_rest_x") : t.how === "web" ? E("w_web_x", { n: t.name }) : E("w_mail_x")}</p>` : ""}${todo.filter((x) => sicuro(x.open)).map((x, i) => `<div class="riga alta"><div class="chi"><b>${esc(x.name)}</b>${one ? "" : `<small class="b">${x.how === "web" ? E("w_web_x", { n: x.name }) : E("w_mail_x")}</small>`}<div class="az spazio"><a class="btn${one ? "" : " s"}" href="${esc(x.open)}" target="_blank" rel="noopener noreferrer">${x.how === "web" ? E("w_web_go", { h: host(x.open) }) : E("w_mail_go")}</a><button class="btn s" data-fatto="${i}">${E("w_web_done")}</button></div></div></div>`).join("")}<div class="az destra"><button class="btn s" data-a="close">${E("close")}</button></div>`);
  $$("[data-fatto]").forEach((b) => (b.onclick = () => act(async () => { const x = todo[+b.dataset.fatto]; b.disabled = true; try { await api("mail/asked", { email: a.email, key: x.k, type: tipo, how: x.how }); } catch (e) { b.disabled = false; throw e; } b.textContent = SEGNO.ok + T("w_web_done"); if (todo.length === 1) { closeModal(); toast(T("w_out_ok", { n: x.name }), "ok"); } })));
}
// Richiesta di cancellazione: l'utente vede il testo, il destinatario e la lingua prima di inviarla.
async function cancellami(a, w, l = lang, to) {
  const t = await act(() => api("mail/letter", { email: a.email, key: w.key, lang: l })); if (!t) return;
  modal(`<h1>${E("er_t")}</h1><p>${E("er_x")}</p><form id="ef" novalidate><div class="campi"><label class="campo">${E("er_to")}<input name="to" type="email" value="${esc(to ?? t.to)}" autocomplete="off" spellcheck="false"></label><label class="campo">${E("er_lang")}<select name="lang">${opts(LANGS, l)}</select></label></div>${t.to ? "" : `<p class="t">${E("er_to_x")}</p>`}<div class="lettera" tabindex="0">${esc(t.subject + "\n\n" + t.text)}</div><div id="ee"></div><div class="az"><button class="btn">${E(t.send ? "er_send" : "er_open")}</button><button type="button" class="btn s" id="ecopy">${E("er_copy")}</button><button type="button" class="btn s" data-a="close">${E("cancel")}</button></div></form>`);
  const f = $("#ef");
  f.lang.onchange = () => cancellami(a, w, f.lang.value, f.to.value);
  $("#ecopy").onclick = async () => { const x = t.subject + "\n\n" + t.text; try { await navigator.clipboard.writeText(x); } catch { const r = document.createRange(); r.selectNodeContents($(".lettera", f)); getSelection().removeAllRanges(); getSelection().addRange(r); document.execCommand("copy"); } toast(T("er_copied"), "ok"); };
  f.onsubmit = async (e) => {
    e.preventDefault(); const b = $(".az .btn", f); b.disabled = true;
    try { const r = await api("mail/erase", { email: a.email, key: w.key, to: f.to.value, lang: l }); closeModal(); if (r.open) finisci(a, [{ k: w.key, how: r.how, open: r.open, name: w.name || w.key }], "", "erase"); else toast(T("er_ok"), "ok"); } catch (x) { b.disabled = false; $("#ee").innerHTML = box("er", esc(x.message)); }
  };
}
function wireMail() {
  const a = curMail(), sel = $("#mbox");
  if (sel) sel.onchange = () => { mbox = sel.value; PAG.mail(); $("#mbox").focus(); };
  const tb = $$("[data-tab]"); tb.forEach((b, i) => { b.onclick = () => { mtab = b.dataset.tab; PAG.mail(); $("#t-" + mtab).focus(); }; b.onkeydown = (e) => { const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (d) { e.preventDefault(); tb[(i + d + tb.length) % tb.length].click(); } }; });
  const conta = () => { // i pulsanti seguono le spunte senza ridisegnare l'elenco
    const P = picked(a), n = chosen(a).length, m = wchosen(a).length, t = $("#tutti"), w = $("#tutte"), o = $("[data-a=wouts]");
    $$("[data-a=mailmove]").forEach((b) => { if (b.dataset.to === "trash") { b.disabled = !n; b.innerHTML = ic("trash") + E("m_trash", { n: num(n) }); } else b.disabled = !a.list.some((x) => P.has(x.id) && x.dir !== "junk"); });
    if (t) t.checked = n === a.list.length; if (w) w.checked = m === a.who.filter((x) => x.how).length;
    if (o) { o.disabled = !m || !!run; o.textContent = T("w_out_n", { n: num(m) }); }
  };
  const segna = (P, v, on) => (on ? P.add(v) : P.delete(v));
  $$("[data-uid]").forEach((x) => (x.onchange = () => { segna(picked(a), +x.dataset.uid, x.checked); conta(); }));
  $$("[data-who]").forEach((x) => (x.onchange = () => { segna(wpicked(a), x.dataset.who, x.checked); conta(); }));
  if ($("#tutti")) $("#tutti").onchange = (e) => { $$("[data-uid]").forEach((x) => { x.checked = e.target.checked; segna(picked(a), +x.dataset.uid, x.checked); }); conta(); };
  if ($("#tutte")) $("#tutte").onchange = (e) => { $$("[data-who]").forEach((x) => { x.checked = e.target.checked; segna(wpicked(a), x.dataset.who, x.checked); }); conta(); };
  $$("[data-det]").forEach((x) => (x.ontoggle = () => segna(aperti, x.dataset.det, x.open)));
  $$("[data-folder]").forEach((x) => (x.onchange = () => { dove[x.dataset.folder] = x.value; }));
  $$("[data-days]").forEach((x) => (x.onchange = () => { mf.days = x.value; }));
  $("#emls").onchange = (e) => { openMails([...e.target.files]); e.target.value = ""; };
  const f = $("#mc"); if (!f) return;
  if (waiting) $$(".tipo, #mc .btn:not([data-a=webstop]), #mc input, #mc select").forEach((b) => (b.disabled = true));
  f.oninput = () => { for (const k of ["email", "password", "days", "host", "port", "user"]) if (f[k]) mf[k] = f[k].value; if (f.remember) mf.remember = f.remember.checked; };
  // Ogni protezione ha la sua porta abituale: cambia da sola, se non ne è stata scritta un'altra.
  if (f.sec) f.sec.onchange = () => { mf.sec = f.sec.value; if (/^(993|143|)$/.test(mf.port.trim())) f.port.value = mf.port = mf.sec === "tls" ? "993" : "143"; };
  // Appena l'indirizzo è scritto si sa se serve una password per app o se quel servizio non lo permette.
  f.email.onchange = async () => {
    const email = mf.email.trim(); if (mf.manual || !/^\S+@\S+\.\S+$/.test(email)) return;
    try { const r = await api("mail/connect", { email }); if (mf.email.trim() !== email || mf.manual || page !== "mail") return; const k = () => [mf.need, mf.site, mf.web, mf.help].join(), c = k(), scelto = PROV[mf.via] && !r.web && r.ask !== "site" ? mf.via : ""; Object.assign(mf, { need: r.need || "", help: r.help || "", web: r.web || scelto, pw: false, site: r.ask === "site" }); if (c !== k()) { mailMsg = ""; const on = document.activeElement && document.activeElement.name; PAG.mail(); const g = $("#mc"); if (on && g && g[on]) { g[on].focus(); } } } catch { /* si dirà alla conferma */ }
  };
  f.onsubmit = async (e) => { e.preventDefault(); await (mf.web && !mf.pw && !mf.manual ? enterWeb() : connect(mf.host)); };
}
// L'accesso avviene nel browser dell'utente: qui si aspetta soltanto, e si può annullare.
async function enterWeb() {
  waiting = new AbortController(); const w = waiting, email = mf.email;
  mailMsg = `<div class="x nn nota" role="status"><span class="chi">${E("m_web_wait", { p: PROV[mf.web] })}</span><button type="button" class="btn s" data-a="webstop">${E("cancel")}</button></div>`; PAG.mail();
  try { await api("mail/web", { email, web: mf.web, remember: mf.remember, days: +mf.days }, "POST", w.signal); mailMsg = ""; mbox = email.trim().toLowerCase(); mtab = "spam"; clearForm(); await reload(); }
  catch (x) { mailMsg = w.signal.aborted ? "" : box("er", esc(x.message)); }
  waiting = null; if (page === "mail") PAG.mail();
}
const clearForm = () => { mf = { ...mf, email: "", password: "", host: "", manual: false, port: "993", sec: "tls", user: "", need: "", help: "", web: "", pw: false, site: false, open: false, via: "" }; };
async function connect(host) {
  const say = (h) => { mailMsg = h; const o = $("#me"); if (o) o.innerHTML = h; };
  if (!mf.password && mf.email.trim() && !mf.manual) { // l'indirizzo può essere appena stato scritto: forse quel provider ha la sua pagina
    try { const r = await api("mail/connect", { email: mf.email }); if (r.ask === "web" && !mf.pw) { Object.assign(mf, { web: r.web, need: r.need || "", help: r.help || "" }); return PAG.mail(); } } catch { /* si dirà qui sotto */ }
  }
  if (!mf.password) { say(box("er", E("m_e_pass"))); return $("#mc").password.focus(); }
  $$("#mc button").forEach((b) => (b.disabled = true)); say(`<div class="x nn" role="status">${E("m_opening")}</div>`);
  try {
    const r = await api("mail/connect", { email: mf.email, password: mf.password, host: host || "", remember: mf.remember, days: +mf.days, ...(mf.manual && { manual: true, port: /^\d+$/.test(mf.port.trim()) ? +mf.port : 0, startTLS: mf.sec === "starttls", user: mf.user }) });
    mailMsg = "";
    if (r.ask === "confirm") { PAG.mail(); return confirmBox(T("m_host_q"), T("m_host_qx", { h: r.host, e: mf.email }), T("m_host_ok"), () => connect(r.host)); }
    if (r.ask) { mf.site = r.ask === "site"; if (r.ask === "host") { mf.manual = true; mailMsg = box("av", E("m_nohost")); } return PAG.mail(); }
    mbox = r.email || mbox; mtab = "spam"; clearForm(); await reload(); if (page === "mail") PAG.mail();
  } catch (x) { mailMsg = box("er", esc(x.message)); if (page === "mail") PAG.mail(); }
}
async function openMails(l) {
  if (!l.length) return; const o = $("#er"); if (o) o.innerHTML = `<div class="x nn" role="status">${E("m_opening")}</div>`;
  try {
    const files = []; for (const f of l.slice(0, 21)) files.push({ name: f.name, data: await b64(f) });
    const R = await api("mail/open", { files }), K = { spam: ["er", "lv_spam"], doubt: ["av", "lv_doubt"], clean: ["ok", "lv_clean"] };
    emls = R.map((m) => (m.bad ? box("er", esc(m.file) + ": " + E("e_eml")) : `<div class="riga alta">${rischio(m.risk)}<div class="chi"><b>${esc(m.subject || T("m_nosub"))}</b><small class="b">${esc(m.name && m.name !== m.from ? m.name + " <" + m.from + ">" : m.from)}</small>${m.level !== "clean" ? reasons(m.reasons) : ""}<p class="t">${E(K[m.level][1] + "_x")}</p></div>${tag(K[m.level][0], E(K[m.level][1]))}</div>`)).join("");
  } catch (x) { emls = box("er", esc(x.message)); }
  if (page === "mail") { const o = $("#er"); if (o) o.innerHTML = emls; }
}
// Le email si possono anche trascinare nella finestra.
for (const t of ["dragover", "drop"]) document.addEventListener(t, (e) => { if (!e.dataTransfer || ![...e.dataTransfer.types].includes("Files")) return; e.preventDefault(); const d = $("#drop"); if (d) d.classList.toggle("sopra", t === "dragover"); if (t === "drop" && page === "mail" && !$("#modal .ov")) openMails([...e.dataTransfer.files]); });

/* ---------- registro ---------- */
let evFil = "";
const EVF = { bad: ["listed", "offline"], good: ["gone", "fixed"], req: ["sent", "mail_unsub", "mail_erase"], mail: ["mail_trash", "mail_junk", "mail_back", "mail_block"] };
const EVC = { listed: "er", offline: "av", gone: "ok", fixed: "ok" };
PAG.log = () => {
  $("#main").innerHTML = `<div>${testa("nav_log", `<label class="campo" style="width:230px"><select id="fil" aria-label="${E("show")}">${opts([["", T("f_all")], ["bad", T("f_bad")], ["good", T("f_good")], ["req", T("f_req")], ["mail", T("f_mail")]], evFil)}</select></label>`)}
  <section class="card"><div class="sc"><table><thead><tr><th>${E("ev_when")}</th><th>${E("box")}</th><th>${E("event")}</th><th>${E("list")}</th></tr></thead><tbody id="evs"></tbody></table></div><div class="az"><a class="btn s" href="api/events.csv">${ic("down")}${E("export_events")}</a></div></section></div>`;
  $("#fil").onchange = (e) => { evFil = e.target.value; drawEvents(); }; drawEvents();
};
function drawEvents() { const e = $("#evs"); if (!e) return; const L = S.events.filter((v) => !evFil || EVF[evFil].includes(v.type)).slice(-300).reverse(); e.innerHTML = L.length ? L.map((v) => `<tr><td>${dt(v.t)}</td><td class="largo">${esc(v.name)}</td><td>${tag(EVC[v.type] || "nn", E("ev_" + v.type))}</td><td class="largo">${esc(v.text)}</td></tr>`).join("") : `<tr><td colspan="4" class="vuoto">${E("no_events")}</td></tr>`; }
const save = (o) => act(async () => { const r = await api("settings", o); S.settings = r.settings; return r; });

/* ---------- guida e video ---------- */
const playable = (v) => v.url[lang] || v.url.en || "";
const videoBox = (v) => (playable(v) ? `<a class="video" href="${esc(playable(v))}" target="_blank" rel="noopener"><span class="play"></span><b class="m">${E(v.k)}</b><small>${E("video_play")}</small></a>` : `<div class="video"><b class="m">${E(v.k)}</b><span>${E("video_soon")}</span><small>${E("video_soon_x")}</small></div>`);
PAG.guide = () => {
  const altri = VIDEO.slice(1).map((v) => `<div class="riga"><span class="chi">${playable(v) ? `<a href="${esc(playable(v))}" target="_blank" rel="noopener">${E(v.k)}</a>` : E(v.k)}</span>${playable(v) ? "" : tag("nn", E("video_soon"))}</div>`).join("");
  $("#main").innerHTML = `<div>${testa("nav_guide")}<div class="due"><div>${videoBox(VIDEO[0])}<div class="az"><a class="btn" href="api/manual" target="_blank" rel="noopener">${E("open_manual")}</a></div>${card(E("faq"), [1, 2, 3, 4, 5, 6, 7, 8].map((i) => `<details><summary>${E(`q${i}`)}</summary><p>${E(`a${i}`)}</p></details>`).join(""))}</div>
  <div>${card(E("first_steps"), `<ol class="passi"><li>${E("step1")}</li><li>${E("step2")}</li><li>${E("step3")}</li></ol><div class="az"><button class="btn s" data-a="add">${E("step_go")}</button></div>`)}${card(E("other_videos"), altri)}${card(E("no_answer"), `<button class="btn s" data-nav="support">${ic("chat")}${E("write_us")}</button>`)}</div></div></div>`;
};

/* ---------- impostazioni ---------- */
PAG.settings = () => {
  const s = S.settings, ck = (k, l) => `<label class="c"><input type="checkbox" data-set="${k}"${s[k] ? " checked" : ""}><span>${E(l)}</span></label>`;
  const li = (l) => `<div class="riga alta"><label class="c chi"><input type="checkbox" data-list="${l.id}"${l.on ? " checked" : ""}><span><b>${esc(l.name)}</b><small class="b">${E(l.domain ? "is_domain" : "is_server")}${l.consent ? ". " + E("use_" + l.id.split("-")[0]) : ""}</small></span></label>${link(l.terms, T(l.consent ? "conditions" : "website"))}</div>`;
  $("#main").innerHTML = `<div class="stretto">${testa("nav_settings")}${card(E("look"), `<div class="campi"><label class="campo">${E("theme")}<select data-set="theme">${opts([["auto", T("th_auto")], ["light", T("th_light")], ["dark", T("th_dark")]], s.theme)}</select></label><label class="campo">${E("language")}<select data-set="lang">${opts([["", T("as_computer")], ...LANGS], s.lang)}</select></label></div>`)}
  ${card(E("behaviour"), ck("auto", "set_auto") + `<label class="campo" style="max-width:220px">${E("check_at")}<input type="time" required data-set="checkAt" value="${esc(s.checkAt)}"></label><p class="t">${E("check_at_x")}</p>` + ck("notify", "set_notify") + ck("background", "set_background") + ck("autostart", "set_autostart") + `<div class="az"><button class="btn s" data-a="t-desktop">${E("t_desktop")}</button></div>`)}
  <section class="card" id="lists" tabindex="-1"><h2>${E("lists_set")}</h2>${S.lists.filter((l) => !l.consent).map(li).join("")}<h3 class="spazio">${E("lists_cond")}</h3><p class="t">${E("lists_cond_x")}</p>${S.lists.filter((l) => l.consent).map(li).join("")}</section>
  ${card(E("data"), `<p class="t">${E("data_in")} <code>${esc(S.dataDir)}</code></p><div class="az"><a class="btn s" href="api/boxes.csv">${ic("down")}${E("export")}</a><button class="btn r" data-a="wipe">${ic("trash")}${E("wipe")}</button></div>`)}
  ${card(E("updates"), `<div class="riga" style="padding:0"><div class="chi">${E("version")} ${esc(S.version)}, ${E(S.portable ? "portable" : "installed")}</div><button class="btn s" data-a="upd-check">${E("upd_check")}</button></div><div id="um"></div>`)}
  ${card(E("privacy"), ck("installStats", "set_install") + ck("dailyStats", "set_daily") + `<p class="t">${E("privacy_x")}</p><p class="t">${E("privacy_dns")}</p><p class="t">${E("privacy_mail")}</p>`)}</div>`;
  $$("[data-set]").forEach((e) => (e.onchange = async () => { const k = e.dataset.set, v = e.type === "checkbox" ? e.checked : e.value; if (k === "lang") return setLang(v); if (!(await save({ [k]: v }))) return PAG.settings(); if (k === "theme") theme(); }));
  $$("[data-list]").forEach((e) => (e.onchange = async () => { const r = await act(() => api("lists", { id: e.dataset.list, on: e.checked })); if (r) S.lists = r.lists; else e.checked = !e.checked; }));
};

/* ---------- assistenza ---------- */
let fb = { tipo: "problema", nome: "", email: "", messaggio: "", log: false };
PAG.support = () => {
  $("#main").innerHTML = `<div>${testa("nav_support")}<div class="due"><form class="card" id="fb"><label class="campo">${E("fb_what")}<select name="tipo">${opts([["problema", T("fb_problem")], ["idea", T("fb_idea")], ["feedback", T("fb_question")]], fb.tipo)}</select></label><label class="campo">${E("fb_msg")}<textarea name="messaggio" rows="6" required minlength="5" placeholder="${E("fb_ph")}">${esc(fb.messaggio)}</textarea></label>
  <div class="campi" style="margin-top:14px"><label class="campo">${E("fb_name")}<input name="nome" value="${esc(fb.nome)}"></label><label class="campo">${E("fb_email")}<input name="email" type="email" value="${esc(fb.email)}" placeholder="${E("ph_mail")}"></label></div><label class="c"><input type="checkbox" name="log"${fb.log ? " checked" : ""}><span>${E("fb_log")}</span></label><p class="t">${E("fb_also")}</p><div id="fm"></div>
  <div class="az"><button class="btn">${E("send")}</button><button type="button" class="btn s" data-a="fb-see">${E("fb_see")}</button><button type="button" class="btn s" data-a="fb-mail">${E("fb_mail")}</button><button type="button" class="btn s" data-a="fb-file">${E("fb_file")}</button></div></form>
  <div>${card(E("contacts"), `<p><a href="mailto:support@wolmuti.com">support@wolmuti.com</a></p><p class="t">${E("contacts_x")}</p>`)}${card(E("about"), `<p><b>Wolmuti Blacklist Monitor</b> ${esc(S.version)}</p><p class="t">© 2026 Fly System di Toto Alex – wolmuti.<br>${E("about_x")}</p><div class="az"><button class="btn s" data-a="news">${E("news")}</button><button class="btn s" data-a="license">${E("license")}</button><button class="btn s" data-a="parts">${E("parts")}</button><a class="btn s" href="https://wolmuti.com" target="_blank" rel="noopener">wolmuti.com</a></div>`)}${card(E("errlog"), `<p class="t">${E("errlog_x")}</p><div class="az"><button class="btn s" data-a="applog">${E("errlog_show")}</button></div>`)}</div></div></div>`;
  const f = $("#fb"); f.oninput = () => { for (const k of ["tipo", "nome", "email", "messaggio"]) fb[k] = f[k].value; fb.log = f.log.checked; };
  f.onsubmit = async (e) => { e.preventDefault(); const b = $(".btn", f); b.disabled = true; try { await api("feedback", fb); fb.messaggio = ""; f.messaggio.value = ""; $("#fm").innerHTML = box("ok", E("fb_ok")); } catch (er) { $("#fm").innerHTML = box("er", E("fb_ko", { e: er.message })); } b.disabled = false; };
};
const testo = (k, x) => modal(`<h1>${E(k)}</h1><div class="eula" tabindex="0" style="height:min(60vh,480px)">${esc(x)}</div><div class="az destra"><button class="btn" data-a="close">${E("close")}</button></div>`);

/* ---------- licenza al primo avvio ---------- */
function firstRun() {
  const old = S.terms > 0;
  modal(`<form id="lic"><div class="head"><img src="${mark()}" alt="Wolmuti"><h1>Wolmuti Blacklist Monitor <span class="beta">BETA</span></h1><label class="campo"><select id="llang" aria-label="${E("language")}">${opts(LANGS, lang)}</select></label></div>${old ? box("av", E("terms_new")) : ""}<h2 style="margin-top:12px">${E("terms_t")}</h2><div class="eula" tabindex="0">${esc(S.license)}</div>
  <label class="c"><input type="checkbox" name="a" required><span>${E("terms_a")}</span></label><label class="c"><input type="checkbox" name="b" required><span>${E("terms_b")}</span></label><p class="t">${E("terms_install")}</p><label class="c"><input type="checkbox" name="c"><span>${E("terms_daily")}</span></label>
  <div class="az destra"><button type="button" class="btn s" data-a="refuse">${E("terms_no")}</button><button class="btn">${E("terms_yes")}</button></div></form>`, "first");
  const f = $("#lic"); f.c.checked = old && S.settings.dailyStats;
  $("#llang").onchange = async (e) => { await save({ lang: e.target.value }); await reload(); shell(); go("home"); firstRun(); };
  f.onsubmit = (e) => { e.preventDefault(); act(async () => { await api("license", { daily: f.c.checked }); await reload(); closeModal(); go("home"); }); };
}

/* ---------- azioni ---------- */
const report = async () => { if (fb.messaggio.trim().length < 5) throw new Error(T("fb_first")); return api("feedback/text", fb); };
const A = {
  close: closeModal, add: () => { go("home"); $("#fh input").focus(); }, edit: () => { const b = byId(sel); form = { id: b.id, email: b.email, ip: b.ip, owner: b.owner, selector: b.selector, found: null }; go("edit"); }, canceledit: () => { form = null; go("box"); },
  open: (b) => { sel = b.dataset.id; reqSel = null; go("box"); },
  check: (b) => act(() => api(`boxes/${b.dataset.id}/check`, {})),
  del: () => { const x = byId(sel); confirmBox(T("remove_one", { n: x.email }), T("remove_x"), T("remove"), () => act(async () => { await api("boxes/" + x.id, {}, "DELETE"); sel = null; await reload(); go("home"); }), true); },
  lists: () => { go("settings"); $("#lists").scrollIntoView(); $("#lists").focus({ preventScroll: true }); },
  pickeml: () => $("#eml").click(), pickmails: () => $("#emls").click(),
  mailadd: () => { clearForm(); mf.open = true; mailMsg = ""; PAG.mail(); $(".tipo").focus(); }, mailcancel: () => { mf.open = false; mailMsg = ""; PAG.mail(); },
  mailpass: (b) => { const a = S.mail.find((x) => x.email === b.dataset.mail); Object.assign(mf, { open: true, email: a.email, host: a.host, web: a.web || "", pw: false, via: a.web || "other", manual: !!a.manual, port: String(a.port || 993), sec: a.starttls ? "starttls" : "tls", user: a.manual ? a.user : "" }); PAG.mail(); ($("#mc").password || $("#mc .btn")).focus(); },
  tipo: (b) => { const v = b.dataset.via; Object.assign(mf, { via: v, manual: v === "manual", web: PROV[v] ? v : "", need: v === "google" ? "app" : "", help: "", pw: false, site: false }); if (v !== "manual") mf.host = ""; mailMsg = ""; PAG.mail(); $("#mc").email.focus(); if (v === "other" && mf.email) $("#mc").email.onchange(); },
  mailpw: () => { mf.pw = !mf.pw; mailMsg = ""; PAG.mail(); if (mf.pw) $("#mc").password.focus(); }, webstop: () => waiting && waiting.abort(),
  mailscan: (b) => act(() => api("mail/scan", { email: b.dataset.mail, days: +mf.days, folder: $("[data-folder]")?.value || "" }).then(() => { delete dove[b.dataset.mail]; })),
  mailmove: (b) => { const a = curMail(), ids = chosen(a), junk = b.dataset.to === "junk"; confirmBox(N(junk ? "m_junk_q" : "m_trash_q", ids.length), T(junk ? "m_junk_x" : "m_trash_x"), T(junk ? "m_junk" : "m_trash_ok"), () => act(() => api("mail/move", { email: a.email, ids, to: b.dataset.to })), !junk); },
  wout: (b) => rimuovimi(curMail(), [b.dataset.key]), wouts: () => rimuovimi(curMail(), wchosen(curMail())),
  werase: (b) => { const a = curMail(); return cancellami(a, a.who.find((w) => w.key === b.dataset.key)); },
  wblock: (b) => { const a = curMail(), w = a.who.find((x) => x.key === b.dataset.key), go = () => act(() => api("mail/block", { email: a.email, key: w.key, on: !w.blocked })); if (w.blocked) return go(); confirmBox(T("w_block_q", { n: w.name || w.key }), T("w_block_x"), T("w_block"), go); },
  wtrash: (b) => { const a = curMail(), w = a.who.find((x) => x.key === b.dataset.key); confirmBox(T("w_trash_q", { n: w.name || w.key, c: num(w.count) }), T("m_trash_x"), T("m_trash_ok"), () => act(() => api("mail/move", { email: a.email, ids: [], key: w.key, to: "trash" })), true); },
  mailundo: (b) => act(() => api("mail/undo", { email: b.dataset.mail })),
  mailforget: (b) => confirmBox(T("m_forget_q", { n: b.dataset.mail }), T("m_forget_x"), T("m_forget"), () => act(() => api("mail/forget", { email: b.dataset.mail }))),
  trust: (b) => confirmBox(T("m_not_q"), T("m_not_x", { n: b.dataset.from }), T("m_not"), () => act(() => api("mail/trust", { email: b.dataset.from }))),
  "t-desktop": () => act(() => api("test/desktop", {})),
  applog: () => act(async () => { const r = await api("applog"); testo("errlog", r.text || T("errlog_none")); }), news: () => testo("news", D.news_text), license: () => testo("license", S.license),
  parts: () => act(async () => testo("parts", await (await fetch("api/thirdparty")).text())),
  "fb-see": () => act(async () => { const r = await report(); testo("fb_see", r.subject + "\n\n" + r.text); }),
  "fb-mail": () => act(async () => { const r = await report(); location.href = `mailto:support@wolmuti.com?subject=${encodeURIComponent(r.subject)}&body=${encodeURIComponent(r.text.slice(0, 1700))}`; }),
  "fb-file": () => act(async () => { const r = await report(), a = document.createElement("a"); a.href = URL.createObjectURL(new Blob([r.subject + "\n\n" + r.text])); a.download = "wolmuti-blacklist-monitor.txt"; a.click(); }),
  "upd-check": (b) => act(async () => { b.disabled = true; try { S.update = await api("update/check", {}); later = ""; updBar(); $("#um").innerHTML = S.update.available ? box("ok", E("upd_ready", { v: S.update.version })) : box("ok", esc(S.update.message || T("upd_latest"))); } finally { b.disabled = false; } }),
  "upd-later": () => { later = S.update.version; updBar(); },
  "upd-install": () => confirmBox(T("upd_q"), T("upd_x"), T("upd_now"), () => act(() => api("update/install", {}))),
  wipe: () => confirmBox(T("wipe_q"), T("wipe_x"), T("wipe"), () => act(async () => { await api("wipe", {}); closed(); }), true),
  refuse: () => { act(() => api("quit", {})); closed(); },
};
document.addEventListener("click", (e) => { const n = e.target.closest("[data-nav]"); if (n) return go(n.dataset.nav); const b = e.target.closest("[data-a]"); if (b && A[b.dataset.a]) A[b.dataset.a](b); });
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && $("#modal .ov:not(.first)")) return closeModal();
  if (e.key !== "Tab") return; const m = $("#modal .box"); if (!m) return; // il fuoco resta nella finestra aperta
  const L = $$("a[href],button:not(:disabled),input,select,textarea,[tabindex='0']", m).filter((x) => x.offsetParent !== null); if (!L.length) return;
  const i = L.indexOf(document.activeElement); if (e.shiftKey ? i <= 0 : i === L.length - 1 || i < 0) { e.preventDefault(); L[e.shiftKey ? L.length - 1 : 0].focus(); }
});


/* ---------- avvio e aggiornamento in diretta ---------- */
const mq = matchMedia("(prefers-color-scheme:dark)");
const theme = () => { const v = S.settings.theme; document.documentElement.dataset.theme = v === "dark" || (v === "auto" && mq.matches) ? "dark" : "light"; $$(".logo").forEach((l) => (l.src = mark())); };
async function reload() { S = await api("state"); if (lang !== S.lang || !D.menu) { lang = S.lang; D = await (await fetch(`lang/${lang}.json`)).json(); } badge(); }
function badge() { const n = S.boxes.filter((b) => b.findings.length).length, c = $("#cnt"); if (!c) return; c.hidden = !n; c.textContent = n; c.title = N("home_bad", n); }
// Ridisegna solo le pagine che mostrano le caselle, e mai mentre l'utente scrive.
function redraw() {
  badge(); if (!["home", "box", "mail"].includes(page) || $("#modal .ov")) return;
  const a = document.activeElement, m = $("#main"), y = m.scrollTop, k = a && ["data-conf", "data-req", "data-uid", "data-who", "data-tab", "data-key", "id", "data-a"].map((n) => a.getAttribute && a.getAttribute(n) && `[${n}="${CSS.escape(a.getAttribute(n))}"]`).find(Boolean);
  if (a && m.contains(a) && (a.tagName === "TEXTAREA" || a.tagName === "SELECT" || a.tagName === "INPUT" && a.type !== "checkbox")) return;
  PAG[page](); m.scrollTop = y; if (k && m.isConnected) { const e = $(k, m); e && e.focus({ preventScroll: true }); }
}
function stream() {
  const s = new EventSource("api/stream"); let lost = false;
  s.onopen = async () => { if (lost) { lost = false; const v = S.version; await act(reload); if (S.version !== v) return location.reload(); updBar(); if (!$("#modal .ov")) redraw(); } };
  s.onerror = () => { lost = true; };
  s.addEventListener("boxes", (e) => { S.boxes = JSON.parse(e.data); redraw(); });
  s.addEventListener("mail", (e) => { S.mail = JSON.parse(e.data); if (page === "mail") redraw(); });
  s.addEventListener("event", (e) => { S.events.push(JSON.parse(e.data)); if (page === "log") drawEvents(); });
  s.addEventListener("update", (e) => { S.update = JSON.parse(e.data); updBar(); if (S.update.error) toast(S.update.error, "er"); }); s.addEventListener("toast", (e) => toast(JSON.parse(e.data))); s.addEventListener("done", (e) => toast(JSON.parse(e.data), "ok"));
}
(async () => { try { await reload(); } catch (e) { $("#app").innerHTML = `<div class="vuoto"><h1>Wolmuti Blacklist Monitor</h1>${esc(e.message)}</div>`; return; } theme(); shell(); badge(); go("home"); mq.addEventListener("change", theme); if (!S.accepted) firstRun(); stream(); })();
