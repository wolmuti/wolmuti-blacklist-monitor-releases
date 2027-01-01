// Crea le immagini dei manuali con dati inventati: node tools/anteprime.js CARTELLA_PLAYWRIGHT [CARTELLA] [LINGUE]
// Usa la vera interfaccia di web/ e risposte finte: nessuna domanda alle liste e nessun invio in rete.
const http = require('http'), fs = require('fs'), path = require('path');
const { chromium } = require(process.argv[2] || 'playwright');
const R = path.join(__dirname, '..'), W = R + '/web/', V = /version\s*=\s*"([^"]+)"/.exec(fs.readFileSync(R + '/main.go', 'utf8'))[1];
const O = (process.argv[3] || R + '/docs/img') + '/', LANG = (process.argv[4] || 'it,en,fr,pt,es').split(',');
const H = 36e5, day = new Date().setHours(9, 0, 0, 0), now = Date.now(), last = day < now ? day : day - 24 * H;
// Le liste vere, lette dal motore: così le immagini non restano indietro.
const LISTS = [...fs.readFileSync(R + '/motore/liste.go', 'utf8').matchAll(/\{ID: "([\w-]+)", Name: "([^"]+)"[^\n]*/g)].map((m) => ({ id: m[1], name: m[2], domain: m[0].includes('Domain: true'), consent: m[0].includes('Consent: true'), terms: /Terms: "([^"]+)/.exec(m[0])?.[1] || 'https://www.spamhaus.org/', on: true }));
const F = (id, name, exit, list, actor, ago, sent) => ({ id, name, exit, list, actor, url: 'https://example.com', domain: false, ip: '203.0.113.25', since: last - ago * 24 * H, stale: false, sent: sent || null });
const res = (bad, unk) => LISTS.map((l) => ({ list: l.id, state: bad.includes(l.id) ? 'listed' : unk.includes(l.id) ? 'unknown' : 'free', why: unk.includes(l.id) ? 'refused' : '' }));
const cause = (dkim, dmarc) => [{ id: 'spf', state: 'ok', code: 'spf_ok', info: 'v=spf1 ip4:203.0.113.25 -all' }, dkim ? { id: 'dkim', state: 'ok', code: 'dkim_ok', info: 'mail' } : { id: 'dkim', state: 'bad', code: 'dkim_none', info: 'mail' }, { id: 'dmarc', state: 'warn', code: 'dmarc_watch', info: 'v=DMARC1; p=none' }, { id: 'mx', state: 'ok', code: 'mx_ok', info: 'mail.studiorossi.example' }, { id: 'ptr', state: 'ok', code: 'ptr_ok', info: 'mail.studiorossi.example' }];
function state(l, theme, fixed, empty) {
  const bad = [F('barracuda', 'Barracuda', 'form', 'barracuda', 'me', 1), F('spamhaus-css', 'Spamhaus CSS', 'form', 'spamhaus', 'me', 1, fixed ? { at: now - 20 * 6e4, note: '' } : null), F('spamcop', 'SpamCop', 'auto', 'spamcop', 'auto', 0), F('uceprotect1', 'UCEPROTECT 1', 'auto', 'uceprotect1', 'auto', 2)];
  const boxes = empty === true ? [] : [
    { id: 'a', email: 'info@studiorossi.example', domain: 'studiorossi.example', ip: '203.0.113.25', owner: 'me', selector: 'mail', lastCheck: last, results: res(['barracuda', 'spamhaus', 'spamcop', 'uceprotect1'], ['surbl']), causes: cause(fixed), confirm: { pass: true, av: true, news: !!fixed }, fixedAt: fixed ? now - 32 * 6e4 : 0, busy: false, findings: bad, missing: fixed ? [] : ['dkim', 'news'], next: last + 24 * H },
    { id: 'b', email: 'ordini@cartolerianeri.example', domain: 'cartolerianeri.example', ip: '198.51.100.40', owner: 'provider', selector: '', lastCheck: last, results: res(['mailspike'], []), causes: cause(true), confirm: {}, fixedAt: 0, busy: false, findings: [F('mailspike', 'Mailspike', 'form', 'mailspike', 'provider', 0)], missing: ['pass', 'av', 'news'], next: last + 24 * H },
    { id: 'c', email: 'posta@officinabianchi.example', domain: 'officinabianchi.example', ip: '198.51.100.7', owner: 'me', selector: '', lastCheck: last, results: res([], []), causes: cause(true), confirm: {}, fixedAt: 0, busy: false, findings: [], missing: ['pass', 'av', 'news'], next: last + 24 * H }];
  const ev = [['added', 72, ''], ['listed', 48, 'UCEPROTECT 1'], ['listed', 24, 'Barracuda'], ['fixed', 1, ''], ['sent', .5, 'Spamhaus CSS']].map(([type, h, text]) => ({ t: now - h * H, name: 'info@studiorossi.example', host: '203.0.113.25', type, text }));
  return { version: V, lang: l, terms: 1, accepted: true, license: '', boxes, events: ev, lists: LISTS.map((x) => ({ ...x, on: !x.consent || empty !== true })), maxBoxes: 20, mail: empty === 'posta' ? posta(l) : [], canSave: true, maxMails: 500, dataDir: 'dati-data', portable: true, update: {}, settings: { lang: l, theme, auto: true, checkAt: '09:00', notify: true, background: true, autostart: true, installStats: true, dailyStats: false } };
}
// Messaggi inventati per la pagina che trova lo spam.
const IOTA = { it: ['Il tuo pacco è fermo: paga 1,99 €', 'Fattura in allegato', 'Offerta riservata a te', 'pacco bloccato'], en: ['Your parcel is on hold: pay £1.99', 'Invoice attached', 'An offer just for you', 'parcel on hold'], fr: ['Ton colis est bloqué : paie 1,99 €', 'Facture en pièce jointe', 'Une offre réservée pour toi', 'colis bloqué'], pt: ['A tua encomenda está retida: paga 1,99 €', 'Fatura em anexo', 'Uma oferta só para ti', 'encomenda retida'], es: ['Tu paquete está retenido: paga 1,99 €', 'Factura adjunta', 'Una oferta solo para ti', 'paquete retenido'] };
const R_ = (code, info) => ({ code, info: info || '', points: 1 });
const posta = (l) => [{ email: 'info@studiorossi.example', host: 'mail.studiorossi.example', user: 'info', saved: true, last: now, ready: true, busy: false, step: '', done: 0, total: 0, err: '', seen: 214, undo: 0, moved: 0, where: '', junk: true, folder: 'INBOX', folders: [{ id: 'INBOX', name: 'INBOX', kind: 'inbox' }, { id: 'Spam', name: 'Spam', kind: 'junk' }], list: [
  { uid: 1, level: 'spam', from: 'avvisi@consegne-rapide.example', name: 'Express', subject: IOTA[l][0], at: now - 5 * H, reasons: [R_('fake', 'consegne-rapide.example'), R_('words', IOTA[l][3])] },
  { uid: 2, level: 'spam', from: 'contabile@forniture.example', name: '', subject: IOTA[l][1], at: now - 30 * H, reasons: [R_('listed', '198.51.100.99 (SpamCop, PSBL)'), R_('file', 'fattura.pdf.exe')] },
  { uid: 3, level: 'doubt', from: 'news@negozio.example', name: 'Shop', subject: IOTA[l][2], at: now - 50 * H, reasons: [R_('unsigned', 'negozio.example'), R_('notme')] }] }];
const cur = {}; // una risposta per lingua: le lingue si fotografano insieme
const TY = { '.svg': 'image/svg+xml', '.css': 'text/css', '.js': 'text/javascript', '.png': 'image/png', '.woff2': 'font/woff2', '.json': 'application/json', '.html': 'text/html' };
const srv = http.createServer((q, r) => {
  const u = q.url.split('?')[0]; if (u === '/api/state') return r.end(JSON.stringify(cur[q.headers['x-lingua']]));
  if (u.startsWith('/api')) return r.writeHead(204).end();
  const f = W + (u === '/' ? 'index.html' : u.slice(1)); r.setHeader('content-type', TY[path.extname(f)] || 'text/plain'); r.end(fs.existsSync(f) ? fs.readFileSync(f) : '');
});
srv.listen(0, '127.0.0.1', async () => {
  const U = `http://127.0.0.1:${srv.address().port}/`; fs.mkdirSync(O, { recursive: true });
  const b = await chromium.launch({ args: ['--no-sandbox'] }), bad = [];
  const one = async (l) => {
    const p = await (await b.newContext({ viewport: { width: 1180, height: 800 }, deviceScaleFactor: 1.6, reducedMotion: 'reduce', extraHTTPHeaders: { 'x-lingua': l } })).newPage(); p.setDefaultTimeout(8000);
    p.on('pageerror', (e) => bad.push(l + ': ' + e)); p.on('console', (m) => { if (m.type() === 'error' && !/stream|MIME/.test(m.text() + m.location().url)) bad.push(l + ': ' + m.text() + m.location().url); });
    const s = async (n) => { await p.waitForTimeout(250); const w = await p.evaluate(() => { const m = document.querySelector('main'); return m.scrollWidth - m.clientWidth; }); if (!(await p.getAttribute('html', 'lang')).startsWith(l)) bad.push(`${l}-${n}: lingua sbagliata`); if (w > 1) bad.push(`${l}-${n}: esce di ${w}px`); if (await p.evaluate(() => /undefined|\{\w+\}|\b(nav|st|ev|cx|how|m|r|lv)_\w+/.test(document.body.innerText))) bad.push(`${l}-${n}: testo mancante`); await p.screenshot({ path: `${O}${l}-${n}.jpg`, type: 'jpeg', quality: 84 }); };
    const open = async (c) => { cur[l] = c; await p.goto(U); await p.waitForSelector('.cima'); };
    await open(state(l, 'light')); await s('inizio');
    await p.locator('[data-a=open]').first().click(); await s('risultato');
    await open(state(l, 'light', true)); await p.locator('[data-a=open]').first().click(); await p.locator('.passo').nth(1).evaluate((e) => e.scrollIntoView()); await s('richieste');
    await p.click('nav [data-nav=mail]'); await s('collega'); await p.fill('#mc [name=email]', 'info@studiorossi.example'); await p.click('[data-a=mailman]'); await p.fill('#mc [name=host]', 'imap.studiorossi.example'); await p.waitForTimeout(200); await s('manuale');
    await open(state(l, 'light', true, 'posta')); await p.click('nav [data-nav=mail]'); await s('posta');
    await p.click('nav [data-nav=log]'); await s('registro'); await p.click('nav [data-nav=settings]'); await p.evaluate(() => document.querySelector('#lists').scrollIntoView()); await s('liste');
    await open(state(l, 'dark', true, 'posta')); await p.click('nav [data-nav=mail]'); await s('scuro');
    await p.context().close();
  };
  try { await Promise.all(LANG.map(one)); } catch (e) { bad.push(String(e)); }
  await b.close(); srv.close(); if (bad.length) { console.error(bad.join('\n')); process.exitCode = 1; } else console.log('immagini a posto');
});
