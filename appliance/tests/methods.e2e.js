// The Backup page: every way to back up, and "Any USB" from start to end.  BBX_URL=... node tests/methods.e2e.js   (needs usb/STICK, usb/DISK, mirror and backup in the -dev folder)
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message));
  const shot = n => OUT ? p.screenshot({ path: OUT + '/m-' + n + '.png' }) : 0;
  const tab = async () => { await p.locator('#tabs button').nth(1).tap(); await p.waitForTimeout(400); };
  await p.goto(process.env.BBX_URL); await p.waitForSelector('.tile'); await tab(); await p.waitForSelector('[data-method=usb]');
  ok(await p.locator('.method').count() === 4, 'not four methods');
  ok(await p.evaluate(() => document.documentElement.scrollWidth <= 533 && [...document.querySelectorAll('.method')].every(m => m.getBoundingClientRect().height >= 48 && m.getBoundingClientRect().bottom <= 320)), 'too wide or too small'); await shot('list');
  await p.locator('[data-method=camera]').tap(); await p.waitForSelector('.sheet [data-sw=camera]'); await p.locator('.sheet > .row.end .btn').first().tap(); await p.waitForTimeout(400);
  await p.locator('[data-method=cloud]').tap(); await p.waitForSelector('.sheet'); await p.locator('.sheet > .row.end .btn').first().tap(); await p.waitForTimeout(400);
  await p.locator('[data-method=usb]').tap(); await p.waitForSelector('[data-src]'); await shot('pick');
  await p.locator('[data-src]', { hasText: 'STICK' }).tap(); await p.waitForFunction(() => /USB › \d/.test(document.body.textContent)); await shot('usb');
  ok(await p.locator('#go').isEnabled(), 'cannot start'); const r = await p.locator('#go').boundingBox(); ok(r.y + r.height <= 320 && r.width > 180, 'start button: ' + JSON.stringify(r));
  ok(await p.locator('[data-to].on').count() === 1 && await p.locator('[data-to]', { hasText: 'STICK' }).count() === 0, 'target choice is wrong');
  await p.locator('#go').tap(); await p.waitForSelector('.result.good', { timeout: 20000 }); await shot('done'); ok(/STICK/.test(await p.textContent('.result')), 'no folder in the result');
  await p.locator('[data-act=check]').tap(); await p.waitForTimeout(800); ok(/doc.txt|film/.test(await p.textContent('#view')), 'files do not open'); 
  await tab(); await p.locator('[data-method=usb]').tap(); await p.locator('[data-src]', { hasText: 'STICK' }).tap(); await p.waitForFunction(() => /USB › \d/.test(document.body.textContent)); ok(await p.locator('#go').isDisabled(), 'nothing new, but it can start');
  await p.locator('[data-to]', { hasText: 'mirror' }).tap(); await p.waitForTimeout(700); ok(await p.locator('#go').isEnabled(), 'the other drive cannot be chosen');
  await p.locator('[data-act=back]').tap(); await p.locator('[data-act=back]').tap(); await p.waitForSelector('[data-method=card]'); await p.locator('[data-method=card]').tap(); await p.waitForTimeout(400); ok(await p.locator('.steps, .empty, .item.tap').count() > 0, 'card method does not open');
  await b.close(); console.log(errs.length ? errs.join('\n') : 'METHODS OK'); process.exit(errs.length ? 1 : 0);
})();
