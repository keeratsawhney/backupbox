// A sleeping box: the first touch only wakes it, at once, and the page is usable again; also when the box wakes by itself.
//   BBX_URL=... NODE_PATH=$(npm root -g) node tests/wake.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); };
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message));
  let dark = false, slow = 0, sock = null; const wait = n => p.waitForTimeout(n);
  await p.route('**/api/v1/status', async r => { const j = await (await r.fetch()).json(); j.data.power = { screen: dark ? 'off' : 'on', sleeping: dark, countdown: 0 }; await r.fulfill({ json: j }); });
  await p.route('**/api/v1/screen/touch', async r => { await new Promise(x => setTimeout(x, slow)); dark = false; await r.fulfill({ json: { ok: true, data: { swallow: true } } }); });
  await p.routeWebSocket('**/api/v1/ws', w => { sock = w; });
  await p.goto(process.env.BBX_URL); await wait(700);
  const told = () => sock.send(JSON.stringify({ type: 'power', data: {} })), wake = () => p.evaluate(() => [...document.querySelectorAll('.wake')].filter(x => x.style.opacity !== '0').length), tab = () => p.evaluate(() => (document.querySelector('#tabs button.on') || {}).dataset?.tab);
  const r = await p.locator('[data-tab=files]').boundingBox(), tap = () => p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2);
  dark = true; told(); await wait(500); ok(await wake() === 1, 'no cover on the sleeping screen');
  slow = 1500; await tap(); await wait(150); ok(await wake() === 0, 'the page waits for the box before it shows again'); ok(await tab() === 'home', 'the waking touch pressed a button: ' + await tab()); await wait(1800);
  ok(await wake() === 0, 'dark again'); await tap(); await wait(300); ok(await tab() === 'files', 'the page does not react after waking: ' + await tab());
  dark = true; told(); await wait(500); ok(await wake() === 1, 'no cover the second time'); dark = false; told(); await wait(400); ok(await wake() === 0, 'the cover stays although the box is awake');
  await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'WAKE OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message); process.exit(1); });
