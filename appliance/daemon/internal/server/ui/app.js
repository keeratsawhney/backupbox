(function () {
'use strict';
// ---------- helpers ----------
const $ = (s, r = document) => r.querySelector(s);
function h(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const k in (attrs || {})) {
    const v = attrs[k];
    if (v == null || v === false) continue;
    if (k === 'class') e.className = v;
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'style') e.style.cssText = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat(9)) if (c != null && c !== false) e.append(c.nodeType ? c : document.createTextNode(String(c)));
  return e;
}

// ---------- icons: drawn here, so the box needs no emoji font ----------
const ICON_PATHS = {
  home: '<path d="M3 11l9-8 9 8v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/>',
  down: '<path d="M12 3v12m0 0l-5-5m5 5l5-5M4 20h16"/>',
  list: '<path d="M4 6h16M4 12h16M4 18h16"/>',
  grid: '<rect x="4" y="4" width="7" height="7" rx="1"/><rect x="13" y="4" width="7" height="7" rx="1"/><rect x="4" y="13" width="7" height="7" rx="1"/><rect x="13" y="13" width="7" height="7" rx="1"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M19.1 4.9L17 7M7 17l-2.1 2.1"/>',
  folder: '<path d="M3 6a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z"/>',
  file: '<path d="M6 3h8l5 5v12a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zM14 3v5h5"/>',
  video: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M10 9l5 3-5 3z"/>',
  audio: '<path d="M9 18V6l10-2v12"/><circle cx="7" cy="18" r="2"/><circle cx="17" cy="16" r="2"/>',
  card: '<path d="M7 3h8l4 4v13a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zM10 7v3M13 7v3"/>',
  drive: '<rect x="3" y="9" width="18" height="8" rx="2"/><path d="M7 13h.01M11 13h6"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M4.9 19.1L7 17M17 7l2.1-2.1"/>',
  wifi: '<path d="M2 9a15 15 0 0 1 20 0M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0"/><path d="M12 19.5h.01"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
  play: '<path d="M7 4l13 8-13 8z"/>',
  bolt: '<path d="M13 2L5 14h6l-1 8 8-12h-6z"/>',
  bluetooth: '<path d="M7 7l10 10-5 5V2l5 5L7 17"/>',
  battery: '<rect x="2" y="8" width="17" height="9" rx="2"/><path d="M21 11v3"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  power: '<path d="M12 3v9M6.3 6.3a8 8 0 1 0 11.4 0"/>',
  restart: '<path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7"/>',
  eject: '<path d="M12 5l8 9H4zM5 18h14"/>',
  download: '<path d="M12 4v11m0 0l-4-4m4 4l4-4M5 20h14"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  check: '<path d="M5 12l5 5 9-10"/>',
  sort: '<path d="M8 4v16m0 0l-3-3m3 3l3-3M16 20V4m0 0l-3 3m3-3l3 3"/>',
  select: '<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M8 12l3 3 5-6"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.01"/>',
  warn: '<path d="M12 3l10 18H2zM12 10v5M12 18v.01"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  up: '<path d="M10 7l-5 5 5 5M5 12h14"/>',
  empty: '<circle cx="12" cy="12" r="9"/><path d="M6 18L18 6"/>',
};
function ico(name, size) {
  const e = document.createElement('span');
  e.className = 'ico';
  e.style.cssText = 'display:inline-flex;vertical-align:-0.18em;width:' + (size || 1.1) + 'em;height:' + (size || 1.1) + 'em';
  e.innerHTML = '<svg viewBox="0 0 24 24" width="100%" height="100%" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">' + (ICON_PATHS[name] || '') + '</svg>';
  return e;
}
const KIOSK = ['localhost', '127.0.0.1', '[::1]'].includes(location.hostname) || /[?&]kiosk=1/.test(location.search);
let S = null;          // last status
let CFG = {};          // settings
let lang = 'en';
const t = k => (I18N[lang] && I18N[lang][k]) || I18N.en[k] || k;

async function api(path, body) {
  const o = body === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  let r;
  try { r = await fetch('/api/v1/' + path, o); } catch (e) { throw new Error('No connection'); }
  let j = {};
  try { j = await r.json(); } catch (e) {}
  if (!r.ok || j.ok === false) throw new Error(j.error || ('Error ' + r.status));
  return j.data;
}
function toast(msg, bad) {
  const el = h('div', { class: 'toast' + (bad ? ' bad' : '') }, msg);
  document.body.append(el);
  setTimeout(() => leave(el), bad ? 4500 : 2200);
}
const fail = e => toast(e.message || String(e), true);

// ---------- formatting ----------
function bytes(n) {
  if (n == null) return '';
  const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0;
  while (n >= 1000 && i < 4) { n /= 1000; i++; }
  return (i > 1 ? n.toFixed(n >= 100 ? 0 : 1) : Math.round(n)) + ' ' + u[i];
}
const mbps = v => (v / 1e6).toFixed(v >= 1e8 ? 0 : 1);
function dur(s) { if (s == null || s < 0) return '–'; const m = Math.floor(s / 60); return m >= 60 ? Math.floor(m / 60) + ' h ' + (m % 60) + ' min' : m + ':' + String(s % 60).padStart(2, '0'); }
let clockBase = null;
function clockText() {
  if (!clockBase) return '--:--';
  const ms = (clockBase.unix + clockBase.offset) * 1000 + (Date.now() - clockBase.at);
  const d = new Date(ms); let hh = d.getUTCHours(); const mm = String(d.getUTCMinutes()).padStart(2, '0');
  if (CFG.clock_24h) return String(hh).padStart(2, '0') + ':' + mm;
  const ap = hh >= 12 ? 'PM' : 'AM'; hh = hh % 12 || 12; return hh + ':' + mm + ' ' + ap;
}
function fmtDate(unix) {
  if (!unix) return '';
  const off = clockBase ? clockBase.offset : 0;
  const d = new Date((unix + off) * 1000);
  const mo = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getUTCMonth()];
  let hh = d.getUTCHours(); const mm = String(d.getUTCMinutes()).padStart(2, '0');
  const tm = CFG.clock_24h ? String(hh).padStart(2, '0') + ':' + mm : (hh % 12 || 12) + ':' + mm + ' ' + (hh >= 12 ? 'PM' : 'AM');
  return mo + ' ' + d.getUTCDate() + ', ' + tm;
}

// ---------- drag scroll for mouse (touch scrolls natively) ----------
function dragScroll(el) {
  // The box's screen may act like a mouse: a drag then scrolls like a finger on a phone. It works from any
  // place, also from a button (the press is cancelled once it became a drag), and glides after a flick.
  // Real touch input scrolls natively (touch-action: pan-y) and is left alone.
  let down = null, moved = false, glide = 0;
  const stop = () => { cancelAnimationFrame(glide); glide = 0; };
  el.addEventListener('pointerdown', e => {
    stop();
    if (e.pointerType !== 'mouse' || e.button !== 0 || e.target.closest('input,select,textarea')) return;
    down = { y: e.clientY, top: el.scrollTop, t: performance.now(), v: 0, ly: e.clientY, lt: performance.now() }; moved = false;
  });
  window.addEventListener('pointermove', e => {
    if (!down) return;
    const dy = e.clientY - down.y, now = performance.now();
    if (!moved && Math.abs(dy) > 8) { moved = true; el.classList.add('grabbing'); }
    if (moved) {
      el.scrollTop = down.top - dy;
      const dt = now - down.lt; if (dt > 0) down.v = 0.8 * down.v + 0.2 * (down.ly - e.clientY) / dt; // px per ms, positive = scrolling down
      down.ly = e.clientY; down.lt = now;
    }
  });
  const up = () => {
    const d = down; down = null; el.classList.remove('grabbing');
    if (!d || !moved || performance.now() - d.lt > 80) return; // stopped before lifting: no glide
    let v = d.v * 16, last = 0; // px per frame
    const step = () => { v *= 0.95; const before = el.scrollTop; el.scrollTop += v; if (Math.abs(v) < 0.4 || el.scrollTop === before) { glide = 0; return; } glide = requestAnimationFrame(step); };
    glide = requestAnimationFrame(step);
  };
  window.addEventListener('pointerup', up); window.addEventListener('pointercancel', up);
  el.addEventListener('click', e => { if (moved) { e.stopPropagation(); e.preventDefault(); moved = false; } }, true);
}
function scroller(...kids) { const s = h('div', { class: 'scroll' }, ...kids); dragScroll(s); return s; }

