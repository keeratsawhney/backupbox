#!/usr/bin/env node
// End-to-end UI test: runs the real daemon in DEV mode (fake cards, fake
// target, stub sensors) and drives the embedded UI with Playwright at the
// kiosk size (533x320 CSS px = 800x480 panel at page scale 1.5) and a phone.
// Fails on any console error, page error, failed request, undersized touch
// target or horizontal overflow.
//
//   BBXD=/path/to/backupboxd node ui-test.js [screenshot-dir]
'use strict';
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path'), crypto = require('crypto');
const assert = require('assert');

const BBXD = process.env.BBXD || path.join(__dirname, '../../daemon/backupboxd');
const SHOTS = process.argv[2] || path.join(__dirname, '../../docs/screenshots');
fs.mkdirSync(SHOTS, { recursive: true });
const LOCAL = 18080, LAN = 18443;
const sleep = ms => new Promise(r => setTimeout(r, ms));

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'bbx-ui-'));
const data = path.join(tmp, 'data'), fake = path.join(tmp, 'fake');
fs.mkdirSync(path.join(fake, 'sources'), { recursive: true });

function addFiles(card, n, startIdx, sizeMB) {
  const dir = path.join(fake, 'sources', card, 'DCIM', '100EOSR5');
  fs.mkdirSync(dir, { recursive: true });
  for (let i = 0; i < n; i++) {
    const f = path.join(dir, `IMG_${String(startIdx + i).padStart(4, '0')}.CR3`);
    fs.writeFileSync(f, crypto.randomBytes(sizeMB * 1e6));
  }
}

