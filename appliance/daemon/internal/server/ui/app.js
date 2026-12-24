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
  star: '<path d="M12 3l2.7 5.8 6.3.8-4.6 4.3 1.2 6.2L12 17l-5.6 3.1 1.2-6.2L3 9.6l6.3-.8z"/>',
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
  const el = h('div', { class: 'toast' + (bad ? ' bad' : '') }, ico(bad ? 'warn' : 'check', 1.2), h('span', null, msg));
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
  sheet(title, text ? h('div', { class: 'lead' }, text) : null, close => [
    h('button', { class: 'btn', onclick: close }, t('cancel')),
    h('button', { class: 'btn ' + (danger ? 'danger solid' : 'primary'), onclick: () => { close(); onOk(); } }, okLabel)], { center: true });
}

// One line that needs attention or says that all is well: colour, icon and words together, never colour alone.
const note = (kind, text, btn) => h('div', { class: 'note ' + kind }, ico(kind === 'good' ? 'check' : kind === 'info' ? 'info' : 'warn', 1.3), h('div', { class: 'grow' }, text), btn || null);
const badge = (kind, text) => h('span', { class: 'badge ' + kind }, text);
const FSNAMES = { exfat: 'exFAT', vfat: 'FAT32', ntfs: 'NTFS', ntfs3: 'NTFS', hfsplus: 'Mac OS Extended' };
const fsName = f => FSNAMES[f] || f || '';
const KIND_KEYS = { backup: 'backupDrive', card: 'memCard', drive: 'extDrive' };
const kindName = d => S.mirror_drive && d.id === S.mirror_drive.id ? t('secondCopy') : t(KIND_KEYS[d.kind] || 'extDrive');
const folderName = f => (f || '').split('/').join(' › ');

// ---------- on-screen keyboard (only on the box's own screen) ----------
const osk = $('#osk');
let oskTarget = null, oskShift = false, oskSym = false;
const ROWS = ['1234567890', 'qwertyuiop', 'asdfghjkl', 'zxcvbnm'];
const SYMS = ['1234567890', '-_./:;()@&', '!?,\'"#%+=*', '[]{}<>~^$|'];
let oskHide = false;
function oskKeyEl(label, fn, cls, pop) { return h('button', { class: cls || '', 'data-pop': pop || null, onmousedown: ev => { ev.preventDefault(); keyPop(ev.currentTarget); }, onclick: fn }, label); }
function oskDraw() {
  // the line on top shows what has been typed, also when the field itself is hidden behind something
  osk.replaceChildren(h('div', { class: 'typed' }, h('span', { class: 'lbl' }), h('span', { class: 'txt' }), oskTarget && oskTarget.type === 'password' ? oskKeyEl(oskHide ? t('show') : t('hide'), () => { oskHide = !oskHide; oskDraw(); }, 'eye') : null));
  const rows = oskSym ? SYMS : ROWS, up = oskShift && !oskSym;
  rows.forEach((r, i) => {
    const row = h('div', { class: 'kr' });
    if (i === 3) row.append(oskKeyEl('⇧', () => { oskShift = !oskShift; oskDraw(); }, oskShift ? 'on' : ''));
    for (const c of r) { const x = up ? c.toUpperCase() : c; row.append(oskKeyEl(x, () => oskType(x), '', x)); }
    if (i === 3) row.append(oskKeyEl('⌫', () => oskKey('back'), 'del'));
    osk.append(row);
  });
  osk.append(h('div', { class: 'kr' },
    oskKeyEl(oskSym ? 'abc' : '123', () => { oskSym = !oskSym; oskDraw(); }, 'fn'),
    oskKeyEl(' ', () => oskType(' '), 'w'),
    oskKeyEl(t('done'), () => oskKey('enter'), 'act')));
  oskShow();
}
function oskShow() {
  if (!oskTarget || !osk.firstChild) return;
  const el = oskTarget, box = osk.querySelector('.txt'), at = el.selectionStart ?? el.value.length, v = el.type === 'password' && oskHide ? '•'.repeat(el.value.length) : el.value;
  const lb = el.closest('.field') && el.closest('.field').querySelector('span');
  osk.querySelector('.lbl').textContent = el.value ? '' : (el.placeholder || (lb && lb.textContent) || '');
  box.replaceChildren(v.slice(0, at), h('i', { class: 'caret' }), v.slice(at));
  if (at === v.length) box.scrollLeft = box.scrollWidth;
}
// The pressed key lights up and its letter jumps out above the finger.
function keyPop(b) {
  if (!b) return;
  b.classList.add('press'); setTimeout(() => b.classList.remove('press'), 140);
  if (!b.dataset.pop) return;
  const q = b.getBoundingClientRect(), p = h('div', { class: 'keypop' }, b.dataset.pop);
  p.style.left = (q.left + q.width / 2) + 'px'; p.style.top = q.top + 'px';
  document.body.append(p); setTimeout(() => p.remove(), 220);
}
function oskType(c) { if (!oskTarget) return; const el = oskTarget, s = el.selectionStart ?? el.value.length, e = el.selectionEnd ?? s; el.setRangeText(c, s, e, 'end'); el.dispatchEvent(new Event('input', { bubbles: true })); const names = el.id === 'nm', cap = names && c === ' '; if (oskShift !== cap && !(c === ' ' && !names && !oskShift)) { oskShift = cap; oskDraw(); } else oskShow(); }
function oskKey(k) {
  if (!oskTarget) return;
  if (k === 'back') { const el = oskTarget, s = el.selectionStart, e = el.selectionEnd; if (s !== e) el.setRangeText('', s, e, 'end'); else if (s > 0) el.setRangeText('', s - 1, s, 'end'); el.dispatchEvent(new Event('input', { bubbles: true })); oskShow(); }
  else { oskTarget.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); oskTarget.blur(); }
}
if (KIOSK) {
  document.addEventListener('focusin', e => {
    if (e.target.matches('input[type=text],input[type=password],input[type=search]')) {
      oskTarget = e.target; oskSym = false; oskHide = false; oskShift = e.target.id === 'nm' && !e.target.value; oskDraw(); osk.hidden = false; document.body.classList.add('osk'); document.documentElement.style.setProperty('--osk', osk.offsetHeight + 'px');
      setTimeout(() => e.target.scrollIntoView({ block: 'center' }), 50);
    }
  });
  document.addEventListener('focusout', () => setTimeout(() => {
    if (!document.activeElement || !document.activeElement.matches('input')) { osk.hidden = true; oskTarget = null; document.body.classList.remove('osk'); document.documentElement.style.setProperty('--osk', '0px'); }
  }, 80));
}