// ---------- overlays ----------
const layer = $('#layer');
// Takes an overlay away with a short movement; it stops taking touches at once.
function leave(el) { el.classList.add('closing'); el.inert = true; setTimeout(() => el.remove(), 170); }
function sheet(title, body, buttons, opts) {
  opts = opts || {};
  const scrim = h('div', { class: 'scrim' + (opts.center ? ' center' : ''), onclick: e => { if (e.target === scrim && !opts.sticky) close(); } });
  let gone = false;
  const close = () => { if (gone) return; gone = true; leave(scrim); if (opts.onclose) opts.onclose(); };
  const sh = h('div', { class: 'sheet' }, title && h('h2', null, title), body, buttons && h('div', { class: 'row end' }, buttons(close)));
  dragScroll(sh); scrim.append(sh); layer.append(scrim);
  return { close, el: sh };
}
function confirmDlg(title, text, okLabel, danger, onOk) {
  sheet(title, h('div', { class: 'muted' }, text), close => [
    h('button', { class: 'btn', onclick: close }, t('cancel')),
    h('button', { class: 'btn ' + (danger ? 'danger' : 'primary'), onclick: () => { close(); onOk(); } }, okLabel)], { center: true });
}

// ---------- on-screen keyboard (only on the box's own screen) ----------
const osk = $('#osk');
let oskTarget = null, oskShift = false, oskSym = false;
const ROWS = ['1234567890', 'qwertyuiop', 'asdfghjkl', 'zxcvbnm'];
const SYMS = ['1234567890', '-_./:;()@&', '!?,\'"#%+=*', '[]{}<>~^$|'];
function oskDraw() {
  osk.replaceChildren();
  const rows = oskSym ? SYMS : ROWS;
  rows.forEach((r, i) => {
    const row = h('div', { class: 'kr' });
    if (i === 3) row.append(h('button', { class: oskShift ? 'act' : '', onmousedown: ev => ev.preventDefault(), onclick: () => { oskShift = !oskShift; oskDraw(); } }, '⇧'));
    for (const c of r) row.append(h('button', { onmousedown: ev => ev.preventDefault(), onclick: () => oskType(oskShift && !oskSym ? c.toUpperCase() : c) }, oskShift && !oskSym ? c.toUpperCase() : c));
    if (i === 3) row.append(h('button', { onmousedown: ev => ev.preventDefault(), onclick: () => oskKey('back') }, '⌫'));
    osk.append(row);
  });
  osk.append(h('div', { class: 'kr' },
    h('button', { onmousedown: ev => ev.preventDefault(), onclick: () => { oskSym = !oskSym; oskDraw(); } }, oskSym ? 'abc' : '123'),
    h('button', { class: 'w', onmousedown: ev => ev.preventDefault(), onclick: () => oskType(' ') }, ' '),
    h('button', { class: 'act', onmousedown: ev => ev.preventDefault(), onclick: () => oskKey('enter') }, '↵')));
}
function oskType(c) { if (!oskTarget) return; const el = oskTarget, s = el.selectionStart ?? el.value.length, e = el.selectionEnd ?? s; el.setRangeText(c, s, e, 'end'); el.dispatchEvent(new Event('input', { bubbles: true })); if (oskShift) { oskShift = false; oskDraw(); } }
function oskKey(k) {
  if (!oskTarget) return;
  if (k === 'back') { const el = oskTarget, s = el.selectionStart, e = el.selectionEnd; if (s !== e) el.setRangeText('', s, e, 'end'); else if (s > 0) el.setRangeText('', s - 1, s, 'end'); el.dispatchEvent(new Event('input', { bubbles: true })); }
  else { oskTarget.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); oskTarget.blur(); }
}
if (KIOSK) {
  document.addEventListener('focusin', e => {
    if (e.target.matches('input[type=text],input[type=password],input[type=search]')) {
      oskTarget = e.target; oskDraw(); osk.hidden = false; document.body.classList.add('osk'); document.documentElement.style.setProperty('--osk', osk.offsetHeight + 'px');
      setTimeout(() => e.target.scrollIntoView({ block: 'center' }), 50);
    }
  });
  document.addEventListener('focusout', () => setTimeout(() => {
    if (!document.activeElement || !document.activeElement.matches('input')) { osk.hidden = true; oskTarget = null; document.body.classList.remove('osk'); document.documentElement.style.setProperty('--osk', '0px'); }
  }, 80));
}

