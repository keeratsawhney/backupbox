// Files by touch in a long folder, and the way there. Fixture: a card with MANY/IMG_0001.txt … IMG_0950.txt.
//   BBX_URL=... BBX_OUT=dir NODE_PATH=$(npm root -g) node tests/files.e2e.js
const { chromium } = require('playwright'); const errs = [], ok = (c, w) => { if (!c) errs.push(w); }, OUT = process.env.BBX_OUT;
(async () => {
  const b = await chromium.launch(), p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message)); p.setDefaultTimeout(6000);
  const wait = n => p.waitForTimeout(n); let n = 0; const shot = x => OUT && p.screenshot({ path: `${OUT}/files-${n++}-${x}.png` });
  const at = async s => { const r = await p.locator(s).first().boundingBox(); return [r.x + r.width / 2, r.y + r.height / 2]; }, tap = async s => { await p.touchscreen.tap(...await at(s)); await wait(150); };
  const cdp = await p.context().newCDPSession(p), touch = (type, pts) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: pts.map(([x, y]) => ({ x, y })) });
  const vis = () => p.evaluate(() => { const v = document.querySelector('#view .scroll').getBoundingClientRect(), top = document.querySelector('.fhead').getBoundingClientRect().bottom; return [...document.querySelectorAll('.f .nm')].filter(e => { const r = e.getBoundingClientRect(); return r.top >= top - 2 && r.bottom <= v.bottom + 2; }).map(e => e.textContent); });
  const names = () => p.evaluate(() => [...document.querySelectorAll('.f .nm')].map(e => e.textContent));
  await p.goto(process.env.BBX_URL); await wait(700); await tap('[data-tab=system]'); await tap('[data-part=drives]'); await wait(300); await shot('drives');
  await p.locator('.card:has-text("EOS_DIGITAL") [data-act=open]').scrollIntoViewIfNeeded(); await tap('.card:has-text("EOS_DIGITAL") [data-act=open]'); await wait(500); ok((await names()).includes('MANY'), 'a drive does not open in Files');
  await tap('.f:has-text("MANY")'); await wait(500); await shot('first'); ok((await vis()).includes('IMG_0001.txt'), 'starts elsewhere: ' + await vis());
  ok(await p.textContent('.cnt') === '950', 'the number of files is not shown');
  await tap('[data-info]'); await wait(700); await shot('info'); { const x = await p.textContent('.sheet'); ok(/^MANY/.test(x) && /EOS_DIGITAL/.test(x) && /950 files/.test(x) && /Date/.test(x), 'folder info: ' + x); } await tap('.sheet .btn'); await wait(300);
  await tap('[data-jump=last]'); await wait(700); await shot('last'); ok((await vis()).includes('IMG_0950.txt'), 'last file not reached: ' + await vis());
  for (let i = 0; i < 30; i++) { await p.evaluate(() => { document.querySelector('#view .scroll').scrollTop -= 700; }); await wait(60); } await wait(300);
  let l = await names(); ok(l.length > 400 && l.every((x, i) => !i || x > l[i - 1]), 'files before the last ones: wrong order or missing, ' + l.length);
  await tap('[data-jump=first]'); await wait(600); ok((await vis()).includes('IMG_0001.txt'), 'first file not reached: ' + await vis());
  for (let i = 0; i < 60; i++) { await p.evaluate(() => { document.querySelector('#view .scroll').scrollTop += 900; }); await wait(50); } await wait(400);
  l = await names(); ok(l.length === 950 && new Set(l).size === 950, 'scrolling down shows ' + l.length + ' of 950'); ok((await vis()).includes('IMG_0950.txt'), 'the end by scrolling: ' + await vis());
  await tap('.tools input'); await wait(400); for (const k of ['7', '7']) { if (!await p.locator(`#osk button[data-pop="${k}"]`).count()) await tap('#osk button:has-text("123")'); await tap(`#osk button[data-pop="${k}"]`); } await wait(900); await shot('find');
  ok(/^1 \/ \d+$/.test((await p.textContent('.fcount')).trim()), 'live search: ' + await p.textContent('.fcount')); ok(await p.locator('.f.hit .nm').textContent() === 'IMG_0077.txt', 'first match'); await tap('#osk .hide'); await wait(500); await shot('found'); ok((await vis()).includes('IMG_0077.txt'), 'the match is not on the screen: ' + await vis());
  await tap('[data-find=prev]'); await wait(700); ok(await p.locator('.f.hit .nm').textContent() === 'IMG_0877.txt', 'last match: ' + await p.locator('.f.hit .nm').textContent()); await tap('[data-find-close]'); await wait(200); ok(await p.locator('.fcount').count() === 0, 'search does not close');
  if (await p.locator('body.osk').count()) await tap('#osk .hide'); await tap('[data-jump=first]'); await wait(500);
  const c = await at('.f:has-text("IMG_0002")'); await touch('touchStart', [c]); await wait(800); await touch('touchEnd', []); await wait(200); await shot('picked');
  ok(await p.locator('.f.sel').count() === 1 && await p.locator('.full').count() === 0, 'a long press does not select'); ok(/1 · 9 B/.test(await p.textContent('.fhead')), 'size of the selection: ' + await p.textContent('.fhead'));
  await tap('.f:has-text("IMG_0003")'); ok(/2 · 18 B/.test(await p.textContent('.fhead')), 'second file: ' + await p.textContent('.fhead'));
  await tap('.fhead .btn:not(.primary)'); await wait(600); ok(/950/.test(await p.textContent('.fhead')), 'select all: ' + await p.textContent('.fhead'));
  await p.locator('[data-selsize]').scrollIntoViewIfNeeded(); await tap('[data-selsize]'); await wait(400); await shot('size'); ok(/950 files/.test(await p.textContent('.sheet')), 'size window'); await tap('.sheet .btn'); await wait(300);
  await tap('.fhead .btn.primary'); await tap('[data-up]'); await wait(400); ok((await names()).includes('MANY'), 'the up button'); await shot('root');
  // a new folder: a bad name is refused with the window open, a good one is made and shown, a second one with that name not
  const nf = 'Z Test ' + Date.now(); await tap('[data-newfolder]'); await wait(400); await p.locator('.sheet input').fill('a:b'); await p.locator('.sheet .btn.primary').tap(); await wait(200); await shot('badname'); ok(await p.locator('.sheet').count() === 1 && /Not allowed/.test(await p.textContent('.sheet')), 'a bad name is not refused');
  await p.locator('.sheet input').fill(nf); await p.locator('.sheet .btn.primary').tap(); await wait(900); await shot('newfolder'); ok(await p.locator('.sheet').count() === 0 && await p.locator('.f.hit .nm').textContent() === nf, 'the new folder is not shown');
  ok(/new/i.test((await p.locator('.f.hit').textContent()).replace(nf, '')), 'no NEW badge on a new folder'); await p.locator('.f.hit').tap(); await wait(500); await tap('[data-up]'); await wait(500); ok(!/new/i.test((await p.locator('.f:has-text("' + nf + '")').textContent()).replace(nf, '')), 'NEW stays after opening the folder');
  await tap('[data-newfolder]'); await wait(300); await p.locator('.sheet input').fill(nf); await p.locator('.sheet .btn.primary').tap(); await wait(500); ok(/already used/.test(await p.textContent('body')), 'the same name twice');
  // the same while choosing where to copy to: the new folder is opened
  await p.locator('.fbtns .btn:has-text("Select")').tap(); await wait(200); await p.locator('.f:has-text("' + nf + '")').tap(); await p.locator('.actionbar .btn:has-text("Copy to")').tap(); await wait(600); await shot('copyto'); await p.locator('[data-newfolder=here]').tap(); await wait(400); await p.locator('.sheet').last().locator('input').fill(nf + ' b'); await p.locator('.sheet').last().locator('.btn.primary').tap(); await wait(800); await shot('copytonew');
  ok((await p.textContent('.sheet')).includes('/' + nf + ' b'), 'Copy to does not go into the new folder'); await p.locator('.sheet .btn:not(.primary)').last().tap(); await wait(300); await p.locator('.fhead .btn.primary').tap(); await wait(300);
  // the last backup: check its files, same project again
  await p.route('**/api/v1/status', async r => { const j = await (await r.fetch()).json(), d = j.data, src = d.backup_drive || d.cards[0]; d.backup_drive = Object.assign({}, src, { kind: 'backup', cards_left: 12, health: { status: 'check', temp_c: 71, wear_percent: 84 } }); d.last_project = { client: 'Smith', event: '2026-12-01_1200_Wedding', crew: 'A', card: 'Card 1' }; d.ips = ['192.168.1.20'];
    d.battery = { present: true, percent: 63, level: 'ok', state: 'discharging', minutes: 130, volts: 7.4, watts: 8 }; d.last_backup = { folder: 'MANY', time: d.time, complete: true, files: 950, new: 950, already: 0, bytes: 8550 };
    d.job = { id: 'b1', state: 'done', folder: 'MANY', report: { complete: true, copied: 950, copied_bytes: 8550, already: 0 } }; await r.fulfill({ json: j }); });
  await p.reload(); await wait(900); await shot('home-done'); ok(/safe to format/.test(await p.textContent('.result')), 'safe to format');
  const fit = await p.evaluate(() => { const v = document.querySelector('#view .scroll') || document.querySelector('#view'); return v.scrollHeight <= v.clientHeight + 1; }); ok(fit, 'Home scrolls');
  await tap('.result [data-act=check]'); await wait(700); await shot('check'); ok((await names()).includes('IMG_0001.txt'), 'check files: ' + (await names()).slice(0, 3));
  await tap('[data-tab=system]'); await tap('[data-part=status]'); await wait(300); await shot('status'); ok(/192\.168\.1\.20/.test(await p.textContent('#view')) && /2 h 10 min/.test(await p.textContent('#view')), 'address or battery time');
  await tap('[data-part=drives]'); await wait(300); await shot('health'); ok(/84% worn/.test(await p.textContent('#view')) && /about 12 cards left/.test(await p.textContent('#view')), 'health or cards left');
  await tap('[data-tab=backup]'); await p.waitForTimeout(300); await tap('[data-method=card]'); await wait(600); await shot('same'); await tap('[data-same]'); await wait(600); await shot('same2'); ok(/Smith/.test(await p.textContent('.trail')) && await p.inputValue('#nm') === 'Card 1', 'same as last time');
  await b.close(); console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'FILES OK'); process.exit(errs.length ? 1 : 0);
})().catch(e => { console.log('FAIL', e.message, errs); process.exit(1); });
