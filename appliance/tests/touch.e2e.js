// Touch behaviour at the box's screen size (533x320 CSS px at page scale 1.5). Needs a daemon on fixture folders (see ui.e2e.js).
//   BBX_URL=http://localhost:18080/ NODE_PATH=$(npm root -g) node tests/touch.e2e.js
const { chromium } = require('playwright');
const URL = process.env.BBX_URL || 'http://localhost:18080/';
(async () => {
  const b = await chromium.launch(); const errs = [];
  const ok = (c, m) => { if (!c) errs.push(m); };
  // ---- real touch events ----
  const tctx = await b.newContext({ viewport: { width: 533, height: 320 }, hasTouch: true });
  const t = await tctx.newPage(); await t.goto(URL); await t.waitForSelector('#tabs button');
  const cdp = await tctx.newCDPSession(t);
  // a real touch stream: finger down, many small moves, finger up
  const swipe = async (x, y, dy) => {
    const pt = yy => ({ x, y: yy });
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [pt(y)] });
    const n = Math.max(1, Math.abs(Math.round(dy / 10)));
    for (let i = 1; i <= n; i++) { await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [pt(y + (dy * i) / n)] }); await t.waitForTimeout(16); }
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  };
  const tapEl = async sel => { const r = await t.locator(sel).first().boundingBox(); await t.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); };
  await tapEl('#tabs [data-tab=system]'); await t.waitForTimeout(400);
  await tapEl('[data-part=settings]'); await t.waitForTimeout(800);
  const top0 = await t.evaluate(() => document.querySelector('.scroll').scrollTop);
  await swipe(266, 220, -200); await t.waitForTimeout(500);
  const top1 = await t.evaluate(() => document.querySelector('.scroll').scrollTop);
  ok(top1 > top0 + 60, `touch swipe did not scroll (${top0} -> ${top1})`);
  // a touch swipe that starts ON a switch must scroll and must not toggle it
  const before = await t.evaluate(() => [...document.querySelectorAll('.sw')].map(e => e.className).join());
  const sw = await t.locator('.sw').first().boundingBox();
  if (sw && sw.y > 60 && sw.y < 280) { await swipe(sw.x + 20, sw.y + 10, 80); await t.waitForTimeout(300); }
  ok(before === await t.evaluate(() => [...document.querySelectorAll('.sw')].map(e => e.className).join()), 'a swipe starting on a switch toggled it');
  await t.waitForTimeout(1500); // the page glides on after a swipe
  // a tap toggles
  await t.evaluate(() => document.querySelector('.scroll').scrollTop = 0);
  await tapEl('[data-open=ftp]'); await t.waitForSelector('[data-sw=ftp]');
  const r2 = await t.locator('[data-sw=ftp]').boundingBox();
  await t.touchscreen.tap(r2.x + r2.width / 2, r2.y + r2.height / 2); await t.waitForSelector('[data-ftp=on]', { timeout: 5000 });
  await t.touchscreen.tap(r2.x + r2.width / 2, r2.y + r2.height / 2); await t.waitForSelector('[data-ftp=off]', { timeout: 5000 });
  // a tap just beside the switch (inside the enlarged hit area) also works
  await t.touchscreen.tap(r2.x + r2.width + 4, r2.y + r2.height / 2); await t.waitForSelector('[data-ftp=on]', { timeout: 5000 });
  await t.touchscreen.tap(r2.x + r2.width / 2, r2.y + r2.height / 2); await t.waitForSelector('[data-ftp=off]', { timeout: 5000 });
  // target sizes on every screen
  const small = {};
  for (const [tab, part] of [['home'], ['backup'], ['log'], ['files'], ['system', 'status'], ['system', 'drives'], ['system', 'settings'], ['system', 'power']]) {
    await tapEl(`#tabs [data-tab=${tab}]`); await t.waitForTimeout(350);
    if (part) { await tapEl(`[data-part=${part}]`); await t.waitForTimeout(600); }
    const bad = await t.evaluate(() => [...document.querySelectorAll('button,.btn,.chip,.sw,select,input[type=text],.item.tap,.f')].map(e => { const r = e.getBoundingClientRect(); return { n: (e.textContent || e.className || '').trim().slice(0, 16), w: Math.round(r.width), h: Math.round(r.height) }; }).filter(x => x.w > 0 && x.h > 0 && (x.h < 44 || x.w < 44) && !(x.h >= 44 || x.w >= 44 && x.h >= 30)));
    for (const x of bad) small[tab + '/' + (part || '') + ' ' + x.n] = x.w + 'x' + x.h;
  }
  ok(Object.keys(small).length === 0, 'targets under 44 CSS px (66 device px): ' + JSON.stringify(small));
  // Manage sheet: reachable and scrollable to Format with touch
  await tapEl('#tabs [data-tab=system]'); await tapEl('[data-part=drives]'); await t.waitForTimeout(500);
  await tapEl('[data-act=manage]'); await t.waitForSelector('.sheet');
  await swipe(266, 200, -300); await t.waitForTimeout(500);
  const fr = await t.locator('[data-act=format]').boundingBox();
  ok(fr && fr.y + fr.height <= 321, 'Format not reachable by swiping the sheet');
  await tctx.close();
  // ---- mouse-style drag (the box's screen may behave like a mouse) ----
  const mctx = await b.newContext({ viewport: { width: 533, height: 320 } });
  const m = await mctx.newPage(); await m.goto(URL); await m.waitForSelector('#tabs button');
  await m.click('#tabs [data-tab=system]'); await m.click('[data-part=drives]'); await m.waitForTimeout(500);
  await m.evaluate(() => { window.__clicks = 0; document.addEventListener('click', e => { if (e.target.closest('[data-act]')) window.__clicks++; }, false); });
  const btn = await m.locator('[data-act=manage]').first().boundingBox();
  const h0 = await m.evaluate(() => document.querySelector('.scroll').scrollTop);
  await m.mouse.move(btn.x + 10, btn.y + 10); await m.mouse.down();
  for (let i = 1; i <= 8; i++) await m.mouse.move(btn.x + 10, btn.y + 10 - i * 14);
  await m.mouse.up(); await m.waitForTimeout(700);
  const h1 = await m.evaluate(() => document.querySelector('.scroll').scrollTop);
  ok(h1 > h0 + 60, `mouse drag from a button did not scroll (${h0} -> ${h1})`);
  ok(await m.evaluate(() => window.__clicks) === 0 && await m.locator('.sheet').count() === 0, 'a drag from a button pressed it');
  // glide: a quick flick keeps moving after release
  await m.evaluate(() => document.querySelector('.scroll').scrollTop = 0);
  await m.mouse.move(300, 260); await m.mouse.down();
  for (let i = 1; i <= 6; i++) { await m.mouse.move(300, 260 - i * 20); await m.waitForTimeout(8); }
  await m.mouse.up(); const g0 = await m.evaluate(() => document.querySelector('.scroll').scrollTop); await m.waitForTimeout(500);
  const g1 = await m.evaluate(() => document.querySelector('.scroll').scrollTop);
  const max = await m.evaluate(() => { const s = document.querySelector('.scroll'); return s.scrollHeight - s.clientHeight; });
  ok(g1 > g0 + 5 || g0 >= max - 1, `no glide after a flick (${g0} -> ${g1})`);
  // a plain click still presses
  await m.evaluate(() => document.querySelector('.scroll').scrollTop = 0);
  await m.locator('[data-act=manage]').first().click(); ok(await m.locator('.sheet').count() === 1, 'a normal click no longer works');
  await b.close();
  console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'TOUCH OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e); process.exit(1); });