// ---------- status, events ----------
let refreshing = false, again = false, view = null, tab = 'home';
async function refresh() {
  if (refreshing) { again = true; return; }
  refreshing = true;
  try {
    S = await api('status');
    for (const k of ['cards', 'drives', 'tasks']) if (!Array.isArray(S[k])) S[k] = [];
    clockBase = { unix: S.clock.unix, offset: S.clock.offset, at: Date.now() };
    drawPowerLayers();
    if (!DARK()) { drawClock(); drawTop(); if (view && view.status) view.status(); }
  } catch (e) { drawTop(true); }
  refreshing = false;
  if (again) { again = false; setTimeout(refresh, 100); }
}
let wsTimer = null;
function connectWS() {
  let ws;
  try { ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/v1/ws'); } catch (e) { return; }
  ws.onmessage = ev => {
    let m; try { m = JSON.parse(ev.data); } catch (e) { return; }
    if (m.type === 'progress' && S && S.job) { S.job.progress = m.data.progress; S.job.state = m.data.state; if (!DARK() && view && view.status) view.status(); return; }
    if (m.type === 'power' && m.data && m.data.state) { showBig(m.data.state === 'reboot' ? t('restarting') : t('poweringOff')); return; }
    clearTimeout(wsTimer); wsTimer = setTimeout(refresh, 150);
  };
  ws.onclose = () => setTimeout(connectWS, 2000);
}

function drawTop(offline) {
  const old = $('#pills'), p = old.cloneNode(false);
  fillTop(p, offline);
  if (p.innerHTML !== old.innerHTML) old.replaceChildren(...p.childNodes);
}
function fillTop(p, offline) {
  if (offline) { p.append(h('span', { class: 'pill bad' }, ico('warn'), ' offline')); return; }
  if (S.pairing && KIOSK) p.append(h('span', { class: 'pill good', 'data-pairing': S.pairing }, ico('bluetooth'), ' ' + t('btCode') + ' ' + S.pairing.slice(0, 3) + ' ' + S.pairing.slice(3)));
  { const j = S.job, busy = S.running || (j && ['planning', 'copying', 'verifying', 'mirror'].includes(j.state));
    p.append(h('span', { class: 'pill state ' + (busy ? 'warn' : 'good'), 'data-state': busy ? 'busy' : 'ready' }, h('span', { class: 'dot' }), ' ' + (busy ? t('stBusy') + (j && j.progress && j.progress.percent ? ' ' + Math.round(j.progress.percent) + '%' : '') : t('stReady')))); }
  if (S.update && S.update.pending) p.append(h('span', { class: 'pill warn', 'data-update': 'pending' }, ico('bolt'), ' ' + t('updRestart')));
  else if (S.update && S.update.available) p.append(h('span', { class: 'pill good', 'data-update': 'available' }, ico('bolt'), ' ' + t('updNew') + ' ' + S.update.latest));
  if (S.under_voltage) p.append(h('span', { class: 'pill bad' }, ico('bolt'), ' ' + t('underVoltage')));
  if (S.clock.suspect) p.append(h('span', { class: 'pill warn' }, ico('clock'), ' ?'));
  if (S.temp != null) p.append(h('span', { class: 'pill' + (S.temp > 75 ? ' bad' : S.temp > 65 ? ' warn' : '') }, Math.round(S.temp) + '°C'));
  const b = S.battery;
  if (b && b.present) p.append(h('span', { class: 'pill ' + (b.level === 'critical' ? 'bad' : b.level === 'low' ? 'warn' : 'good') }, ico(b.state === 'charging' ? 'bolt' : 'battery'), ' ' + b.percent + '%' + (b.minutes != null ? ' · ' + Math.floor(b.minutes / 60) + ':' + String(b.minutes % 60).padStart(2, '0') : '')));
}
// Power: a page that does not change is not drawn again and the graphics chip sleeps. So nothing is written to
// the page unless it is different, and the box is asked rarely while nothing happens (events still come at once).
const DARK = () => KIOSK && S && S.power && (S.power.screen === 'off' || S.power.sleeping);
const drawClock = () => { const v = clockText(), c = $('#clock'); if (!DARK() && c.textContent !== v) c.textContent = v; };
setInterval(drawClock, 1000);
function pollIn() {
  if (!S || S.running || (S.job && ['planning', 'copying', 'verifying', 'mirror'].includes(S.job.state)) || S.tasks.length || (S.transfer && S.transfer.active) || (S.power && S.power.countdown > 0)) return 3000;
  return DARK() ? 30000 : 10000;
}
function poll() { setTimeout(async () => { await refresh(); poll(); }, pollIn()); }

let wakeEl = null, bigEl = null, cdEl = null;
function drawPowerLayers() {
  const pw = S.power || {};
  // sleeping screen: the first touch only wakes it
  if (KIOSK && (pw.screen === 'off' || pw.sleeping)) {
    if (!wakeEl) { wakeEl = h('div', { class: 'wake', onpointerdown: async e => { e.preventDefault(); try { await api('screen/touch', {}); } catch (x) {} wakeEl.remove(); wakeEl = null; refresh(); } }); document.body.append(wakeEl); }
  } else if (wakeEl) { wakeEl.remove(); wakeEl = null; }
  if (pw.countdown > 0) {
    if (!cdEl) { cdEl = h('div', { class: 'scrim center', style: 'z-index:92' }); layer.append(cdEl); }
    cdEl.replaceChildren(h('div', { class: 'sheet' }, h('h2', null, t('powerOffIn')), h('div', { class: 'cd num' }, pw.countdown + ' s'),
      h('div', { class: 'row end' }, h('button', { class: 'btn primary', onclick: () => api('power', { action: 'cancel' }).then(refresh).catch(fail) }, t('cancel')))));
  } else if (cdEl) { cdEl.remove(); cdEl = null; }
}
function showBig(text) { if (!bigEl) { bigEl = h('div', { class: 'bigstate' }); document.body.append(bigEl); } bigEl.textContent = text; }

// ---------- tabs ----------
const TABS = [['home', 'home'], ['backup', 'down'], ['log', 'list'], ['files', 'grid'], ['system', 'gear']];
function drawTabs() {
  const n = $('#tabs');
  if (n.dataset.lang !== lang) {
    n.dataset.lang = lang;
    n.replaceChildren(h('i', { class: 'mark' }));
    for (const [id, ic] of TABS) n.append(h('button', { 'data-tab': id, onclick: () => go(id) }, h('b', null, ico(ic, 1.45)), h('span', null, t(id))));
  }
  n.style.setProperty('--at', TABS.findIndex(x => x[0] === tab));
  for (const b of n.querySelectorAll('button')) b.classList.toggle('on', b.dataset.tab === tab);
}
const VIEWS = {};
function go(id) {
  tab = id; view = null; drawTabs();
  const v = $('#view'); v.replaceChildren();
  v.classList.remove('enter'); void v.offsetWidth; v.classList.add('enter');
  view = VIEWS[id](v) || {};
  if (S && view.status) view.status();
}

// ---------- HOME ----------
VIEWS.home = function (root) {
  const sc = scroller(); root.append(sc);
  let key = '';
  function status() {
    const sig = JSON.stringify([S.job, S.cards, S.backup_drive, S.transfer, S.last_backup, S.mirror_drive, S.tasks.length, lang]);
    if (S.job && S.job.state && ['copying', 'verifying', 'planning', 'mirror'].includes(S.job.state)) { drawJob(); return; }
    if (sig === key) return; key = sig; draw();
  }
  function drawJob() {
    const j = S.job, p = j.progress || {};
    let card = sc.querySelector('#jobcard');
    if (!card) {
      // built once and then only updated in place, so the bar and the numbers move instead of jumping
      sc.replaceChildren(); key = '';
      const el = (k, cls) => h('div', { class: cls, 'data-j': k });
      card = h('div', { class: 'card job', id: 'jobcard' },
        h('div', { class: 'row between' }, el('label', 'heroT'), el('pct', 'pct num')),
        h('div', { class: 'bar thick' }, h('i', { 'data-j': 'bar' })),
        h('div', { class: 'facts' }, el('speed', 'num'), el('files', 'num'), el('eta', 'num')),
        el('folder', 'small muted trunc'), el('current', 'small muted trunc'),
        h('button', { class: 'btn danger', onclick: () => confirmDlg(t('confirmStop'), t('confirmStopText'), t('stop'), true, () => api('backup/stop', {}).then(refresh).catch(fail)) }, t('stop')));
      sc.append(card);
    }
    const set = (k, v) => { const e = card.querySelector('[data-j=' + k + ']'); if (e.textContent !== v) e.textContent = v; };
    const pc = Math.min(100, p.percent || 0);
    set('label', j.state === 'mirror' ? t('mirrorRunning') : j.state === 'verifying' ? t('verifying') : j.state === 'planning' ? t('planning') : t('copying'));
    set('pct', Math.floor(pc) + '%');
    card.querySelector('[data-j=bar]').style.transform = 'translateX(' + (pc - 100) + '%)';
    set('speed', mbps(p.speed || 0) + ' ' + t('speed'));
    set('files', (p.done_files || 0) + ' / ' + (p.total_files || 0) + ' ' + t('files_'));
    set('eta', p.eta >= 0 ? dur(p.eta) + ' ' + t('eta') : '');
    set('folder', j.folder || ''); set('current', p.current || '');
  }
  function draw() {
    sc.replaceChildren();
    const j = S.job;
    if (j && ['done', 'failed', 'stopped'].includes(j.state)) sc.append(resultCard(j));
    // hero: what is ready, in two checks, and one big button
    const c0 = S.cards[0], can = !!(c0 && S.backup_drive && !S.running);
    const row = (ok, label, main, sub) => h('div', { class: 'stat' }, h('i', { class: 'tick ' + (ok ? 'ok' : 'no') }, ico(ok ? 'check' : 'warn', 1.2)),
      h('div', { class: 'grow' }, h('div', { class: 'small muted' }, label), h('div', { class: 'big trunc' }, main), sub ? h('div', { class: 'small muted trunc' }, sub) : null));
    const pv0 = c0 && c0.preview && c0.preview.state === 'ready' ? c0.preview : null;
    const title = can ? t('stReady') : !S.backup_drive ? t('noDrive') : t('noCard');
    sc.append(h('div', { class: 'card hero', 'data-hero': can ? 'ready' : 'wait' }, h('div', { class: 'heroT' }, title),
      row(!!S.backup_drive, '1 · ' + t('backup'), S.backup_drive ? S.backup_drive.name + ' · ' + bytes(S.backup_drive.free) + ' ' + t('free') : t('noDriveHint')),
      row(!!c0, '2 · ' + t('cardLbl'), c0 ? c0.name : t('noCardHint'), c0 ? (pv0 ? pv0.new + ' ' + t('willCopy') + ' (' + bytes(pv0.new_bytes) + ') · ' + pv0.already + ' ' + t('alreadyDone') : bytes(c0.used) + ' ' + t('used') + (c0.known && c0.known.known ? ' · ' + t('knownCard') : '')) : '')));
    sc.append(h('div', { class: 'bigbtns' },
      h('button', { class: 'btn primary xl', 'data-act': 'start', disabled: !can, onclick: () => startWizard(c0.id) }, ico('play', 1.6), h('span', null, t('backUp'), c0 && c0.known && c0.known.known ? h('small', null, t('knownCard')) : null)),
      c0 ? h('button', { class: 'btn xl', 'data-act': 'eject', onclick: () => confirmEject(c0) }, ico('eject', 1.4), h('span', null, t('ejectCard'))) : (S.mirror_ready && S.backup_drive && !S.running ? h('button', { class: 'btn xl', onclick: () => api('backup/mirror', {}).then(refresh).catch(fail) }, ico('drive', 1.4), h('span', null, t('startMirror'))) : h('div'))));
    for (const c of S.cards.slice(1)) {
      sc.append(h('div', { class: 'card' }, h('div', { class: 'row' }, h('div', { class: 'grow' }, h('div', { class: 'big trunc' }, c.name), h('div', { class: 'small muted' }, bytes(c.used) + ' ' + t('used') + ' · ' + c.fstype)),
        h('button', { class: 'btn primary', disabled: !S.backup_drive || S.running, onclick: () => startWizard(c.id) }, t('backUp')), h('button', { class: 'btn small', onclick: () => confirmEject(c) }, ico('eject')))));
    }
    if (S.cards.length && !S.backup_drive) sc.append(h('div', { class: 'card muted' }, t('noDriveHint')));
    // transfer mode
    const tr = S.transfer;
    if (tr && tr.link) {
      sc.append(h('div', { class: 'card' }, h('h3', null, t('transfer')),
        tr.active ? h('div', { class: 'big num' }, mbps(tr.mbps * 1e6) + ' MB/s ' + (tr.direction === 'to' ? t('toBox') : t('fromBox'))) : h('div', { class: 'muted' }, t('transferHint')),
        h('div', { class: 'small', style: 'margin-top:6px' }, h('span', { class: 'muted' }, t('address') + ': '), h('b', null, tr.share || tr.smb_url || tr.addr)),
        h('div', { class: 'small muted' }, tr.link_mbps + ' Mb/s')));
    }
    // drives
    const ds = [S.backup_drive, S.mirror_drive].filter(Boolean);
    if (ds.length) sc.append(h('div', { class: 'card' }, h('h3', null, t('drives')), ds.map(d => storageRow(d, d === S.backup_drive ? t('backup') : t('secondCopy')))));
    // mirror
    if (S.mirror_ready && S.backup_drive && !S.running) {
      const m = S.job && S.job.mirror;
      sc.append(h('div', { class: 'card row between' }, h('div', null, h('b', null, t('secondCopy')), m ? h('div', { class: 'small muted' }, m.state === 'ok' ? t('mirrorOk') : m.state === 'failed' ? (m.error || t('failedBackup')) : t('mirrorRunning')) : null),
        h('button', { class: 'btn', onclick: () => api('backup/mirror', {}).then(refresh).catch(fail) }, t('startMirror'))));
    }
    const lb = S.last_backup;
    sc.append(h('div', { class: 'card' }, h('h3', null, t('lastBackup')), lb ? h('div', null, h('div', { class: 'trunc' }, lb.folder), h('div', { class: 'small muted' }, fmtDate(lb.time) + ' · ' + lb.files + ' ' + t('files_') + ' · ' + (lb.complete ? t('complete') : t('incomplete')))) : h('div', { class: 'muted' }, t('never'))));
    sc.append(h('div', { class: 'small muted', style: 'text-align:center;padding:4px' }, t('copyOnly')));
  }
  return { status };
};
function resultCard(j) {
  const r = j.report, ok = j.state === 'done' && r && r.complete;
  const title = j.state === 'stopped' ? t('stopped') : ok ? t('finished') : t('failedBackup');
  return h('div', { class: 'card', style: 'border-color:' + (ok ? 'var(--good)' : 'var(--bad)') },
    h('div', { class: 'big', style: 'color:' + (ok ? 'var(--good)' : 'var(--bad)') }, ico(ok ? 'check' : 'warn'), ' ' + title),
    h('div', { class: 'trunc small muted' }, j.folder),
    r ? h('div', { style: 'margin-top:4px' }, ok ? t('verifiedAll') : '', (r.missing && r.missing.length) ? r.missing.length + ' ' + t('missingFiles') + '. ' : '', (r.errors && r.errors.length) ? r.errors.length + ' ' + t('errorsCount') + '. ' : '',
      h('div', { class: 'small muted' }, r.copied + ' ' + t('files_') + ' · ' + bytes(r.copied_bytes) + (r.already ? ' · ' + r.already + ' ' + t('alreadyDone') : ''))) : (j.error ? h('div', null, j.error) : null));
}
function storageRow(d, label) {
  const pct = d.total ? Math.round(d.used / d.total * 100) : 0;
  return h('div', { style: 'margin:6px 0' }, h('div', { class: 'row between small' }, h('span', { class: 'trunc' }, (label ? label + ' · ' : '') + d.name), h('span', { class: 'muted num' }, bytes(d.free) + ' ' + t('free') + ' ' + t('of') + ' ' + bytes(d.total))),
    h('div', { class: 'bar' + (pct > 92 ? ' bad' : ''), style: 'margin-top:3px' }, h('i', { style: 'width:' + pct + '%' })));
}
function confirmEject(c) { confirmDlg(t('ejectCard'), c.name, t('eject'), false, () => api('drives/eject', { id: c.id }).then(() => { toast(t('ejected')); refresh(); }).catch(fail)); }

// ---------- BACKUP wizard ----------
function startWizard(cardId) { tab = 'backup'; drawTabs(); const v = $('#view'); v.replaceChildren(); view = wizard(v, cardId); }
VIEWS.backup = function (root) {
  const cs = (S && S.cards) || [];
  if (S && S.running) { go('home'); return; }
  if (cs.length === 1) return wizard(root, cs[0].id);
  const sc = scroller(); root.append(sc);
  if (!cs.length) sc.append(h('div', { class: 'empty' }, h('b', null, ico('card', 2.4)), h('div', { class: 'big' }, t('noCard')), h('div', null, t('noCardHint'))));
  else { sc.append(h('h2', null, t('pickCard'))); sc.append(h('div', { class: 'card list' }, cs.map(c => h('div', { class: 'item tap', onclick: () => startWizard(c.id) }, h('div', { class: 'grow' }, h('b', null, c.name), h('div', { class: 'small muted' }, bytes(c.used))), '›')))); }
};
function wizard(root, cardId) {
  const card = (S.cards || []).find(c => c.id === cardId);
  if (!card) { go('home'); return {}; }
  const known = card.known && card.known.known ? card.known : null;
  const v = { card_id: cardId, client: known ? known.client : '', event: '', crew: known ? known.crew : '', card: known ? known.card : '' };
  const steps = known ? ['event'] : ['client', 'event', 'crew', 'card'];
  let i = 0, lists = { clients: [], events: [], crews: [] };
  const sc = scroller(); root.append(sc);
  async function load() { try { lists = (await api('projects?client=' + encodeURIComponent(v.client || ''))).lists; } catch (e) {} }
  async function draw() {
    sc.replaceChildren();
    if (i >= steps.length) return confirmStep();
    const st = steps[i];
    await load();
    const items = (st === 'client' ? lists.clients : st === 'event' ? lists.events : st === 'crew' ? lists.crews : []) || [];
    const titles = { client: t('pickClient'), event: t('pickEvent'), crew: t('pickCrew'), card: t('pickCardName') };
    sc.replaceChildren(...[
      h('div', { class: 'steps' }, steps.map((_, k) => h('i', { class: k <= i ? 'on' : '' }))),
      known ? h('div', { class: 'card small' }, h('b', null, t('knownCard')), h('div', { class: 'muted' }, [known.client, known.crew, known.card].filter(Boolean).join(' · '))) : null,
      h('div', { class: 'row between' }, h('h2', { style: 'margin:0' }, titles[st]), h('div', { class: 'muted small trunc' }, card.name))].filter(Boolean));
    const inp = h('input', { type: 'text', placeholder: t('newName'), autocomplete: 'off', value: st === 'event' && known ? '' : v[st] || '', id: 'nm' });
    const chips = h('div', { class: 'chips' });
    const pick = val => { v[st] = val; i++; draw(); };
    const useTyped = () => { const x = inp.value.trim(); if (x) pick(x); };
    for (const x of items.slice(0, 24)) chips.append(h('button', { class: 'chip' + (v[st] === x ? ' on' : ''), onclick: () => pick(x) }, x));
    if (st === 'card') {
      let sug = 'Card 1';
      if (v.client && v.event && v.crew) { try { const r = await api('projects?client=' + encodeURIComponent(v.client) + '&event=' + encodeURIComponent(v.event) + '&crew=' + encodeURIComponent(v.crew)); sug = r.next_card || sug; } catch (e) {} }
      if (!inp.value) inp.value = sug;
    }
    inp.addEventListener('keydown', e => { if (e.key === 'Enter') useTyped(); });
    sc.append(chips, h('label', { class: 'field' }, inp),
      h('div', { class: 'row end', style: 'justify-content:space-between' },
        h('button', { class: 'btn', onclick: () => { if (i === 0) go('home'); else { i--; draw(); } } }, t('back')),
        h('button', { class: 'btn primary', onclick: useTyped }, t('next'))));
  }
  async function confirmStep() {
    sc.replaceChildren();
    const box = h('div', { class: 'card' });
    const pvEl = h('div', { class: 'muted' }, t('counting'));
    box.append(h('h3', null, t('summary')), h('div', { class: 'big trunc' }, [v.client, v.event, v.crew, v.card].filter(Boolean).join(' / ')), h('div', { class: 'small muted' }, card.name), pvEl);
    const go_ = h('button', { class: 'btn primary', id: 'go' }, t('startBackup'));
    go_.onclick = async () => { go_.disabled = true; try { await api('backup/start', v); await refresh(); go('home'); } catch (e) { go_.disabled = false; fail(e); } };
    sc.append(box, h('div', { class: 'row', style: 'justify-content:space-between' }, h('button', { class: 'btn', onclick: () => { i = steps.length - 1; draw(); } }, t('back')), go_));
    for (let n = 0; n < 60; n++) {
      let p; try { p = await api('backup/preview?card=' + encodeURIComponent(cardId)); } catch (e) { break; }
      if (p.state === 'ready') { pvEl.replaceChildren(h('b', { class: 'big num' }, p.new + ' '), t('willCopy') + ' (' + bytes(p.new_bytes) + ')', h('div', { class: 'muted' }, p.already + ' ' + t('alreadyDone'))); break; }
      if (p.state === 'error') { pvEl.textContent = p.error; break; }
      await new Promise(r => setTimeout(r, 500));
      if (!document.body.contains(go_)) return;
    }
  }
  draw();
  return {};
}

// ---------- LOG ----------
VIEWS.log = function (root) {
  const sc = scroller(); root.append(sc);
  (async () => {
    try {
      const hist = (await api('history')).slice().reverse();
      const lines = await api('log');
      sc.append(h('h3', { class: 'muted' }, t('history')));
      if (!hist.length) sc.append(h('div', { class: 'card muted' }, t('noHistory')));
      else sc.append(h('div', { class: 'card list' }, hist.map(x => h('div', { class: 'item' }, h('div', { class: 'grow' }, h('div', { class: 'trunc' }, x.folder), h('div', { class: 'small muted' }, fmtDate(x.time) + ' · ' + x.new + ' / ' + x.files + ' ' + t('files_') + (x.mirror ? ' · ' + t('secondCopy') + ': ' + x.mirror : ''))),
        h('span', { class: 'pill ' + (x.complete ? 'good' : 'bad') }, ico(x.complete ? 'check' : 'warn'), ' ' + (x.complete ? t('complete') : t('incomplete')))))));
      sc.append(h('div', { class: 'row between' }, h('h3', { class: 'muted' }, t('systemLog')), h('button', { class: 'btn small', onclick: () => api('log', {}).then(() => go('log')) }, t('clear'))));
      sc.append(h('pre', { class: 'card small', style: 'white-space:pre-wrap;word-break:break-word;margin:0' }, (lines || []).join('\n')));
    } catch (e) { fail(e); }
  })();
};

// ---------- FILES ----------
const FS = { medium: null, path: '', sort: 'name', desc: false, find: '', select: false, sel: new Set() };
VIEWS.files = function (root) {
  const sc = scroller(); root.append(sc);
  const media = () => [S.backup_drive, S.mirror_drive, ...(S.cards || []), ...((S.drives || []).filter(d => d !== S.backup_drive))].filter(Boolean).filter((d, i, a) => a.findIndex(x => x.id === d.id) === i && d.mounted !== false);
  let entries = [], total = 0;
  async function load() {
    const ms = media();
    if (!ms.length) { sc.replaceChildren(h('div', { class: 'empty' }, h('b', null, ico('card', 2.4)), t('noDrive'))); return; }
    if (!FS.medium || !ms.find(m => m.id === FS.medium)) { FS.medium = ms[0].id; FS.path = ''; }
    let l;
    try { l = await api('files?medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(FS.path) + '&sort=' + FS.sort + '&desc=' + (FS.desc ? 1 : 0) + '&limit=400' + (FS.find ? '&find=' + encodeURIComponent(FS.find) : '')); }
    catch (e) { fail(e); FS.path = ''; if (e.message) l = { entries: [], total: 0 }; }
    entries = l.entries || []; total = l.total || 0; draw();
  }
  function crumbs() {
    const parts = FS.path ? FS.path.split('/') : [];
    const c = h('div', { class: 'crumbs' }, h('button', { onclick: () => { FS.path = ''; FS.sel.clear(); load(); } }, (media().find(m => m.id === FS.medium) || {}).name || '/'));
    let acc = '';
    parts.forEach(p => { acc = acc ? acc + '/' + p : p; const to = acc; c.append(h('span', null, '›'), h('button', { onclick: () => { FS.path = to; FS.sel.clear(); load(); } }, p)); });
    return c;
  }
  function draw() {
    const top = sc.scrollTop;
    sc.replaceChildren();
    const ms = media();
    if (ms.length > 1) sc.append(h('div', { class: 'subtabs' }, ms.map(m => h('button', { class: 'chip' + (m.id === FS.medium ? ' on' : ''), onclick: () => { FS.medium = m.id; FS.path = ''; FS.sel.clear(); load(); } }, m.name))));
    const search = h('input', { type: 'search', placeholder: t('search'), value: FS.find, style: 'max-width:140px;min-height:34px' });
    search.addEventListener('keydown', e => { if (e.key === 'Enter') { FS.find = search.value.trim(); load(); } });
    sc.append(h('div', { class: 'row', style: 'margin-bottom:8px' }, crumbs(), search,
      h('button', { class: 'btn small', onclick: sortDlg }, ico('sort')), h('button', { class: 'btn small' + (FS.select ? ' primary' : ''), onclick: () => { FS.select = !FS.select; FS.sel.clear(); draw(); } }, ico('select')),
      h('button', { class: 'btn small', title: t('info'), onclick: folderInfo }, ico('info'))));
    if (!entries.length) sc.append(h('div', { class: 'empty' }, h('b', null, ico('empty', 2.4)), t('noFiles')));
    const g = h('div', { class: 'files' });
    entries.forEach((en, idx) => g.append(tile(en, idx)));
    sc.append(g);
    if (total > entries.length) sc.append(h('div', { class: 'small muted', style: 'text-align:center;padding:8px' }, entries.length + ' / ' + total));
    if (FS.select) sc.append(actionBar());
    sc.scrollTop = top;
  }
  const rel = en => FS.path ? FS.path + '/' + en.name : en.name;
  function tile(en, idx) {
    const th = h('div', { class: 'th' }, ico(en.dir ? 'folder' : en.kind === 'video' ? 'video' : en.kind === 'audio' ? 'audio' : en.kind === 'image' || en.kind === 'raw' ? 'card' : 'file', 2.2));
    if (!en.dir && (en.kind === 'image' || en.kind === 'raw' || en.kind === 'video')) lazyThumb(th, rel(en));
    const f = h('div', { class: 'f' + (FS.sel.has(en.name) ? ' sel' : ''), 'data-kind': en.dir ? 'dir' : en.kind, onclick: () => {
      if (FS.select) { FS.sel.has(en.name) ? FS.sel.delete(en.name) : FS.sel.add(en.name); draw(); return; }
      if (en.dir) { FS.path = rel(en); FS.find = ''; load(); } else open(idx);
    } }, th, h('div', { class: 'nm trunc' }, en.name), en.new ? h('span', { class: 'tag' }, t('newTag')) : null, h('span', { class: 'ck' }, ico('check', 0.9)));
    return f;
  }
  const io = 'IntersectionObserver' in window ? new IntersectionObserver(es => es.forEach(e => { if (e.isIntersecting) { io.unobserve(e.target); e.target._go && e.target._go(); } }), { root: sc, rootMargin: '200px' }) : null;
  function lazyThumb(el, p) {
    el._go = async () => {
      const url = '/api/v1/thumb?medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(p) + '&edge=240';
      for (let n = 0; n < 8; n++) {
        const r = await fetch(url).catch(() => null);
        if (r && r.ok) { el.style.backgroundImage = 'url(' + URL.createObjectURL(await r.blob()) + ')'; el.replaceChildren(); return; }
        if (!r || r.status !== 503) return;
        await new Promise(x => setTimeout(x, 1500));
        if (!document.body.contains(el)) return;
      }
    };
    io ? io.observe(el) : el._go();
  }
  function sortDlg() {
    const s = sheet(t('sort'), h('div', { class: 'chips' }, [['name', t('name')], ['date', t('date')], ['size', t('size')]].map(([k, l]) => h('button', { class: 'chip' + (FS.sort === k ? ' on' : ''), onclick: () => { if (FS.sort === k) FS.desc = !FS.desc; else { FS.sort = k; FS.desc = k !== 'name'; } s.close(); load(); } }, l + (FS.sort === k ? (FS.desc ? ' ↓' : ' ↑') : '')))), c => [h('button', { class: 'btn', onclick: c }, t('close'))]);
  }
  async function folderInfo() {
    const body = h('div', { class: 'big num' }, '…');
    const s = sheet(t('info'), body, c => [h('button', { class: 'btn', onclick: c }, t('close'))]);
    try {
      let tk = await api('files/size?medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(FS.path));
      for (let n = 0; n < 80 && tk.state === 'running'; n++) { await new Promise(r => setTimeout(r, 500)); tk = await api('files/size?task=' + tk.id); }
      const r = tk.result;
      if (r) body.replaceChildren(h('div', { class: 'big num' }, bytes(r.bytes)), h('div', { class: 'muted' }, r.files + ' ' + t('filesCount') + ' · ' + r.folders + ' folders' + (r.partial ? ' +' : '')), h('div', { class: 'muted' }, bytes(r.free) + ' ' + t('free')));
      else body.textContent = tk.error || '';
    } catch (e) { body.textContent = e.message; }
  }
  function actionBar() {
    const n = FS.sel.size;
    const run = async (op, extra) => { try { const tk = await api('files/op', Object.assign({ op, medium: FS.medium, paths: [...FS.sel].map(x => FS.path ? FS.path + '/' + x : x) }, extra)); toast('…'); FS.sel.clear(); await waitTask(tk); await load(); } catch (e) { fail(e); } };
    return h('div', { class: 'actionbar' },
      h('button', { class: 'btn small', onclick: nameDlg.bind(null, t('newFolder'), '', v => api('files/op', { op: 'mkdir', medium: FS.medium, path: FS.path, name: v }).then(load).catch(fail)) }, ico('plus'), ' ' + t('newFolder')),
      h('button', { class: 'btn small', disabled: n !== 1, onclick: () => { const nm = [...FS.sel][0]; nameDlg(t('rename'), nm, v => api('files/op', { op: 'rename', medium: FS.medium, path: FS.path ? FS.path + '/' + nm : nm, name: v }).then(() => { FS.sel.clear(); load(); }).catch(fail)); } }, t('rename')),
      h('button', { class: 'btn small', disabled: !n, onclick: () => pickFolder(async (m, p) => run('copy', { dest_medium: m, dest_path: p })) }, t('copyTo')),
      h('button', { class: 'btn small danger', disabled: !n, onclick: () => confirmDlg(t('deleteQ'), t('deleteText') + ' (' + n + ')', t('delete_'), true, () => run('delete', {})) }, t('delete_')));
  }
  function nameDlg(title, val, cb) {
    const inp = h('input', { type: 'text', value: val, autocomplete: 'off' });
    const s = sheet(title, h('label', { class: 'field' }, inp), c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: () => { const x = inp.value.trim(); if (x) { c(); cb(x); } } }, t('ok'))], { center: true });
    setTimeout(() => inp.focus(), 50);
  }
  function pickFolder(cb) {
    let m = FS.medium, p = '';
    const body = h('div'), s = sheet(t('chooseFolder'), body, c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: () => { c(); cb(m, p); } }, t('copyHere'))]);
    async function ld() {
      let l; try { l = await api('files?medium=' + encodeURIComponent(m) + '&path=' + encodeURIComponent(p) + '&limit=300'); } catch (e) { fail(e); return; }
      body.replaceChildren(h('div', { class: 'subtabs' }, media().map(x => h('button', { class: 'chip' + (x.id === m ? ' on' : ''), onclick: () => { m = x.id; p = ''; ld(); } }, x.name))),
        h('div', { class: 'small muted' }, '/' + p),
        h('div', { class: 'list' }, p ? h('div', { class: 'item tap', onclick: () => { p = p.split('/').slice(0, -1).join('/'); ld(); } }, ico('up'), ' ..') : null,
          (l.entries || []).filter(x => x.dir).map(x => h('div', { class: 'item tap', onclick: () => { p = p ? p + '/' + x.name : x.name; ld(); } }, ico('folder'), ' ' + x.name))));
    }
    ld();
  }
  // viewer with swipe
  function open(idx) {
    const list = entries.map((e, i) => [e, i]).filter(([e]) => !e.dir && ['image', 'raw', 'video', 'audio'].includes(e.kind));
    let pos = list.findIndex(([, i]) => i === idx);
    if (pos < 0) { const en = entries[idx]; window.open('/api/v1/file?medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(rel(en)) + '&dl=1'); return; }
    const stage = h('div', { class: 'stage' });
    const title = h('div', { class: 'grow trunc' });
    const dl = h('a', { class: 'btn small', style: 'text-decoration:none' }, ico('download'));
    const ov = h('div', { class: 'full' }, h('div', { class: 'bar2' }, h('button', { class: 'btn small', onclick: () => ov.remove() }, ico('close')), title, dl), stage);
    const prev = h('button', { class: 'nav', style: 'left:0', onclick: () => step(-1) }, '‹'), next = h('button', { class: 'nav', style: 'right:0', onclick: () => step(1) }, '›');
    function step(d) { const np = pos + d; if (np >= 0 && np < list.length) { pos = np; show(); } }
    async function show() {
      const en = list[pos][0], p = rel(en), q = 'medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(p);
      title.textContent = en.name + ' · ' + bytes(en.size); dl.href = '/api/v1/file?' + q + '&dl=1'; dl.setAttribute('download', en.name);
      stage.replaceChildren(prev, next);
      prev.hidden = pos === 0; next.hidden = pos === list.length - 1;
      if (en.kind === 'video') stage.prepend(h('video', { src: '/api/v1/file?' + q, controls: true, autoplay: true }));
      else if (en.kind === 'audio') stage.prepend(h('audio', { src: '/api/v1/file?' + q, controls: true, autoplay: true }));
      else {
        const msg = h('div', { class: 'muted' }, '…'); stage.prepend(msg);
        const my = pos;
        for (let n = 0; n < 20 && my === pos; n++) {
          const r = await fetch('/api/v1/thumb?' + q + '&edge=1600').catch(() => null);
          if (r && r.ok) { msg.replaceWith(h('img', { src: URL.createObjectURL(await r.blob()) })); return; }
          if (!r || r.status !== 503) { msg.textContent = '–'; return; }
          await new Promise(x => setTimeout(x, 1500));
        }
      }
    }
    let sx = null;
    stage.addEventListener('pointerdown', e => { sx = e.clientX; });
    stage.addEventListener('pointerup', e => { if (sx != null && Math.abs(e.clientX - sx) > 60) step(e.clientX < sx ? 1 : -1); sx = null; });
    document.body.append(ov); show();
  }
  async function waitTask(tk) { for (let n = 0; n < 7200 && tk && tk.state === 'running'; n++) { await new Promise(r => setTimeout(r, 600)); try { tk = await api('tasks?id=' + tk.id); } catch (e) { return; } } if (tk && tk.state === 'failed') throw new Error(tk.error); }
  load();
  return { status: () => {} };
};

// ---------- SYSTEM ----------
const SYS = { part: 'status' };
VIEWS.system = function (root) {
  const sc = scroller(); root.append(sc);
  function draw() {
    sc.replaceChildren(h('div', { class: 'subtabs' }, [['status', 'status'], ['drives', 'drives'], ['settings', 'settings'], ['power', 'power']].map(([k, l]) => h('button', { class: 'chip' + (SYS.part === k ? ' on' : ''), 'data-part': k, onclick: () => { SYS.part = k; draw(); } }, t(l)))));
    const body = h('div'); sc.append(body);
    PARTS[SYS.part](body);
  }
  draw();
  return { status: () => { if (SYS.part === 'status' || SYS.part === 'drives') { const b = sc.lastChild; if (b && b.tagName === 'DIV' && !b.classList.contains('subtabs')) { const top = sc.scrollTop; b.replaceChildren(); PARTS[SYS.part](b); sc.scrollTop = top; } } } };
};
const kv = (k, v) => h('div', { class: 'row between', style: 'padding:4px 0' }, h('span', { class: 'muted' }, k), h('span', { class: 'num' }, v));
const PARTS = {
  status(b) {
    const bt = S.battery;
    b.append(h('div', { class: 'card' }, kv(t('version'), S.version), kv(t('host'), S.hostname), kv(t('uptime'), dur(S.uptime)), kv(t('temp'), S.temp != null ? Math.round(S.temp) + ' °C' : '–'),
      bt && bt.present ? kv(t('battery'), bt.percent + '% · ' + bt.volts.toFixed(2) + ' V · ' + bt.watts.toFixed(1) + ' W' + (bt.state === 'charging' ? ' · ' + t('charging') : '')) : null,
      S.clock.suspect ? h('div', { class: 'small', style: 'color:var(--warn)' }, t('dateTimeSuspect')) : null));
  },
  drives(b) {
    const all = [...(S.backup_drive ? [S.backup_drive] : []), ...(S.mirror_drive ? [S.mirror_drive] : []), ...S.drives.filter(d => d !== S.backup_drive && d !== S.mirror_drive), ...S.cards];
    const seen = new Set();
    for (const d of all) { if (seen.has(d.id)) continue; seen.add(d.id);
      b.append(h('div', { class: 'card' }, storageRow(d, d.kind), h('div', { class: 'row between' }, h('span', { class: 'small muted' }, d.fstype + (d.read_only ? ' · ro' : '')), h('button', { class: 'btn small', 'data-act': 'manage', onclick: () => manageDrive(d) }, t('manage')), h('button', { class: 'btn small', onclick: () => confirmDlg(t('eject'), d.name, t('eject'), false, () => api('drives/eject', { id: d.id }).then(() => { toast(t('ejected')); refresh(); }).catch(fail)) }, ico('eject'), ' ' + t('eject'))))); }
    if (!seen.size) b.append(h('div', { class: 'empty' }, t('noDrive')));
  },
  async settings(b) {
    // Laid out like the old box's Settings page: a row of buttons (each opens its own window), then
    // brightness with - and +, then one row of choices per power setting.
    try { CFG = await api('settings'); } catch (e) { return fail(e); }
    const set = async (k, v) => { try { CFG = await api('settings', { [k]: v }); if (k === 'language') { lang = v; layer.replaceChildren(); drawTabs(); go('system'); } else if (k === 'clock_24h') $('#clock').textContent = clockText(); } catch (e) { fail(e); } };
    const sel = (key, opts, num) => { const s = h('select', { onchange: () => set(key, num ? +s.value : s.value) }, opts.map(([v, l]) => h('option', { value: v, selected: String(CFG[key]) === String(v) }, l))); return s; };
    const sw = key => { const e = h('div', { class: 'sw' + (CFG[key] ? ' on' : ''), role: 'switch', onclick: () => set(key, !CFG[key]).then(() => e.classList.toggle('on', !!CFG[key])) }); return e; };
    const row = (label, ctl) => h('div', { class: 'row between', style: 'padding:6px 0;gap:12px' }, h('span', null, label), h('div', { style: 'min-width:150px;display:flex;justify-content:flex-end' }, ctl));
    const window_ = (title, build) => { const body = h('div', { class: 'col' }); build(body); sheet(title, body, c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true }); };
    const chips = (label, key, opts, num) => {
      const box = h('div', { class: 'chips' });
      const draw = () => box.replaceChildren(...opts.map(([v, l]) => h('button', { class: 'chip' + (String(CFG[key]) === String(v) ? ' on' : ''), 'data-key': key, 'data-val': v, onclick: async () => { await set(key, num ? +v : v); draw(); } }, l)));
      draw();
      return h('div', { class: 'setrow' }, h('div', { class: 'setlabel' }, label), box);
    };
    const mins = [[0, t('never_')], [1, '1 ' + t('min')], [2, '2 ' + t('min')], [5, '5 ' + t('min')], [10, '10 ' + t('min')]];
    const act = [['stay', t('stay')], ['sleep', t('sleep')], ['off', t('off')]];
    const dr = () => [['', t('auto')], ...[...S.drives].filter(d => d.kind !== 'card').map(d => [d.id, d.name])];
    const zones = ['UTC', 'Europe/London', 'Europe/Berlin', 'Europe/Paris', 'Europe/Madrid', 'Europe/Athens', 'Asia/Kolkata', 'Asia/Dubai', 'Asia/Tokyo', 'Australia/Sydney', 'America/New_York', 'America/Chicago', 'America/Denver', 'America/Los_Angeles'];
    if (CFG.timezone && !zones.includes(CFG.timezone)) zones.unshift(CFG.timezone);
    const btn = (name, icon, label, fn) => h('button', { class: 'btn', 'data-open': name, onclick: fn }, ico(icon, 1.2), h('span', null, label));
    const buttons = [
      btn('wifi', 'wifi', t('wifi'), () => window_(t('wifi'), bx => wifiCard(bx, set, row, sw))),
      btn('mirror', 'copy', t('secondCopy'), () => window_(t('secondCopy'), bx => {
        bx.append(row(t('mirrorDrive'), sel('mirror_drive', [['', t('none')], ...dr().slice(1)])), row(t('mirrorAuto'), sw('mirror_auto')));
        if (S.mirror_ready && S.backup_drive && !S.running) bx.append(h('button', { class: 'btn', onclick: () => api('backup/mirror', {}).then(refresh).catch(fail) }, t('startMirror')));
      })),
      btn('clock', 'clock', t('clock'), () => window_(t('clock'), bx => bx.append(row(t('timezone'), sel('timezone', zones.map(z => [z, z]))), row(t('clock24'), sw('clock_24h')), h('div', { class: 'row end' }, h('button', { class: 'btn', onclick: clockDlg }, t('setClock')))))),
      btn('update', 'restart', t('update'), () => window_(t('update'), bx => {
        bx.append(row(t('updAutoCheck'), sw('update_auto_check')), row(t('updAutoInstall'), sw('update_auto_install')), row(t('updAutoRestart'), sw('update_auto_restart')), row(t('updChannel'), sel('update_channel', [['stable', 'Stable'], ['beta', 'Beta']])), h('div', { class: 'small muted' }, t('updAutoHint')));
        const up = h('div'); bx.append(up); updateCard(up);
      })),
      btn('language', 'globe', t('language'), () => window_(t('language'), bx => bx.append(row(t('language'), sel('language', [['en', 'English'], ['de', 'Deutsch'], ['es', 'Español'], ['fr', 'Français']]))))),
      btn('backup', 'drive', t('backup'), () => window_(t('backup'), bx => bx.append(row(t('backupDrive'), sel('backup_drive', dr())), row(t('deepVerify'), sw('deep_verify'))))),
      btn('ftp', 'folder', t('ftp'), () => window_(t('ftp'), bx => {
        const ftpLine = h('div', { class: 'small muted' }), ftpErr = h('div', { class: 'small err' });
        const ftpShow = f => { f = f || {}; ftpLine.dataset.ftp = f.running ? 'on' : 'off'; ftpLine.textContent = f.running ? t('ftpRunning').replace('{p}', f.port) : t('ftpHint'); ftpErr.textContent = f.error || ''; };
        ftpShow(S.ftp);
        const ftpSw = h('div', { class: 'sw' + (CFG.ftp_enabled ? ' on' : ''), role: 'switch', 'data-sw': 'ftp', onclick: () => set('ftp_enabled', !CFG.ftp_enabled).then(async () => { ftpSw.classList.toggle('on', !!CFG.ftp_enabled); await new Promise(r => setTimeout(r, 200)); try { ftpShow((await api('status')).ftp); } catch (e) { } }) });
        bx.append(row(t('ftpOn'), ftpSw), ftpErr, ftpLine);
      })),
    ];
    if (KIOSK) buttons.push(h('button', { class: 'btn', id: 'showpw', 'data-open': 'access', onclick: credDlg }, ico('lock', 1.2), h('span', null, t('access'))));
    const br = h('input', { type: 'range', min: 5, max: 100, step: 5, value: CFG.brightness, 'aria-label': t('brightness') });
    const brv = h('b', { class: 'num' }, CFG.brightness + '%');
    const setBr = v => { v = Math.max(5, Math.min(100, v)); br.value = v; brv.textContent = v + '%'; clearTimeout(setBr.t); setBr.t = setTimeout(() => set('brightness', v), 120); };
    br.addEventListener('input', () => setBr(+br.value));
    b.append(h('div', { class: 'card setpage' }, h('h3', null, t('settings')),
      h('div', { class: 'btn-row' }, buttons),
      h('div', { class: 'brightness' }, h('span', { class: 'setlabel' }, ico('sun', 1.2), ' ', t('brightness')),
        h('button', { class: 'btn icon', 'aria-label': '-', onclick: () => setBr(+br.value - 10) }, '−'), br,
        h('button', { class: 'btn icon', 'aria-label': '+', onclick: () => setBr(+br.value + 10) }, '+'), brv),
      chips(t('screenOff'), 'screen_off_min', mins, true),
      chips(t('afterBackup'), 'after_backup', act),
      chips(t('idleOff'), 'idle_off_min', [[0, t('never_')], [30, '30 ' + t('min')], [60, '1 ' + t('hour')], [120, '2 ' + t('hour')]], true),
      chips(t('afterTransfer'), 'after_transfer', act),
      row(t('lightSleep'), sw('light_sleep'))));
  },
  power(b) {
    b.append(h('div', { class: 'card' }, h('div', { class: 'row', style: 'gap:10px' },
      h('button', { class: 'btn danger grow', id: 'poweroff', onclick: () => confirmDlg(t('powerOffQ'), '', t('powerOff'), true, () => api('power', { action: 'off' }).then(() => { }).catch(fail)) }, ico('power'), ' ' + t('powerOff')),
      h('button', { class: 'btn grow', onclick: () => confirmDlg(t('restartQ'), '', t('restart'), false, () => api('power', { action: 'reboot' }).then(() => showBig(t('restarting'))).catch(fail)) }, ico('restart'), ' ' + t('restart')))));
  }
};
function clockDlg() {
  const d = new Date(); const pad = n => String(n).padStart(2, '0');
  const inp = h('input', { type: 'text', value: d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes()) });
  sheet(t('setClock'), h('label', { class: 'field' }, h('span', null, 'YYYY-MM-DD HH:MM'), inp), c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: async () => {
    const m = inp.value.match(/^(\d{4})-(\d\d)-(\d\d)[ T](\d\d):(\d\d)$/); if (!m) return toast('Format', true);
    const off = S.clock.offset; const u = Date.UTC(+m[1], m[2] - 1, +m[3], +m[4], +m[5]) / 1000 - off;
    try { await api('clock', { unix: u }); c(); refresh(); } catch (e) { fail(e); } } }, t('ok'))], { center: true });
}
async function credDlg() {
  try {
    const c = await api('credentials');
    sheet(t('loginTitle'), h('div', null,
      h('div', { class: 'muted small' }, t('password')), h('div', { class: 'pw' }, c.password),
      h('div', { class: 'muted small', style: 'margin-top:8px' }, t('transfer') + ' · ' + t('user')), h('div', { class: 'pw' }, c.smb_user),
      h('div', { class: 'muted small', style: 'margin-top:8px' }, t('transfer') + ' · ' + t('password')), h('div', { class: 'pw' }, c.smb_password),
      c.hotspot_ssid ? h('div', { class: 'muted small', style: 'margin-top:8px' }, 'Wi-Fi: ' + c.hotspot_ssid + ' / ' + c.hotspot_psk) : null), c2 => [h('button', { class: 'btn', onclick: c2 }, t('close'))]);
  } catch (e) { fail(e); }
}
async function wifiCard(box, set, row, sw) {
  box.append(h('div', { class: 'card' }, h('h3', null, t('wifi')), h('div', { class: 'muted' }, '…')));
  let w; try { w = await api('wifi'); } catch (e) { box.replaceChildren(); return; }
  const card = h('div', { class: 'card' }, h('h3', null, t('wifi')));
  if (!w.available) { card.append(h('div', { class: 'muted' }, t('noWifi'))); box.replaceChildren(card); return; }
  if (w.hotspot) card.append(h('div', { class: 'pill good' }, t('hotspotOn')));
  if (w.connected) card.append(h('div', { style: 'margin:6px 0' }, h('b', null, w.connected), h('span', { class: 'muted' }, ' · ' + (w.ip || ''))));
  card.append(row(t('hotspot'), sw('hotspot_fallback')));
  card.append(h('div', { class: 'list' }, (w.networks || []).map(n => h('div', { class: 'item' }, h('div', { class: 'grow' }, h('div', { class: 'trunc' }, n.ssid), h('div', { class: 'small muted' }, (n.connected ? t('connected') : n.saved ? t('saved') : '') + (n.signal ? ' ' + n.signal + ' dBm' : '') + (n.secure ? ' (secured)' : ''))),
    n.connected ? null : h('button', { class: 'btn small', onclick: () => joinDlg(n) }, t('connect')),
    n.saved ? h('button', { class: 'btn small', onclick: () => { const s = (w.saved || []).find(x => x.ssid === n.ssid); if (s) api('wifi/forget', { id: s.id }).then(() => go('system')).catch(fail); } }, t('forget')) : null))));
  card.append(h('div', { class: 'row end' }, h('button', { class: 'btn small', onclick: async () => { box.replaceChildren(); box.append(h('div', { class: 'card muted' }, '…')); const r = await api('wifi?scan=1').catch(() => null); box.replaceChildren(); wifiCard(box, set, row, sw); } }, t('scan'))));
  box.replaceChildren(card);
}
function joinDlg(n) {
  const inp = h('input', { type: 'password', placeholder: t('wifiPw'), autocomplete: 'off' });
  const s = sheet(n.ssid, n.secure && !n.saved ? h('label', { class: 'field' }, inp) : null, c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: async () => { try { await api('wifi/connect', { ssid: n.ssid, psk: inp.value }); c(); toast(t('connected')); } catch (e) { fail(e); } } }, t('connect'))], { center: true });
}
// ---------- drive maintenance: rename, check, repair, format ----------
async function driveTask(action, d, extra, busyText) {
  const wait = sheet(busyText, h('div', { class: 'muted' }, d.name), null, { center: true, sticky: true });
  try {
    const r = await api('drives/action', Object.assign({ id: d.id, action }, extra));
    let tk = { state: 'running' };
    for (let n = 0; n < 7200 && tk.state === 'running'; n++) { await new Promise(x => setTimeout(x, 600)); tk = await api('tasks?id=' + r.task); }
    wait.close();
    if (tk.state === 'failed') return fail(new Error(tk.error));
    const res = tk.result;
    if (res && typeof res === 'object' && 'ok' in res) {
      const msg = res.ok ? (res.repaired ? t('driveRepaired') : t('driveClean')) : t('driveErrors');
      sheet(t('check'), h('div', null, h('div', { class: res.ok ? '' : 'err' }, msg), h('pre', { class: 'small muted out' }, res.output || '')), c => [h('button', { class: 'btn primary', onclick: c }, t('ok'))], { center: true });
    } else toast(t('done'));
    refresh();
  } catch (e) { wait.close(); fail(e); }
}
function manageDrive(d) {
  const name = h('input', { type: 'text', value: d.name, maxlength: 32, 'data-field': 'drivename', placeholder: t('driveName') });
  const fs = h('select', { 'data-field': 'fstype' }, ['exfat', 'ext4', 'vfat'].map(f => h('option', { value: f }, f === 'vfat' ? 'FAT32' : f)));
  const sh = sheet(d.name, h('div', { class: 'col' },
    h('div', { class: 'small muted' }, d.fstype + (d.total ? ' · ' + bytes(d.total) : '')),
    h('div', { class: 'row' }, h('label', { class: 'field grow' }, name),
    h('button', { class: 'btn', 'data-act': 'rename', onclick: () => { sh.close(); driveTask('rename', d, { label: name.value }, t('renaming')); } }, t('rename'))),
    h('div', { class: 'row' },
      h('button', { class: 'btn', 'data-act': 'check', onclick: () => { sh.close(); driveTask('check', d, {}, t('checking')); } }, t('check')),
      h('button', { class: 'btn', 'data-act': 'repair', onclick: () => { sh.close(); confirmDlg(t('repair'), t('repairWarn'), t('repair'), false, () => driveTask('repair', d, {}, t('repairing'))); } }, t('repair'))),
    h('hr'),
    h('label', { class: 'field' }, h('span', { class: 'small muted' }, t('newFs')), fs),
    h('button', { class: 'btn danger', 'data-act': 'format', onclick: () => { sh.close(); confirmDlg(t('format') + ' ' + d.name + '?', t('formatWarn'), t('formatNow'), true, () => driveTask('format', d, { label: name.value, fstype: fs.value }, t('formatting'))); } }, t('format'))),
    c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true });
}
async function installUpdate() {
  try {
    let tk = await api('update/install', {});
    toast(t('install') + '…');
    for (let n = 0; n < 3600 && tk.state === 'running'; n++) { await new Promise(r => setTimeout(r, 1000)); tk = await api('tasks?id=' + tk.id); }
    if (tk.state === 'failed') return fail(new Error(tk.error));
    confirmDlg(t('restartQ'), t('update'), t('restart'), false, () => api('power', { action: 'reboot' }).then(() => showBig(t('restarting'))).catch(fail));
  } catch (e) { fail(e); }
}
async function updateCard(box) {
  const card = h('div', { class: 'card' }, h('h3', null, t('update')), h('div', { class: 'row between' }, h('span', null, t('installed')), h('b', null, S.version)));
  const out = h('div'); card.append(out, h('div', { class: 'row end', style: 'margin-top:8px' }, h('button', { class: 'btn small', id: 'chk', onclick: check }, t('checkUpdate'))));
  box.append(card);
  async function check() {
    out.replaceChildren(h('div', { class: 'muted' }, '…'));
    try {
      const u = await api('update');
      out.replaceChildren(h('div', null,
        u.error ? h('div', { class: 'small muted' }, u.error) : u.available ? h('div', { class: 'row between' }, h('b', { style: 'color:var(--accent)' }, t('updAvail') + ': ' + u.latest), h('button', { class: 'btn small primary', onclick: () => confirmDlg(t('install'), u.latest, t('install'), false, () => installUpdate()) }, t('install'))) : h('div', { class: 'muted' }, t('upToDate')),
        h('h3', { style: 'margin-top:10px' }, t('whatsNew')),
        (u.whats_new || []).map(e => h('div', { style: 'margin-bottom:8px' }, h('b', null, e.version + ' · ' + e.title), h('div', { class: 'small muted', style: 'white-space:pre-wrap' }, e.text)))));
    } catch (e) { out.replaceChildren(h('div', { class: 'small muted' }, e.message)); }
  }
}

// ---------- start ----------
async function boot() {
  try { CFG = await api('settings'); lang = CFG.language || 'en'; document.documentElement.lang = lang; } catch (e) {}
  drawTabs();
  await refresh();
  go('home');
  connectWS();
  poll();
  // tell the daemon about touches on the box's own screen (idle timers)
  if (KIOSK) { let last = 0; document.addEventListener('pointerdown', () => { const n = Date.now(); if (n - last > 4000) { last = n; fetch('/api/v1/screen/touch', { method: 'POST', body: '{}' }).catch(() => { }); } }, true); }
  window.__bbx = { go, get S() { return S; } };
}
boot();
})();
