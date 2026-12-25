// Cloud and Camera: signing in, sending a folder, the pill, what a camera needs. Needs daemon/cmd/cloudfake running.
//   BBX_URL=... BBX_LAN=http://<own address>:port/ BBX_OUT=dir node tests/cloud.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message)); p.setDefaultTimeout(8000);
  const wait = n => p.waitForTimeout(n); let n = 0; const shot = x => OUT && p.screenshot({ path: `${OUT}/cloud-${n++}-${x}.png` });
  const tap = async s => { const l = p.locator(s).last(); await l.scrollIntoViewIfNeeded(); await l.tap(); await wait(350); }, txt = s => p.locator(s).last().textContent();
  const wide = async w => ok(await p.evaluate(() => { const s = document.querySelector('.sheet'); return s.scrollWidth <= s.clientWidth + 1; }), w + ' is wider than the window');
  await p.goto(process.env.BBX_URL); await wait(800); await tap('[data-tab=system]'); await tap('[data-part=settings]'); await wait(300); await shot('settings');
  await tap('[data-open=cloud]'); await wait(500); await shot('start'); await wide('cloud');
  await tap('[data-service=onedrive] [data-in]'); await p.waitForSelector('.code'); await shot('code'); ok(await txt('.code') === 'ABCD-EFGH' && /microsoft\.com\/devicelogin/.test(await txt('[data-service=onedrive]')), 'code: ' + await txt('[data-service=onedrive]'));
  await fetch('http://127.0.0.1:18155/approve'); await p.waitForSelector('[data-service=onedrive] .sw.on'); await wait(2500); await shot('in'); ok(/free/.test(await txt('[data-service=onedrive]')), 'space');
  await tap('[data-service=dropbox] [data-in]'); await wait(300); await p.locator('[data-service=dropbox]').scrollIntoViewIfNeeded(); await shot('dropbox-box'); ok(/:8080/.test(await txt('[data-service=dropbox]')), 'where to go on: ' + await txt('[data-service=dropbox]'));
  await tap('[data-what=all]'); ok(await p.locator('[data-what=all].on').count() === 1, 'all files'); await tap('.sheet > .row.end .btn');
  // a folder by hand
  await tap('[data-tab=files]'); await wait(500); if (await p.locator('.subtabs .chip:has-text("backup")').count()) await tap('.subtabs .chip:has-text("backup")'); await wait(500);
  const f = p.locator('.f[data-kind=dir]').first(), name = await f.locator('.nm').textContent(); await tap('.fhead .btn:has-text("Select")'); await f.tap(); await wait(200); await tap('.actionbar .btn:has-text("Copy to")'); await p.waitForSelector('[data-tocloud=onedrive]'); await shot('copyto');
  ok(await p.locator('[data-tocloud]').count() === 1, 'only services that are signed in'); await tap('[data-tocloud=onedrive]'); await wait(1500);
  await tap('[data-tab=system]'); await tap('[data-part=settings]'); await tap('[data-open=cloud]'); await p.waitForSelector('[data-job=done]', { timeout: 20000 }); await p.locator('[data-job=done]').last().scrollIntoViewIfNeeded(); await shot('done'); await wide('uploads');
  const there = await (await fetch('http://127.0.0.1:18155/files')).text(); ok(there.includes('onedrive/' + name + '/'), 'in the cloud: ' + there.slice(0, 300));
  await tap('[data-service=onedrive] [data-out]'); await shot('out'); await tap('.sheet .btn.danger'); await wait(400); ok(await p.locator('[data-service=onedrive] [data-in]').count() === 1, 'signed out'); await tap('.sheet > .row.end .btn');
  // the pill while it sends
  await p.route('**/api/v1/status', async r => { const j = await (await r.fetch()).json(); j.data.cloud = { state: 'sending', files: 340, done: 12 }; await r.fulfill({ json: j }); });
  await p.waitForSelector('[data-cloud]', { timeout: 15000 }); await shot('pill'); ok(/12\/340/.test(await txt('[data-cloud]')), 'pill'); await tap('[data-cloud]'); ok(await p.locator('[data-service]').count() === 3, 'the pill opens the uploads'); await tap('.sheet > .row.end .btn');
  // camera
  await tap('[data-open=camera]'); await wait(300); await tap('[data-sw=camera]'); await wait(2500); await shot('camera'); const c = await txt('.sheet'); ok(/camera/.test(c) && /\d{10}/.test(c) && /Passive mode/.test(c), 'camera: ' + c); await wide('camera'); await tap('[data-sw=camera]'); await tap('.sheet > .row.end .btn');
  await b.close();
  // Dropbox is finished on a phone or computer, on the page of the box
  if (process.env.BBX_LAN) { const b2 = await chromium.launch(), q = await (await b2.newContext({ viewport: { width: 390, height: 800 }, hasTouch: true, httpCredentials: process.env.BBX_AUTH ? { username: process.env.BBX_AUTH.split(':')[0], password: process.env.BBX_AUTH.split(':').slice(1).join(':') } : undefined })).newPage(); q.setDefaultTimeout(8000);
    await q.goto(process.env.BBX_LAN); await q.locator('[data-tab=system]').tap(); await q.locator('[data-part=settings]').tap(); await q.locator('[data-open=cloud]').tap(); const d = q.locator('[data-service=dropbox]'); await d.waitFor(); if (await d.locator('[data-in]').count()) await d.locator('[data-in]').tap();
    ok(/^https:\/\/www\.dropbox\.com\/oauth2\/authorize\?/.test(await d.locator('a').getAttribute('href')), 'link'); await d.locator('[data-code]').fill('good'); if (OUT) await q.screenshot({ path: OUT + '/phone.png' }); await d.locator('[data-act=code]').tap(); await d.locator('.sw.on').waitFor(); await b2.close(); }
  console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'CLOUD OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message.slice(0, 600), errs); process.exit(1); });
