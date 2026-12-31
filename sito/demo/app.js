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
  home: "M4 11l8-7 8 7v9h-5v-6H9v6H4z", mail: "M3 5h18v14H3zM3 7l9 6 9-6", tool: "M14 6a4 4 0 0 0 5 5l-9 9-4-4 9-9zM5 19l1 0", send: "M4 12l16-8-6 16-3-6z", log: "M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6",
  video: "M3 5h18v14H3zM10 9l5 3-5 3z", gear: "M4 7h10m4 0h2M4 17h2m4 0h10M16 5v4M8 15v4", chat: "M4 5h16v11H10l-5 4v-4H4z", power: "M12 3v9M6 6a8 8 0 1 0 12 0",
  plus: "M12 5v14M5 12h14", up: "M12 16V4M7 9l5-5 5 5M4 21h16", down: "M12 3v12M7 11l5 5 5-5M4 21h16", redo: "M20 11a8 8 0 1 0-2 6M20 5v6h-6", edit: "M4 20h4L19 9l-4-4L4 16z", trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13",
};
const ic = (n) => `<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="${P[n]}"/></svg>`;

async function api(path, body, method) {
  let r;
  try { r = await fetch("api/" + path, body !== undefined || method ? { method: method || "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body ?? {}) } : {}); } catch { throw new Error(T("err_app_gone")); }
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
const NAV = [["home", "home"], ["boxes", "mail"], ["causes", "tool"], ["requests", "send"], ["log", "log"], ["guide", "video"], ["settings", "gear"], ["support", "chat"], ["quit", "power"]];
const SUB = { add: "boxes", box: "boxes" }; // pagine che stanno sotto una voce del menu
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
const cur = () => byId(sel) || S.boxes[0];
const known = (b) => b.results.filter((r) => r.state !== "unknown").length;
const srvText = (b) => (b.ip ? T("server", { ip: b.ip }) : T("no_server"));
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
const offLists = () => S.lists.filter((l) => !l.on);
const vuoto = () => card("", `<div class="vuoto"><h2>${E("empty_t")}</h2><p>${E("empty_x")}</p><div class="az"><button class="btn" data-a="add">${ic("plus")}${E("add_box")}</button></div></div>`);
const chooser = (b) => (S.boxes.length > 1 ? `<label class="campo scelta">${E("box")}<select id="pick">${opts(S.boxes.map((x) => [x.id, x.email]), b.id)}</select></label>` : `<span class="t">${esc(b.email)}</span>`);
const wirePick = () => { const p = $("#pick"); if (p) p.onchange = () => { sel = p.value; reqSel = null; PAG[page](); }; };

/* ---------- inizio ---------- */
PAG.home = () => {
  const L = S.boxes, bad = L.filter((b) => b.findings.length), tot = L.reduce((n, b) => n + b.findings.length, 0), next = L.length ? L[0].next : 0;
  const top = `<div class="cima"><h1>${E("nav_home")} <span class="beta">BETA</span></h1>${L.length ? `<button class="btn" data-a="add">${ic("plus")}${E("add_box")}</button>` : ""}</div>`;
  if (!L.length) { $("#main").innerHTML = `<div>${top}${vuoto()}${card(E("what_t"), `<p>${E("what_x")}</p>`)}</div>`; return; }
  $("#main").innerHTML = `<div>${top}${bad.length ? box("er", N("home_bad", bad.length)) : L.every((b) => known(b)) ? box("ok", E("home_ok")) : box("av", E("home_wait"))}
  <div class="tre"><div class="card"><b>${num(L.length)}</b><span>${N("s_boxes", L.length).replace(/^\d+ /, "")}</span></div><div class="card"><b>${num(tot)}</b><span>${E("s_lists")}</span></div><div class="card"><b>${next ? esc(hour(next)) : "–"}</b><span>${next ? E(midnight(next) === midnight(Date.now()) ? "s_today" : "s_tomorrow") : E("s_off")}</span></div></div>
  ${card(E("your_boxes"), L.map((b) => riga(b)).join(""))}${offNote()}${card(E("what_t"), `<p>${E("what_x")}</p>`)}</div>`;
};
const riga = (b) => `<div class="riga"><div class="chi"><b>${esc(b.email)}</b><small class="b">${esc(srvText(b))}${b.lastCheck ? ", " + E("checked", { t: when(b.lastCheck) }) : ""}</small></div>${stTag(b)}<button class="btn s" data-a="open" data-id="${b.id}" aria-label="${E(b.findings.length ? "see_todo" : "details")}: ${esc(b.email)}">${E(b.findings.length ? "see_todo" : "details")}</button></div>`;
// Le liste con condizioni restano spente finché l'utente non le conferma: va detto, altrimenti «libera» sembra dire di più.
const offNote = () => { const o = offLists(); return o.length ? `<div class="card nota"><span class="chi">${E("off_note", { l: o.map((l) => l.name).join(", ") })}</span><button class="btn s" data-a="lists">${E("off_go")}</button></div>` : ""; };

/* ---------- elenco delle caselle ---------- */
PAG.boxes = () => {
  if (!S.boxes.length) { $("#main").innerHTML = `<div>${testa("nav_boxes")}${vuoto()}</div>`; return; }
  $("#main").innerHTML = `<div>${testa("nav_boxes", `<button class="btn" data-a="add">${ic("plus")}${E("add_box")}</button>`)}${card("", S.boxes.map((b) => riga(b)).join(""))}<div class="az"><a class="btn s" href="api/boxes.csv">${ic("down")}${E("export")}</a><small>${E("max_note", { m: S.maxBoxes })}</small></div></div>`;
};

/* ---------- risultato di una casella ---------- */
const actTag = (f) => (f.actor === "auto" ? tag("av", E("st_wait")) : f.sent ? tag("ok", E("st_sent")) : f.actor === "provider" ? tag("av", E("st_provider")) : tag("av", E("st_todo")));
const how = (f) => E("how_" + f.id.replace(/-/g, "_"));
PAG.box = () => {
  const b = byId(sel); if (!b) return go("boxes");
  const free = b.results.filter((r) => r.state === "free"), unk = b.results.filter((r) => r.state === "unknown"), F = b.findings, nm = (id) => (S.lists.find((l) => l.id === id) || { name: id }).name;
  const head = `<div class="cima"><h1 class="mail">${esc(b.email)}</h1><div class="az"><button class="btn s" data-a="check" data-id="${b.id}"${b.busy ? " disabled" : ""}>${ic("redo")}${E(b.busy ? "checking" : "recheck")}</button>${F.length ? `<button class="btn" data-nav="causes">${E("fix_causes")}</button>` : ""}</div></div>`;
  let msg = "";
  if (F.length) msg = box("er", N("res_bad", F.length) + " " + E("res_bad_x"));
  else if (b.lastCheck && b.results.length && known(b)) msg = box("ok", E("res_ok", { t: when(b.lastCheck) }));
  else if (b.lastCheck && !b.busy) msg = box("av", E(b.results.length ? "res_none" : "no_active"));
  else if (b.busy) msg = `<div class="x nn" role="status">${E("checking_x")}</div>`;
  const tab = F.length ? card(E("where_t"), `<div class="sc"><table><thead><tr><th>${E("list")}</th><th>${E("how_out")}</th><th>${E("who_acts")}</th><th>${E("state")}</th></tr></thead><tbody>${F.map((f) => `<tr><td><b>${esc(f.name)}</b><small class="b">${E(f.domain ? "is_domain" : "is_server")}, ${E("since", { t: when(f.since) })}</small></td><td class="largo">${how(f)}${f.stale ? `<small class="b">${E("stale")}</small>` : ""}</td><td class="largo">${E("act_" + f.actor)}</td><td>${actTag(f)}</td></tr>`).join("")}</tbody></table></div><div class="az"><button class="btn s" data-a="toreq">${E("go_requests")}</button></div>`) : "";
  const oth = b.results.length ? card(E(F.length ? "others_t" : "lists_t"), `<div class="az">${free.length ? tag("ok", N("free", free.length)) : ""}${unk.length ? tag("av", N("silent", unk.length)) : ""}</div>${free.length ? `<p class="t">${esc(free.map((r) => nm(r.list)).join(", "))}</p>` : ""}${unk.map((r) => `<p class="t"><b>${esc(nm(r.list))}</b>: ${E("why_" + r.why)}</p>`).join("")}${unk.length ? `<p class="t">${E("unknown_x")}</p>` : ""}`) : "";
  $("#main").innerHTML = `<div>${head}<p class="t">${esc(srvText(b))} · ${E("own_" + b.owner)}${b.lastCheck ? " · " + E("checked", { t: when(b.lastCheck) }) : ""}</p>${b.ip ? "" : box("av", E("no_server_x"))}${msg}${tab}${oth}${offNote()}<div class="az"><button class="btn s" data-a="edit">${ic("edit")}${E("edit")}</button><button class="btn r" data-a="del">${ic("trash")}${E("remove")}</button></div></div>`;
};

/* ---------- aggiungi o modifica ---------- */
let form = null; // { id, email, ip, owner, selector, found }
const newForm = (b) => { form = b ? { id: b.id, email: b.email, ip: b.ip, owner: b.owner, selector: b.selector, found: null } : { id: "", email: "", ip: "", owner: "", selector: "", found: null }; go("add"); };
PAG.add = () => {
  if (!form) form = { id: "", email: "", ip: "", owner: "", selector: "", found: null };
  const f = form, ed = !!f.id, show = ed || f.found, F = f.found;
  $("#main").innerHTML = `<div class="stretto">${testa(ed ? "edit_box" : "add_t")}
  <form id="fa" novalidate>${card(E("which"), `<label class="campo">${E("email")}<input name="email" type="email" required value="${esc(f.email)}" placeholder="${E("ph_mail")}" autocomplete="off" spellcheck="false"></label><p class="t">${E("no_pass")}</p>`)}
  ${card(E("find_t"), `<div class="due pari"><div class="opz"><h3>${E("find_eml")}</h3><p class="t">${E("find_eml_x")}</p><button type="button" class="btn s" data-a="pickeml">${ic("up")}${E("choose_eml")}</button><input type="file" id="eml" accept=".eml,.txt,message/rfc822" hidden></div><div class="opz"><h3>${E("find_dns")}</h3><p class="t">${E("find_dns_x")}</p><button type="button" class="btn s" data-a="finddns">${E("find_go")}</button></div></div><div id="fm" class="spazio"></div>`)}
  ${show ? card(E("found_t"), `${F ? foundText(F) : ""}<div class="campi"><label class="campo">${E("ip_l")}<input name="ip" value="${esc(f.ip)}" placeholder="203.0.113.25" inputmode="decimal" autocomplete="off" spellcheck="false"></label><label class="campo">${E("owner_l")}<select name="owner">${opts([["me", T("own_me")], ["provider", T("own_provider")]], f.owner || "provider")}</select></label></div><p class="t">${E("owner_x")}</p><details><summary>${E("adv")}</summary><label class="campo">${E("sel_l")}<input name="selector" value="${esc(f.selector)}" placeholder="default" autocomplete="off" spellcheck="false"></label><p class="t">${E("sel_x")}</p></details>`) : ""}
  <div id="fe"></div><div class="az">${show ? `<button class="btn">${E(ed ? "save_check" : "check_now")}</button>` : ""}<button type="button" class="btn s" data-a="canceladd">${E("cancel")}</button></div></form></div>`;
  const e = $("#fa"); e.oninput = () => { for (const k of ["email", "ip", "owner", "selector"]) if (e[k]) form[k] = e[k].value; };
  $$("[data-ip]").forEach((r) => (r.onchange = () => { form.ip = r.value; e.ip.value = r.value; }));
  $("#eml").onchange = async (v) => { const x = v.target.files[0]; if (!x) return; v.target.value = ""; if (x.size > 8e6) return ($("#fm").innerHTML = box("er", E("file_big"))); const b = new Uint8Array(await x.arrayBuffer()); let s = ""; for (let i = 0; i < b.length; i += 32768) s += String.fromCharCode(...b.subarray(i, i + 32768)); cerca(btoa(s) || "IA=="); };
  e.onsubmit = async (v) => {
    v.preventDefault(); if (!show) return cerca();
    const b = $(".az:last-child .btn", e); b.disabled = true;
    try { const r = await api("boxes", { id: form.id, email: form.email, ip: form.ip, owner: form.owner || "provider", selector: form.selector }); form = null; sel = r.id; await reload(); go("box"); } catch (x) { b.disabled = false; $("#fe").innerHTML = box("er", esc(x.message)); }
  };
};
const FROM = { eml: "from_eml", spf: "from_spf", mx: "from_mx" };
function foundText(F) {
  const n = F.servers.length;
  let h = `<p>${E("dom_l")}: <b>${esc(F.domain)}</b></p>`;
  if (n > 1) h += `<fieldset><legend>${N("servers", n)}</legend>${F.servers.map((s) => `<label class="c"><input type="radio" name="srv" data-ip value="${esc(s.ip)}"${s.ip === form.ip ? " checked" : ""}><span>${esc(s.ip)}${s.name ? " · " + esc(s.name) : ""}<small class="b">${E(FROM[s.from])}</small></span></label>`).join("")}</fieldset>`;
  else if (n) h += `<p class="t">${E(FROM[F.servers[0].from])}${F.servers[0].name ? ": " + esc(F.servers[0].name) : ""}</p>`;
  if (F.providers.length) h += box("av", E(n ? "prov_also" : "prov_only", { p: F.providers.join(", ") }));
  else if (!n) h += box("av", E("none_found"));
  return h + `<div class="spazio"></div>`;
}
async function cerca(data) {
  const f = form, o = $("#fm"); $$("#fa button").forEach((b) => (b.disabled = true)); o.innerHTML = `<div class="x nn" role="status">${E("searching")}</div>`;
  try {
    const r = await api("find", { email: f.email, data }), s = r.found.servers;
    if (form !== f) return;
    // Un servizio condiviso o un solo indirizzo di ricezione non dicono che il server sia dell'utente: si propone il gestore.
    Object.assign(f, { email: r.email, found: r.found, ip: s.length ? s[0].ip : "", selector: r.found.selector || f.selector, owner: s.length && s[0].from === "spf" && !r.found.providers.length ? "me" : "provider" });
    if (page === "add") { PAG.add(); $("#fa [name=ip]").focus(); }
  } catch (x) { if (form !== f || page !== "add") return; $$("#fa button").forEach((b) => (b.disabled = false)); o.innerHTML = box("er", esc(x.message)); }
}

/* ---------- cause ---------- */
const CONF = ["pass", "av", "news"];
PAG.causes = () => {
  const b = cur(); if (!b) { $("#main").innerHTML = `<div>${testa("nav_causes")}${vuoto()}</div>`; return; } sel = b.id;
  const C = { ok: ["ok", "c_ok"], warn: ["av", "c_warn"], bad: ["er", "c_bad"], unknown: ["av", "c_unk"] };
  const row = (c) => { const prov = c.id === "ptr" && b.owner === "provider" && c.state !== "ok", [k, t] = prov ? ["av", "c_prov"] : C[c.state]; return `<div class="riga alta"><div class="chi"><h3>${E("t_" + c.id)}</h3><p class="t">${E("cx_" + c.code, { ip: b.ip, d: b.domain, i: c.info || "" })}</p>${c.info && c.id !== "ptr" && c.id !== "dkim" ? `<code>${esc(c.info)}</code>` : ""}</div>${tag(k, E(t))}</div>`; };
  const mis = b.missing.filter((k) => k !== "check"), chk = b.missing.includes("check");
  $("#main").innerHTML = `<div>${testa("causes_t", `<div class="az">${chooser(b)}<button class="btn s" data-a="check" data-id="${b.id}"${b.busy ? " disabled" : ""}>${ic("redo")}${E(b.busy ? "checking" : "recheck")}</button></div>`)}<p class="t">${E("causes_x")}</p>
  <div class="due pari"><div>${card(E("by_prog"), b.causes.length ? b.causes.map(row).join("") : `<p class="t">${E(b.busy ? "checking_x" : "causes_none")}</p>`)}</div>
  <div>${card(E("by_you"), CONF.map((k) => `<label class="c"><input type="checkbox" data-conf="${k}"${b.confirm[k] ? " checked" : ""}><span><b>${E("k_" + k)}</b><small class="b">${E("k_" + k + "_x")}</small></span></label>`).join(""))}
  ${card(E("dns_t"), `<p class="t">${E("dns_x")}</p><div class="az"><button class="btn s" data-nav="guide">${E("dns_go")}</button></div>`)}
  ${card(E("requests_t"), `<p>${!b.findings.length ? E("rq_nothing") : chk ? E("rq_check") : mis.length ? N("rq_missing", mis.length, { l: mis.map((k) => T((CONF.includes(k) ? "k_" : "t_") + k)).join(", ") }) : E("rq_ready")}</p><div class="az"><button class="btn${b.missing.length ? " s" : ""}" data-nav="requests">${E("go_requests")}</button></div>`)}</div></div></div>`;
  $$("[data-conf]").forEach((x) => (x.onchange = () => act(async () => { try { await api(`boxes/${b.id}/confirm`, { key: x.dataset.conf, on: x.checked }); } catch (e) { x.checked = !x.checked; throw e; } })));
  wirePick();
};

/* ---------- richieste ---------- */
let reqSel = null; const notes = {}; // testo scritto per ogni lista, tenuto finché la finestra è aperta
PAG.requests = () => {
  const b = cur(); if (!b) { $("#main").innerHTML = `<div>${testa("nav_requests")}${vuoto()}</div>`; return; } sel = b.id;
  const F = b.findings, ask = F.filter((f) => f.actor !== "auto"), lock = b.missing.length > 0;
  if (!F.some((f) => f.id === reqSel)) reqSel = (ask.find((f) => !f.sent) || F[0] || {}).id || null;
  const f = F.find((x) => x.id === reqSel);
  const st = (x) => (x.actor === "auto" ? tag("av", E("st_wait")) : x.sent ? tag("ok", E("st_sent")) : x.actor === "me" && lock ? tag("nn", E("st_locked")) : tag("av", E("st_ready")));
  const top = !F.length ? box("ok", E(b.lastCheck ? "rq_nothing" : "rq_check")) : ask.some((x) => x.actor === "me") ? (lock ? box("av", E("rq_locked")) : box("ok", E("rq_open", { t: when(b.fixedAt) }))) : "";
  $("#main").innerHTML = `<div>${testa("requests_t", chooser(b))}${top}${F.length ? `<div class="due inv"><div>${card(esc(b.email), F.map((x) => `<button class="voce" data-req="${x.id}"${x.id === reqSel ? ' aria-current="true"' : ""}><span class="chi"><b>${esc(x.name)}</b><small class="b">${x.sent ? E("sent_at", { t: when(x.sent.at) }) : E("act_" + x.actor)}</small></span>${st(x)}</button>`).join(""))}</div><div>${f ? reqForm(b, f, lock) : ""}</div></div>` : ""}</div>`;
  $$("[data-req]").forEach((x) => (x.onclick = () => { reqSel = x.dataset.req; PAG.requests(); $(`[data-req="${reqSel}"]`).focus(); }));
  wirePick(); wireReq(b, f);
};
function reqForm(b, f, lock) {
  const h = E("req_for", { l: f.name }), why = f.reason ? `<p class="t">${E("reason")}: ${esc(f.reason)}</p>` : "", site = `<p class="t">${link(f.url, T("official"))}</p>`;
  if (f.actor === "auto") return card(h, `<p>${how(f)}</p>${why}<p class="t">${E("auto_x")}</p>${site}`);
  if (f.actor === "me" && lock) return card(h, `<p>${how(f)}</p>${why}<div class="az"><button class="btn" data-nav="causes">${E("fix_causes")}</button></div>`);
  const prov = f.actor === "provider", n = notes[b.id + f.id] ?? (f.sent ? f.sent.note : "");
  return card(h, `<p>${how(f)}</p>${why}<form id="rf"><label class="campo">${E(prov ? "note_prov" : "note_l")}<textarea name="note" rows="4" maxlength="1500">${esc(n)}</textarea></label><p class="t">${E(prov ? "note_prov_x" : "note_x")}</p><div id="rt"></div>
  ${prov ? "" : box("av", E("once"))}<div class="az"><button class="btn">${E(prov ? "copy_only" : "copy_open")}</button><button type="button" class="btn s" data-a="seereq">${E("see_text")}</button>${f.sent ? `<button type="button" class="btn s" data-a="unsent">${E("not_sent")}</button>` : `<button type="button" class="btn s" data-a="sent">${E("i_sent")}</button>`}</div></form>`);
}
function wireReq(b, f) {
  const e = $("#rf"); if (!e) return; const id = f.id, note = () => e.note.value;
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

/* ---------- registro ---------- */
let evFil = "";
const EVF = { bad: ["listed", "offline"], good: ["gone", "fixed"], req: ["sent"] };
const EVC = { listed: "er", offline: "av", gone: "ok", fixed: "ok" };
PAG.log = () => {
  $("#main").innerHTML = `<div>${testa("nav_log", `<label class="campo" style="width:230px"><select id="fil" aria-label="${E("show")}">${opts([["", T("f_all")], ["bad", T("f_bad")], ["good", T("f_good")], ["req", T("f_req")]], evFil)}</select></label>`)}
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
  $("#main").innerHTML = `<div>${testa("nav_guide")}<div class="due"><div>${videoBox(VIDEO[0])}<div class="az"><a class="btn" href="api/manual" target="_blank" rel="noopener">${E("open_manual")}</a></div>${card(E("faq"), [1, 2, 3, 4, 5, 6, 7].map((i) => `<details><summary>${E(`q${i}`)}</summary><p>${E(`a${i}`)}</p></details>`).join(""))}</div>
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
  ${card(E("privacy"), ck("installStats", "set_install") + ck("dailyStats", "set_daily") + `<p class="t">${E("privacy_x")}</p><p class="t">${E("privacy_dns")}</p>`)}</div>`;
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
  f.onsubmit = (e) => { e.preventDefault(); act(async () => { await api("license", { daily: f.c.checked }); await reload(); closeModal(); go(old ? "home" : "guide"); }); };
}

/* ---------- azioni ---------- */
const report = async () => { if (fb.messaggio.trim().length < 5) throw new Error(T("fb_first")); return api("feedback/text", fb); };
const A = {
  close: closeModal, add: () => newForm(), edit: () => newForm(byId(sel)), canceladd: () => { const id = form && form.id; form = null; go(id ? "box" : S.boxes.length ? "boxes" : "home"); },
  open: (b) => { sel = b.dataset.id; go("box"); }, toreq: () => { reqSel = null; go("requests"); },
  check: (b) => act(() => api(`boxes/${b.dataset.id}/check`, {})),
  del: () => { const x = byId(sel); confirmBox(T("remove_one", { n: x.email }), T("remove_x"), T("remove"), () => act(async () => { await api("boxes/" + x.id, {}, "DELETE"); sel = null; await reload(); go("boxes"); }), true); },
  lists: () => { go("settings"); $("#lists").scrollIntoView(); $("#lists").focus({ preventScroll: true }); },
  pickeml: () => { if (!$("#fa").email.value.trim()) { $("#fm").innerHTML = box("er", E("e_email")); return $("#fa").email.focus(); } $("#eml").click(); }, finddns: () => cerca(),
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
  badge(); if (!["home", "boxes", "box", "causes", "requests"].includes(page)) return;
  const a = document.activeElement, m = $("#main"), y = m.scrollTop, k = a && ["data-conf", "data-req", "data-a", "id"].map((n) => a.getAttribute && a.getAttribute(n) && `[${n}="${CSS.escape(a.getAttribute(n))}"]`).find(Boolean);
  if (a && a.tagName === "TEXTAREA") return;
  PAG[page](); m.scrollTop = y; if (k && m.isConnected) { const e = $(k, m); e && e.focus({ preventScroll: true }); }
}
function stream() {
  const s = new EventSource("api/stream"); let lost = false;
  s.onopen = async () => { if (lost) { lost = false; const v = S.version; await act(reload); if (S.version !== v) return location.reload(); updBar(); if (!$("#modal .ov")) redraw(); } };
  s.onerror = () => { lost = true; };
  s.addEventListener("boxes", (e) => { S.boxes = JSON.parse(e.data); redraw(); });
  s.addEventListener("event", (e) => { S.events.push(JSON.parse(e.data)); if (page === "log") drawEvents(); });
  s.addEventListener("update", (e) => { S.update = JSON.parse(e.data); updBar(); if (S.update.error) toast(S.update.error, "er"); }); s.addEventListener("toast", (e) => toast(JSON.parse(e.data)));
}
(async () => { try { await reload(); } catch (e) { $("#app").innerHTML = `<div class="vuoto"><h1>Wolmuti Blacklist Monitor</h1>${esc(e.message)}</div>`; return; } theme(); shell(); badge(); go("home"); mq.addEventListener("change", theme); if (!S.accepted) firstRun(); stream(); })();
