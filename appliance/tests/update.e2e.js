// A whole update as the owner sees it: found, downloaded (slowly), installed, ready to restart; then one that fails.
// Starts its own daemon, update server and a stand-in for rauc.
//   (cd daemon && go build -ldflags "-X main.version=2026.12.3" -o /tmp/bbxd ./cmd/bbxd)
//   BBXD=/tmp/bbxd NODE_PATH=$(npm root -g) [BBX_OUT=dir] node tests/update.e2e.js
const { chromium } = require('playwright');
const http = require('http'), fs = require('fs'), os = require('os'), path = require('path'), crypto = require('crypto'), { spawn } = require('child_process');
const D = fs.mkdtempSync(path.join(os.tmpdir(), 'bbx-upd-')), errs = [], ok = (c, m) => { if (!c) errs.push(m); };
const PORT = 18090, WEB = 18091, bundle = crypto.randomBytes(6 << 20);
let gets = 0;
const web = http.createServer((q, r) => {
  if (q.url.startsWith('/beta.json') || q.url.startsWith('/stable.json')) return r.end(JSON.stringify({ version: '2026.12.4', bundle_url: `http://127.0.0.1:${WEB}/b.raucb`, size: bundle.length, sha256: crypto.createHash('sha256').update(bundle).digest('hex'), changelog_url: `http://127.0.0.1:${WEB}/c.md` }));
  if (q.url === '/c.md') return r.end('# x\n\n## 2026.12.4 (2026-12-24)\n- **Progress**: the update shows how far it is\n- **Keyboard**: many repairs\n\n## 2026.12.3 (2026-12-20)\n- old\n');
  gets++; let at = 0; const t = setInterval(() => { r.write(bundle.subarray(at, at += 256 << 10)); if (at >= bundle.length) { clearInterval(t); r.end(); } }, 130);
  r.on('close', () => clearInterval(t));
});
(async () => {
  await new Promise(r => web.listen(WEB, '127.0.0.1', r));
  const bin = path.join(D, 'bin'); fs.mkdirSync(bin); fs.mkdirSync(path.join(D, 'dev'));
  const rauc = body => fs.writeFileSync(path.join(bin, 'rauc'), '#!/bin/sh\n[ "$1" = install ] || exit 0\n' + body, { mode: 0o755 });
  rauc('echo "installing"; echo "  0% Installing"; sleep 1; echo " 40% Copying image to rootfs.1"; sleep 1.6; echo "error: disk is full"; echo "LastError: disk is full"; exit 1\n');
  const d = spawn(process.env.BBXD, ['-dev', path.join(D, 'dev'), '-data', path.join(D, 'data'), '-http', '127.0.0.1:' + PORT, '-https', '', '-update-url', `http://127.0.0.1:${WEB}/stable.json`], { env: { ...process.env, PATH: bin + ':' + process.env.PATH } });
  const b = await chromium.launch(); let n = 0;
  try {
    await new Promise(r => setTimeout(r, 1200));
    const p = await (await b.newContext({ viewport: { width: 533, height: 320 }, deviceScaleFactor: 2, hasTouch: true })).newPage(); p.on('pageerror', e => errs.push(e.message));
    const tap = async s => { const r = await p.locator(s).first().boundingBox(); await p.touchscreen.tap(r.x + r.width / 2, r.y + r.height / 2); };
    const shot = async () => { if (process.env.BBX_OUT) await p.screenshot({ path: path.join(process.env.BBX_OUT, `upd-${n++}.png`) }); };
    const state = (s, ms) => p.waitForSelector(`.update[data-state=${s}]`, { timeout: ms || 8000 });
    await p.goto(`http://localhost:${PORT}/`); await p.waitForTimeout(500);
    await tap('[data-tab=system]'); await tap('[data-part=settings]'); await p.waitForTimeout(400); await tap('[data-open=update]');
    await state('available'); await p.waitForTimeout(400); await shot();
    ok(/2026\.12\.4/.test(await p.textContent('.update')) && /Progress/.test(await p.textContent('.news')), 'version and news are not shown');
    await tap('[data-act=install]'); await state('running');
    await p.evaluate(() => fetch('/api/v1/update/install', { method: 'POST', body: '{}' })); // a second start must not start a second download
    const seen = new Set(), pct = [];
    for (let k = 0; k < 60; k++) {
      const x = await p.evaluate(() => { const u = document.querySelector('.update'), s = u.querySelector('.upsteps'), q = u.querySelector('[data-pct]'); return { st: u.dataset.state, stage: s && s.dataset.stage, pct: q && +q.dataset.pct, sub: u.querySelector('.updhero .muted').textContent, pill: (document.querySelector('[data-update]') || {}).textContent }; });
      if (x.st !== 'running') break;
      seen.add(x.stage); if (x.stage === 'download') pct.push(x.pct);
      if (k === 8) { await shot(); ok(/ of /.test(x.sub), 'MB are not shown: ' + x.sub); ok(/Updating \d+%/.test(x.pill || ''), 'no pill: ' + x.pill); }
      await p.waitForTimeout(150);
    }
    ok(new Set(pct).size >= 3, 'the percent does not move: ' + pct.join(' ')); ok(seen.has('download') && seen.has('install'), 'steps seen: ' + [...seen]);
    await state('failed'); await p.waitForTimeout(300); await shot(); ok(gets === 1, 'downloads started: ' + gets);
    ok(/disk is full/.test(await p.textContent('.update')), 'the reason of the failure is not shown: ' + await p.textContent('.update'));
    rauc('for i in 0 20 40 60 80 100; do echo " $i% Copying image to rootfs.1"; sleep .4; done\n');
    await tap('[data-act=install]'); await state('running'); await p.waitForSelector('.upsteps[data-stage=install]', { timeout: 9000 }); await p.waitForTimeout(1300); await shot();
    await state('ready'); await p.waitForTimeout(300); await shot();
    await tap('.sheet > .row.end .btn'); await p.waitForTimeout(400); await tap('[data-tab=home]'); await p.waitForTimeout(300);
    await tap('[data-update=pending]'); await p.waitForSelector('#upddlg [data-act=updrestart]'); await p.waitForTimeout(900); await shot();
    for (const a of ['updrestart', 'later']) { const r = await p.locator(`#upddlg [data-act=${a}]`).boundingBox(); ok(r && r.y >= 0 && r.y + r.height <= 320, a + ' is not on the screen'); }
    await tap('#upddlg [data-act=later]'); await p.waitForTimeout(400); ok(await p.locator('#upddlg').count() === 0, 'Later does not close');
    await tap('[data-update=pending]'); await p.waitForTimeout(500); await tap('#upddlg [data-act=updrestart]'); await p.waitForTimeout(500); await shot();
    ok(/Restarting to update/.test(await p.textContent('body')), 'no restart screen');
  } catch (e) { errs.push(e.message.split('\n')[0]); }
  await b.close(); d.kill(); web.close(); fs.rmSync(D, { recursive: true, force: true });
  console.log(errs.length ? 'FAIL\n' + errs.join('\n') : 'UPDATE OK'); process.exit(errs.length ? 1 : 0);
})();
