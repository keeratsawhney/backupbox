// Walks through every page, window and text field at the box's screen size, in every language and both looks, and reports
// what a person would call a bug: text cut off, buttons outside the screen or under something, a keyboard that covers the
// field, stays open or cannot type. Needs a fresh daemon on fixture folders (see ui.e2e.js).
//   BBX_URL=http://localhost:18086/ NODE_PATH=$(npm root -g) [BBX_LANGS=en,de] [BBX_OUT=dir] node tests/sweep.e2e.js
const { chromium } = require('playwright'); const path = require('path');
const URL = process.env.BBX_URL || 'http://localhost:18086/', LANGS = (process.env.BBX_LANGS || 'en,de,es,fr').split(',');
const errs = new Set();
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, hasTouch: true })).newPage();
  let where = ''; p.setDefaultTimeout(4000);
  p.on('pageerror', e => errs.add(where + ': ' + e.message)); p.on('console', m => { if (m.type() === 'error') errs.add(where + ': ' + m.text()); });
  await p.route('**/api/v1/wifi', r => r.fulfill({ json: { ok: true, data: { available: true, connected: 'Studio 5G', ip: '192.168.1.20', networks: [{ ssid: 'Studio 5G', signal: -40, secure: true, connected: true, saved: true }, { ssid: 'A guest network with a very long name', signal: -70, secure: true }, { ssid: 'Cafe', signal: -80 }], saved: [{ id: 0, ssid: 'Studio 5G' }] } } }));
  const tap = async s => { const l = p.locator(s).last(); await l.scrollIntoViewIfNeeded({ timeout: 2500 }); const r = await l.boundingBox(); await p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); await p.waitForTimeout(90); };
  let n = 0; const shot = async () => { if (process.env.BBX_OUT) await p.screenshot({ path: path.join(process.env.BBX_OUT, `sweep-${String(n++).padStart(3, '0')}-${where.replace(/[^a-z0-9]+/gi, '_')}.png`) }); };
  const look = async () => {
    await p.waitForTimeout(230);
    const bad = await p.evaluate(() => {
      const out = [], root = [...document.querySelectorAll('#layer .scrim:not(.closing)')].pop() || document.body, kb = document.querySelector('#osk'), W = innerWidth, H = kb && !kb.hidden ? kb.getBoundingClientRect().top : innerHeight;
      const name = e => (e.tagName.toLowerCase() + ' "' + (e.textContent || e.value || e.placeholder || e.className || '').trim().replace(/\s+/g, ' ').slice(0, 40) + '"');
      const box = e => { for (e = e.parentElement; e; e = e.parentElement) if (/auto|scroll/.test(getComputedStyle(e).overflowY)) return e; return null; };
      for (const e of root.querySelectorAll('*')) {
        if (e.closest('svg,#osk,.keypop,.toast') || e.closest('[hidden]')) continue;
        const q = e.getBoundingClientRect(); if (!q.width || !q.height) continue;
        const st = getComputedStyle(e), text = [...e.childNodes].some(c => c.nodeType === 3 && c.textContent.trim());
        if (text && e.scrollWidth > e.clientWidth + 2 && st.display !== 'inline' && st.textOverflow !== 'ellipsis' && st.overflowX !== 'auto') out.push('text cut or spilling: ' + name(e) + ' ' + e.scrollWidth + '>' + e.clientWidth);
        if (q.right > W + 1.5 || q.left < -1.5) { if (!e.closest('.viewer,.full')) out.push('beyond the side: ' + name(e)); }
        const ctl = e.matches('button,input,select,.sw,.item.tap,.chip');
        if (!ctl) continue;
        if (e.matches('button,.btn,.chip') && e.scrollWidth > e.clientWidth + 2) out.push('label does not fit: ' + name(e));
        const x = q.left + q.width / 2, y = q.top + q.height / 2, sc = box(e);
        if (!sc && (q.top < -1 || q.bottom > innerHeight + 1)) out.push('outside the screen: ' + name(e));
        const r = sc ? sc.getBoundingClientRect() : { top: 0, bottom: innerHeight };
        if (y > Math.max(0, r.top) + 1 && y < Math.min(H, r.bottom) - 1 && x > 0 && x < W) { const hit = document.elementFromPoint(x, y); const bar = hit && hit.closest('.sysnav'), under = bar && !bar.contains(e) && bar.parentElement.contains(e) && bar.parentElement.scrollTop > 0; /* scrolled under the tabs that stay */ if (!under && hit && hit !== e && !e.contains(hit) && !hit.contains(e) && !(hit.closest('label') && hit.closest('label').contains(e))) out.push('covered: ' + name(e) + ' by ' + name(hit)); }
      }
      if (document.documentElement.scrollWidth > W + 1 || document.documentElement.scrollHeight > innerHeight + 1) out.push('the whole page scrolls');
      return out;
    });
    for (const x of new Set(bad)) errs.add(where + ': ' + x);
    await shot();
  };
  // types into the field, checks that everything about the keyboard is right, closes it
  const field = async (sel, wantAfter) => {
    await tap(sel); await p.waitForTimeout(260);
    if (await p.locator('#osk').isHidden()) { errs.add(where + ': no keyboard for ' + sel); return; }
    const before = await p.inputValue(sel);
    for (const k of ['a', '1']) { const kk = await p.locator(`#osk button[data-pop="${k}"]`).count() ? k : k.toUpperCase(); const r = await p.locator(`#osk button[data-pop="${kk}"]`).boundingBox(); await p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); await p.waitForTimeout(50); }
    const v = await p.inputValue(sel); if (v.toLowerCase() !== (before + 'a1').toLowerCase()) errs.add(where + `: typed a1 into "${before}", got "${v}"`);
    const line = await p.textContent('#osk .txt'); if (line !== v) errs.add(where + `: the line above the keys says "${line}", the field "${v}"`);
    const o = await p.evaluate(s => { const e = [...document.querySelectorAll(s)].pop().getBoundingClientRect(), k = document.querySelector('#osk').getBoundingClientRect(); return { top: e.top, bottom: e.bottom, k: k.top, kb: k.bottom }; }, sel);
    if (o.bottom > o.k + 1 || o.top < -1) errs.add(where + ': the keyboard hides the field ' + JSON.stringify(o)); if (o.kb > 321) errs.add(where + ': the keyboard is cut off');
    await look();
    await tap('#osk .del'); await tap('#osk .del'); if (await p.inputValue(sel) !== before) errs.add(where + ': delete does not work');
    if (wantAfter === 'keep') return;
    await tap('#osk .act'); await p.waitForTimeout(250); if (await p.locator('#osk').isVisible()) errs.add(where + ': the keyboard stays open after Done');
    if (await p.locator('#tabs').isHidden()) errs.add(where + ': the menu is gone after Done');
  };
  const shut = async () => { await p.evaluate(() => { for (const s of document.querySelectorAll('#layer .scrim:not(.closing)')) s.click(); }); await p.waitForTimeout(230); if (await p.locator('#osk').isVisible()) errs.add(where + ': the keyboard stays open when the window closes'); if (await p.locator('#tabs').isHidden()) errs.add(where + ': the menu is gone when the window closes'); };
  const step = async (name, fn) => { where = name; try { await fn(); } catch (e) { errs.add(name + ': ' + e.message.split('\n')[0]); await p.evaluate(() => document.querySelectorAll('#layer .scrim').forEach(x => x.remove())); } };
  const setCfg = (k, v) => p.evaluate(([k, v]) => fetch('/api/v1/settings', { method: 'POST', body: JSON.stringify({ [k]: v }) }).then(r => r.ok), [k, v]);
  await p.goto(URL);
  for (const [li, lang] of LANGS.entries()) {
    if (!await setCfg('language', lang) || !await setCfg('theme', li % 2 ? 'light' : 'dark')) errs.add('settings cannot be set');
    await p.goto(URL); await p.waitForSelector('#tabs button'); await p.waitForTimeout(400);
    const L = lang + ' ';
    for (const tab of ['home', 'log', 'files']) await step(L + tab, async () => { await tap(`[data-tab=${tab}]`); await p.waitForTimeout(250); await look(); });
    await step(L + 'files search', () => field('input[type=search]'));
    await step(L + 'files select', async () => { await tap('[data-tab=files]'); await p.waitForTimeout(250); await p.locator('.subtabs .chip').nth(1).tap(); await p.waitForTimeout(400); await look(); const bs = p.locator('.tools .btn'); await p.locator('.fbtns .btn:not([data-view]):not([data-newfolder]):not([data-info])').tap(); await p.waitForTimeout(150); await p.locator('.f').first().tap(); await look(); const a = p.locator('.actionbar .btn'); await a.nth(0).tap(); await p.waitForTimeout(300); });
    await step(L + 'new folder', async () => { await look(); await field('.sheet input', 'keep'); await shut(); });
    await step(L + 'rename', async () => { await p.locator('.actionbar .btn').nth(1).tap(); await p.waitForTimeout(300); await look(); await shut(); await p.locator('.actionbar .btn').nth(2).tap(); await p.waitForTimeout(300); where = L + 'copy to'; await look(); await shut(); await p.locator('.actionbar .btn').nth(3).tap(); await p.waitForTimeout(200); where = L + 'delete'; await look(); await shut(); });
    for (const part of ['status', 'drives', 'settings', 'power']) await step(L + 'system ' + part, async () => { await tap('[data-tab=system]'); await tap(`[data-part=${part}]`); await p.waitForTimeout(300); await look(); });
    await step(L + 'power off', async () => { await tap('#poweroff'); await look(); await shut(); });
    await step(L + 'manage drive', async () => { await tap('[data-part=drives]'); await p.waitForTimeout(300); await tap('[data-act=manage]'); await look(); await field('[data-field=drivename]'); await tap('select[data-field=fstype]'); where = L + 'file system list'; await look(); await p.locator('.scrim .item.tap').first().tap(); await p.waitForTimeout(200); where = L + 'format'; await tap('[data-act=format]'); await look(); await shut(); });
    await step(L + 'settings', async () => { await tap('[data-tab=system]'); await tap('[data-part=settings]'); await p.waitForTimeout(300); });
    const opens = await p.evaluate(() => [...document.querySelectorAll('[data-open]')].map(x => x.dataset.open));
    for (const o of opens) await step(L + 'settings ' + o, async () => { await tap(`[data-open=${o}]`); await p.waitForTimeout(300); await look(); if (o === 'custom') await field('#boxname', 'keep');
      if (o === 'clock') { await tap('.sheet .btn:not(.scrim > .sheet > .row.end > .btn)'); where = L + 'set clock'; await look(); }
      if (o === 'wifi') { await p.locator('.sheet .item .btn', { hasNotText: '…' }).nth(1).tap(); await p.waitForTimeout(400); where = L + 'wifi password'; if (await p.locator('input[type=password]').count()) await field('input[type=password]', 'keep'); else errs.add(where + ': did not open'); }
      await shut(); });
    await step(L + 'settings end', async () => { await p.evaluate(() => { document.querySelector('.scroll').scrollTop = 9999; }); await look(); });
    await step(L + 'backup', async () => { await tap('[data-tab=backup]'); await p.waitForTimeout(300); await look(); await p.waitForTimeout(300); await tap('[data-method=card]'); await p.waitForTimeout(400); await look(); if (await p.locator('#nm').count()) { await field('#nm', 'keep'); await tap('#osk [data-pop=B], #osk [data-pop=b]'); await tap('#osk .act'); await p.waitForTimeout(150); await tap('.navbtns .primary'); await p.waitForTimeout(400); where = L + 'backup step 2'; await look(); await field('#nm', 'keep'); await tap('[data-pop=e],[data-pop=E]'); await tap('#osk .act'); await p.waitForTimeout(150); await tap('.navbtns .primary'); await p.waitForTimeout(400); where = L + 'backup step 3'; await look(); } else if (await p.locator('.item.tap').count()) { await tap('.item.tap'); await p.waitForTimeout(300); await look(); } });
  }
  await setCfg('language', 'en'); await setCfg('theme', 'dark'); await b.close();
  console.log(errs.size ? 'FAIL ' + errs.size + '\n' + [...errs].join('\n') : 'SWEEP OK'); process.exit(errs.size ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, [...errs].join('\n')); process.exit(1); });
