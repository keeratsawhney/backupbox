// The clock, Wi-Fi and Bluetooth stay in their place however many pills there are; nothing important disappears.
// BBX_URL=... node tests/topbar.e2e.js
const { chromium } = require('playwright'); const errs = [], OUT = process.env.BBX_OUT;
const job = (state, percent) => ({ state, card: 'C', folder: 'A/B', progress: { percent, speed: 1e8, done_files: 1, total_files: 2 } });
const bat = { present: true, percent: 100, state: 'discharging', level: 'ok', minutes: 1439 };
const ALL = { under_voltage: true, temp: 78, battery: bat, clock: 'bad', full: true };
const CASES = {
  quiet: { temp: 52 }, battery: { temp: 52, battery: bat, update: { available: { version: '9' } } },
  copy: { ...ALL, running: true, job: job('copying', 88.8), update: { pending: '9' } }, check: { ...ALL, running: true, job: job('verifying', 99), update: { available: { version: '9' } } },
  mirror: { ...ALL, running: true, job: job('mirror', 100), update: { error: 'x' } },
  cloud: { ...ALL, cloud: { state: 'sending', done: 1234, files: 5678 }, update: { pending: '9' } },
  task: { ...ALL, tasks: [{ id: 'u', kind: 'update', state: 'running', percent: 77 }] }, copyto: { ...ALL, tasks: [{ id: 'k', kind: 'copy', state: 'running', percent: 66 }], update: { pending: '9' } },
};
(async () => {
  const b = await chromium.launch(); let seen = {};
  await Promise.all(['en', 'de', 'es', 'fr'].flatMap(lang => [533, 390].map(async width => {
    const p = await (await b.newContext({ viewport: { width, height: width === 533 ? 320 : 760 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(lang + ' ' + e.message));
    let st = {};
    await p.route('**/api/v1/settings', async r => { const j = await (await r.fetch()).json(); Object.assign(j.data, { language: lang, box_name: 'Studio North Backup' }); await r.fulfill({ json: j }); });
    await p.route('**/api/v1/status', async r => { const j = await (await r.fetch()).json(), d = j.data; Object.assign(d, { wifi: { available: true, ssid: 'S', signal: -50 }, bluetooth: { on: true }, job: null, running: false, tasks: [], update: {}, battery: null, cloud: null }, st, { clock: { ...d.clock, suspect: st.clock === 'bad' } }); d.drives = !st.full ? [] : [{ id: 'q', name: 'Q', mounted: true, total: 1e12, free: 1e10, used: 1e12, kind: 'backup' }]; await r.fulfill({ json: j }); });
    let at = null;
    for (const [k, v] of Object.entries(CASES)) {
      st = v; await p.goto(process.env.BBX_URL + (width === 533 ? '?kiosk=1' : '')); await p.waitForSelector('#pills .pill, #clock'); await p.waitForTimeout(600);
      const m = await p.evaluate(() => { const r = s => { const x = document.querySelector(s).getBoundingClientRect(); return [x.left, x.right]; }, ps = document.querySelector('#pills'); return { clock: r('#clock'), stat: r('#stat'), w: innerWidth, pills: r('#pills'), first: ps.firstChild ? ps.firstChild.getBoundingClientRect().left : 0, last: ps.lastChild ? ps.lastChild.getBoundingClientRect().right : 0, fit: ps.dataset.fit, warn: !!ps.querySelector('[data-warn]'), upd: !!ps.querySelector('[data-update]'), state: !!ps.querySelector('[data-state],[data-workpill]'), text: ps.innerText, title: !document.querySelector('#title').hidden }; });
      const id = `${lang} ${width} ${k}`, bad = w => errs.push(`${id}: ${w} (fit ${m.fit}: ${m.text})`);
      if (m.clock[1] > m.w - 9) bad('clock ends at ' + m.clock[1]); if (at && Math.abs(at[0] - m.stat[0]) > 1) bad('signs moved'); at = at || m.stat;
      if (m.last && (m.first < m.pills[0] - 1 || m.last > m.pills[1] + 1)) bad('a pill is cut off: ' + [m.first, m.last, ...m.pills].map(Math.round));
      if (v.under_voltage && !m.warn) bad('warning missing'); if (Object.keys(v.update || {}).length && !m.upd) bad('update missing'); if (v.running && !m.state) bad('backup missing');
      if (k === 'quiet' && width === 533 && !m.title) bad('box name missing');
      seen[`${width} ${k}`] = Math.max(seen[`${width} ${k}`] || 0, +m.fit); if (OUT && width === 533 && lang !== 'es') await p.screenshot({ path: `${OUT}/top-${lang}-${k}.png`, clip: { x: 0, y: 0, width, height: 36 } });
    }
  })));
  await b.close(); console.log(JSON.stringify(seen)); console.log(errs.length ? errs.join('\n') : 'TOPBAR OK'); process.exit(errs.length ? 1 : 0);
})();
