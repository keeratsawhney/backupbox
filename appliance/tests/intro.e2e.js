// The start picture opens into Home and the box says goodbye.  BBX_URL=... node tests/intro.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT, U = process.env.BBX_URL;
(async () => {
  const b = await chromium.launch(), ctx = await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true });
  for (const theme of ['dark', 'light']) {
    const p = await ctx.newPage(); p.on('pageerror', e => errs.push(e.message)); let hold, held = new Promise(r => { hold = r; });
    await p.route('**/api/v1/settings', async r => { const q = await r.fetch(), j = await q.json(); j.data.theme = theme; j.data.logo = 'yws'; await held; await r.fulfill({ response: q, json: j }); });
    await p.goto(U + '?intro=1'); await p.waitForTimeout(700);
    const r = await p.locator('#intro .ilogo').boundingBox(); ok(Math.abs(r.y - 41.6) < 1.5 && Math.abs(r.height - 204.8) < 1.5 && Math.abs(r.x + r.width / 2 - 266.5) < 1.5, 'the logo is not where the start picture has it: ' + JSON.stringify(r));
    if (OUT) await p.screenshot({ path: `${OUT}/i-${theme}-0.png` });
    hold(); await p.waitForSelector('.tile'); const t0 = Date.now(); await p.locator('[data-tab=files]').tap(); await p.waitForTimeout(100); ok(await p.locator('[data-tab=files].on').count() === 1, 'the page cannot be used while the picture opens'); await p.locator('[data-tab=home]').tap();
    // while the logo flies up, Home is behind it: nothing black in between, no box around the logo
    ok(await p.evaluate(() => new Promise(done => { const t0 = Date.now(), f = () => { const e = document.querySelector('#intro'); if (!e) return done(true); if (getComputedStyle(e).backgroundColor !== 'rgba(0, 0, 0, 0)' || [...e.querySelectorAll('.ilogo')].some(x => getComputedStyle(x).backgroundColor !== 'rgba(0, 0, 0, 0)')) return done(false); Date.now() - t0 > 900 ? done(true) : requestAnimationFrame(f); }; f(); })), 'the start picture covers Home');
    if (OUT) for (let i = 1; i < 6; i++) { await p.waitForTimeout(40); await p.screenshot({ path: `${OUT}/i-${theme}-${i}.png` }); }
    await p.waitForFunction(() => !document.querySelector('#intro'), null, { timeout: 5000 }); ok(Date.now() - t0 < 4500, 'the start picture stays too long');
    await p.waitForTimeout(700);  if (OUT) await p.screenshot({ path: `${OUT}/i-${theme}-6.png` });
    await p.close();
  }
  // nothing that is drawn again and again by the page: it made the real screen flicker
  const q = await ctx.newPage(); await q.goto(U); await q.waitForSelector('.tile'); ok(await q.locator('#intro').count() === 0, 'the start picture on a normal visit');
  // switching off: the messages the box sends
  const w = await ctx.newPage(); let send; await w.routeWebSocket(/\/ws/, s => { send = m => s.send(JSON.stringify(m)); }); await w.goto(U); await w.waitForSelector('.tile'); await w.waitForTimeout(300);
  send({ type: 'power', data: { state: 'off' } }); await w.waitForTimeout(900); ok(/off/i.test(await w.textContent('.bigstate')), 'no text'); if (OUT) await w.screenshot({ path: `${OUT}/i-off-0.png` });
  ok(await w.locator('canvas').count() === 0 && await w.evaluate(() => document.querySelector('.ilogo').getAnimations({ subtree: true }).length) === 0, 'the logo is animated by the page');
  const f = await w.evaluate(() => [...document.querySelectorAll('.bigstate>*')].every(e => { const r = e.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; })); ok(f, 'the closing picture does not fit');
  send({ type: 'power', data: { state: 'bye' } }); await w.waitForTimeout(250); if (OUT) await w.screenshot({ path: `${OUT}/i-off-1.png` }); await w.waitForTimeout(450); if (OUT) await w.screenshot({ path: `${OUT}/i-off-2.png` });
  ok(await w.evaluate(() => getComputedStyle(document.querySelector('.bigstate'), '::after').opacity) > 0.95, 'not black at the end');
  await b.close(); console.log(errs.length ? errs.join('\n') : 'INTRO OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, errs); process.exit(1); });