let daemon, logs = '';
async function startDaemon() {
  daemon = spawn(BBXD, ['serve', '-data', data, '-fake-root', fake, '-local-addr', `127.0.0.1:${LOCAL}`, '-lan-addr', `127.0.0.1:${LAN}`, '-dev-throttle-mbps', '4'], { stdio: ['ignore', 'pipe', 'pipe'] });
  daemon.stdout.on('data', d => logs += d); daemon.stderr.on('data', d => logs += d);
  for (let i = 0; i < 50; i++) { try { const r = await fetch(`http://127.0.0.1:${LOCAL}/api/ping`); if (r.ok) return; } catch (_) {} await sleep(100); }
  throw new Error('daemon did not start:\n' + logs);
}
const J = async (p, method = 'GET', body) => { const r = await fetch(`http://127.0.0.1:${LOCAL}${p}`, { method, headers: { 'X-BBX': '1', 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined }); return r.json(); };

const problems = [];
let pw = '';
function watch(page, label) {
  page.on('console', m => { if (['error', 'warning'].includes(m.type())) problems.push(`${label} console.${m.type()}: ${m.text()}`); });
  page.on('pageerror', e => problems.push(`${label} pageerror: ${e.message}`));
  page.on('requestfailed', r => problems.push(`${label} requestfailed: ${r.url()} ${r.failure() && r.failure().errorText}`));
  page.on('response', r => { if (r.status() >= 400 && !r.url().includes('/api/auth/first-password') && !r.url().includes('/api/login')) problems.push(`${label} HTTP ${r.status()}: ${r.url()}`); });
}

async function checkLayout(page, label) {
  const bad = await page.evaluate(() => {
    const out = [];
    const sel = 'button, a.btn, label.btn, input.in, .frow, .listrow, input[type=range]';
    for (const el of document.querySelectorAll(sel)) {
      const cs = getComputedStyle(el), r = el.getBoundingClientRect();
      if (cs.display === 'none' || cs.visibility === 'hidden' || r.width === 0 || r.height === 0) continue;
      if (el.closest('[hidden]') || el.classList.contains('sprite')) continue;
      if (r.height < 43.5 || r.width < 43.5) out.push(`${el.tagName}.${el.className} "${(el.textContent || el.getAttribute('aria-label') || '').trim().slice(0, 20)}" ${Math.round(r.width)}x${Math.round(r.height)}`);
    }
    if (document.documentElement.scrollWidth > innerWidth + 1) out.push(`horizontal overflow ${document.documentElement.scrollWidth} > ${innerWidth}`);
    return out;
  });
  for (const b of bad) problems.push(`${label} layout: ${b}`);
}
const shot = async (page, name) => { await page.screenshot({ path: path.join(SHOTS, name + '.png') }); };
let lastPage = null;
const tap = (page, sel) => page.locator(sel).first().click();
const nav = (page, id) => tap(page, `#rail [data-nav=${id}]`);

(async () => {
  await startDaemon();
  const browser = await chromium.launch({ args: ['--no-sandbox'] });
  try {
    // ---------------- kiosk: 533x320 at scale 1.5 ----------------
    const kctx = await browser.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 1.5, hasTouch: false });
    const k = await kctx.newPage(); lastPage = k; watch(k, 'kiosk');
    await k.goto(`http://127.0.0.1:${LOCAL}/`);

    // first boot: password shown once on the device screen
    await k.waitForSelector('#pw:not([hidden]) .pwbox');
    pw = (await k.textContent('#pw .pwbox')).trim();
    assert.match(pw, /^[a-z0-9]{4}-[a-z0-9]{4}-[a-z0-9]{4}$/, 'first-boot password format');
    await shot(k, '01-first-boot-password');
    await tap(k, '#pw button');
    await k.waitForSelector('#pw', { state: 'hidden' });
    assert.strictEqual((await J('/api/auth/first-password')).pending, false, 'password must be gone after ack');

    await k.waitForSelector('#top-clock:not(:text("--:--"))');
    const clock = await k.textContent('#top-clock');
    assert.match(clock, /^\d{1,2}:\d{2} (AM|PM)$/, '12-hour clock: ' + clock);

    // Home without card
    await k.waitForSelector('text=No card');
    await shot(k, '02-home-no-card'); await checkLayout(k, 'home-empty');

    // insert a card (~48 MB) -> Home shows it
    addFiles('EOS_R5', 6, 1, 8);
    await k.waitForSelector('text=EOS_R5');
    await shot(k, '03-home-card'); await checkLayout(k, 'home-card');

    // Backup: type with the on-screen keyboard
    await nav(k, 'backup');
    await k.waitForSelector('input.in');
    await tap(k, 'input.in >> nth=0');
    await k.waitForSelector('#osk:not([hidden])');
    await shot(k, '04-backup-osk');
    for (const [i, ch] of [...'smith'].entries()) await k.locator(`#osk button.k span:text-is("${i === 0 ? ch.toUpperCase() : ch}")`).first().click(); // first letter: shift is on
    assert.strictEqual(await k.inputValue('input.in >> nth=0'), 'Smith', 'OSK types with auto-capital first letter');
    await tap(k, '#osk button.go');
    await k.waitForSelector('#osk', { state: 'hidden' });
    await k.fill('input.in >> nth=1', 'Wedding'); await k.fill('input.in >> nth=2', 'Alex'); await k.fill('input.in >> nth=3', 'A001');
    await checkLayout(k, 'backup-form'); await shot(k, '05-backup-form');
    await tap(k, 'text=Check card');
    await k.waitForSelector('text=Start…');
    assert.ok(await k.isVisible('text=New card'));
    await shot(k, '06-backup-ready'); await checkLayout(k, 'backup-ready');

    // explicit confirm: nothing starts before it
    await tap(k, 'text=Start…');
    await k.waitForSelector('#modal:not([hidden])');
    await shot(k, '07-backup-confirm'); await checkLayout(k, 'confirm');
    assert.strictEqual((await J('/api/status')).job.phase, 'ready', 'must not run before confirm');
    await tap(k, '#modal .btn.primary');
    await k.waitForSelector('#bk-speed');
    await sleep(2500);
    const speed = parseFloat(await k.textContent('#bk-speed'));
    assert.ok(speed > 0.5 && speed < 10, 'live MB/s shown: ' + speed);
    assert.match(await k.textContent('#bk-eta'), /s|min|few/, 'time left shown');
    await shot(k, '08-backup-running'); await checkLayout(k, 'running');
    await k.waitForSelector('text=Backup complete', { timeout: 60000 });
    await shot(k, '09-backup-done'); await checkLayout(k, 'done');
    // bytes really landed, verified, with history
    const dest = path.join(fake, 'target/Smith/Wedding/Alex/A001/DCIM/100EOSR5');
    assert.strictEqual(fs.readdirSync(dest).length, 6);
    const hist = fs.readFileSync(path.join(fake, 'target/.backupbox/history.jsonl'), 'utf8').trim().split('\n').map(JSON.parse);
    assert.strictEqual(hist.length, 6); assert.ok(hist.every(r => r.status === 'copied' && r.sha256.length === 64));
    await tap(k, '.view .btn:text-is("Done")');

    // same card returns with 2 more photos: only the 2 new ones
    addFiles('EOS_R5', 2, 7, 3);
    await nav(k, 'backup');
    await k.waitForSelector('text=Check card'); await tap(k, 'text=Check card');
    await k.waitForSelector('text=Returning card');
    assert.ok(await k.isVisible('text=2 new files'), 'only new files are planned');
    assert.ok(await k.isVisible('text=6 already backed up'));
    await shot(k, '10-backup-returning-card');
    await tap(k, '.view .btn:text-is("Back")');
    await k.waitForSelector('text=Check card');

    // Files
    await nav(k, 'files'); await k.waitForSelector('.frow'); await shot(k, '11-files'); await checkLayout(k, 'files');
    await tap(k, '.frow >> text=Smith'); await k.waitForSelector('.frow >> text=Wedding');
    await tap(k, '.crumbs .crumb >> text=Drive'); await k.waitForSelector('.frow >> text=Smith');

    // Transfer
    await nav(k, 'transfer'); await shot(k, '12-transfer-off');
    await tap(k, '.switch'); await k.waitForSelector('#tf-down');
    await shot(k, '13-transfer-on'); await checkLayout(k, 'transfer');

    // Settings
    await nav(k, 'settings'); await k.waitForSelector('.listrow'); await shot(k, '14-settings'); await checkLayout(k, 'settings');
    for (const [label, name] of [['Screen', '15-settings-screen'], ['Wi-Fi', '16-settings-wifi'], ['Power', '17-settings-power'], ['Access', '18-settings-access']]) {
      await tap(k, `.listrow >> text=${label}`); await sleep(250);
      if (label === 'Wi-Fi') { await tap(k, 'text=Scan'); await k.waitForSelector('.listrow >> text=Studio-5G'); }
      await shot(k, name); await checkLayout(k, name);
      await tap(k, 'text=Settings >> nth=-1').catch(() => {}); await sleep(150);
      if (!(await k.isVisible('.listrow >> text=About'))) await k.locator('.view .btn.ghost').first().click();
    }

    // drag-scroll in a scroll area with the mouse
    await nav(k, 'settings');
    const before = await k.evaluate(() => document.querySelector('#main').scrollTop);
    await tap(k, '.listrow >> text=Wi-Fi'); await tap(k, 'text=Scan'); await k.waitForSelector('.listrow >> text=Neighbour');
    await k.mouse.move(250, 260); await k.mouse.down(); await k.mouse.move(250, 120, { steps: 8 }); await k.mouse.up();
    const after = await k.evaluate(() => document.querySelector('#main').scrollTop);
    assert.ok(after > before, `drag-scroll moved the list (${before} -> ${after})`);
    await shot(k, '19-wifi-dragged');

    // screen dim / sleep / wake: first touch only wakes
    await J('/api/settings', 'PUT', { screen: { brightness: 80, dim_after_s: 1, sleep_after_s: 2, dim_level: 10 } });
    await nav(k, 'home');
    await sleep(4200);
    assert.strictEqual((await J('/api/status')).screen, 'off', 'screen sleeps after idle');
    await k.waitForSelector('#wake:not([hidden])');
    await k.mouse.click(300, 160); // touch on wake overlay: must not press anything below
    await k.waitForSelector('#wake', { state: 'hidden' });
    assert.strictEqual((await J('/api/status')).screen, 'on', 'touch wakes the screen');
    await J('/api/settings', 'PUT', { screen: { dim_after_s: 0, sleep_after_s: 0 } });

    // power off after backup: countdown with Cancel
    await J('/api/settings', 'PUT', { power: { off_after_backup: true } });
    await J('/api/backup/reset', 'POST');
    const p = await J('/api/backup/prepare', 'POST', { source: 'fake-EOS_R5' });
    assert.strictEqual(p.new_files, 2);
    await J('/api/backup/start', 'POST', { id: p.id, confirm: true });
    await k.waitForSelector('#banner:not([hidden]) >> text=Powering off', { timeout: 60000 });
    await shot(k, '20-auto-poweroff');
    await tap(k, '#banner .btn'); await k.waitForSelector('#banner', { state: 'hidden' });
    await J('/api/backup/reset', 'POST');
    await J('/api/settings', 'PUT', { power: { off_after_backup: false } });
    await kctx.close();

    // ---------------- phone over LAN: HTTPS + login ----------------
    const pctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true, ignoreHTTPSErrors: true });
    const ph = await pctx.newPage(); watch(ph, 'phone');
    await ph.goto(`https://127.0.0.1:${LAN}/`);
    await ph.waitForSelector('#login:not([hidden]) input');
    await shot(ph, 'phone-01-login');
    await ph.fill('#login input', 'wrong-password'); await tap(ph, '#login .btn.primary');
    await ph.waitForSelector('#login .badc:not(:empty)');
    problems.splice(0, problems.length, ...problems.filter(x => !x.includes('401'))); // the deliberate wrong login
    await ph.fill('#login input', pw); // acknowledged on the device, still valid (stored hashed)
    await tap(ph, '#login .btn.primary');
    await ph.waitForSelector('#rail');
    await ph.waitForSelector('text=Backup drive');
    await shot(ph, 'phone-02-home'); await checkLayout(ph, 'phone-home');
    await nav(ph, 'transfer'); await shot(ph, 'phone-03-transfer'); await checkLayout(ph, 'phone-transfer');
    await nav(ph, 'files'); await ph.waitForSelector('.frow'); await shot(ph, 'phone-04-files');
    await nav(ph, 'backup'); await shot(ph, 'phone-05-backup'); await checkLayout(ph, 'phone-backup');
    await nav(ph, 'settings'); await tap(ph, '.listrow >> text=Access'); await shot(ph, 'phone-06-access'); await checkLayout(ph, 'phone-access');
    // credentials never shown on the LAN UI
    assert.ok(!(await ph.content()).includes(pw), 'password must not appear in the phone UI');
    await pctx.close();
  } catch (e) {
    try { await lastPage.screenshot({ path: '/tmp/bbx-fail.png' }); } catch (_) {}
    throw e;
  } finally {
    await browser.close();
    daemon.kill('SIGTERM');
  }
  // the daemon log must not contain secrets
  assert.ok(!logs.includes('PRIVATE KEY'), 'TLS key leaked into the log');
  assert.ok(!logs.includes(pw), 'admin password leaked into the log');
  assert.ok(!logs.includes(fs.readFileSync(path.join(data, 'secure/identity.json'), 'utf8').match(/"HotspotPass":"([^"]+)"/)[1]), 'hotspot passphrase leaked into the log');
  if (problems.length) { console.error('PROBLEMS:\n - ' + problems.join('\n - ')); process.exit(1); }
  console.log('UI test OK; screenshots in', SHOTS);
})().catch(async e => { try { await lastPage.screenshot({ path: '/tmp/bbx-fail.png' }); } catch (_) {} console.error('FAILED:', e.stack || e); console.error('--- daemon log ---\n' + logs.slice(-3000)); try { daemon.kill('SIGTERM'); } catch (_) {} process.exit(1); });
