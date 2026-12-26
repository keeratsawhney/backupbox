// Photos, videos and other files on the whole screen, by touch. Fixture: a card EOS_DIGITAL whose folder VIEW holds
// a.jpg (45 MP), b.NEF, c.mp4 (8 s), d.webp, e.txt, f.bin and 30 more big JPEGs (the queue of small pictures).
//   BBX_URL=... BBX_OUT=dir NODE_PATH=$(npm root -g) node tests/view.e2e.js
const { chromium } = require('playwright'); const errs = [], U = process.env.BBX_URL, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage();
  p.on('pageerror', e => errs.push(e.message)); p.setDefaultTimeout(9000);
  const next = () => tap('.full [data-next]'); const wait = n => p.waitForTimeout(n), tap = async s => { const r = await p.locator(s).first().boundingBox(); await p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); await wait(120); };
  let n = 0; const shot = x => OUT && p.screenshot({ path: `${OUT}/view-${n++}-${x}.png` });
  const ok = (c, w) => { if (!c) errs.push(w); };
  const colours = () => p.evaluate(() => { const c = document.querySelector('.full canvas'); if (!c || !c.width) return ''; const d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data; let s = 0; for (let i = 0; i < d.length; i += 997) s = (s * 31 + d[i]) >>> 0; return c.width + 'x' + c.height + ':' + s; });
  await p.goto(U); await wait(600); await tap('[data-tab=files]'); await wait(300); await tap('.subtabs .chip:has-text("EOS_DIGITAL")'); await wait(400);
  await tap('.f:has-text("VIEW")'); await wait(400);
  const t0 = Date.now(); await tap('.f:has-text("a.jpg")');
  await p.waitForFunction(() => { const i = document.querySelector('.full img'); return i && i.naturalWidth === 1600 && !i.classList.contains('soft'); });
  const ms = Date.now() - t0; ok(ms < 6000, 'the photo took ' + ms + ' ms although small pictures are being made'); console.log('photo sharp after', ms, 'ms'); await shot('jpg');
  const fills = await p.evaluate(() => { const r = document.querySelector('.full img').getBoundingClientRect(); return r.height > 230 && r.width > 500; }); ok(fills, 'the photo does not fill the screen');
  await next(); await p.waitForFunction(() => { const i = document.querySelector('.full img'); return i && i.naturalWidth === 1600 && document.querySelector('.full .bar2').textContent.includes('b.NEF'); }); await shot('nef');
  await next(); await p.waitForFunction(() => document.querySelector('.full canvas') && document.querySelector('.full canvas').width === 800); await wait(500);
  const c1 = await colours(); await wait(900); const c2 = await colours(); ok(c1 && c1 !== c2, 'the video does not move'); await shot('video');
  await tap('[data-play]'); await wait(400); const c3 = await colours(); await wait(700); ok(c3 === await colours(), 'pause does not stop the video');
  const r = await p.locator('.play input').boundingBox(); await p.touchscreen.tap(r.x + r.width * 0.75, r.y + r.height / 2); await wait(1500); const at = await p.textContent('.play .num'); ok(/0:0[5-8]/.test(at), 'jumped to ' + at); await shot('seek');
  await wait(3500); ok(await p.locator('.full canvas').count() === 1, 'the video disappears at its end');
  await next(); await p.waitForFunction(() => { const i = document.querySelector('.full img'); return i && i.naturalWidth > 0; }); await wait(300); await shot('webp');
  await next(); await wait(400); ok((await p.textContent('.full .stage')).includes('hello text'), 'the text file is not shown'); await shot('text');
  await next(); await wait(400); ok((await p.textContent('.full .stage')).includes('no preview'), 'nothing is said about an unknown file'); await shot('other');
  await tap('.full [data-close]'); await wait(200); ok(await p.locator('.full').count() === 0, 'the viewer does not close'); ok(p.context().pages().length === 1, 'a second window was opened');
  if (process.env.BBX_CARD) { // the card is pulled without Eject, while a photo is open, and put back
    const fs = require('fs'), c = process.env.BBX_CARD, away = require('path').resolve(c, '../../pulled');
    await tap('.f:has-text("a.jpg")'); await wait(500); fs.renameSync(c, away); await wait(3000);
    ok(await p.locator('.full').count() === 0, 'the photo stays open without its card'); ok(await p.locator('.subtabs .chip:has-text("EOS_DIGITAL")').count() === 0, 'the pulled card is still listed'); await shot('pulled');
    fs.renameSync(away, c); await wait(3000); ok(await p.locator('.subtabs .chip:has-text("EOS_DIGITAL")').count() === 1, 'the card that was put back is not listed');
    await tap('[data-tab=backup]'); await p.waitForTimeout(300); await tap('[data-method=card]'); await wait(600); ok(await p.locator('#nm').count() === 1, 'no backup steps'); fs.renameSync(c, away); await wait(3000);
    ok(await p.locator('#nm').count() === 0, 'the backup steps stay without a card'); fs.renameSync(away, c); await wait(300);
  }
  await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'VIEW OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, errs.join('\n')); process.exit(1); });
