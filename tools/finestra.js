// Apre il programma vero con una casella appena collegata, senza richieste né ricerche, e passa da tutte le pagine.
// node tools/finestra.js PROGRAMMA [CARTELLA_PLAYWRIGHT]. Il programma va compilato con -X main.siteURL=http://127.0.0.1:9
const fs = require('fs'), os = require('os'), path = require('path'), cp = require('child_process');
const { chromium } = require(process.argv[3] || 'playwright');
(async () => {
  const T = fs.mkdtempSync(path.join(os.tmpdir(), 'wbm-')), D = T + '/dati-data', X = T + '/wbm', bad = []; fs.mkdirSync(D); fs.copyFileSync(process.argv[2], X); fs.chmodSync(X, 0o755);
  const mail = [{ email: 'uno@gmail.com', host: 'imap.gmail.com', user: 'uno@gmail.com', web: 'google', saved: false, last: 0 }, { email: 'due@example.com', host: 'imap.example.com', user: 'due@example.com', saved: false, last: 0 }];
  fs.writeFileSync(D + '/impostazioni.json', JSON.stringify({ terms: 99, appVersion: '', settings: { lang: 'it', theme: 'auto', auto: false, checkAt: '09:00', installStats: false, dailyStats: false, lists: {} }, mail }));
  const p = cp.spawn(X, ['-background'], { stdio: 'ignore' }), b = await chromium.launch({ args: ['--no-sandbox'] }), ok = (n, c) => { console.log((c ? 'ok   ' : 'FAIL ') + n); if (!c) bad.push(n); };
  try {
    for (let n = 0; n < 50 && !fs.existsSync(D + '/istanza.json'); n++) await new Promise((r) => setTimeout(r, 200));
    const i = JSON.parse(fs.readFileSync(D + '/istanza.json')), g = await b.newPage({ viewport: { width: 1100, height: 800 } }); g.setDefaultTimeout(5000);
    g.on('pageerror', (e) => { ok('errore nella finestra: ' + e.message, false); });
    await g.goto(`http://127.0.0.1:${i.port}/?k=${i.token}`);
    for (const k of ['home', 'log', 'guide', 'settings', 'support', 'mail']) { await g.click(`nav [data-nav=${k}]`); ok('pagina ' + k, (await g.getAttribute(`nav [data-nav=${k}]`, 'aria-current')) === 'page' && (await g.locator('main h1').count()) > 0); }
    ok('due caselle nel menù', (await g.locator('#mbox option').count()) === 2);
    await g.selectOption('#mbox', 'due@example.com'); await g.click('[data-a=mailpass]'); ok('password della casella', await g.isVisible('#mc [name=password]'));
    await g.click('[data-a=mailcancel]'); await g.click('[data-a=mailadd]'); ok('quattro tipi di casella', (await g.locator('.tipo').count()) === 4 && (await g.locator('#mc').count()) === 0);
    for (const v of ['google', 'microsoft']) { await g.click(`[data-via=${v}]`); ok(v + ': accesso dalla sua pagina', (await g.locator('#mc [name=password]').count()) === 0 && (await g.locator('#mc .btn:not(.s)').isEnabled())); }
    await g.click('[data-via=google]'); await g.fill('#mc [name=email]', 'x@hotmail.com'); await g.keyboard.press('Tab'); await g.waitForSelector('[data-via=microsoft][aria-pressed=true]'); ok('l\'indirizzo corregge la scelta', true);
    await g.click('[data-via=other]'); await g.fill('#mc [name=email]', 'x@libero.it'); await g.keyboard.press('Tab'); await g.waitForTimeout(400); ok('altra casella: email e password', await g.isVisible('#mc [name=password]'));
    await g.click('[data-via=manual]'); ok('manuale: server e porta', await g.isVisible('#mc [name=host]') && (await g.inputValue('#mc [name=email]')) === 'x@libero.it');
    if (process.env.FOTO) await g.screenshot({ path: process.env.FOTO });
  } catch (e) { ok(e.message.slice(0, 300), false); }
  await b.close(); p.kill(); setTimeout(() => { fs.rmSync(T, { recursive: true, force: true }); process.exit(bad.length ? 1 : 0); }, 800);
})();