// ---------- the finger on the box's own screen ----------
// The box's browser turns a touch into a click or a scroll with fixed limits (a press over 0.2 s that moves a pixel is a
// scroll, no glide, no pressed look). So on the box the page handles the finger itself: a press shows at once, a tap may
// wobble and last, a drag scrolls from anywhere and glides on.
const PRESS = '.pill.tap,button,a,.item.tap,.f,.sw,select';
const TAP_SLOP = 12;
function pickSheet(sel) {
  const s = sheet(sel.dataset.title || '', h('div', { class: 'list' }, [...sel.options].map(o => h('div', { class: 'item tap' + (o.selected ? ' cur' : ''), onclick: () => { s.close(); if (sel.value !== o.value) { sel.value = o.value; sel.dispatchEvent(new Event('change', { bubbles: true })); } } }, h('span', { class: 'grow' }, o.textContent), o.selected ? ico('check', 1.3) : null))), c => [h('button', { class: 'btn', onclick: c }, t('cancel'))], { center: true });
}
function setRange(el, x) {
  const q = el.getBoundingClientRect(), lo = +el.min, hi = +el.max, st = +el.step || 1, k = Math.max(0, Math.min(1, (x - q.left - 10) / (q.width - 20)));
  const v = String(Math.round((lo + k * (hi - lo)) / st) * st);
  if (el.value !== v) { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); }
}
function tapOn(el, x, y) {
  const act = document.activeElement, field = el.closest('input,textarea') || (el.closest('label') && el.closest('label').querySelector('input'));
  if (field && field.type !== 'range') { if (field !== act) { field.focus(); if (field.setSelectionRange) try { field.setSelectionRange(field.value.length, field.value.length); } catch (x) {} oskShow(); } return; }
  if (act && act.matches('input,textarea') && !osk.contains(el)) act.blur();
  const sel = el.closest('select');
  if (sel) { pickSheet(sel); return; }
  el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, view: window, clientX: x, clientY: y }));
}
function finger() {
  let F = null, glide = 0, gv = 0;
  const canScroll = (el, y) => { for (; el && el !== document.documentElement; el = el.parentElement) { const o = getComputedStyle(el); if (y ? el.scrollHeight > el.clientHeight + 1 && /auto|scroll/.test(o.overflowY) : el.scrollWidth > el.clientWidth + 1 && /auto|scroll/.test(o.overflowX)) return el; } return null; };
  const unpress = f => { clearTimeout(f.pt); if (f.press) { const p = f.press; setTimeout(() => p.classList.remove('press'), 110); } };
  const end = f => { for (const k in f.on) f.el.removeEventListener(k, f.on[k]); clearInterval(f.rep); if (F === f) F = null; };
  const mine = (e, id) => [...e.changedTouches].find(x => x.identifier === id);
  function key(e, c, b) { // a key works at once when touched, also with two thumbs; ⌫ repeats while it is held
    keyPop(b); const f = { el: e.target, on: {} };
    f.on.touchend = f.on.touchcancel = ev => { if (mine(ev, c.identifier)) end(f); };
    for (const k in f.on) f.el.addEventListener(k, f.on[k]);
    if (b.classList.contains('del')) { let n = 0; f.rep = setInterval(() => { if (++n > 4) oskKey('back'); }, 90); }
    b.click();
  }
  document.addEventListener('touchstart', e => {
    if (e.target.closest('video,audio')) return;
    e.preventDefault(); touched();
    if (e.target.closest('.wake')) { wakeUp(); return; }
    let other = null;
    for (const c of e.changedTouches) { const b = c.target.closest && c.target.closest('#osk button'); if (b) key(e, c, b); else other = other || c; }
    if (!other || osk.contains(other.target)) return;
    if (F) { unpress(F); end(F); return; } // a second finger: neither a tap nor a drag
    const wasGliding = glide !== 0 && Math.abs(gv) > 0.35; // a touch on a fast page only stops it cancelAnimationFrame(glide); glide = 0;
    const el = other.target, f = F = { el, id: other.identifier, x: other.clientX, y: other.clientY, lx: other.clientX, ly: other.clientY, lt: e.timeStamp, v: 0, mode: wasGliding ? 'stop' : '', on: {}, press: null };
    f.text = (el.closest(PRESS) || el).textContent;
    f.range = el.closest('input[type=range]');
    if (f.range) setRange(f.range, f.x);
    else if (!wasGliding) { const p = el.closest(PRESS); if (p && !p.disabled) f.pt = setTimeout(() => { f.press = p; p.classList.add('press'); }, 40); }
    f.on.touchmove = ev => {
      const c = mine(ev, f.id); if (!c) return; ev.preventDefault();
      if (f.range) { setRange(f.range, c.clientX); return; }
      const dx = c.clientX - f.x, dy = c.clientY - f.y;
      if (f.mode !== 'x' && f.mode !== 'y' && Math.max(Math.abs(dx), Math.abs(dy)) > TAP_SLOP) {
        f.mode = Math.abs(dy) >= Math.abs(dx) ? 'y' : 'x'; f.box = canScroll(f.el, f.mode === 'y'); unpress(f); f.lx = c.clientX; f.ly = c.clientY; f.lt = ev.timeStamp;
        f.pos = f.box ? (f.mode === 'y' ? f.box.scrollTop : f.box.scrollLeft) : 0; f.fx = c.clientX; f.fy = c.clientY; return;
      }
      if (f.mode !== 'x' && f.mode !== 'y') return;
      const y = f.mode === 'y', now = y ? c.clientY : c.clientX, d = (y ? f.ly : f.lx) - now, dt = Math.max(1, ev.timeStamp - f.lt);
      f.v = 0.6 * f.v + 0.4 * d / dt; f.lx = c.clientX; f.ly = c.clientY; f.lt = ev.timeStamp;
      f.to = f.pos + (y ? f.fy : f.fx) - now;
      if (f.box && !f.raf) f.raf = requestAnimationFrame(() => { f.raf = 0; if (y) f.box.scrollTop = f.to; else f.box.scrollLeft = f.to; });
    };
    f.on.touchend = ev => {
      const c = mine(ev, f.id); if (!c) return; ev.preventDefault(); end(f);
      if (f.range) return;
      if (f.mode === 'stop') return;
      if (!f.mode) {
        if (!f.press) { clearTimeout(f.pt); const p = f.el.closest(PRESS); if (p && !p.disabled) { p.classList.add('press'); f.press = p; } }
        unpress(f);
        // the page may have been redrawn below the finger: then the same thing must still be there
        let el = f.el; if (!el.isConnected) { el = document.elementFromPoint(f.x, f.y); if (!el || (el.closest(PRESS) || el).textContent !== f.text) return; }
        tapOn(el, f.x, f.y); return;
      }
      if (f.mode === 'x' && !f.box && Math.abs(c.clientX - f.x) > 50) f.el.dispatchEvent(new CustomEvent('bbxswipe', { bubbles: true, detail: c.clientX < f.x ? 1 : -1 }));
      if (!f.box || ev.timeStamp - f.lt > 80) return;
      let v = Math.max(-3.5, Math.min(3.5, f.v)), last = performance.now(), pos = f.to != null ? f.to : f.pos;
      const y = f.mode === 'y', step = now => {
        const dt = Math.min(50, now - last); last = now; pos += v * dt; v *= Math.pow(0.9965, dt); gv = v;
        const max = y ? f.box.scrollHeight - f.box.clientHeight : f.box.scrollWidth - f.box.clientWidth, p = Math.max(0, Math.min(max, pos));
        if (y) f.box.scrollTop = p; else f.box.scrollLeft = p;
        glide = Math.abs(v) < 0.03 || p !== pos || !f.box.isConnected ? 0 : requestAnimationFrame(step);
      };
      gv = v; if (Math.abs(v) > 0.08) glide = requestAnimationFrame(step);
    };
    f.on.touchcancel = () => { unpress(f); end(f); };
    for (const k in f.on) el.addEventListener(k, f.on[k], { passive: false });
  }, { passive: false, capture: true });
  // the same list for a mouse: the browser's own drop-down does not work well on the small screen
  document.addEventListener('mousedown', e => { const s = e.target.closest && e.target.closest('select'); if (s) { e.preventDefault(); pickSheet(s); } });
}
// tell the daemon about touches on the box's own screen (idle timers)
let lastTouch = 0;
function touched() { const n = Date.now(); if (n - lastTouch > 4000) { lastTouch = n; fetch('/api/v1/screen/touch', { method: 'POST', body: '{}' }).catch(() => { }); } }
if (KIOSK) finger();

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
  if (p.innerHTML !== old.innerHTML) { $('#title').hidden = p.childNodes.length > 2 && innerWidth < 700; old.replaceChildren(...p.childNodes); }
}
function warnings() {
  const w = [], full = (S.drives || []).filter(d => d.mounted && d.total > 0 && d.free / d.total < 0.05);
  if (S.under_voltage) w.push({ id: 'power', bad: true, icon: 'bolt', text: t('lowPower'), hint: t('lowPowerHint') });
  if (S.temp > 75) w.push({ id: 'hot', bad: true, icon: 'warn', text: t('tooHot'), hint: t('tooHotHint') });
  if (full.length) w.push({ id: 'full', bad: false, icon: 'drive', text: t('driveFull'), hint: full.map(d => d.name + ': ' + size(d.free)).join(', ') + '. ' + t('driveFullHint') });
  if (S.clock.suspect) w.push({ id: 'clock', bad: false, icon: 'clock', text: t('checkClock'), hint: t('clockHint') });
  return w;
}
$('#pills').addEventListener('click', e => {
  if (e.target.closest('[data-state]')) { document.querySelector('#tabs [data-tab=home]').click(); return; }
  if (!e.target.closest('[data-warn]')) return;
  sheet(t('warnings'), h('div', { class: 'list' }, warnings().map(x => h('div', { class: 'item', 'data-w': x.id }, h('span', { style: 'color:var(--' + (x.bad ? 'bad' : 'warn') + '-text)' }, ico(x.icon, 1.4)), h('div', { class: 'grow' }, h('b', null, x.text), h('div', { class: 'small muted', style: 'white-space:normal' }, x.hint))))), c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true });
});
function fillTop(p, offline) {
  if (offline) { p.append(h('span', { class: 'pill bad' }, ico('warn'), ' ' + t('noConn'))); return; }
  if (S.pairing && KIOSK) p.append(h('span', { class: 'pill good', 'data-pairing': S.pairing }, ico('bluetooth'), ' ' + t('btCode') + ' ' + S.pairing.slice(0, 3) + ' ' + S.pairing.slice(3)));
  { const j = S.job, busy = S.running || (j && ['planning', 'copying', 'verifying', 'mirror'].includes(j.state));
    // when a backup is over its result stays until the card is taken out
    const over = !busy && j && ['done', 'failed', 'stopped'].includes(j.state) && (!j.card || S.cards.some(c => c.id === j.card));
    const good = over && j.state === 'done' && j.report && j.report.complete, st = busy ? 'busy' : !over ? 'ready' : good ? 'done' : j.state === 'stopped' ? 'stopped' : 'failed';
    const pc = j && j.progress && j.progress.percent ? ' ' + Math.round(j.progress.percent) + '%' : '';
    const tx = busy ? (j && j.state === 'verifying' ? t('pillCheck') : j && j.state === 'mirror' ? t('pillMirror') : t('stBusy')) + pc : t({ ready: 'stReady', done: 'pillDone', stopped: 'pillStopped', failed: 'pillFailed' }[st]);
    p.append(h('span', { class: 'pill tap state ' + (st === 'failed' ? 'bad' : busy || st === 'stopped' ? 'warn' : 'good'), 'data-state': st }, over ? ico(good ? 'check' : 'warn') : h('span', { class: 'dot' }), ' ' + tx)); }
  if (S.update && S.update.pending) p.append(h('span', { class: 'pill warn', 'data-update': 'pending' }, ico('bolt'), ' ' + t('updRestart')));
  else if (S.update && S.update.available) p.append(h('span', { class: 'pill good', 'data-update': 'available' }, ico('bolt'), ' ' + t('updAvail')));
  // all warnings share one pill: the worst one by name, "+1" when there are more, a tap explains them
  const w = warnings();
  if (w.length) p.append(h('span', { class: 'pill tap ' + (w[0].bad ? 'bad' : 'warn'), 'data-warn': w.map(x => x.id).join(' ') }, ico(w[0].icon), ' ' + w[0].text + (w.length > 1 ? ' +' + (w.length - 1) : '')));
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

async function wakeUp() {
  if (!wakeEl) return;
  try { await api('screen/touch', {}); } catch (x) {}
  if (wakeEl) { wakeEl.remove(); wakeEl = null; }
  refresh();
}
let wakeEl = null, bigEl = null, cdEl = null;
function drawPowerLayers() {
  const pw = S.power || {};
  // sleeping screen: the first touch only wakes it
  if (KIOSK && (pw.screen === 'off' || pw.sleeping)) {
    if (!wakeEl) { wakeEl = h('div', { class: 'wake', onpointerdown: e => { e.preventDefault(); wakeUp(); } }); document.body.append(wakeEl); }
  } else if (wakeEl) { wakeEl.remove(); wakeEl = null; }
  if (pw.countdown > 0) {
    if (!cdEl) { cdEl = h('div', { class: 'scrim center', style: 'z-index:92' }); layer.append(cdEl); }
    cdEl.replaceChildren(h('div', { class: 'sheet' }, h('h2', null, t('powerOffIn')), h('div', { class: 'cd num' }, pw.countdown + ' s'),
      h('div', { class: 'row end' }, h('button', { class: 'btn primary', onclick: () => api('power', { action: 'cancel' }).then(refresh).catch(fail) }, t('cancel')))));
  } else if (cdEl) { cdEl.remove(); cdEl = null; }
}
function showBig(text) { if (!bigEl) { bigEl = h('div', { class: 'bigstate' }); document.body.append(bigEl); } bigEl.replaceChildren(...(CFG.logo === 'yws' ? [h('i', { class: 'yws big' })] : []), h('div', null, text)); }

// ---------- tabs ----------
const TABS = [['home', 'home'], ['backup', 'down'], ['log', 'list'], ['files', 'grid'], ['system', 'gear']];
function theme() {
  document.documentElement.dataset.theme = CFG.theme === 'light' ? 'light' : 'dark';
  $('#title').textContent = document.title = CFG.box_name || 'Backup Box'; $('#mark').hidden = CFG.logo !== 'yws';
}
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
  const sc = h('div', { class: 'home' }); root.append(sc);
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
        el('folder', 'trunc'), el('current', 'small muted trunc'),
        h('button', { class: 'btn danger wide', onclick: () => confirmDlg(t('confirmStop'), t('confirmStopText'), t('stopBackup'), true, () => api('backup/stop', {}).then(refresh).catch(fail)) }, ico('close'), t('stopBackup')));
      sc.append(card);
    }
    const set = (k, v) => { const e = card.querySelector('[data-j=' + k + ']'); if (e.textContent !== v) e.textContent = v; };
    const pc = Math.min(100, p.percent || 0);
    set('label', j.state === 'mirror' ? t('mirrorRunning') : j.state === 'verifying' ? t('verifying') : j.state === 'planning' ? t('planning') : t('copying'));
    set('pct', Math.floor(pc) + '%');
    card.querySelector('[data-j=bar]').style.transform = 'translateX(' + (pc - 100) + '%)';
    set('speed', mbps(p.speed || 0) + ' ' + t('speed'));
    set('files', (p.done_files || 0) + ' ' + t('of') + ' ' + (p.total_files || 0) + ' ' + t('files_'));
    set('eta', p.eta >= 0 ? dur(p.eta) + ' ' + t('eta') : '');
    set('folder', folderName(j.folder)); set('current', p.current || '');
  }
  const tile = (icon, cls, key, val, fn, id) => h('button', { class: 'tile ' + cls, 'data-tile': id, onclick: fn }, h('span', { class: 'k' }, ico(icon), h('span', { class: 'trunc' }, key)), h('span', { class: 'v trunc' }, val));
  function draw() {
    const j = S.job, c0 = S.cards[0], many = S.cards.length > 1, bd = S.backup_drive, can = !!(c0 && bd && !S.running);
    // the result of the last run stays until another card is put in
    const over = j && ['done', 'failed', 'stopped'].includes(j.state) && (!c0 || !j.card || S.cards.some(c => c.id === j.card));
    const pv0 = c0 && c0.preview && c0.preview.state === 'ready' ? c0.preview : null;
    // A card with nothing new on it: the next thing to do is to take it out. Never after a backup that failed or
    // was stopped (then the card must stay), and not while there are more cards.
    const broken = over && !(j.state === 'done' && j.report && j.report.complete);
    const nothingNew = can && !many && !broken && pv0 && pv0.new === 0 && pv0.already > 0;
    const title = nothingNew ? t('allSafe') : can ? t('readyTo') : !bd ? t('noDrive') : t('noCard');
    const check = (ok, label, name, ...rest) => h('div', { class: 'check' }, h('i', { class: 'tick ' + (ok ? 'ok' : 'no') }, ico(ok ? 'check' : 'warn', 1.2)),
      h('div', { style: 'min-width:0' }, h('div', { class: 'small muted trunc' }, label), ok ? h('div', { class: 'nm trunc' }, name) : h('div', { class: 'hint' }, name), rest));
    const cardText = !c0 ? null : many ? S.cards.length + ' ' + t('cards_') : pv0 ? (pv0.new ? pv0.new + ' ' + t('newShort') + ' · ' + bytes(pv0.new_bytes) : t('nothingNew')) : bytes(c0.used) + ' ' + t('used');
    const hero = () => h('div', { class: 'card hero ' + (can ? 'ready' : 'wait'), 'data-hero': can ? 'ready' : 'wait' }, h('div', { class: 'heroT trunc' }, title), h('div', { class: 'checks' },
      check(!!bd, t('backupDrive'), bd ? bd.name : t('noDriveHint'), bd ? h('div', { class: 'small num trunc' }, bytes(bd.free) + ' ' + t('free')) : null, bd && bd.total ? h('div', { class: 'bar' + (bd.used / bd.total > 0.92 ? ' bad' : '') }, h('i', { style: 'width:' + Math.round(bd.used / bd.total * 100) + '%' })) : null),
      check(!!c0, t('memCard'), c0 ? S.cards.map(c => c.name).join(', ') : t('cardHintShort'), c0 ? h('div', { class: 'small num trunc' }, cardText) : null, c0 && pv0 && pv0.already && pv0.new ? h('div', { class: 'small muted trunc' }, pv0.already + ' ' + t('alreadyDone')) : null)));
    const again = c0 && !many && c0.known && c0.known.known;
    const btns = h('div', { class: 'bigbtns' + (c0 ? '' : ' one') },
      h('button', { class: 'btn xl' + (nothingNew ? '' : ' primary'), 'data-act': 'start', disabled: !can, onclick: () => many ? go('backup') : startWizard(c0.id) }, ico('play', 1.6), h('span', null, t('backUp'), again ? h('small', null, t('knownShort')) : null)),
      c0 ? h('button', { class: 'btn xl' + (nothingNew ? ' primary' : ''), 'data-act': 'eject', onclick: () => many ? ejectDlg() : confirmEject(c0) }, ico('eject', 1.4), h('span', null, t('ejectCard'))) : null);
    const lb = S.last_backup, tr = S.transfer || {}, tiles = h('div', { class: 'tiles' });
    if (over && bd) tiles.append(tile('drive', '', t('freeSpace'), bytes(bd.free), () => { SYS.part = 'drives'; go('system'); }, 'drive'));
    else tiles.append(tile(lb ? (lb.complete ? 'check' : 'warn') : 'clock', lb ? (lb.complete ? 'good' : 'bad') : '', t('lastShort'), lb ? fmtDate(lb.time) : t('never'), lb ? lastDlg : () => go('log'), 'last'));
    tiles.append(tile('copy', tr.active ? 'act' : tr.link ? 'good' : '', t('transferShort'), tr.active ? mbps(tr.mbps * 1e6) + ' MB/s' : tr.link ? t('connected') : t('noCable'), transferDlg, 'transfer'));
    if (S.mirror_ready && bd && !S.running) { const m = S.job && S.job.mirror;
      tiles.append(tile('drive', m ? (m.state === 'ok' ? 'good' : m.state === 'failed' ? 'bad' : '') : '', t('secondShort'), m && m.state === 'ok' ? t('complete') : m && m.state === 'failed' ? t('incomplete') : t('ready_'), () => confirmDlg(t('startMirror') + '?', m && m.error ? m.error : S.mirror_drive ? S.mirror_drive.name + ' · ' + bytes(S.mirror_drive.free) + ' ' + t('free') : '', t('startMirror'), false, () => api('backup/mirror', {}).then(refresh).catch(fail)), 'mirror')); }
    sc.replaceChildren(over ? resultCard(j) : hero(), btns, tiles);
  }
  const closeBtn = c => [h('button', { class: 'btn', onclick: c }, t('close'))];
  function lastDlg() {
    const lb = S.last_backup;
    sheet(t('lastBackup'), h('div', { class: 'pairs' }, note(lb.complete ? 'good' : 'bad', lb.complete ? t('complete') : t('incomplete')), kv(t('client'), lb.client), kv(t('event'), lb.event), kv(t('crew'), lb.crew), kv(t('cardName'), lb.card),
      kv(t('date'), fmtDate(lb.time)), kv(t('newFiles'), lb.new + ' (' + bytes(lb.bytes) + ')'), kv(t('alreadyDone'), lb.already), lb.missing ? kv(t('missN'), lb.missing) : null), closeBtn, { center: true });
  }
  function transferDlg() {
    const tr = S.transfer || {};
    sheet(t('transfer'), h('div', null, tr.link ? null : note('info', t('cableOut')), h('div', { class: 'lead' }, t('transferHint')),
      h('div', { class: 'addr' }, tr.share || tr.smb_url || tr.addr || '–'), tr.link && tr.link_mbps ? h('div', { class: 'small muted' }, t('cableSpeed') + ': ' + Math.round(tr.link_mbps / 8) + ' MB/s') : null), closeBtn, { center: true });
  }
  function ejectDlg() {
    const s = sheet(t('ejectCard'), h('div', { class: 'list' }, S.cards.map(c => h('div', { class: 'item' }, h('div', { class: 'grow' }, h('b', { class: 'trunc blk' }, c.name), h('div', { class: 'small muted' }, bytes(c.used) + ' ' + t('used'))),
      h('button', { class: 'btn', onclick: () => { s.close(); confirmEject(c); } }, ico('eject'), t('eject'))))), closeBtn, { center: true });
  }
  return { status };
};
function resultCard(j) {
  const r = j.report, ok = j.state === 'done' && r && r.complete;
  const title = j.state === 'stopped' ? t('stopped') : ok ? t('finished') : t('failedBackup');
  return h('div', { class: 'card result ' + (ok ? 'good' : 'bad') },
    h('div', { class: 'big trunc' }, ico(ok ? 'check' : 'warn'), ' ' + title),
    h('div', { class: 'clamp' }, folderName(j.folder)),
    r ? h('div', null, h('div', { class: 'clamp' }, ok ? t('verifiedAll') : '', (r.missing && r.missing.length) ? t('missN') + ': ' + r.missing.length + '. ' : '', (r.errors && r.errors.length) ? t('errN') + ': ' + r.errors.length + '. ' : ''),
      h('div', { class: 'small muted' }, r.copied + ' ' + t('copiedN') + ' (' + bytes(r.copied_bytes) + ')' + (r.already ? ' · ' + r.already + ' ' + t('alreadyDone') : ''))) : (j.error ? h('div', { class: 'clamp' }, j.error) : null));
}
function storageRow(d) {
  const pct = d.total ? Math.round(d.used / d.total * 100) : 0;
  return h('div', { class: 'storage' }, h('div', { class: 'row between' }, h('b', { class: 'trunc' }, d.name), badge(d.kind === 'backup' ? 'accent' : '', kindName(d))),
    h('div', { class: 'bar' + (pct > 92 ? ' bad' : '') }, h('i', { style: 'width:' + pct + '%' })),
    h('div', { class: 'row between small muted num' }, h('span', null, bytes(d.free) + ' ' + t('free') + ' ' + t('of') + ' ' + bytes(d.total)), h('span', null, fsName(d.fstype) + (d.read_only ? ' · ' + t('readOnly') : ''))));
}
function confirmEject(c) { confirmDlg(t('ejectCard') + '?', c.name + '. ' + t('ejectText'), t('eject'), false, () => api('drives/eject', { id: c.id }).then(() => { toast(t('ejected')); refresh(); }).catch(fail)); }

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
      known ? note('info', h('div', null, h('b', null, t('knownCard')), h('div', { class: 'small' }, [known.client, known.crew, known.card].filter(Boolean).join(' › ')))) : null,
      h('div', { class: 'row between' }, h('h2', { class: 'ask' }, titles[st]), h('div', { class: 'muted small trunc' }, (steps.length > 1 ? t('step') + ' ' + (i + 1) + ' ' + t('of') + ' ' + steps.length : card.name))),
      i > 0 ? h('div', { class: 'small muted trunc' }, steps.slice(0, i).map(k => v[k]).join(' › ')) : null].filter(Boolean));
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
      h('div', { class: 'navbtns' },
        h('button', { class: 'btn', onclick: () => { if (i === 0) go('home'); else { i--; draw(); } } }, t('back')),
        h('button', { class: 'btn primary', onclick: useTyped }, t('next'))));
  }
  async function confirmStep() {
    sc.replaceChildren();
    const box = h('div', { class: 'card' });
    const pvEl = h('div', { class: 'count' }, t('counting'));
    const line = (k, x) => x ? h('div', { class: 'pair' }, h('span', null, k), h('b', { class: 'trunc' }, x)) : null;
    box.append(h('h3', null, t('summary')), pvEl, h('div', { class: 'pairs' }, line(t('client'), v.client), line(t('event'), v.event), line(t('crew'), v.crew), line(t('cardName'), v.card)));
    const go_ = h('button', { class: 'btn primary', id: 'go' }, ico('play', 1.2), t('startBackup'));
    go_.onclick = async () => { go_.disabled = true; try { await api('backup/start', v); await refresh(); go('home'); } catch (e) { go_.disabled = false; fail(e); } };
    sc.append(box, h('div', { class: 'navbtns' }, h('button', { class: 'btn', onclick: () => { i = steps.length - 1; draw(); } }, t('back')), go_));
    for (let n = 0; n < 60; n++) {
      let p; try { p = await api('backup/preview?card=' + encodeURIComponent(cardId)); } catch (e) { break; }
      if (p.state === 'ready') { pvEl.replaceChildren(h('b', { class: 'num' }, p.new), h('div', null, h('div', null, t('willCopy') + ' (' + bytes(p.new_bytes) + ')'), h('div', { class: 'small muted' }, p.already + ' ' + t('alreadyDone')))); break; }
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
      const hist = ((await api('history')) || []).slice().reverse();
      const lines = await api('log');
      sc.append(h('h2', { class: 'sec' }, t('history')));
      if (!hist.length) sc.append(h('div', { class: 'card muted' }, t('noHistory')));
      else sc.append(h('div', { class: 'card list' }, hist.map(x => h('div', { class: 'item' }, h('div', { class: 'grow' }, h('b', { class: 'trunc blk' }, folderName(x.folder)), h('div', { class: 'small muted' }, fmtDate(x.time) + (x.new ? ' · ' + x.new + ' ' + t('copiedN') : '') + (x.files > x.new ? ' · ' + (x.files - x.new) + ' ' + t('alreadyDone') : '')), x.mirror ? h('div', { class: 'small muted' }, t('secondCopy') + ': ' + (x.mirror === 'ok' ? t('complete') : x.mirror === 'failed' ? t('incomplete') : x.mirror)) : null),
        badge(x.complete ? 'good' : 'bad', x.complete ? t('complete') : t('incomplete'))))));
      sc.append(h('div', { class: 'row between' }, h('h2', { class: 'sec' }, t('systemLog')), h('button', { class: 'btn small', onclick: () => confirmDlg(t('clearLogQ'), t('clearLogText'), t('clearLog'), false, () => api('log', {}).then(() => go('log')).catch(fail)) }, t('clearLog'))));
      sc.append(h('pre', { class: 'card logtext' }, (lines || []).join('\n')));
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
    const search = h('input', { type: 'search', placeholder: t('search'), value: FS.find });
    search.addEventListener('keydown', e => { if (e.key === 'Enter') { FS.find = search.value.trim(); load(); } });
    if (FS.path && !FS.select) sc.append(crumbs());
    sc.append(FS.select
      ? h('div', { class: 'row tools' }, h('b', { class: 'grow' }, t('selected') + ': ' + FS.sel.size),
        h('button', { class: 'btn small', onclick: () => { const all = FS.sel.size === entries.length; FS.sel = new Set(all ? [] : entries.map(e => e.name)); draw(); } }, FS.sel.size === entries.length && entries.length ? t('selNone') : t('selAll')),
        h('button', { class: 'btn small primary', onclick: () => { FS.select = false; FS.sel.clear(); draw(); } }, t('done')))
      : h('div', { class: 'row tools' }, h('div', { class: 'grow' }, search),
        h('button', { class: 'btn small', onclick: sortDlg }, ico('sort'), t('sort')),
        h('button', { class: 'btn small', onclick: () => { FS.select = true; FS.sel.clear(); draw(); } }, ico('select'), t('selectMode')),
        h('button', { class: 'btn small', onclick: folderInfo }, ico('info'), t('size'))));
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
      if (r) body.replaceChildren(h('div', { class: 'big num' }, bytes(r.bytes)), h('div', { class: 'muted' }, r.files + ' ' + t('filesCount') + ' · ' + r.folders + ' ' + t('folders_') + (r.partial ? ' +' : '')), h('div', { class: 'muted' }, bytes(r.free) + ' ' + t('free')));
      else body.textContent = tk.error || '';
    } catch (e) { body.textContent = e.message; }
  }
  function actionBar() {
    const n = FS.sel.size;
    const run = async (op, extra) => { try { const tk = await api('files/op', Object.assign({ op, medium: FS.medium, paths: [...FS.sel].map(x => FS.path ? FS.path + '/' + x : x) }, extra)); toast('…'); FS.sel.clear(); await waitTask(tk); await load(); } catch (e) { fail(e); } };
    return h('div', { class: 'actionbar' },
      h('button', { class: 'btn small', onclick: nameDlg.bind(null, t('newFolder'), '', v => api('files/op', { op: 'mkdir', medium: FS.medium, path: FS.path, name: v }).then(load).catch(fail)) }, t('newFolder')),
      h('button', { class: 'btn small', disabled: n !== 1, onclick: () => { const nm = [...FS.sel][0]; nameDlg(t('rename'), nm, v => api('files/op', { op: 'rename', medium: FS.medium, path: FS.path ? FS.path + '/' + nm : nm, name: v }).then(() => { FS.sel.clear(); load(); }).catch(fail)); } }, t('rename')),
      h('button', { class: 'btn small', disabled: !n, onclick: () => pickFolder(async (m, p) => run('copy', { dest_medium: m, dest_path: p })) }, t('copyTo')),
      h('button', { class: 'btn small danger', disabled: !n, onclick: () => confirmDlg(t('deleteQ'), t('selected') + ': ' + n + '. ' + t('deleteText'), t('delete_'), true, () => run('delete', {})) }, t('delete_')));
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
        h('div', { class: 'list' }, p ? h('div', { class: 'item tap', onclick: () => { p = p.split('/').slice(0, -1).join('/'); ld(); } }, ico('up', 1.4), h('span', { class: 'grow' }, t('back'))) : null,
          (l.entries || []).filter(x => x.dir).map(x => h('div', { class: 'item tap', onclick: () => { p = p ? p + '/' + x.name : x.name; ld(); } }, ico('folder', 1.4), h('span', { class: 'grow trunc' }, x.name)))));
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
    stage.addEventListener('bbxswipe', e => step(e.detail));
    stage.addEventListener('pointerdown', e => { sx = KIOSK && e.pointerType !== 'mouse' ? null : e.clientX; });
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
    sc.replaceChildren(h('div', { class: 'subtabs seg' }, [['status', 'status'], ['drives', 'drives'], ['settings', 'settings'], ['power', 'power']].map(([k, l]) => h('button', { class: 'chip' + (SYS.part === k ? ' on' : ''), 'data-part': k, onclick: () => { SYS.part = k; draw(); } }, t(l)))));
    const body = h('div'); sc.append(body);
    PARTS[SYS.part](body);
  }
  draw();
  return { status: () => {
    // drawn beside the page first, and only swapped in when something is different
    if (SYS.part !== 'status' && SYS.part !== 'drives') return;
    const b = sc.lastChild, nb = h('div'); PARTS[SYS.part](nb);
    if (b && nb.innerHTML !== b.innerHTML) { const top = sc.scrollTop; b.replaceWith(nb); sc.scrollTop = top; }
  } };
};
const kv = (k, v) => h('div', { class: 'pair' }, h('span', null, k), h('b', { class: 'num trunc' }, v));
const upText = s => { const m = Math.floor(s / 60), hr = Math.floor(m / 60), d = Math.floor(hr / 24); return d ? d + ' d ' + (hr % 24) + ' h' : hr ? hr + ' h ' + (m % 60) + ' min' : m + ' min'; };
const PARTS = {
  status(b) {
    const bt = S.battery;
    if (S.under_voltage) b.append(note('bad', t('underVoltageText')));
    if (S.clock.suspect) b.append(note('warn', t('dateTimeSuspect'), h('button', { class: 'btn small', onclick: clockDlg }, t('setClock'))));
    b.append(h('div', { class: 'card pairs' }, kv(t('version'), S.version), kv(t('host'), S.hostname), kv(t('uptime'), upText(S.uptime)), S.temp != null ? kv(t('temp'), Math.round(S.temp) + ' °C') : null,
      bt && bt.present ? kv(t('battery'), bt.percent + '%' + (bt.state === 'charging' ? ' · ' + t('charging') : '')) : null,
      bt && bt.present ? kv(t('batteryNow'), bt.volts.toFixed(2) + ' V · ' + bt.watts.toFixed(1) + ' W') : null));
  },
  drives(b) {
    const all = [...(S.backup_drive ? [S.backup_drive] : []), ...(S.mirror_drive ? [S.mirror_drive] : []), ...S.drives.filter(d => d !== S.backup_drive && d !== S.mirror_drive), ...S.cards];
    const seen = new Set();
    for (const d of all) { if (seen.has(d.id)) continue; seen.add(d.id);
      b.append(h('div', { class: 'card' }, storageRow(d), h('div', { class: 'two' },
        h('button', { class: 'btn', 'data-act': 'manage', onclick: () => manageDrive(d) }, ico('gear'), t('manage')),
        h('button', { class: 'btn', onclick: () => confirmDlg(t('eject') + '?', d.name + '. ' + t('ejectText'), t('eject'), false, () => api('drives/eject', { id: d.id }).then(() => { toast(t('ejected')); refresh(); }).catch(fail)) }, ico('eject'), t('eject'))))); }
    if (!seen.size) b.append(h('div', { class: 'empty' }, h('b', null, ico('drive', 2.4)), h('div', { class: 'big' }, t('noDrive')), h('div', null, t('noDriveHint'))));
  },
  async settings(b) {
    // Laid out like the old box's Settings page: a row of buttons (each opens its own window), then
    // brightness with - and +, then one row of choices per power setting.
    try { CFG = await api('settings'); } catch (e) { return fail(e); }
    const set = async (k, v) => { try { CFG = await api('settings', { [k]: v }); if (k === 'language') { lang = v; layer.replaceChildren(); drawTabs(); go('system'); } else if (k === 'theme' || k === 'logo' || k === 'box_name') theme(); else if (k === 'clock_24h') $('#clock').textContent = clockText(); } catch (e) { fail(e); } };
    const sel = (key, opts, num) => { const s = h('select', { onchange: () => set(key, num ? +s.value : s.value) }, opts.map(([v, l]) => h('option', { value: v, selected: String(CFG[key]) === String(v) }, l))); return s; };
    const sw = key => { const e = h('div', { class: 'sw' + (CFG[key] ? ' on' : ''), role: 'switch', onclick: () => set(key, !CFG[key]).then(() => e.classList.toggle('on', !!CFG[key])) }); return e; };
    const row = (label, ctl) => { if (ctl.tagName === 'SELECT') ctl.dataset.title = label; return h('div', { class: 'opt' }, h('span', { class: 'grow' }, label), h('div', { class: ctl.tagName === 'SELECT' ? 'ctl' : '' }, ctl)); };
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
      btn('clock', 'clock', t('clock'), () => window_(t('clock'), bx => bx.append(row(t('timezone'), sel('timezone', [...new Set([CFG.timezone, ...zones])].map(z => [z, z]))), row(t('clock24'), sw('clock_24h')), h('div', { class: 'row end' }, h('button', { class: 'btn', onclick: clockDlg }, t('setClock')))))),
      btn('custom', 'star', t('customise'), () => window_(t('customise'), bx => {
        const nm = h('input', { type: 'text', id: 'boxname', maxlength: 24, value: CFG.box_name, placeholder: t('boxName'), autocomplete: 'off' });
        const save = async () => { const v = nm.value.trim(); if (!v || v === CFG.box_name) return; await set('box_name', v); if (CFG.box_name === v) toast(t('saved')); };
        nm.addEventListener('keydown', e => { if (e.key === 'Enter') save(); });
        bx.append(h('div', { class: 'field' }, h('span', null, t('boxName')), h('div', { class: 'row' }, h('div', { class: 'grow' }, nm), h('button', { class: 'btn primary', 'data-act': 'savename', onclick: save }, t('save')))),
          chips(t('logo'), 'logo', [['yws', 'YWS'], ['none', t('none')]]), h('div', { class: 'small muted' }, t('customHint')), chips(t('look'), 'theme', [['dark', t('dark')], ['light', t('light')]]));
      })),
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
      chips(t('look'), 'theme', [['dark', t('dark')], ['light', t('light')]]),
      chips(t('screenOff'), 'screen_off_min', mins, true),
      chips(t('afterBackup'), 'after_backup', act),
      chips(t('idleOff'), 'idle_off_min', [[0, t('never_')], [30, '30 ' + t('min')], [60, '1 ' + t('hour')], [120, '2 ' + t('hour')]], true),
      chips(t('afterTransfer'), 'after_transfer', act),
      row(t('lightSleep'), sw('light_sleep'))));
  },
  power(b) {
    b.append(h('div', { class: 'card' }, h('div', { class: 'lead' }, t('powerHint')), h('div', { class: 'two' },
      h('button', { class: 'btn danger tall', id: 'poweroff', onclick: () => confirmDlg(t('powerOffQ'), t('powerOffText'), t('powerOff'), true, () => api('power', { action: 'off' }).then(() => { }).catch(fail)) }, ico('power', 1.3), t('powerOff')),
      h('button', { class: 'btn tall', onclick: () => confirmDlg(t('restartQ'), t('restartText'), t('restart'), false, () => api('power', { action: 'reboot' }).then(() => showBig(t('restarting'))).catch(fail)) }, ico('restart', 1.3), t('restart')))));
  }
};
function clockDlg() {
  const d = new Date(); const pad = n => String(n).padStart(2, '0');
  const inp = h('input', { type: 'text', value: d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes()) });
  sheet(t('setClock'), h('label', { class: 'field' }, h('span', null, 'YYYY-MM-DD HH:MM'), inp), c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: async () => {
    const m = inp.value.match(/^(\d{4})-(\d\d)-(\d\d)[ T](\d\d):(\d\d)$/); if (!m) return toast(t('badDate'), true);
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
  if (w.hotspot) card.append(h('div', { class: 'note good' }, ico('wifi', 1.3), t('hotspotOn')));
  if (w.connected) card.append(h('div', { style: 'margin:6px 0' }, h('b', null, w.connected), h('span', { class: 'muted' }, ' · ' + (w.ip || ''))));
  card.append(row(t('hotspot'), sw('hotspot_fallback')));
  card.append(h('div', { class: 'list' }, (w.networks || []).map(n => h('div', { class: 'item' }, h('div', { class: 'grow' }, h('div', { class: 'trunc' }, n.ssid), h('div', { class: 'small muted' }, (n.connected ? t('connected') : n.saved ? t('saved') : '') + (n.signal ? ' ' + n.signal + ' dBm' : '') + (n.secure ? ' · ' + t('secured') : ''))),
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
  const fs = h('select', { 'data-field': 'fstype', 'data-title': t('newFs') }, ['exfat', 'ext4', 'vfat'].map(f => h('option', { value: f }, fsName(f))));
  const sh = sheet(d.name, h('div', { class: 'col' },
    h('div', { class: 'small muted' }, fsName(d.fstype) + (d.total ? ' · ' + bytes(d.total) : '')),
    h('div', { class: 'row' }, h('label', { class: 'field grow' }, name),
    h('button', { class: 'btn', 'data-act': 'rename', onclick: () => { sh.close(); driveTask('rename', d, { label: name.value }, t('renaming')); } }, t('rename'))),
    h('div', { class: 'two' },
      h('button', { class: 'btn', 'data-act': 'check', onclick: () => { sh.close(); driveTask('check', d, {}, t('checking')); } }, t('check')),
      h('button', { class: 'btn', 'data-act': 'repair', onclick: () => { sh.close(); confirmDlg(t('repair'), t('repairWarn'), t('repair'), false, () => driveTask('repair', d, {}, t('repairing'))); } }, t('repair'))),
    h('hr'),
    h('label', { class: 'field' }, h('span', null, t('newFs')), fs),
    h('button', { class: 'btn danger wide', 'data-act': 'format', onclick: () => { sh.close(); confirmDlg(t('format') + ' ' + d.name + '?', t('formatWarn'), t('formatNow'), true, () => driveTask('format', d, { label: name.value, fstype: fs.value }, t('formatting'))); } }, t('format'))),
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
  try { CFG = await api('settings'); theme(); lang = CFG.language || 'en'; document.documentElement.lang = lang; } catch (e) {}
  drawTabs();
  await refresh();
  go('home');
  connectWS();
  poll();
  if (KIOSK) document.addEventListener('pointerdown', touched, true);
  window.__bbx = { go, get S() { return S; } };
}
boot();
})();
