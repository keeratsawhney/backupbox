// Home must show everything without scrolling, in every state and language, on the box (533x320 CSS px) and a phone.
// Needs a daemon on fixture folders (see ui.e2e.js).   BBX_URL=... BBX_OUT=shots NODE_PATH=$(npm root -g) node tests/home.e2e.js
const { chromium } = require('playwright');
const URL = process.env.BBX_URL || 'http://localhost:18080/', OUT = process.env.BBX_OUT;
const card = (id, name, extra) => Object.assign({ id, name, kind: 'card', used: 61e9, total: 128e9, free: 67e9, fstype: 'exfat', mounted: true }, extra);
const bd = { id: 'B', name: 'Studio Archive 2026', kind: 'backup', used: 1.31e12, total: 2e12, free: 690e9, fstype: 'exfat', mounted: true };
const md = { id: 'M', name: 'Travel SSD', kind: 'drive', used: 1e12, total: 2e12, free: 1e12, fstype: 'exfat', mounted: true };
const folder = 'Anderson & Whitfield Studio/Summer Wedding 2026/Crew B/Card 12';
const lb = { folder, time: 1798120000, complete: true, files: 1890, new: 1890, already: 0, bytes: 61e9, client: 'Anderson & Whitfield Studio', event: 'Summer Wedding 2026', crew: 'Crew B', card: 'Card 12' };
const rep = (ok) => ({ complete: ok, missing: ok ? [] : ['a', 'b'], errors: ok ? [] : ['x'], copied: 1890, copied_bytes: 61e9, already: 240 });
const link = { link: true, active: false, share: 'smb://bbx-t7j9.local/backup', link_mbps: 1000 };
const STATES = {
  nodrive: { cards: [], backup_drive: null, last_backup: null, transfer: null },
  nocard: { cards: [], transfer: link },
  counting: { cards: [card('C', 'EOS_DIGITAL')] },
  ready: { cards: [card('C', 'EOS_DIGITAL', { preview: { state: 'ready', new: 1890, new_bytes: 61e9, already: 240 }, known: { known: true } })], mirror_drive: md, mirror_ready: true, transfer: link },
  safe: { cards: [card('C', 'EOS_DIGITAL', { preview: { state: 'ready', new: 0, new_bytes: 0, already: 1890 }, known: { known: true } })] },
  twocards: { cards: [card('C', 'EOS_DIGITAL'), card('D', 'NIKON Z 9')], transfer: Object.assign({}, link, { active: true, mbps: 112, direction: 'from' }) },
  copying: { cards: [card('C', 'EOS_DIGITAL')], running: true, job: { state: 'copying', card: 'C', folder, progress: { percent: 43.2, speed: 184e6, done_files: 812, total_files: 1890, eta: 4120, current: 'DCIM/100EOS5D/IMG_4412.CR3' } } },
  done: { cards: [card('C', 'EOS_DIGITAL', { preview: { state: 'ready', new: 0, already: 1890 }, known: { known: true } })], mirror_drive: md, mirror_ready: true, job: { state: 'done', card: 'C', folder, report: rep(true), mirror: { state: 'ok' } } },
  stoppedout: { cards: [], job: { state: 'stopped', card: 'C', folder, report: rep(false) } },
  stoppedejected: { cards: [card('C', 'EOS_DIGITAL', { mounted: false })], job: { state: 'stopped', card: 'C', folder, report: rep(false) } },
  stoppedin: { cards: [card('C', 'EOS_DIGITAL')], job: { state: 'stopped', card: 'C', folder, report: rep(false) } },
  goeson: { cards: [card('C', 'EOS_DIGITAL', { preview: { state: 'ready', new: 1211, new_bytes: 41e9, already: 188 }, known: { known: true, client: 'Keerat', crew: 'Samir', card: 'Card 1', unfinished: { client: 'Keerat', event: 'Engagement', crew: 'Samir', card: 'Card 1', folder } } })], job: null },
  failedout: { cards: [], job: { state: 'failed', card: 'C', folder, report: rep(false) } },
  failed: { cards: [card('C', 'EOS_DIGITAL', { preview: { state: 'ready', new: 0, already: 1890 }, known: { known: true } })], job: { state: 'failed', card: 'C', folder, report: rep(false) } },
  error: { cards: [card('C', 'EOS_DIGITAL')], job: { state: 'failed', card: 'C', folder, error: 'The backup drive was unplugged while files were being copied. Connect it again and start the backup once more; files already copied are kept.' } },
  newcard: { cards: [card('D', 'NIKON Z 9')], job: { state: 'done', card: 'C', folder, report: rep(true) } },
};
(async () => {
  const b = await chromium.launch(), errs = [];
  await Promise.all([['box', 533, 320], ['phone', 390, 760]].map(async ([vp, width, height]) => {
    const ctx = await b.newContext({ viewport: { width, height }, deviceScaleFactor: 2 }), p = await ctx.newPage();
    let st = {}, cfg = {};
    await p.route('**/api/v1/status', async r => { const q = await r.fetch(), j = await q.json(); Object.assign(j.data, { job: null, running: false, backup_drive: bd, mirror_drive: null, mirror_ready: false, transfer: null, last_backup: lb, clock: Object.assign(j.data.clock, { suspect: false }) }, st); await r.fulfill({ response: q, json: j }); });
    await p.route('**/api/v1/settings', async r => { const q = await r.fetch(), j = await q.json(); Object.assign(j.data, cfg); await r.fulfill({ response: q, json: j }); });
    for (const theme of ['dark', 'light']) for (const language of theme === 'dark' ? ['en', 'de', 'es', 'fr'] : ['en']) for (const n in STATES) {
      st = STATES[n]; cfg = { language, theme };
      await p.goto(URL); await p.waitForSelector('.home>*'); await p.evaluate(() => document.fonts.ready); await p.waitForTimeout(OUT ? 280 : 60);
      const at = [vp, theme, language, n].join(' ');
      const bad = await p.evaluate(() => {
        const home = document.querySelector('.home'), box = home.getBoundingClientRect(), out = [];
        if (home.scrollHeight > home.clientHeight + 1) out.push('page is ' + (home.scrollHeight - home.clientHeight) + ' px too tall');
        for (const e of home.querySelectorAll('*')) { const r = e.getBoundingClientRect(); if (!r.height || e.closest('.bar') || e.closest('svg')) continue; let c = e.closest('.card,.btn,.tile') || home; const cr = c.getBoundingClientRect(); if (r.bottom > Math.min(box.bottom, cr.bottom) + 1 || r.right > Math.min(box.right, cr.right) + 1) { out.push('cut off: ' + (e.textContent || e.className).slice(0, 30)); break; } }
        for (const e of home.querySelectorAll('.btn .trunc,.heroT,.tile .trunc,.check .num,.result .big')) if (e.scrollWidth > e.clientWidth + 1) out.push('shortened: ' + e.textContent);
        return out;
      });
      for (const x of bad) errs.push(at + ': ' + x);
      const eject = await p.locator('[data-act=eject].primary').count();
      if ((['failed', 'error', 'ready', 'counting', 'twocards', 'newcard'].includes(n)) && eject) errs.push(at + ': Eject is highlighted');
      if (['safe', 'done'].includes(n) && !eject) errs.push(at + ': Eject is not highlighted');
      if (/^(stopped|failedout)/.test(n) && !!await p.locator('.result').count() !== ['stoppedin', 'failedout'].includes(n)) errs.push(at + ': the result is ' + (n === 'stoppedin' || n === 'failedout' ? 'gone' : 'still there'));
      if (n === 'stoppedejected' && await p.locator('[data-act=eject]').count()) errs.push(at + ': eject for an ejected card');
      if (await p.locator('[data-act=continue].primary').count() !== (n === 'goeson' ? 1 : 0)) errs.push(at + ': Continue backup');
      if (n === 'newcard' && await p.locator('.result').count()) errs.push(at + ': an old result hides the new card');
      if (OUT && (language === 'en' || (language === 'de' && theme === 'dark'))) await p.screenshot({ path: `${OUT}/home-${vp}-${theme}-${language}-${n}.png` });
    }
    await ctx.close();
  }));
  { // a box that has never made a backup: no page may show an error (run this on a daemon with an empty data folder)
    const p = await b.newPage({ viewport: { width: 533, height: 320 } }); p.on('pageerror', e => errs.push('fresh box: ' + e.message));
    await p.goto(URL); await p.waitForSelector('.home>*');
    for (const sel of ['[data-tab=backup]', '[data-tab=log]', '[data-tab=files]', '[data-tab=system]', '[data-part=drives]', '[data-part=settings]', '[data-part=power]']) {
      await p.click(sel); await p.waitForTimeout(400);
      for (const x of await p.locator('.toast.bad').allTextContents()) errs.push('fresh box ' + sel + ': ' + x);
    }
  }
  await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'HOME OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message); process.exit(1); });
