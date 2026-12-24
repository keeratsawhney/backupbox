// Changing names and passwords and the record of the box, by touch.   BBX_URL=http://localhost:PORT/ node tests/logins.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message)); p.setDefaultTimeout(6000);
  const wait = n => p.waitForTimeout(n); let n = 0; const shot = x => OUT && p.screenshot({ path: `${OUT}/files-${n++}-${x}.png` });
  const tap = async s => { const l = p.locator(s).last(); await l.scrollIntoViewIfNeeded(); const r = await l.boundingBox(); await p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); await wait(300); };
  const type = async v => { await p.locator('#editval').fill(v); };
  await p.goto(process.env.BBX_URL); await wait(700); await tap('[data-tab=system]'); await wait(400); await tap('[data-part=settings]'); await wait(300); await shot('settings');
  await tap('#showpw'); await wait(300); await shot('logins');
  await tap('[data-edit=password]'); await wait(200); await shot('edit'); await type('short'); await tap('[data-act=saveval]'); ok(/8 to 63/.test(await p.locator('.sheet .err').last().textContent()), 'short password accepted');
  await type('studio 12345'); await tap('[data-act=saveval]'); await tap('[data-edit=smb_user]'); await type('studio'); await tap('[data-act=saveval]'); await wait(300); await shot('changed');
  const c = (await (await p.request.get(process.env.BBX_URL + 'api/v1/credentials')).json()).data; ok(c.password === 'studio 12345' && c.smb_user === 'studio' && c.smb_password.length > 8, 'not saved: ' + JSON.stringify(c));
  await p.reload(); await wait(700); await tap('[data-tab=system]'); await wait(400); await tap('[data-part=settings]'); await wait(300);
  await tap('[data-open=device]'); await wait(200); ok(/BBX(-[A-Z2-9]{4}){3}/.test(await p.locator('.sheet').textContent()), 'no device ID'); await tap('[data-edit=serial]'); await type('YWS-0001'); await tap('[data-act=saveval]'); await tap('[data-edit=warranty]'); await shot('warranty'); await tap('.sheet [data-pick=year] .btn[aria-label="+"]'); await tap('[data-act=savedate]'); await wait(300); await shot('device');
  const d = (await (await p.request.get(process.env.BBX_URL + 'api/v1/device')).json()).data.device; ok(d.serial === 'YWS-0001' && /^20\d\d-\d\d-\d\d$/.test(d.warranty_until), 'record: ' + JSON.stringify(d));
  await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'LOGINS OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, errs); process.exit(1); });
