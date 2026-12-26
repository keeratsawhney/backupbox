// Long names while copying: vertical room for the picture is short, but nothing may be cut in height and the end of the name (number, ending) stays readable.  BBX_URL=... node tests/names.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
const LONG = 'DCIM/100MSDCF/20261226_Wedding_Reception_Second_Camera_Anna_and_Michael_A7M4_08123.ARW', F = 'Smith Family Productions/2026-12-26 1830 Wedding Reception/Second Unit/Card 1';
(async () => {
  const b = await chromium.launch();
  for (const [w, hh] of [[533, 320], [390, 760]]) for (const nm of [LONG, 'DCIM/100EOS5D/IMG_4412.CR3']) for (const kind of ['job', 'copy']) {
    const p = await (await b.newContext({ viewport: { width: w, height: hh }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message)); let k = 0;
    await p.route('**/api/v1/status', async r => { const j = await (await r.fetch()).json(), d = j.data; k++; const cur = nm.replace(/(\d+)\.(\w+)$/, (_, n, e) => String(+n + k).padStart(n.length, '0') + '.' + e);
      if (kind === 'job') Object.assign(d, { running: true, job: { state: 'copying', card: 'C', folder: F, progress: { percent: 43, speed: 184e6, done_files: 812, total_files: 1890, eta: 4120, current: cur } } });
      else d.tasks = [{ id: 'T', kind: 'copy', state: 'running', percent: 43, done: 4e8, total: 9e8, progress: { done_files: 8, total_files: 90, speed: 1e8, eta: 60, current: cur } }];
      await r.fulfill({ json: j }); });
    await p.goto(process.env.BBX_URL); await p.waitForTimeout(1200); if (kind === 'copy') { await p.locator('[data-task], .pill.tap').first().tap(); await p.waitForTimeout(500); }
    for (let i = 0; i < 2; i++) { await p.evaluate(() => refresh()).catch(() => { }); await p.waitForTimeout(2200); }
    const id = [kind, w, nm === LONG ? 'long' : 'short'].join('-'); if (OUT) await p.screenshot({ path: `${OUT}/n-${id}.png` });
    const r = await p.evaluate(() => { const box = document.querySelector('[data-j=names]') || document.querySelector('.work [data-j=current]'); if (!box) return 'no name'; const B = box.getBoundingClientRect(), l = box.matches('[data-j=names]') ? [...box.children] : [box]; const e = l[0]; if (!e) return 'no name';
      const R = e.getBoundingClientRect(); if (R.bottom > B.bottom + 1 || B.bottom > innerHeight) return 'cut in height: ' + Math.round(R.bottom - B.bottom); const half = l.slice(1).find(x => { const q = x.getBoundingClientRect(); return q.top < B.bottom - 2 && q.bottom > B.bottom + 2; }); if (half) return 'a line is cut in half';
      const s = e.querySelector('.tail') || e; if (s.scrollWidth > s.clientWidth + 1) return 'the end is cut'; return ''; });
    ok(!r, id + ': ' + r); await p.close();
  }
  await b.close(); console.log(errs.length ? errs.join('\n') : 'NAMES OK'); process.exit(errs.length ? 1 : 0);
})();
