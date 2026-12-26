// After an update with other screen drivers only the OK button on the box's own screen counts.  BBX_URL=... node tests/eyes.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch();
  for (const kiosk of [true, false]) {
    const p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message));
    const seen = []; let upd = { updated: true, eyes: true, other: '2026.12.12' };
    await p.route('**/api/v1/status', async r => { const j = await (await r.fetch()).json(); j.data.update = upd; await r.fulfill({ json: j }); });
    await p.route('**/api/v1/update/seen', r => { seen.push(r.request().postDataJSON()); upd = {}; r.fulfill({ json: { ok: true } }); });
    await p.goto(process.env.BBX_URL + (kiosk ? '?kiosk=1' : '')); await p.waitForSelector('[data-told]'); if (OUT && kiosk) await p.screenshot({ path: OUT + '/eyes.png' });
    ok(/within 10 minutes/.test(await p.textContent('.sheet')), 'no hint'); const r = await p.locator('.sheet .btn.primary').boundingBox(); ok(r.y + r.height <= 320, 'OK is not on the screen');
    if (kiosk) { await p.touchscreen.tap(8, 8); await p.waitForTimeout(500); ok(!seen.length, 'a tap beside the window counts'); await p.waitForSelector('[data-told]', { timeout: 25000 }).catch(() => { }); ok(await p.locator('[data-told]').count() === 1, 'the message is gone'); }
    await p.locator('.sheet .btn.primary').tap(); await p.waitForTimeout(400); ok(kiosk ? seen.length === 1 && seen[0].ok === true : !seen.length, 'sent: ' + JSON.stringify(seen));
  }
  await b.close(); console.log(errs.length ? errs.join('\n') : 'EYES OK'); process.exit(errs.length ? 1 : 0);
})();
