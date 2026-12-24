// End-to-end UI check. Needs a running daemon on fixture folders, e.g.
//   bbxd -dev FIX -data FIX/data -http 127.0.0.1:18080 -https ""   (FIX/backup, FIX/cards/EOS_DIGITAL with JPEGs, FIX/mirror; each with a .bbx-uuid file)
// then: BBX_OUT=shots NODE_PATH=$(npm root -g) node tests/ui.e2e.js   (screenshots at 533x320 @2x and 390x844 @2x)
const { chromium } = require('playwright');
const SP = process.env.BBX_OUT || '.';
(async () => {
  const browser = await chromium.launch();
  const errs = [];
  async function run(name, vp, scale) {
    const ctx = await browser.newContext({ viewport: vp, deviceScaleFactor: scale || 1, hasTouch: name === 'phone', isMobile: name === 'phone' });
    const p = await ctx.newPage();
    p.on('console', m => { if (m.type() === 'error' || m.type() === 'warning') errs.push(name + ' console: ' + m.text()); });
    p.on('pageerror', e => errs.push(name + ' pageerror: ' + e.message));
    p.on('requestfailed', r => errs.push(name + ' reqfail: ' + r.url()));
    p.on('response', r => { if (r.status() >= 400 && r.status() !== 503) errs.push(name + ' http ' + r.status() + ' ' + r.url()); });
    const shot = n => p.screenshot({ path: `${SP}/${name}-${n}.png` });
    await p.goto(process.env.BBX_URL || 'http://localhost:18080/');
    await p.waitForSelector('#tabs button');
    await p.waitForTimeout(600);
    await shot('01-home');
    // wizard
    await p.click('[data-act=start]');
    await p.waitForSelector('#nm');
    await shot('02-wizard-client');
    const nsteps = await p.locator('.steps i').count();
    const kiosk = name === 'kiosk';
    const adv = async () => { if (kiosk) await p.click('#osk .act'); await p.click('text=Next'); };
    if (nsteps === 4) {
      await p.fill('#nm', 'Acme'); await shot('02b-osk'); await adv();
      await p.waitForSelector('#nm'); await p.fill('#nm', 'Wedding'); await adv();
      await p.waitForSelector('#nm'); await p.fill('#nm', 'Crew A'); await adv();
      await p.waitForSelector('#nm'); await shot('03-wizard-card'); if (kiosk) await p.focus('#nm'); await adv();
    } else {
      await p.fill('#nm', 'Day 2'); await adv();
    }
    await p.waitForSelector('#go'); await p.waitForTimeout(1200);
    await shot('04-confirm');
    // nothing started yet
    const st0 = await p.evaluate(() => fetch('/api/v1/status').then(r => r.json()));
    if (st0.data.running) errs.push(name + ': backup started without confirmation');
    await p.click('#go');
    await p.waitForSelector('text=Backup complete', { timeout: 20000 });
    await shot('05-done');
    // files
    await p.click('#tabs [data-tab=files]');
    await p.waitForSelector('.f');
    await p.waitForTimeout(1500);
    await shot('06-files');
    await p.click('.f >> nth=0'); await p.waitForTimeout(800); await shot('07-files-in');
    await p.waitForSelector('.f .nm');
    if (name === 'phone') { await p.click('.subtabs .chip:has-text("EOS_DIGITAL")'); await p.waitForTimeout(500); }
    // open a folder chain until images
    for (let i = 0; i < 10 && !(await p.$('.f .th[style*=background-image]')); i++) {
      const dirs = await p.$$('.f[data-kind=dir] .th'); if (!dirs.length) break; await dirs[0].click(); await p.waitForTimeout(900);
    }
    await p.waitForTimeout(1500); await shot('08-thumbs');
    const th = await p.$$('.f .th[style*=background-image]'); if (!th.length) errs.push(name + ': no thumbnails rendered');
    if (th.length) { await th[0].click(); await p.waitForSelector('.full img', { timeout: 8000 }); await shot('09-viewer'); await p.click('.full .nav[style*=right]'); await p.waitForTimeout(800); await p.click('.full .bar2 button'); }
    // select mode + delete confirm
    await p.click('.row .btn.small >> nth=1'); await p.click('.f >> nth=0'); await shot('10-select');
    await p.click('text=Delete'); await shot('11-delete-confirm'); await p.click('.sheet >> text=Cancel');
    // system
    await p.click('#tabs [data-tab=system]'); await p.waitForTimeout(400); await shot('12-system');
    await p.click('[data-part=settings]'); await p.waitForTimeout(1200); await shot('13-settings');
    // FTP: off by default; the switch starts it and the line says where
    await p.evaluate(() => fetch('/api/v1/settings', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ ftp_port: 28021 }) }));
    await p.click('[data-open=ftp]'); if (await p.locator('[data-ftp=off]').count() !== 1) errs.push(name + ': FTP not shown as off by default'); await p.click('[data-sw=ftp]'); await p.waitForSelector('[data-ftp=on]', { timeout: 5000 }); await shot('13b-ftp');
    await p.click('[data-sw=ftp]'); await p.waitForSelector('[data-ftp=off]', { timeout: 5000 }); await p.click('.scrim >> text=Close');
    if (name === 'kiosk') { // drag scroll with the mouse (touch scrolls natively)
      const sc = p.locator('.scroll'); const bb = await sc.boundingBox();
      await p.mouse.move(bb.x + 120, bb.y + 220); await p.mouse.down(); await p.mouse.move(bb.x + 120, bb.y + 60, { steps: 8 }); await p.mouse.up();
      if ((await sc.evaluate(e => e.scrollTop)) <= 0) errs.push(name + ': drag scroll did not scroll');
    }
    await p.click('[data-part=drives]'); await p.waitForTimeout(300); await shot('14-drives');
    // drive maintenance: manage sheet, rename, check, and a format that needs a second confirm
    await p.click('[data-act=manage] >> nth=0'); await p.waitForSelector('[data-act=format]'); await shot('14b-manage');
    await p.fill('[data-field=drivename]', 'Wedding Archive'); await p.click('[data-act=rename]');
    await p.waitForSelector('.scrim', { state: 'detached', timeout: 8000 }); await p.waitForTimeout(500);
    await p.click('[data-act=manage] >> nth=0'); await p.click('[data-act=check]');
    await p.waitForSelector('text=No problems found', { timeout: 8000 }); await shot('14c-check'); await p.click('text=OK');
    await p.click('[data-act=manage] >> nth=0'); await p.click('[data-act=format]');
    await p.waitForSelector('text=Erase everything'); await shot('14d-format-confirm');
    const fmtCalls = []; p.on('request', r => { if (r.url().includes('drives/action')) fmtCalls.push(r.postData()); });
    await p.click('text=Cancel'); await p.waitForTimeout(300);
    if (fmtCalls.length) errs.push(name + ': format started without the confirm');
    // Bluetooth pairing code in the top bar (kiosk only; the real code comes from BlueZ, tested in internal/ble)
    await p.route('**/api/v1/status', async r => { const resp = await r.fetch(); const j = await resp.json(); j.data.pairing = '042917'; await r.fulfill({ response: resp, json: j }); });
    await p.waitForSelector('[data-pairing]', { timeout: 13000 }); await shot('14e-pairing');
    await p.unroute('**/api/v1/status');
    await p.click('[data-part=power]'); await shot('15-power');
    await p.click('#poweroff'); await shot('16-poweroff-confirm'); await p.click('.sheet >> text=Cancel');
    await p.evaluate(async () => {
      await fetch('/api/v1/settings', { method: 'POST', body: JSON.stringify({ after_backup: 'off' }) });
      const st = (await fetch('/api/v1/status').then(r => r.json())).data;
      const c = st.cards[0], k = c.known && c.known.known ? c.known : { client: 'Acme', crew: 'Crew A', card: 'Card 9' };
      await fetch('/api/v1/backup/start', { method: 'POST', body: JSON.stringify({ card_id: c.id, client: k.client, event: 'Countdown', crew: k.crew, card: k.card }) });
    });
    await p.waitForSelector('.cd', { timeout: 20000 }); await shot('16b-countdown');
    await p.click('.scrim >> text=Cancel'); await p.waitForTimeout(800);
    if (await p.$('.cd')) errs.push(name + ': countdown not cancelled');
    await p.evaluate(() => fetch('/api/v1/settings', { method: 'POST', body: JSON.stringify({ after_backup: 'stay' }) }));
    await p.click('#tabs [data-tab=log]'); await p.waitForTimeout(600); await shot('17-log');
    // language
    await p.click('#tabs [data-tab=system]'); await p.click('[data-part=settings]'); await p.waitForTimeout(800);
    await p.click('[data-part=settings]'); await p.waitForTimeout(800); await p.click('[data-open=update]'); await p.waitForSelector('.update[data-state=latest],.update[data-state=offline],.update[data-state=available]'); await p.waitForTimeout(1500); await shot('17b-update'); await p.click('.sheet > .row.end .btn');
    await p.click('[data-open=language]');
    for (const l of ['de','es','fr','en']) {
      const sel = p.locator('select:has(option[value=de])'); await sel.selectOption(l); await p.waitForTimeout(900);
      await p.click('[data-part=settings]'); await p.waitForTimeout(700); if (l !== 'en') await p.click('[data-open=language]');
      if (l !== 'en') await shot('18-lang-' + l);
    }
    const lg = await p.evaluate(() => fetch('/api/v1/settings').then(r => r.json()));
    if (lg.data.language !== 'en') errs.push(name + ': language not saved');
    // a failed or stopped backup must never highlight "Eject card" or call the card backed up
    for (const st of ['failed', 'stopped']) {
      await p.route('**/api/v1/status', async r => { const q = await r.fetch(); const j = await q.json(); j.data.job = { state: st, folder: 'A/B', report: { complete: false, missing: ['x'], errors: [], copied: 1, copied_bytes: 1 } }; for (const c of j.data.cards) c.preview = { state: 'ready', new: 0, already: 8 }; await r.fulfill({ response: q, json: j }); });
      await p.reload(); await p.waitForSelector('[data-act=eject]');
      if (await p.locator('[data-act=eject].primary').count() || await p.locator('.result.good').count()) errs.push(name + ': ' + st + ' backup shown as safe to eject');
      await p.unroute('**/api/v1/status');
    }
    await p.reload(); await p.waitForSelector('#tabs button');
    // known card: second run asks only for the event
    await p.click('#tabs [data-tab=home]'); await p.waitForTimeout(800);
    await p.click('[data-act=start]'); await p.waitForSelector('#nm'); await shot('19-known-card'); if (await p.locator('.steps i').count() !== 1) errs.push(name + ': known card did not skip to the event');
    await ctx.close();
  }
  await run('kiosk', { width: 533, height: 320 }, 2);
  await run('phone', { width: 390, height: 844 }, 2);
  console.log(errs.length ? errs.join('\n') : 'NO ERRORS');
  await browser.close();
})().catch(e => { console.error('FAIL', e); process.exit(1); });
