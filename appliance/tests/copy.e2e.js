// "Copy to…" in Files: window with progress, minimise to a pill, Home, stop, the end. The copy is a played one (a real
// one is over too fast), the last part is real. Fixture: a drive and a card with files.   BBX_URL=... node tests/copy.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message)); p.setDefaultTimeout(6000);
  const wait = n => p.waitForTimeout(n); let n = 0; const shot = x => OUT && p.screenshot({ path: `${OUT}/files-${n++}-${x}.png` });
  const tap = async s => { const l = p.locator(s).last(); await l.scrollIntoViewIfNeeded(); const r = await l.boundingBox(); await p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); await wait(300); };
  let play = true, no = 8, tk = null, stopped = false;
  const step = () => { if (tk && tk.state === 'running') { tk.percent = Math.min(97, tk.percent + 4); tk.done = tk.total * tk.percent / 100; tk.progress.done_files = Math.floor(240 * tk.percent / 100); if (stopped) { tk.state = 'failed'; tk.error = 'stopped'; } } return tk; };
  await p.route('**/api/v1/files/op', async r => { if (!play) return r.continue(); stopped = false; tk = { id: 't' + ++no, kind: 'copy', title: 'x', state: 'running', percent: 8, done: 0, total: 12.4e9, can_stop: true, progress: { phase: 'copying', speed: 310e6, eta: 38, done_files: 3, total_files: 240, current: 'DCIM/100EOS/IMG_0412.CR3' } }; await r.fulfill({ json: { ok: true, data: tk } }); });
  await p.route('**/api/v1/tasks?id=t*', async r => play ? r.fulfill({ json: { ok: true, data: step() } }) : r.continue()); await p.route('**/api/v1/tasks/stop', async r => { stopped = true; await r.fulfill({ json: { ok: true, data: {} } }); });
  await p.route('**/api/v1/status', async r => { const j = await (await r.fetch()).json(); if (play && tk && tk.state === 'running') j.data.tasks = [tk]; await r.fulfill({ json: j }); });
  const start = async () => { await tap('[data-tab=files]'); await wait(500); if (!await p.locator('.actionbar').count()) await tap('.fhead .btn:has-text("Select")'); await tap('.f >> nth=0'); await tap('.actionbar .btn:has-text("Copy to")'); await wait(400); if (await p.locator('.sheet .chip').count() > 1) await tap('.sheet .chip >> nth=' + (play ? 0 : 1)); await wait(300); await tap('.sheet .btn.primary'); await wait(500); };
  await p.goto(process.env.BBX_URL); await wait(700); await start(); await shot('window');
  ok(/310 MB\/s/.test(await p.textContent('.sheet .work')) && /of 240 files/.test(await p.textContent('.sheet .work')), 'window: ' + await p.textContent('.sheet .work'));
  await tap('[data-act=hidework]'); await wait(300); ok(await p.locator('.sheet').count() === 0, 'not minimised'); await shot('pill'); const pill = () => p.textContent('[data-workpill]'), a = await pill(); ok(/Copying \d+%/.test(a), 'pill: ' + a);
  await tap('[data-tab=log]'); await wait(1300); ok(await pill() !== a, 'the pill does not move: ' + a); await shot('log');
  await tap('[data-tab=home]'); await wait(400); await shot('home'); ok(/Copying/.test(await p.textContent('.home .work')) && await p.locator('.home [data-act=stopwork]').count() === 1, 'Home does not show the copy');
  const fit = await p.evaluate(() => { const v = document.querySelector('.home'); return v.scrollHeight <= v.clientHeight + 1; }); ok(fit, 'Home scrolls');
  await tap('[data-workpill]'); ok(await p.locator('.sheet .work').count() === 1, 'the pill does not open the window'); await tap('.sheet [data-act=stopwork]'); await shot('ask'); await tap('.sheet .btn.solid'); await wait(1200); await shot('stopped');
  ok(/Stopped/.test(await p.textContent('.sheet')), 'no word about the stop'); await tap('.sheet .btn.primary'); await wait(400); ok(await p.locator('.home .hero,.home .result').count() === 1 && await p.locator('[data-workpill]').count() === 0, 'Home stays with the copy');
  await start(); tk.state = 'done'; await wait(1200); await shot('done'); ok(/Copied/.test(await p.textContent('.sheet')), 'no word about the end'); await tap('[data-act=opendest]'); await wait(400); ok(await p.locator('.files').count() === 1, 'the folder does not open');
  play = false; tk = null; await start(); await wait(2500); await shot('real'); ok(/Copied/.test(await p.textContent('.sheet')), 'real copy: ' + await p.textContent('.sheet'));
  await tap('[data-act=opendest]'); await wait(500); await shot('badge'); ok(await p.locator('.f .tag').count() >= 1, 'no NEW badge');
  await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'COPY OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, errs); process.exit(1); });
