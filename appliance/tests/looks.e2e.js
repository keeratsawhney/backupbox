// Files: the four ways it can look, and sorting. Fixture: a card EOS_DIGITAL with the folder VIEW (see view.e2e.js).
//   BBX_URL=... BBX_OUT=dir node tests/looks.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch({ ignoreDefaultArgs: ['--hide-scrollbars'] }), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message)); p.setDefaultTimeout(6000);
  const wait = n => p.waitForTimeout(n); let n = 0; const shot = x => OUT && p.screenshot({ path: `${OUT}/look-${n++}-${x}.png` }), tap = async s => { await p.locator(s).last().tap(); await wait(350); };
  const open = async () => { await tap('[data-tab=files]'); await wait(300); if (await p.locator('.subtabs .chip:has-text("EOS_DIGITAL")').count()) await tap('.subtabs .chip:has-text("EOS_DIGITAL")'); await wait(400); if (await p.locator('.f:has-text("VIEW")').count()) await tap('.f:has-text("VIEW")'); await wait(700); };
  const names = () => p.evaluate(() => [...document.querySelectorAll('.f .nm')].map(e => e.textContent)), wide = () => p.evaluate(() => document.querySelector('.f').getBoundingClientRect().width);
  await p.goto(process.env.BBX_URL); await wait(800); await open(); const w = {};
  await tap('[data-view]'); await shot('window'); ok(await p.locator('.looks .chip').count() === 4 && await p.evaluate(() => { const s = document.querySelector('.sheet'); return s.scrollHeight <= s.clientHeight + 1; }), 'the window does not fit'); await tap('.looks [data-look=grid]').catch(() => 0);
  for (const k of ['large', 'small', 'list', 'grid']) { if (!await p.locator('.looks').count()) await tap('[data-view]'); await tap(`.looks [data-look=${k}]`); await wait(250); w[k] = await wide(); await shot(k); if (k === 'list') ok(await p.locator('.f .inf').count() > 5 && /JPG · [\d.]+ (KB|MB) · /.test(await p.locator('.f:has-text("a.jpg") .inf').textContent()), 'list line: ' + await p.locator('.f .inf').first().textContent()); }
  ok(w.small < w.grid && w.grid < w.large && w.large < w.list, 'sizes: ' + JSON.stringify(w));
  // the place in the list stays
  const top = () => p.evaluate(() => { const y = document.querySelector('.fhead').getBoundingClientRect().bottom; return [...document.querySelectorAll('.f')].find(x => x.getBoundingClientRect().bottom > y + 8).textContent; });
  await p.evaluate(() => { document.querySelector('#view .scroll').scrollTop = 420; }); await wait(200); const was = await top(); await tap('[data-view]'); await tap('.looks [data-look=list]'); ok((await top()).startsWith(was), 'the place is lost: ' + was + ' → ' + await top()); await shot('place'); await tap('[data-view]'); await tap('[data-sort=type]'); await wait(400); const l = await names(), ext = l.map(x => x.split('.').pop().toLowerCase()); ok(ext.every((x, i) => !i || x >= ext[i - 1]), 'sorted by type: ' + ext);
  await p.locator('.fhead .btn:has-text("Select")').tap(); await wait(200); await p.locator('.f').nth(1).tap(); await wait(200); await shot('picked'); ok(await p.locator('.f.sel').count() === 1, 'select in the list'); await tap('.fhead .btn.primary');
  await p.reload(); await wait(800); await open(); ok(await p.locator('.files').getAttribute('data-look') === 'list' && (await names()).join() === l.join(), 'the choice is forgotten'); await tap('.f:has-text("a.jpg")'); await wait(400); ok(await p.locator('.full').count() === 1, 'a photo opens from the list');
  await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'LOOKS OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, errs); process.exit(1); });
