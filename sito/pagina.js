// Riconosce il sistema nel browser: il dato non si invia e non si salva. Senza JavaScript restano visibili tutti i file.
function pagina(R, lingua) {
  const $ = (s) => R.querySelector(s), $$ = (s) => [...R.querySelectorAll(s)], u = navigator.userAgent, d = navigator.userAgentData;
  const tel = /Android|iPhone|iPad|iPod/i.test(u) || (/Mac/.test(u) && navigator.maxTouchPoints > 1);
  const suo = tel ? null : /Windows/.test(u) ? "win" : /Mac/.test(u) ? "mac" : /Linux|X11|CrOS/.test(u) ? "lin" : null;
  const tabs = $$(".tabs button");
  const apri = (k) => tabs.forEach((t) => { const s = t.id === "t-" + k; t.setAttribute("aria-selected", s); t.tabIndex = s ? 0 : -1; $("#p-" + t.id.slice(2)).hidden = !s; });
  $(".tabs").hidden = false; $("#tel").hidden = !tel; apri(suo || "win");
  if (suo) $("#t-" + suo).insertAdjacentHTML("beforeend", `<small>${$(".tabs").dataset.tuo}</small>`);
  tabs.forEach((t, i) => { t.onclick = () => apri(t.id.slice(2)); t.onkeydown = (e) => { const v = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (v) { const n = tabs[(i + v + 3) % 3]; n.click(); n.focus(); } }; });
  // Il processore si conosce solo con alcuni browser: su Windows ARM il pulsante grande propone la versione ARM64.
  if (suo === "win" && d && d.getHighEntropyValues) d.getHighEntropyValues(["architecture"]).then((a) => { if (a.architecture === "arm") { $("#w-x64").hidden = true; $("#w-arm").hidden = false; } }).catch(() => {});
  $("#copia").onclick = async (e) => { const b = e.currentTarget; try { await navigator.clipboard.writeText(b.dataset.url); b.textContent = b.dataset.ok; } catch { b.textContent = b.dataset.no; } };
  const dm = $("#demo"), fr = $("#demo iframe"); $("#apri-demo").onclick = () => { if (!fr.getAttribute("src")) fr.src = "/demo/wolmuti-blacklist-monitor/#" + lingua; dm.showModal(); history.pushState({ demo: 1 }, ""); };
  // Il tasto Indietro chiude la demo e lascia aperta la pagina.
  const indietro = () => dm.open && dm.close();
  $("#chiudi-demo").onclick = () => dm.close(); addEventListener("popstate", indietro);
  dm.addEventListener("close", () => { if (history.state && history.state.demo) history.back(); });
  const z = $("#zoom"), zi = $("#zoom img"); $$(".sch button").forEach((b) => (b.onclick = () => { zi.src = b.firstElementChild.src; zi.alt = b.firstElementChild.alt; z.showModal(); })); z.onclick = () => z.close();
}

document.querySelectorAll(".wbm").forEach((R) => pagina(R, R.lang));
