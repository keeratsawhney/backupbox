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
  hidekeys: '<rect x="3" y="4" width="18" height="11" rx="2"/><path d="M7 8h.01M11 8h.01M15 8h.01M8 11.5h8M9 18.5l3 2.5 3-2.5"/>',
  pause: '<path d="M8 5v14M16 5v14"/>',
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
  cloud: '<path d="M7 18.5a4.5 4.5 0 0 1-.6-8.96 6 6 0 0 1 11.5 1.2A3.9 3.9 0 0 1 17.5 18.5z"/>',
  camera: '<path d="M4 7.5h3.5L9 5h6l1.5 2.5H20a1 1 0 0 1 1 1V18a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V8.500a1 1 0 0 1 1-1z"/><circle cx="12" cy="13" r="3.500"/>',
  wifi: '<path d="M2 9a15 15 0 0 1 20 0M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0"/><path d="M12 19.5h.01"/>',
  copy: '<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/>',
  play: '<path d="M7 4l13 8-13 8z"/>',
  bolt: '<path d="M13 2L5 14h6l-1 8 8-12h-6z"/>',
  wifiarcs: '<path d="M12 19.5h.01"/><path d="M8.5 16a5 5 0 0 1 7 0"/><path d="M5 12.5a10 10 0 0 1 14 0"/><path d="M2 9a15 15 0 0 1 20 0"/>', // from weak to strong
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
  one: '<rect x="4" y="4" width="16" height="16" rx="2"/>',
  dots: '<path d="M5 5h.01M12 5h.01M19 5h.01M5 12h.01M12 12h.01M19 12h.01M5 19h.01M12 19h.01M19 19h.01" stroke-width="4"/>',
  rows: '<path d="M4 6h.01M4 12h.01M4 18h.01M9 6h11M9 12h11M9 18h11"/>',
  sort: '<path d="M8 4v16m0 0l-3-3m3 3l3-3M16 20V4m0 0l-3 3m3-3l3 3"/>',
  select: '<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M8 12l3 3 5-6"/>',
  star: '<path d="M12 3l2.7 5.8 6.3.8-4.6 4.3 1.2 6.2L12 17l-5.6 3.1 1.2-6.2L3 9.6l6.3-.8z"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5v.01"/>',
  warn: '<path d="M12 3l10 18H2zM12 10v5M12 18v.01"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  folderplus: '<path d="M3 6a1 1 0 0 1 1-1h5l2 2h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z"/><path d="M12 10v6M9 13h6"/>',
  totop: '<path d="M12 20V8m0 0l-5 5m5-5l5 5M5 4h14"/>',
  toend: '<path d="M12 4v12m0 0l-5-5m5 5l5-5M5 20h14"/>',
  up: '<path d="M10 7l-5 5 5 5M5 12h14"/>', above: '<path d="M7 10l5-5 5 5M12 5v14"/>',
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
const cardsIn = () => ((S && S.cards) || []).filter(c => c.mounted !== false); // an ejected card stays in the list until it is pulled out
// How long the result of a backup is shown: a stopped one only while its card is in. A finished or failed one also without the card, until another one comes.
const jobStays = j => { const there = !j.card || [...cardsIn(), ...S.drives.filter(d => d.mounted !== false)].some(c => c.id === j.card); return there || j.state !== 'stopped' && !cardsIn().length; };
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
  if (!clockBase || clockBase.unix < 1.7e9) return '--:--'; // never known. Without internet and clock battery it goes on from the last time the box was used, with "Check clock"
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
  sh.addEventListener('keydown', e => { const b = sh.querySelector(':scope > .row.end .primary'); if (e.key === 'Enter' && b && e.target.matches('input')) { e.preventDefault(); b.click(); } });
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
let oskTarget = null, oskShift = 0, oskSym = 0, shiftAt = 0; // shift: 0 off, 1 next letter, 2 locked; sym: 0 letters, 1 signs, 2 accents and rare signs
const ROWS = ['1234567890', 'qwertyuiop', 'asdfghjkl', 'zxcvbnm'];
const SYMS = ['1234567890', '-_./:;()@&', '!?,\'"#%+=*', '[]{}<>~^$|'];
const ACCENTS = ['äöüßéèêëàâ', 'çñáíóúîïôù', 'ÄÖÜÉÈÀÇÑÁÓ', '`\\€£§°¿¡'];
let oskHide = false;
function oskKeyEl(label, fn, cls, pop) { return h('button', { class: cls || '', 'data-pop': pop || null, onmousedown: ev => { ev.preventDefault(); keyPop(ev.currentTarget); }, onclick: fn }, label); }
function oskDraw() {
  // the line on top shows what has been typed, also when the field itself is hidden behind something
  osk.replaceChildren(h('div', { class: 'typed' }, h('span', { class: 'lbl' }), h('span', { class: 'txt' }), oskTarget && oskTarget.type === 'password' ? oskKeyEl(oskHide ? t('show') : t('hide'), () => { oskHide = !oskHide; oskDraw(); }, 'eye') : null));
  const rows = [ROWS, SYMS, ACCENTS][oskSym], up = oskShift && !oskSym;
  rows.forEach((r, i) => {
    const row = h('div', { class: 'kr' });
    if (i === 3) row.append(oskSym ? oskKeyEl(oskSym === 1 ? 'äé' : '#+=', () => { oskSym = 3 - oskSym; oskDraw(); }, 'fn')
      : oskKeyEl(oskShift === 2 ? '⇪' : '⇧', () => { const n = Date.now(); oskShift = oskShift === 1 && n - shiftAt < 450 ? 2 : oskShift ? 0 : 1; shiftAt = n; oskDraw(); }, 'shift' + (oskShift ? ' on' : '')));
    for (const c of r) { const x = up ? c.toUpperCase() : c; row.append(oskKeyEl(x, () => oskType(x), '', x)); }
    if (i === 3) row.append(oskKeyEl('⌫', () => oskKey('back'), 'del'));
    osk.append(row);
  });
  osk.append(h('div', { class: 'kr' },
    oskKeyEl(oskSym ? 'abc' : '123', () => { oskSym = oskSym ? 0 : 1; oskDraw(); }, 'fn'),
    oskKeyEl(' ', () => oskType(' '), 'w'),
    oskKeyEl(ico('hidekeys', 1.35), () => { const el = oskTarget; oskClose(); if (el) el.blur(); }, 'fn hide'),
    oskKeyEl(t('done'), () => oskKey('enter'), 'act')));
  oskShow();
}
function oskShow() {
  if (!oskTarget || !osk.firstChild) return;
  const el = oskTarget, box = osk.querySelector('.txt'), at = el.selectionStart ?? el.value.length, v = el.type === 'password' && oskHide ? '•'.repeat(el.value.length) : el.value;
  const lb = el.closest('.field') && el.closest('.field').querySelector('span');
  osk.querySelector('.lbl').textContent = el.value ? '' : ((lb && lb.textContent) || el.placeholder || '');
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
const oskNames = el => ['nm', 'boxname'].includes(el.id) || el.dataset.field === 'drivename' || el.dataset.names; // every word starts with a capital
function oskType(c) {
  const el = oskTarget; if (!el) return;
  const s = el.selectionStart ?? el.value.length, e = el.selectionEnd ?? s;
  if (el.maxLength > 0 && el.value.length - (e - s) >= el.maxLength) { const x = osk.querySelector('.typed'); x.classList.remove('full'); void x.offsetWidth; x.classList.add('full'); return; }
  el.setRangeText(c, s, e, 'end'); el.dispatchEvent(new Event('input', { bubbles: true }));
  const next = oskShift === 2 ? 2 : c === ' ' && oskNames(el) ? 1 : 0;
  if (oskShift !== next) { oskShift = next; oskDraw(); } else oskShow();
}
function oskKey(k) {
  const el = oskTarget; if (!el) return;
  if (k === 'back') {
    const s = el.selectionStart, e = el.selectionEnd; if (s !== e) el.setRangeText('', s, e, 'end'); else if (s > 0) el.setRangeText('', s - 1, s, 'end');
    el.dispatchEvent(new Event('input', { bubbles: true }));
    if (!el.value && oskNames(el) && !oskShift && !oskSym) { oskShift = 1; oskDraw(); } else oskShow();
  } else { el.blur(); oskClose(); el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); }
}
function oskOpen(el) {
  oskTarget = el; oskSym = 0; oskHide = false; oskShift = oskNames(el) && (!el.value || el.value.endsWith(' ')) ? 1 : 0; oskDraw(); osk.hidden = false;
  document.body.classList.add('osk'); document.documentElement.style.setProperty('--osk', osk.offsetHeight + 'px');
  setTimeout(() => el.scrollIntoView({ block: 'nearest' }), 50);
}
function oskClose() { osk.hidden = true; oskTarget = null; document.body.classList.remove('osk'); document.documentElement.style.setProperty('--osk', '0px'); }
// A touch on the line of typed text puts the cursor there.
function oskCaret(x) {
  if (!oskTarget) return;
  let n = 0, at = null;
  for (const k of osk.querySelector('.txt').childNodes) {
    if (k.nodeType !== 3) continue;
    for (let i = 0; i < k.length && at === null; i++) { const g = document.createRange(); g.setStart(k, i); g.setEnd(k, i + 1); const q = g.getBoundingClientRect(); if (x < q.left + q.width / 2) at = n + i; }
    n += k.length;
  }
  if (at === null) at = oskTarget.value.length;
  oskTarget.setSelectionRange(at, at); oskShow();
}
if (KIOSK) {
  const FIELD = 'input[type=text],input[type=password],input[type=search]';
  document.addEventListener('focusin', e => { if (e.target.matches(FIELD)) oskOpen(e.target); });
  const check = () => { const a = document.activeElement; if (oskTarget && (!oskTarget.isConnected || oskTarget.closest('.closing') || !a || !a.matches(FIELD))) oskClose(); };
  document.addEventListener('focusout', () => setTimeout(check, 80));
  // a field that is taken off the page (its window closes, the page is drawn again) says nothing: look for it
  new MutationObserver(() => { if (oskTarget) check(); }).observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['inert'] });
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
  const end = f => { for (const k in f.on) f.el.removeEventListener(k, f.on[k]); clearInterval(f.rep); clearTimeout(f.ht); if (F === f) F = null; };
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
    if (other && other.target.closest && other.target.closest('#osk .typed')) { oskCaret(other.clientX); return; }
    if (!other || osk.contains(other.target)) return;
    if (F) { unpress(F); end(F); return; } // a second finger: neither a tap nor a drag
    const wasGliding = glide !== 0 && Math.abs(gv) > 0.35; // a touch on a fast page only stops it
    cancelAnimationFrame(glide); glide = 0; gv = 0;
    const el = other.target, f = F = { el, id: other.identifier, x: other.clientX, y: other.clientY, lx: other.clientX, ly: other.clientY, lt: e.timeStamp, v: 0, mode: wasGliding ? 'stop' : '', on: {}, press: null };
    f.text = (el.closest(PRESS) || el).textContent;
    f.range = el.closest('input[type=range]');
    if (f.range) setRange(f.range, f.x);
    else if (!wasGliding) { const p = el.closest(PRESS); if (p && !p.disabled) f.pt = setTimeout(() => { f.press = p; p.classList.add('press'); }, 40); }
    const hold = el.closest('.f'); // a long press on a file
    if (hold && !wasGliding) f.ht = setTimeout(() => { if (F !== f || f.mode) return; unpress(f); f.mode = 'stop'; hold.dispatchEvent(new CustomEvent('bbxhold', { cancelable: true })); }, 550);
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
    if (!DARK()) { drawClock(); drawStat(); drawTop(); tellUpdate(); if (view && view.status) view.status(); updViews.forEach(f => f()); }
    { const x = workTask(); if (x) watchWork(x); }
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
    if (m.type === 'taskprogress') { tellWork(m.data); return; }
    if (m.type === 'power' && m.data && m.data.state === 'bye') { if (KIOSK) sayBye(); return; }
    if (m.type === 'power' && m.data && m.data.state) { showBig(m.data.state === 'reboot' ? t('restarting') : t('poweringOff')); return; }
    clearTimeout(wsTimer); wsTimer = setTimeout(refresh, 150);
  };
  ws.onclose = () => setTimeout(connectWS, 2000);
}

function drawTop(offline) {
  const old = $('#pills'), top = $('#top'), title = $('#title');
  let p = old.cloneNode(false); fillTop(p, offline, 0);
  // the clock and the signs keep their place: when it gets tight the pills become shorter, the least important first
  const key = [innerWidth, $('#clock').textContent.length, $('#stat').childElementCount, title.textContent, $('#mark').hidden, p.innerHTML].join('|');
  if (key === old._key) return;
  old._key = key; title.hidden = false;
  let lvl = 0;
  for (; ; lvl++) {
    if (lvl) { p = old.cloneNode(false); fillTop(p, offline, lvl); }
    if (lvl === 1) title.hidden = true;
    top.classList.toggle('tight', lvl === 8);
    const m = p.cloneNode(true); m.removeAttribute('id'); m.className = 'fit'; top.append(m); const need = m.getBoundingClientRect().width; m.remove();
    const room = old.getBoundingClientRect().width; // what the title, the signs and the clock leave
    if (need <= room || lvl === 8) break;
  }
  old.dataset.fit = lvl;
  if (p.innerHTML === old.innerHTML) return;
  // a pill that only counts on keeps its element: a new one under the finger would swallow the tap
  const kind = x => x.className + Object.keys(x.dataset).join();
  if (p.childNodes.length === old.childNodes.length && [...p.childNodes].every((x, i) => kind(x) === kind(old.childNodes[i]))) {
    [...p.childNodes].forEach((x, i) => { const o = old.childNodes[i]; if (x.outerHTML === o.outerHTML) return; for (const a of x.attributes) o.setAttribute(a.name, a.value); if (x.childNodes.length === o.childNodes.length && x.lastChild.nodeType === 3 && o.lastChild.nodeType === 3 && x.childNodes.length === 2 && x.firstChild.outerHTML === o.firstChild.outerHTML) o.lastChild.data = x.lastChild.data; else o.replaceChildren(...x.childNodes); });
  } else old.replaceChildren(...p.childNodes);
}
function warnings() {
  const w = [], full = (S.drives || []).filter(d => d.mounted && d.total > 0 && d.free / d.total < 0.05);
  if (S.under_voltage) w.push({ id: 'power', bad: true, icon: 'bolt', text: t('lowPower'), hint: t('lowPowerHint') });
  if (S.temp > 75) w.push({ id: 'hot', bad: true, icon: 'warn', text: t('tooHot'), hint: t('tooHotHint') });
  if (full.length) w.push({ id: 'full', bad: false, icon: 'drive', text: t('driveFull'), hint: full.map(d => d.name + ': ' + bytes(d.free)).join(', ') + '. ' + t('driveFullHint') });
  // right after the start the box is still asking the internet; only a backup, whose folder gets the date, needs to know at once
  if (S.clock.suspect && (!S.clock.asking || tab === 'backup')) w.push({ id: 'clock', bad: false, icon: 'clock', text: t('checkClock'), hint: t('clockHint') });
  return w;
}
$('#pills').addEventListener('click', e => {
  if (e.target.closest('[data-cloud]')) { cloudDlg(); return; }
  if (e.target.closest('[data-state]')) { document.querySelector('#tabs [data-tab=home]').click(); return; }
  if (e.target.closest('[data-workpill]')) { const x = pillTask(); if (!x) return; if (x.kind !== 'drive') workDlg(x); else if (driveUI) driveUI.open(); else sheet(t('driveBusy'), h('div', { class: 'bar thick going' }, h('i')), c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true }); return; }
  if (e.target.closest('[data-update]')) { updateDlg(); return; }
  if (!e.target.closest('[data-warn]')) return;
  sheet(t('warnings'), h('div', { class: 'list' }, warnings().map(x => h('div', { class: 'item', 'data-w': x.id }, h('span', { style: 'color:var(--' + (x.bad ? 'bad' : 'warn') + '-text)' }, ico(x.icon, 1.4)), h('div', { class: 'grow' }, h('b', null, x.text), h('div', { class: 'small muted', style: 'white-space:normal' }, x.hint))))), c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true });
});
// Wi-Fi with its strength and Bluetooth, on every page: always in the same place, next to the clock.
function drawStat() {
  const el = $('#stat'), w = S.wifi || {}, b = S.bluetooth, sg = w.signal || 0, n = !w.ssid || !sg ? 0 : sg > -55 ? 4 : sg > -65 ? 3 : sg > -75 ? 2 : 1;
  const st = w.joining ? 'joining' : w.off ? 'off' : w.hotspot ? 'own' : w.ssid ? 'on' : 'none';
  const key = JSON.stringify([w.available, st, n, b, lang]); if (el.dataset.key === key) return; el.dataset.key = key;
  const word = { joining: 'connecting', off: 'ccOff', own: 'ccOwn', none: 'ccNoNet' }[st];
  el.replaceChildren(...[
    w.available ? h('button', { 'data-stat': 'wifi', 'data-state': st, 'data-bars': n, 'aria-label': t('wifi') + ': ' + (word ? t(word) : w.ssid), onclick: wifiDlg }, ico(st === 'on' ? 'wifiarcs' : 'wifi', 1.35)) : null,
    b ? h('button', { 'data-stat': 'bt', 'data-state': !b.on ? 'off' : b.phones ? 'on' : 'none', 'aria-label': 'Bluetooth', onclick: btDlg }, ico('bluetooth', 1.15)) : null].filter(Boolean));
}
function btDlg() { const b = S.bluetooth || {}; sheet('Bluetooth', h('div', { class: 'muted' }, t(!b.on ? 'btOff' : b.phones ? 'btPhone' : 'btReady')), c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true }); }
// lvl: how short. 1 no box name, 2 no normal temperature, 3 battery without its time, 4 no "Ready", 5 updates and cloud as signs,
// 6 warnings as a sign with their number, 7 the work as a percentage, 8 (phones) no logo, and no temperature next to its own warning. What is wrong or running never disappears.
function fillTop(p, offline, lvl) {
  if (offline) { p.append(h('span', { class: 'pill bad' }, ico('warn'), ' ' + t('noConn'))); return; }
  if (S.pairing && KIOSK) p.append(h('span', { class: 'pill good', 'data-pairing': S.pairing }, ico('bluetooth'), ' ' + t('btCode') + ' ' + S.pairing.slice(0, 3) + ' ' + S.pairing.slice(3)));
  { const j = S.job, busy = S.running || (j && ['planning', 'copying', 'verifying', 'mirror'].includes(j.state));
    // when a backup is over its result stays until the card is taken out
    const over = !busy && j && ['done', 'failed', 'stopped'].includes(j.state) && jobStays(j);
    const good = over && j.state === 'done' && j.report && j.report.complete, st = busy ? 'busy' : !over ? 'ready' : good ? 'done' : j.state === 'stopped' ? 'stopped' : 'failed';
    if (st === 'ready' && lvl >= 4 && !pillTask()) return fillRest(p, lvl);
    const pc = j && j.progress && j.progress.percent ? ' ' + Math.round(j.progress.percent) + '%' : '';
    const tx = busy ? (j && j.state === 'verifying' ? t('pillCheck') : j && j.state === 'mirror' ? t('pillMirror') : t('stBusy')) + pc : t({ ready: 'stReady', done: 'pillDone', stopped: 'pillStopped', failed: 'pillFailed' }[st]);
    const wk = !busy && pillTask();
    if (wk) p.append(h('span', { class: 'pill tap warn', 'data-workpill': wk.id }, h('span', { class: 'dot' }), ' ' + (lvl >= 7 && wk.kind !== 'drive' ? '' : workName(wk)) + (wk.kind === 'drive' ? '' : ' ' + Math.floor(wk.percent || 0) + '%')));
    else p.append(h('span', { class: 'pill tap state ' + (st === 'failed' ? 'bad' : busy || st === 'stopped' ? 'warn' : 'good'), 'data-state': st }, over ? ico(good ? 'check' : 'warn') : h('span', { class: 'dot' }), ' ' + (lvl < 7 ? tx : busy && pc ? pc.trim() : ''))); }
  fillRest(p, lvl);
}
function fillRest(p, lvl) {
  const word = x => lvl >= 5 ? '' : ' ' + x;
  { const c = S.cloud, j = S.job; if (c && c.state === 'sending' && !S.running && !(j && j.state === 'mirror') && !pillTask()) p.append(h('span', { class: 'pill tap good', 'data-cloud': 1 }, ico('cloud'), word(c.done + '/' + c.files))); }
  const up = updTask();
  if (up) p.append(h('span', { class: 'pill tap warn', 'data-update': 'running' }, ico('restart'), word(t('updating')) + ' ' + Math.round(up.percent || 0) + '%'));
  else if (S.update && S.update.error) p.append(h('span', { class: 'pill tap bad', 'data-update': 'failed' }, ico('warn'), word(t('updFailed'))));
  else if (S.update && S.update.pending) p.append(h('span', { class: 'pill tap warn', 'data-update': 'pending' }, ico('restart'), word(t('updRestart'))));
  else if (S.update && S.update.available) p.append(h('span', { class: 'pill tap good', 'data-update': 'available' }, ico('bolt'), word(t('updAvail'))));
  // all warnings share one pill: the worst one by name, "+1" when there are more, a tap explains them
  const w = warnings();
  if (w.length) p.append(h('span', { class: 'pill tap ' + (w[0].bad ? 'bad' : 'warn'), 'data-warn': w.map(x => x.id).join(' ') }, ico(w[0].icon), lvl >= 6 ? (w.length > 1 ? ' ' + w.length : '') : ' ' + w[0].text + (w.length > 1 ? ' +' + (w.length - 1) : '')));
  if (S.temp != null && (lvl < 2 || S.temp > 65 && (lvl < 8 || S.temp <= 75))) p.append(h('span', { class: 'pill' + (S.temp > 75 ? ' bad' : S.temp > 65 ? ' warn' : '') }, Math.round(S.temp) + '°C'));
  const b = S.battery;
  if (b && b.present) p.append(h('span', { class: 'pill ' + (b.level === 'critical' ? 'bad' : b.level === 'low' ? 'warn' : 'good') }, ico(b.state === 'charging' ? 'bolt' : 'battery'), ' ' + b.percent + '%' + (b.minutes != null && lvl < 3 ? ' · ' + Math.floor(b.minutes / 60) + ':' + String(b.minutes % 60).padStart(2, '0') : '')));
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

// The cover is invisible at once but stays a moment: the touch that woke the box must not press what is below.
function uncover() { const x = wakeEl; wakeEl = null; x.style.opacity = 0; setTimeout(() => x.remove(), 400); }
async function wakeUp() {
  if (!wakeEl) return;
  // the page is there at once, also when the box takes a moment to answer
  uncover(); if (S && S.power) { S.power.screen = 'on'; S.power.sleeping = false; }
  try { await api('screen/touch', {}); } catch (x) {}
  refresh();
}
let wakeEl = null, bigEl = null, cdEl = null;
function drawPowerLayers() {
  const pw = S.power || {};
  // sleeping screen: the first touch only wakes it
  if (KIOSK && (pw.screen === 'off' || pw.sleeping)) {
    if (!wakeEl) { wakeEl = h('div', { class: 'wake', onpointerdown: e => { e.preventDefault(); wakeUp(); } }); document.body.append(wakeEl); }
  } else if (wakeEl) uncover();
  if (pw.countdown > 0) {
    if (!cdEl) { cdEl = h('div', { class: 'scrim center', style: 'z-index:92' }); layer.append(cdEl); }
    cdEl.replaceChildren(h('div', { class: 'sheet' }, h('h2', null, t('powerOffIn')), h('div', { class: 'cd num' }, pw.countdown + ' s'),
      h('div', { class: 'row end' }, h('button', { class: 'btn primary', onclick: () => api('power', { action: 'cancel' }).then(refresh).catch(fail) }, t('cancel')))));
  } else if (cdEl) { cdEl.remove(); cdEl = null; }
}
function showBig(text) { if (!bigEl) { bigEl = h('div', { class: 'bigstate' }); document.body.append(bigEl); } if (bigEl.dataset.text === text) return; bigEl.dataset.text = text; bigEl.replaceChildren(...(CFG.logo === 'yws' ? [logoEl()] : []), h('div', { class: 'btext' }, text), h('i', { class: 'bline' }, h('i'))); }
// The large logo with a light that passes over it. The picture has its colour already and the light is painted on the leaves only:
// a coloured box cut out with a mask showed an outline on the real screen.
function logoEl() { const e = h('i', { class: 'ilogo' }, h('img', { src: '/yws-sage.png', alt: '' })); shine(e); return e; }
function shine(e) {
  const m = e.querySelector('img'), c = h('canvas'), x = c.getContext('2d'), t0 = performance.now(); e.append(c);
  const draw = now => {
    if (!e.isConnected && now - t0 > 500) return; requestAnimationFrame(draw); if (!m.complete || !m.naturalWidth || !e.offsetWidth) return;
    const w = Math.round(e.offsetWidth * devicePixelRatio), hh = Math.round(e.offsetHeight * devicePixelRatio); if (c.width !== w || c.height !== hh) { c.width = w; c.height = hh; }
    const at = ((Math.max(0, now - t0) / 1000) % 2.6) / 1.5 * 1.8 - 0.4; x.globalCompositeOperation = 'source-over'; x.clearRect(0, 0, w, hh); if (at > 1.35) return;
    x.drawImage(m, 0, 0, w, hh); x.globalCompositeOperation = 'source-in';
    const g = x.createLinearGradient((at - 0.26) * w, 0, (at + 0.26) * w, 0.1 * hh); for (const [p, a] of [[0, 0], [0.25, 0.2], [0.5, 0.85], [0.75, 0.2], [1, 0]]) g.addColorStop(p, 'rgba(246,248,232,' + a + ')');
    x.fillStyle = g; x.fillRect(0, 0, w, hh);
  };
  requestAnimationFrame(draw);
}
// Everything is closed: the logo goes out, then the power.
function sayBye() { showBig((bigEl && bigEl.dataset.text) || t('poweringOff')); bigEl.classList.add('bye'); }
// The start picture opens into Home: the line runs full, the logo flies to its place in the top bar. Nothing waits for it, the page can be used at once.
function openIntro() {
  const e = $('#intro'); if (!e) return; const l = e.querySelector('.ilogo'), m = $('#mark'), end = () => e.remove(); setTimeout(end, 2600);
  e.classList.add('i-full');
  setTimeout(() => { if (l && !m.hidden) { const a = l.getBoundingClientRect(), b = m.getBoundingClientRect(); l.style.transform = 'translate(' + (b.left + b.width / 2 - a.left - a.width / 2) + 'px,' + (b.top + b.height / 2 - a.top - a.height / 2) + 'px) scale(' + b.height / a.height + ')'; }
    e.classList.add('i-open'); document.body.classList.add('arrive'); setTimeout(() => { end(); document.body.classList.remove('arrive'); }, 900); }, 380);
}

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
  if (id === 'files' && tab !== 'files') { FS.from = tab; FS.hist = []; FS.loc = null; }
  tab = id; view = null; drawTabs();
  const v = $('#view'); v.replaceChildren();
  v.classList.remove('enter'); void v.offsetWidth; v.classList.add('enter');
  view = VIEWS[id](v) || {};
  if (S && view.status) view.status();
}

// ---------- copying and deleting in Files: percent, speed and time left, on every page ----------
const workTask = () => S && S.tasks.find(x => x.kind === 'copy' || x.kind === 'delete');
const pillTask = () => workTask() || (S && S.tasks.find(x => x.kind === 'drive'));
const workName = x => x.kind === 'drive' ? (driveUI ? driveUI.text : t('driveBusy')) : t(x.kind === 'copy' ? 'copying' : 'deleting');
// A window that is minimised flies into the pill in the top bar.
function minimise(el) { const p = $('#pills').getBoundingClientRect(), b = el.getBoundingClientRect(); el.style.transition = 'transform .17s ease-in,opacity .17s ease-in'; el.style.transform = 'translate(' + (p.right - 60 - b.left - b.width / 2) + 'px,' + (p.top + p.height / 2 - b.top - b.height / 2) + 'px) scale(.12)'; el.style.opacity = '.2'; }
// A long name in one line: the middle gives way, never the end with its number and ending.
function midName(e, name, n) { if (e.dataset.n === name) return; e.dataset.n = name; const at = Math.max(0, name.length - n); e.classList.add('mid'); e.replaceChildren(h('span', { class: 'trunc' }, name.slice(0, at)), h('span', { class: 'tail' }, name.slice(at))); return e; }
const lastPart = f => { const x = (f || '').split('/').pop(); return Math.min(24, x.length + 3); };
const workViews = new Set(), watched = new Map();
function workBox() {
  const el = (k, cls) => h('div', { class: cls, 'data-j': k });
  const e = h('div', { class: 'work', 'data-work': 1 }, h('div', { class: 'row between' }, el('label', 'heroT'), el('pct', 'pct num')), h('div', { class: 'bar thick' }, h('i', { 'data-j': 'bar' })),
    h('div', { class: 'facts' }, el('speed', 'num'), el('files', 'num'), el('eta', 'num')), el('current', ''), el('size', 'small muted num'));
  const set = (k, v) => { const x = e.querySelector('[data-j=' + k + ']'); if (x.textContent !== v) x.textContent = v; };
  e.show = x => {
    const p = x.progress || {}, pc = Math.min(100, x.percent || 0), copy = x.kind === 'copy';
    set('label', p.phase === 'verifying' ? t('verifying') : workName(x)); set('pct', Math.floor(pc) + '%'); e.querySelector('[data-j=bar]').style.transform = 'translateX(' + (pc - 100) + '%)';
    set('speed', copy ? mbps(p.speed || 0) + ' ' + t('speed') : ''); set('files', copy ? (p.done_files || 0) + ' ' + t('of') + ' ' + (p.total_files || 0) + ' ' + t('files_') : x.done + ' ' + t('of') + ' ' + x.total);
    set('eta', copy && p.eta >= 0 ? dur(p.eta) + ' ' + t('eta') : ''); midName(e.querySelector('[data-j=current]'), (p.current || '').split('/').pop(), 14); set('size', copy && x.total ? bytes(x.done) + ' ' + t('of') + ' ' + bytes(x.total) : '');
  };
  return e;
}
const stopWork = x => confirmDlg(t('stopCopyQ'), t('stopCopyText'), t('stop_'), true, () => api('tasks/stop', { id: x.id }).then(refresh).catch(fail));
// The window of a running copy; it can be hidden, the copy goes on and stays visible in the top bar and on Home.
function workDlg(x, dest) {
  if (document.querySelector('.sheet .work')) return;
  const box = workBox(), body = h('div', null, box), btns = h('div', { class: 'row end' }); let s;
  const see = y => {
    if (y.id !== x.id) return;
    x = y; if (y.state === 'running') { box.show(y); return; }
    workViews.delete(see); const bad = y.state === 'failed', halt = y.error === 'stopped';
    body.replaceChildren(note(bad ? (halt ? 'warn' : 'bad') : 'good', bad ? (halt ? t('copyStopped') : t('copyFailed') + ' ' + y.error) : t(y.kind === 'copy' ? 'copyDone' : 'deleted_')), btns);
    btns.replaceChildren(...[dest && !bad ? h('button', { class: 'btn', 'data-act': 'opendest', onclick: () => { s.close(); openFiles(dest.medium, dest.path); } }, ico('folder'), t('openFolder')) : null, h('button', { class: 'btn primary', onclick: () => s.close() }, t('ok'))].filter(Boolean));
  };
  btns.append(...[x.can_stop ? h('button', { class: 'btn danger', 'data-act': 'stopwork', onclick: () => stopWork(x) }, ico('close'), t('stop_')) : null, h('button', { class: 'btn', 'data-act': 'hidework', onclick: () => { minimise(s.el); s.close(); } }, t('minim'))].filter(Boolean));
  see.open = true; box.show(x); workViews.add(see); body.append(btns);
  s = sheet(null, body, null, { center: true, sticky: true, onclose: () => workViews.delete(see) });
}
// Follows a task to its end and says how it went, wherever the user is by then.
function watchWork(x) { if (!watched.has(x.id)) watched.set(x.id, followWork(x)); return watched.get(x.id); }
async function followWork(x) {
  while (x.state === 'running') { await new Promise(r => setTimeout(r, 500)); try { x = await api('tasks?id=' + x.id); } catch (e) { if (e.message === 'unknown task') return x; } if (x.state === 'running') tellWork(x); }
  const open = [...workViews]; if (open.length) open.forEach(f => f(x)); else if (x.state === 'failed') toast(x.error === 'stopped' ? t('copyStopped') : t('copyFailed') + ' ' + x.error, true); else toast(t(x.kind === 'copy' ? 'copyDone' : 'deleted_'));
  refresh(); return x;
}
function tellWork(x) {
  if (!S) return; const i = S.tasks.findIndex(y => y.id === x.id); if (i < 0) S.tasks.push(x); else S.tasks[i] = x;
  workViews.forEach(f => f(x)); if (!DARK()) { drawTop(); if (view && tab === 'home' && view.status) view.status(); }
}

// ---------- HOME ----------
VIEWS.home = function (root) {
  const sc = h('div', { class: 'home' }); root.append(sc);
  let key = '', names = [];
  function status() {
    const sig = JSON.stringify([S.job, S.cards, S.backup_drive, S.transfer, S.last_backup, S.mirror_drive, S.tasks.length, lang]);
    if (S.job && S.job.state && ['copying', 'verifying', 'planning', 'mirror'].includes(S.job.state)) { drawJob(); return; }
    const wk = workTask(); if (wk) { drawWork(wk); return; }
    if (sig === key) return; key = sig; draw();
  }
  function drawWork(x) {
    let box = sc.querySelector('.work');
    if (!box) {
      box = workBox(); key = ''; box.classList.add('card', 'job');
      sc.replaceChildren(...[box, x.can_stop ? h('div', { class: 'bigbtns one' }, h('button', { class: 'btn xl danger', 'data-act': 'stopwork', onclick: () => { const y = workTask(); if (y) stopWork(y); } }, ico('close', 1.4), h('span', null, t('stop_')))) : null].filter(Boolean));
    }
    box.show(x);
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
        el('folder', ''), h('div', { class: 'names', 'data-j': 'names' }), el('drive', 'small muted trunc'));
      names = [];
      sc.append(card, h('div', { class: 'bigbtns one' }, h('button', { class: 'btn xl danger', 'data-act': 'stop', onclick: () => confirmDlg(t('confirmStop'), t('confirmStopText'), t('stopBackup'), true, () => api('backup/stop', {}).then(refresh).catch(fail)) }, ico('close', 1.4), h('span', null, t('stopBackup')))));
    }
    const set = (k, v) => { const e = card.querySelector('[data-j=' + k + ']'); if (e.textContent !== v) e.textContent = v; };
    const pc = Math.min(100, p.percent || 0);
    set('label', j.state === 'mirror' ? t('mirrorRunning') : j.state === 'verifying' ? t('verifying') : j.state === 'planning' ? t('planning') : t('copying'));
    set('pct', Math.floor(pc) + '%');
    card.querySelector('[data-j=bar]').style.transform = 'translateX(' + (pc - 100) + '%)';
    set('speed', mbps(p.speed || 0) + ' ' + t('speed'));
    set('files', (p.done_files || 0) + ' ' + t('of') + ' ' + (p.total_files || 0) + ' ' + t('files_'));
    set('eta', p.eta >= 0 ? dur(p.eta) + ' ' + t('eta') : '');
    midName(card.querySelector('[data-j=folder]'), folderName(j.folder), lastPart(j.folder)); { const d = [...S.drives, S.backup_drive].find(x => x && x.id === j.target) || (j.target ? null : S.backup_drive); set('drive', d ? d.name + ' · ' + bytes(d.free) + ' ' + t('free') : j.target_name || ''); }
    // the files, the one that is copied now first
    if (p.current && p.current !== names[0]) { names = [p.current].concat(names).slice(0, 3); card.querySelector('[data-j=names]').replaceChildren(...names.map(x => midName(h('div'), x.split('/').pop(), 14))); }
  }
  const tile = (icon, cls, key, val, fn, id) => h('button', { class: 'tile ' + cls, 'data-tile': id, onclick: fn }, h('span', { class: 'k' }, ico(icon), h('span', { class: 'trunc' }, key)), h('span', { class: 'v trunc' }, val));
  function draw() {
    const j = S.job, cs = cardsIn(), c0 = cs[0], many = cs.length > 1, bd = S.backup_drive, can = !!(c0 && bd && !S.running);
    // the result of the last run stays until another card is put in
    const over = j && ['done', 'failed', 'stopped'].includes(j.state) && jobStays(j);
    const pv0 = c0 && c0.preview && c0.preview.state === 'ready' ? c0.preview : null;
    // A card with nothing new on it: the next thing to do is to take it out. Never after a backup that failed or
    // was stopped (then the card must stay), and not while there are more cards.
    const broken = over && !(j.state === 'done' && j.report && j.report.complete);
    const nothingNew = can && !many && !(c0.known && c0.known.unfinished) && !broken && pv0 && pv0.new === 0 && pv0.already > 0;
    const un = can && !many && !(over && j.state === 'done') && c0.known && c0.known.unfinished || null; // stopped or cut short before: go on with the same names
    const title = un ? t('wasStopped') : nothingNew ? t('allSafe') : can ? t('readyTo') : !bd ? t('noDrive') : t('noCard');
    // the steps, one below the other: 1 where to, 2 what from
    const step = (ok, label, name, small, btn) => h('div', { class: 'check' }, h('i', { class: 'tick ' + (ok ? 'ok' : 'no') }, ico(ok ? 'check' : 'warn', 1.3)),
      h('div', { class: 'grow' }, h('div', { class: 'small muted trunc' }, label), h('div', { class: 'nmrow' }, h('span', { class: ok ? 'nm trunc' : 'hint' }, name), small ? h('span', { class: 'num' }, small) : null)), btn || null);
    const cardText = !c0 ? null : many ? null : pv0 ? (pv0.new ? pv0.new + ' ' + t('newShort') + ' · ' + bytes(pv0.new_bytes) : t('nothingNew')) + (un && pv0.new ? ' ' + t('left_') : '') : bytes(c0.used) + ' ' + t('used');
    const drives = () => { SYS.part = 'drives'; go('system'); };
    const hero = () => [h('div', { class: 'heroT trunc' }, title),
      step(!!bd, '1 · ' + t('backupDrive') + (bd && bd.cards_left != null ? ' · ' + cardsLeft(bd) : ''), bd ? bd.name : t('noDriveHint'), bd ? bytes(bd.free) + ' ' + t('free') : null, bd ? h('button', { class: 'btn small', 'data-act': 'drive', onclick: drives }, t('change')) : null),
      step(!!c0, '2 · ' + t('memCard') + (many ? ' · ' + cs.length + ' ' + t('cards_') : pv0 && pv0.already && pv0.new ? ' · ' + pv0.already + ' ' + t('alreadyDone') : ''), c0 ? cs.map(c => c.name).join(', ') : t('cardHintShort'), cardText)];
    const again = c0 && !many && c0.known && c0.known.known;
    const goOn = async e => { const b = e.currentTarget; b.disabled = true; try { await api('backup/start', { card_id: c0.id, client: un.client, event: un.event, crew: un.crew, card: un.card }); await refresh(); } catch (x) { b.disabled = false; fail(x); } };
    const btns = h('div', { class: 'bigbtns' + (c0 ? '' : ' one') }, un ? h('button', { class: 'btn xl primary', 'data-act': 'continue', onclick: goOn }, ico('play', 1.6), h('span', { class: 'trunc' }, t('continueBackup'), h('small', { class: 'trunc' }, [un.event, un.card].join(' / ')))) :
      h('button', { class: 'btn xl' + (nothingNew ? '' : ' primary'), 'data-act': 'start', disabled: c0 && !can, onclick: () => many || !c0 ? go('backup') : startWizard(c0.id) }, ico(c0 ? 'play' : 'plus', 1.6), h('span', { class: 'trunc' }, t(c0 ? 'startBackup' : 'newBackup'), again ? h('small', { class: 'trunc' }, [c0.known.client, c0.known.crew, c0.known.card].filter(Boolean).join(' / ') || t('knownShort')) : can && !many ? h('small', { class: 'trunc' }, '→ ' + bd.name) : null)),
      c0 ? h('button', { class: 'btn xl' + (nothingNew ? ' primary' : ''), 'data-act': 'eject', onclick: () => many ? ejectDlg() : confirmEject(c0) }, ico('eject', 1.4), h('span', null, t('ejectCard'))) : null);
    const lb = S.last_backup, tr = S.transfer || {}, tiles = h('div', { class: 'tiles' });
    if (over && bd) tiles.append(tile('drive', '', t('freeSpace'), bytes(bd.free), () => { SYS.part = 'drives'; go('system'); }, 'drive'));
    else tiles.append(tile(lb ? (lb.complete ? 'check' : 'warn') : 'clock', lb ? (lb.complete ? 'good' : 'bad') : '', t('lastShort'), lb ? fmtDate(lb.time) : t('never'), lb ? lastDlg : () => go('log'), 'last'));
    tiles.append(tile('copy', tr.active ? 'act' : tr.link ? 'good' : '', t('transferShort'), tr.active ? mbps(tr.mbps * 1e6) + ' MB/s' : tr.link ? t('connected') : t('noCable'), transferDlg, 'transfer'));
    if (S.mirror_ready && bd && !S.running) { const m = S.job && S.job.mirror;
      tiles.append(tile('drive', m ? (m.state === 'ok' ? 'good' : m.state === 'failed' ? 'bad' : '') : '', t('secondShort'), m && m.state === 'ok' ? t('complete') : m && m.state === 'failed' ? t('incomplete') : t('ready_'), () => confirmDlg(t('startMirror') + '?', m && m.error ? m.error : S.mirror_drive ? S.mirror_drive.name + ' · ' + bytes(S.mirror_drive.free) + ' ' + t('free') : '', t('startMirror'), false, () => api('backup/mirror', {}).then(refresh).catch(fail)), 'mirror')); }
    const main = over ? resultCard(j) : h('div', { class: 'card hero ' + (can ? 'ready' : 'wait'), 'data-hero': can ? 'ready' : 'wait' }, hero());
    main.append(tiles); sc.replaceChildren(main, btns);
  }
  const closeBtn = c => [h('button', { class: 'btn', onclick: c }, t('close'))];
  function lastDlg() {
    const lb = S.last_backup;
    sheet(t('lastBackup'), h('div', { class: 'pairs' }, note(lb.complete ? 'good' : 'bad', lb.complete ? t('complete') : t('incomplete')), lb.client ? [kv(t('client'), lb.client), kv(t('event'), lb.event), kv(t('crew'), lb.crew)] : null, kv(t(lb.client ? 'cardName' : 'fromDrive'), lb.card),
      kv(t('date'), fmtDate(lb.time)), kv(t('newFiles'), lb.new + ' (' + bytes(lb.bytes) + ')'), kv(t('alreadyDone'), lb.already), lb.missing ? kv(t('missN'), lb.missing) : null), c => [S.backup_drive ? h('button', { class: 'btn', 'data-act': 'check', onclick: () => { c(); openFiles(S.backup_drive.id, lb.folder); } }, ico('grid'), t('checkFiles')) : null, h('button', { class: 'btn', onclick: c }, t('close'))].filter(Boolean), { center: true });
  }
  function transferDlg() {
    const tr = S.transfer || {};
    sheet(t('transfer'), h('div', null, tr.link ? null : note('info', t('cableOut')), h('div', { class: 'lead' }, t('transferHint')),
      h('div', { class: 'addr' }, tr.share || tr.smb_url || tr.addr || '–'), tr.link && tr.link_mbps ? h('div', { class: 'small muted' }, t('cableSpeed') + ': ' + Math.round(tr.link_mbps / 8) + ' MB/s') : null), closeBtn, { center: true });
  }
  function ejectDlg() {
    const s = sheet(t('ejectCard'), h('div', { class: 'list' }, cardsIn().map(c => h('div', { class: 'item' }, h('div', { class: 'grow' }, h('b', { class: 'trunc blk' }, c.name), h('div', { class: 'small muted' }, bytes(c.used) + ' ' + t('used'))),
      h('button', { class: 'btn', onclick: () => { s.close(); confirmEject(c); } }, ico('eject'), t('eject'))))), closeBtn, { center: true });
  }
  return { status };
};
function resultCard(j) {
  const r = j.report, ok = j.state === 'done' && r && r.complete;
  const title = j.state === 'stopped' ? t('stopped') : ok ? t('finished') : t('failedBackup');
  return h('div', { class: 'card result ' + (ok ? 'good' : 'bad') },
    h('div', { class: 'row between' }, h('div', { class: 'big trunc' }, ico(ok ? 'check' : 'warn'), ' ' + title), (j.target || S.backup_drive) && j.folder && j.state !== 'failed' ? h('button', { class: 'btn small', 'data-act': 'check', onclick: () => openFiles(j.target || S.backup_drive.id, j.folder) }, ico('grid'), t('files')) : null),
    h('div', { class: 'clamp' }, folderName(j.folder)),
    r ? h('div', null, h('div', { class: 'clamp' }, ok ? t(j.method === 'usb' ? 'usbSafe' : 'safeFormat') : '', (r.missing && r.missing.length) ? t('missN') + ': ' + r.missing.length + '. ' + t('dontFormat') + ' ' : '', (r.errors && r.errors.length) ? t('errN') + ': ' + r.errors.length + '. ' : ''),
      h('div', { class: 'small muted' }, r.copied + ' ' + t('copiedN') + ' (' + bytes(r.copied_bytes) + ')' + (r.already ? ' · ' + r.already + ' ' + t('alreadyDone') : ''))) : (j.error ? h('div', { class: 'clamp' }, j.error) : null));
}
const cardsLeft = d => t('cardsLeft').replace('{n}', d.cards_left);
const healthRow = d => { const x = d.health; return x ? h('div', { class: 'row between small num', 'data-health': x.status }, h('span', { class: 'muted' }, t('health')), badge(x.status === 'ok' ? 'good' : 'bad', [x.status === 'ok' ? 'OK' : t('healthBad'), x.temp_c ? x.temp_c + ' °C' : '', x.wear_percent ? t('worn').replace('{n}', x.wear_percent) : ''].filter(Boolean).join(' · '))) : null; };
function storageRow(d) {
  const pct = d.total ? Math.round(d.used / d.total * 100) : 0;
  return h('div', { class: 'storage' }, h('div', { class: 'row between' }, h('b', { class: 'trunc' }, d.name), badge(d.kind === 'backup' ? 'accent' : '', kindName(d))),
    h('div', { class: 'bar' + (pct > 92 ? ' bad' : '') }, h('i', { style: 'width:' + pct + '%' })),
    h('div', { class: 'row between small muted num' }, h('span', null, bytes(d.free) + ' ' + t('free') + ' ' + t('of') + ' ' + bytes(d.total)), h('span', null, fsName(d.fstype) + (d.read_only ? ' · ' + t('readOnly') : ''))),
    d.cards_left != null ? h('div', { class: 'small muted num' }, cardsLeft(d)) : null, healthRow(d));
}
function confirmEject(c) { confirmDlg(t('ejectCard') + '?', c.name + '. ' + t('ejectText'), t('eject'), false, () => api('drives/eject', { id: c.id }).then(() => { toast(t('ejected')); refresh(); }).catch(fail)); }

// ---------- BACKUP wizard ----------
// `from` is the page behind its first Back button
function startWizard(cardId, from) { tab = 'backup'; drawTabs(); const v = $('#view'); v.replaceChildren(); view = wizard(v, cardId, from || 'home'); }
VIEWS.backup = function (root) {
  if (S && S.running) { go('home'); return; }
  const sc = scroller(); root.append(sc);
  let how = '', src = null, key = ''; // the method that is open, and the USB drive that was picked
  const usb = () => [...S.drives.filter(d => d.kind !== 'backup'), ...cs_()].filter((d, i, a) => d.mounted && a.findIndex(x => x.id === d.id) === i), cs_ = cardsIn;
  const draw = () => {
    if (how === 'card') return cards();
    if (how === 'usb') return usbPage();
    const us = usb(), c = S.camera || {}, names = l => l.map(x => x.name).join(', ');
    const row = (id, icon, name, hint, on, fn) => h('button', { class: 'method', 'data-method': id, onclick: fn }, h('span', { class: 'mhead' }, h('i', { class: 'mico' + (on ? ' on' : '') }, ico(icon, 1.3)), h('b', null, name)), h('span', { class: 'mhint small' + (on ? ' on' : '') }, hint));
    sc.replaceChildren(h('h2', { class: 'mtitle' }, t('howBackup')), h('div', { class: 'methods' },
      row('card', 'card', t('memCard'), cs_().length ? names(cs_()) : t('cardHintShort'), cs_().length, () => { if (cs_().length === 1) startWizard(cs_()[0].id, 'backup'); else { how = 'card'; draw(); } }),
      row('usb', 'drive', t('anyUSB'), us.length ? names(us) : t('usbHint'), us.length, () => { how = 'usb'; src = us.length === 1 ? us[0].id : null; draw(); }),
      row('camera', 'camera', t('mCamera'), c.on ? t('mCameraOn') + (c.received ? ' · ' + c.received + ' ' + t('files_') : '') : t('mCameraOff'), c.on, cameraDlg),
      row('cloud', 'cloud', t('mCloud'), c.cloud ? t('mCloudOn') : t('mCloudOff'), c.cloud, cloudDlg)));
  };
  const top_ = (title, back) => h('div', { class: 'row between askrow' }, h('button', { class: 'btn small', 'data-act': 'back', onclick: back }, '‹ ' + t('back')), h('h2', { class: 'ask grow' }, title));
  const home_ = () => { how = ''; src = null; draw(); };
  const cards = () => { const cs = cs_();
    if (!cs.length) sc.replaceChildren(top_(t('memCard'), home_), h('div', { class: 'empty' }, h('b', null, ico('card', 2.4)), h('div', { class: 'big' }, t('noCard')), h('div', null, t('noCardHint'))));
    else sc.replaceChildren(top_(t('pickCard'), home_), h('div', { class: 'card list' }, cs.map(c => h('div', { class: 'item tap', onclick: () => startWizard(c.id, 'backup') }, h('div', { class: 'grow' }, h('b', null, c.name), h('div', { class: 'small muted' }, bytes(c.used))), '›')))); };
  let target = null, turn = 0;
  const usbPage = () => {
    const us = usb(), my = ++turn, s0 = us.find(d => d.id === src), bd = S.backup_drive;
    if (!us.length) return sc.replaceChildren(top_(t('anyUSB'), home_), h('div', { class: 'empty' }, h('b', null, ico('drive', 2.4)), h('div', { class: 'big' }, t('noUSB')), h('div', null, t('noCardHint'))));
    if (!s0) return sc.replaceChildren(top_(t('pickUSB'), home_), h('div', { class: 'card list' }, us.map(d => h('div', { class: 'item tap', 'data-src': d.id, onclick: () => { src = d.id; draw(); } }, h('div', { class: 'grow' }, h('b', null, d.name), h('div', { class: 'small muted' }, bytes(d.used) + ' ' + t('used'))), '›'))));
    const to = [bd, ...S.drives].filter((d, i, a) => d && d.id !== src && d.mounted && !d.read_only && a.findIndex(x => x && x.id === d.id) === i);
    if (!to.some(d => d.id === target)) target = to.length ? to[0].id : null;
    const count = h('div', { class: 'count' }, target ? t('counting') : t('noDriveHint')), start = h('button', { class: 'btn primary', id: 'go', disabled: !target }, ico('play', 1.2), t('startBackup'));
    start.onclick = async () => { start.disabled = true; try { await api('backup/usb', { source: src, target }); await refresh(); go('home'); } catch (e) { start.disabled = false; fail(e); } };
    const where = h('b', { class: 'trunc' }, 'USB › …');
    sc.replaceChildren(h('div', { class: 'card usbcard' }, count, h('div', { class: 'pairs' }, h('div', { class: 'pair' }, h('span', null, t('fromDrive')), h('b', { class: 'trunc' }, s0.name)), h('div', { class: 'pair' }, h('span', null, t('folder')), where)),
      h('div', { class: 'setlabel' }, t('toDrive')), h('div', { class: 'chips' }, to.map(d => h('button', { class: 'chip' + (d.id === target ? ' on' : ''), 'data-to': d.id, onclick: () => { target = d.id; draw(); } }, d.name, h('small', { class: 'muted' }, ' · ' + bytes(d.free) + ' ' + t('free')))))),
      h('div', { class: 'navbtns' }, h('button', { class: 'btn', 'data-act': 'back', onclick: () => us.length > 1 ? (src = null, draw()) : home_() }, '‹ ' + t('back')), start));
    if (target) api('backup/usb/preview?source=' + encodeURIComponent(src) + '&target=' + encodeURIComponent(target)).then(p => { if (my !== turn) return;
      where.textContent = folderName(p.folder); if (!p.fits || !p.new) start.disabled = true;
      count.replaceChildren(h('b', { class: 'num' }, p.new), h('div', null, h('div', null, t('willCopy') + ' (' + bytes(p.new_bytes) + ')'), h('div', { class: 'small ' + (p.fits ? 'muted' : 'warntext') }, p.fits ? p.already + ' ' + t('alreadyDone') : t('noRoom')))); }).catch(e => { if (my === turn) { count.textContent = e.message; start.disabled = true; } });
  };
  const sig = () => JSON.stringify([S.running, usb().map(d => [d.id, d.name]), S.backup_drive && S.backup_drive.id, how ? 0 : S.camera, lang]);
  draw(); key = sig();
  return { status: () => { if (S.running) return go('home'); if (sig() !== key) { key = sig(); draw(); } } };
};
function wizard(root, cardId, from) {
  const card = cardsIn().find(c => c.id === cardId);
  if (!card) { go('home'); return {}; }
  const known = card.known && card.known.known ? card.known : null;
  const v = { card_id: cardId, client: known ? known.client : '', event: '', crew: known ? known.crew : '', card: known ? known.card : '' };
  let steps = known ? ['event'] : ['client', 'event', 'crew', 'card'];
  let i = 0, lists = { clients: [], events: [], crews: [] };
  const sc = scroller(); root.append(sc);
  const back = () => { if (i === 0) go(from); else { i--; draw(); } };
  let sug0 = null;
  async function load() { try { lists = (await api('projects?client=' + encodeURIComponent(v.client || '') + '&event=' + encodeURIComponent(v.event || '') + '&crew=' + encodeURIComponent(v.crew || ''))).lists; } catch (e) {} }
  async function draw() {
    sc.replaceChildren();
    if (i >= steps.length) return confirmStep();
    const st = steps[i];
    await load();
    const items = (st === 'client' ? lists.clients : st === 'event' ? lists.events : st === 'crew' ? lists.crews : lists.cards) || [];
    const counts = (st === 'event' ? lists.event_cards : st === 'crew' ? lists.crew_cards : null) || {}, cardsOf = x => counts[x] ? ' · ' + (counts[x] === 1 ? t('card1') : counts[x] + ' ' + t('cards_')) : '';
    const titles = { client: t('pickClient'), event: t('pickEvent'), crew: t('pickCrew'), card: t('pickCardName') };
    sc.replaceChildren(...[
      h('div', { class: 'steps' }, steps.map((_, k) => h('i', { class: k <= i ? 'on' : '' }))),
      known ? note('info', h('div', null, h('b', null, t('knownCard')), h('div', { class: 'small' }, [known.client, known.crew, known.card].filter(Boolean).join(' › '))), steps.length > 1 ? null : h('button', { class: 'btn small', 'data-act': 'change', onclick: () => { steps = ['client', 'event', 'crew', 'card']; i = 0; draw(); } }, t('change'))) : null,
      h('div', { class: 'row between askrow' }, h('button', { class: 'btn small oskback', onclick: back }, '‹ ' + t('back')), h('h2', { class: 'ask grow' }, titles[st]), h('div', { class: 'muted small trunc' }, (steps.length > 1 ? t('step') + ' ' + (i + 1) + ' ' + t('of') + ' ' + steps.length : card.name))),
      i > 0 ? h('div', { class: 'trail' }, steps.slice(0, i).map((k, n) => h('button', { onclick: () => { i = n; draw(); } }, v[k]))) : null].filter(Boolean));
    const inp = h('input', { type: 'text', placeholder: st === 'event' ? t('newEvent') : t('newName'), autocomplete: 'off', value: v[st] || '', id: 'nm' });
    const chips = h('div', { class: 'chips' });
    const pick = val => { if (steps[i] !== st || !inp.isConnected) return; v[st] = val; i++; draw(); }; // a double tap must not skip a step
    const lp = S.last_project;
    if (i === 0 && !known && lp && lp.client && lp.event && lp.crew) sc.append(h('button', { class: 'btn wide same', 'data-same': 1, onclick: () => { v.client = lp.client; v.event = lp.event; v.crew = lp.crew; i = 3; draw(); } }, h('span', { class: 'trunc' }, t('sameAs') + ': ' + [lp.client, lp.event, lp.crew].join(' › '))));
    if (known && steps.length === 1 && known.event) sc.append(h('button', { class: 'btn same', 'data-same': 1, onclick: () => pick(known.event) }, h('span', { class: 'trunc' }, t('sameEvent') + ': ' + known.event)));
    const useTyped = () => { const x = inp.value.trim(); if (!x) return;
      // a typed name is kept at once, not only when the backup starts; the next step waits for it so that its list is right
      if (st === 'card') { pick(x); return; }
      api('projects', { kind: st, client: v.client, name: x }).catch(fail).then(() => pick(x)); };
    for (const x of items.slice(0, 24)) chips.append(h('button', { class: 'chip' + (v[st] === x ? ' on' : ''), onclick: () => pick(x) }, st === 'card' ? t('again') + ': ' + x : x, cardsOf(x) ? h('small', { class: 'muted' }, cardsOf(x)) : null));
    if (st === 'card') {
      let sug = 'Card 1';
      if (v.client && v.event && v.crew) { try { const r = await api('projects?client=' + encodeURIComponent(v.client) + '&event=' + encodeURIComponent(v.event) + '&crew=' + encodeURIComponent(v.crew)); sug = r.next_card || sug; } catch (e) {} }
      if (!inp.value || inp.value === sug0) inp.value = v.card = sug; // a name that was only suggested follows the crew
      sug0 = sug;
    }
    // what is typed stays when one goes back; Enter of a real keyboard goes on, "Done" on the screen only closes the keyboard
    inp.addEventListener('input', () => { v[st] = inp.value.trim(); });
    inp.addEventListener('keydown', e => { if (e.key === 'Enter' && e.isTrusted) useTyped(); });
    // a new event: its date is picked with buttons, the name typed behind it (or left out)
    const when = st !== 'event' ? null : h('button', { class: 'btn', 'data-act': 'date', onclick: () => eventDateDlg(inp.value, x => { inp.value = x + ' ' + inp.value.replace(STAMP, '').trim(); v.event = inp.value.trim(); }) }, ico('clock'), t('date'));
    sc.append(chips, h('div', { class: 'row newrow' }, h('label', { class: 'field grow' }, inp), when),
      h('div', { class: 'navbtns' },
        h('button', { class: 'btn', onclick: back }, '‹ ' + t('back')),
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
    sc.append(box, h('div', { class: 'navbtns' }, h('button', { class: 'btn', onclick: () => { i = steps.length - 1; draw(); } }, '‹ ' + t('back')), go_));
    for (let n = 0; n < 60; n++) {
      let p; try { p = await api('backup/preview?card=' + encodeURIComponent(cardId)); } catch (e) { break; }
      if (p.state === 'ready') { pvEl.replaceChildren(h('b', { class: 'num' }, p.new), h('div', null, h('div', null, t('willCopy') + ' (' + bytes(p.new_bytes) + ')'), h('div', { class: 'small muted' }, p.already + ' ' + t('alreadyDone')))); break; }
      if (p.state === 'error') { pvEl.textContent = p.error; break; }
      await new Promise(r => setTimeout(r, 500));
      if (!document.body.contains(go_)) return;
    }
  }
  draw();
  return { status: () => { if (!cardsIn().some(c => c.id === cardId)) { toast(t('mediumGone')); go('home'); } } };
}

// Two round buttons over a long page: to its first and its last line.
function jumper(root, sc, first, last) {
  const top = () => { sc.scrollTop = 0; }, end = () => { sc.scrollTop = sc.scrollHeight; };
  const j = h('div', { class: 'jump', hidden: true }, h('button', { 'data-jump': 'first', 'aria-label': t('jumpFirst'), onclick: first || top }, ico('totop', 1.3)), h('button', { 'data-jump': 'last', 'aria-label': t('jumpLast'), onclick: last || end }, ico('toend', 1.3)));
  root.append(j);
  return more => { j.hidden = !more && sc.scrollHeight < sc.clientHeight * 1.4; root.classList.toggle('jumps', !j.hidden); };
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
      jumper(root, sc)();
    } catch (e) { fail(e); }
  })();
};

// ---------- FILES ----------
const FS = { medium: null, path: '', sort: 'name', desc: false, find: '', select: false, sel: new Set(), hist: [], loc: null, from: 'home' }, PAGE = 200;
// How Files looks: the box keeps its own choice, a phone or computer keeps its own.
const keep = (k, v) => { if (KIOSK) return setCfg(k, v); try { localStorage.setItem(k, v); } catch (e) {} }, kept = k => { if (KIOSK) return CFG[k]; try { return localStorage.getItem(k); } catch (e) { return null; } };
const FVIEWS = [['large', 'one'], ['grid', 'grid'], ['small', 'dots'], ['list', 'rows']];
function openFiles(medium, path) { Object.assign(FS, { medium, path: path || '', find: '', select: false }); FS.sel.clear(); go('files'); }
VIEWS.files = function (root) {
  const sc = scroller(), foot = h('div', { class: 'footbar' }); root.append(sc, foot); // the buttons for a selection float over the list and never move
  const media = () => [S.backup_drive, S.mirror_drive, ...(S.cards || []), ...((S.drives || []).filter(d => d !== S.backup_drive))].filter(Boolean).filter((d, i, a) => a.findIndex(x => x.id === d.id) === i && d.mounted !== false);
  // `entries` are the loaded part of the folder, from number `start` on; both ends grow when they come into view
  let when = 0, entries = [], start = 0, total = 0, viewer = null, turn = 0, busy = false, matches = [], at = 0;
  let look = FVIEWS.some(x => x[0] === kept('files_view')) ? kept('files_view') : 'grid';
  { const o = kept('files_sort') || 'name'; FS.sort = o.replace('-', ''); FS.desc = o[0] === '-'; }
  const seen = new Map(), g = h('div', { class: 'files', 'data-look': look }), head = h('div', { class: 'fhead' }), upper = h('div', { class: 'edge' }), lower = h('div', { class: 'edge' });
  const jump = jumper(root, sc, () => start > 0 ? load(0) : (sc.scrollTop = 0), () => start + entries.length < total ? load(Math.max(0, total - PAGE), 'end') : (sc.scrollTop = sc.scrollHeight));
  const ask = (offset, limit, find) => api('files?opened=1&medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(FS.path) + '&sort=' + FS.sort + '&desc=' + (FS.desc ? 1 : 0) + '&offset=' + offset + '&limit=' + limit + (find ? '&find=' + encodeURIComponent(find) : ''));
  const name = () => (media().find(m => m.id === FS.medium) || {}).name || '/';
  let ab = new AbortController(); const drop = () => { ab.abort(); ab = new AbortController(); }; // small pictures nobody waits for any more must not hold up the next folder
  async function load(offset, to) {
    drop();
    const ms = media(), my = ++turn;
    if (!ms.length) { sc.replaceChildren(h('div', { class: 'empty' }, h('b', null, ico('card', 2.4)), t('noDrive'))); return; }
    if (!FS.medium || !ms.find(m => m.id === FS.medium)) { FS.medium = ms[0].id; FS.path = ''; }
    { const o = FS.loc; if (o && (o.m !== FS.medium || o.p !== FS.path)) { FS.hist.push(o); if (FS.hist.length > 60) FS.hist.shift(); } if (!o || o.m !== FS.medium || o.p !== FS.path) FS.loc = { m: FS.medium, p: FS.path }; }
    let l;
    try { l = await ask(offset || 0, PAGE); }
    catch (e) { fail(e); FS.path = ''; FS.loc = { m: FS.medium, p: '' }; l = { entries: [], total: 0 }; }
    if (my !== turn || !sc.isConnected) return;
    entries = l.entries || []; total = l.total || 0; when = l.mtime; start = l.offset || 0; entries.forEach(e => seen.set(e.name, e));
    g.replaceChildren(...entries.map(tile)); draw();
    if (to === 'end') sc.scrollTop = sc.scrollHeight; else if (to == null) sc.scrollTop = 0; else if (to.at != null) { const f = tileOf(to.at); sc.scrollTop = 0; if (f && f.getBoundingClientRect().bottom > sc.getBoundingClientRect().bottom - 8) show(to.at); else if (f) f.classList.add('hit'); } else show(to);
    fillUp();
  }
  async function more(d) { // d: 1 the files after the loaded ones, -1 the ones before
    const from = d > 0 ? start + entries.length : Math.max(0, start - PAGE), n = d > 0 ? PAGE : start - from, my = turn;
    if (busy || n <= 0 || (d > 0 && from >= total)) return false;
    busy = true;
    try {
      const l = await ask(from, n); if (my !== turn) return false;
      const es = l.entries || []; es.forEach(e => seen.set(e.name, e));
      if (d > 0) { entries = entries.concat(es); g.append(...es.map(tile)); }
      else { const was = sc.scrollHeight; entries = es.concat(entries); start = from; g.prepend(...es.map(tile)); sc.scrollTop += sc.scrollHeight - was; }
      edges(); return es.length > 0;
    } catch (e) { fail(e); return false; } finally { busy = false; }
  }
  const io2 = 'IntersectionObserver' in window ? new IntersectionObserver(() => fillUp(), { root: sc, rootMargin: '500px' }) : null;
  let sf = 0; sc.addEventListener('scroll', () => { if (!sf && (start > 0 || start + entries.length < total)) sf = setTimeout(() => { sf = 0; fillUp(); }, 120); }, { passive: true });
  async function fillUp() { // as long as an end of the loaded part is near the screen
    for (let n = 0; n < 6 && sc.isConnected; n++) {
      const r = sc.getBoundingClientRect();
      if (start + entries.length < total && lower.getBoundingClientRect().top < r.bottom + 500) { if (!await more(1)) return; }
      else if (start > 0 && upper.getBoundingClientRect().bottom > r.top - 500) { if (!await more(-1)) return; }
      else return;
    }
  }
  function edges() {
    upper.textContent = start > 0 ? '…' : ''; lower.textContent = start + entries.length < total ? '…' : '';
    const c = head.querySelector('.cnt'); if (c) c.textContent = total || '';
    jump(entries.length < total);
  }
  const tileOf = i => g.children[i - start];
  function show(i) { // brings file number i into view
    const f = tileOf(i); if (!f) return;
    g.querySelectorAll('.hit').forEach(x => x.classList.remove('hit')); f.classList.add('hit');
    sc.scrollTop += f.getBoundingClientRect().top - sc.getBoundingClientRect().top - head.offsetHeight - 12;
  }
  async function match(k) {
    if (!matches.length) return; at = (k + matches.length) % matches.length; const i = matches[at]; found();
    if (i >= start && i < start + entries.length) { show(i); fillUp(); } else await load(Math.max(0, i - 30), i);
  }
  function found() {
    const c = head.querySelector('.fcount'); if (!c) return;
    c.textContent = matches.length ? (at + 1) + ' / ' + matches.length : t('noMatch');
    head.querySelectorAll('[data-find]').forEach(b => { b.disabled = matches.length < 2; });
  }
  let ft = 0;
  async function search(v) {
    const had = !!FS.find; FS.find = v; matches = []; at = 0;
    if (!!v !== had) tools();
    if (!v) { g.querySelectorAll('.hit').forEach(x => x.classList.remove('hit')); return; }
    try { const l = await ask(0, 1, v); if (FS.find !== v) return; matches = l.matches || []; found(); match(0); } catch (e) { fail(e); }
  }
  const up = () => { FS.path = FS.path.split('/').slice(0, -1).join('/'); FS.sel.clear(); clearFind(); load(); };
  // Back: the folder shown before this one, with the place in it; before the first one the page Files was opened from
  function back() {
    const there = media(); let o; while ((o = FS.hist.pop()) && !there.some(m => m.id === o.m)); // a drive that is gone is left out
    if (!o) { go(FS.from || 'home'); return; }
    FS.loc = o; FS.medium = o.m; FS.path = o.p; FS.sel.clear(); clearFind();
    load(o.at > 0 ? Math.max(0, o.at - 30) : 0, o.at >= 0 ? { at: o.at } : undefined);
  }
  const clearFind = () => { FS.find = ''; matches = []; input.value = ''; };
  const input = h('input', { type: 'search', placeholder: t('search'), value: '' });
  FS.find = '';
  input.addEventListener('input', () => { clearTimeout(ft); ft = setTimeout(() => search(input.value.trim()), 250); });
  input.addEventListener('keydown', e => { if (e.key === 'Enter') match(at + 1); });
  input.addEventListener('blur', () => setTimeout(() => { if (FS.find && matches.length) show(matches[at]); }, 200)); // the keyboard is gone: there is room
  function crumbs() {
    const parts = FS.path.split('/'), c = h('div', { class: 'crumbs' }, h('button', { class: 'btn small', 'data-up': 1, 'aria-label': t('folderUp'), onclick: up }, ico('above')), h('button', { onclick: () => { FS.path = ''; FS.sel.clear(); clearFind(); load(); } }, name()));
    let acc = '';
    parts.forEach(p => { acc = acc ? acc + '/' + p : p; const to = acc; c.append(h('span', null, '›'), h('button', { onclick: () => { FS.path = to; FS.sel.clear(); clearFind(); load(); } }, p)); });
    c.append(h('span', { class: 'cnt num' }, total || ''));
    setTimeout(() => { c.scrollLeft = c.scrollWidth; });
    return c;
  }
  const btns = h('div', { class: 'row fbtns' });
  function tools() { // the field stays the same one, so that the keyboard stays open
    btns.replaceChildren(...(FS.find
      ? [h('span', { class: 'fcount num' }), h('button', { class: 'btn small', 'data-find': 'prev', onclick: () => match(at - 1) }, '‹'), h('button', { class: 'btn small', 'data-find': 'next', onclick: () => match(at + 1) }, '›'), h('button', { class: 'btn small', 'data-find-close': 1, onclick: () => { input.value = ''; search(''); } }, ico('close'))]
      : [h('button', { class: 'btn small', 'data-newfolder': 1, 'aria-label': t('newFolder'), onclick: () => newFolder(FS.medium, FS.path, reveal) }, ico('folderplus', 1.3)), h('button', { class: 'btn small', 'data-view': 1, onclick: viewDlg }, ico('grid'), t('view')), h('button', { class: 'btn small', onclick: () => pickMode(true) }, ico('select'), t('selectMode')), h('button', { class: 'btn small', 'data-info': 1, 'aria-label': t('infoBtn'), onclick: hereInfo }, ico('info'), h('span', null, t('infoBtn')))]));
    found();
  }
  const row = h('div', { class: 'row tools' }, h('button', { class: 'btn small fback', 'data-back': 1, 'aria-label': t('back'), onclick: back }, ico('up'), h('span', null, t('back'))), h('div', { class: 'grow' }, input), btns);
  function pickMode(on, first) { FS.select = on; FS.sel.clear(); if (first) FS.sel.add(first); g.querySelectorAll('.f').forEach(f => f.classList.toggle('sel', FS.sel.has(f._n))); draw(); }
  async function selectAll() {
    if (FS.sel.size === total) { FS.sel.clear(); } else { try { const l = await ask(0, 1000000); (l.entries || []).forEach(e => { seen.set(e.name, e); FS.sel.add(e.name); }); } catch (e) { return fail(e); } }
    g.querySelectorAll('.f').forEach(f => f.classList.toggle('sel', FS.sel.has(f._n))); draw();
  }
  function draw() {
    const top = sc.scrollTop, ms = media();
    if (FS.select) {
      const es = [...FS.sel].map(n => seen.get(n)).filter(Boolean), dirs = es.some(e => e.dir), sum = es.reduce((a, e) => a + (e.dir ? 0 : e.size), 0);
      head.replaceChildren(h('div', { class: 'row tools' }, h('b', { class: 'grow num' }, t('selected') + ': ' + FS.sel.size + (es.length && !dirs ? ' · ' + bytes(sum) : '')),
        h('button', { class: 'btn small', onclick: selectAll }, FS.sel.size === total && total ? t('selNone') : t('selAll')),
        h('button', { class: 'btn small primary', onclick: () => pickMode(false) }, t('done'))));
      foot.replaceChildren(actionBar());
    } else {
      if (row.parentNode !== head || head.querySelector('.crumbs') || FS.path) { head.replaceChildren(...[FS.path ? crumbs() : null, row].filter(Boolean)); tools(); }
      foot.replaceChildren();
    }
    root.classList.toggle('picking', FS.select);
    sc.replaceChildren(...[ms.length > 1 && !FS.select ? h('div', { class: 'subtabs' }, ms.map(m => h('button', { class: 'chip' + (m.id === FS.medium ? ' on' : ''), onclick: () => { FS.medium = m.id; FS.path = ''; FS.sel.clear(); clearFind(); load(); } }, m.name))) : null,
      head, entries.length ? null : h('div', { class: 'empty' }, h('b', null, ico('empty', 2.4)), t('noFiles')), upper, g, lower].filter(Boolean));
    if (io2) { io2.disconnect(); io2.observe(upper); io2.observe(lower); }
    sc.scrollTop = top; edges();
  }
  const rel = en => FS.path ? FS.path + '/' + en.name : en.name;
  function tile(en) {
    const th = h('div', { class: 'th' }, ico(en.dir ? 'folder' : en.kind === 'video' ? 'video' : en.kind === 'audio' ? 'audio' : en.kind === 'image' || en.kind === 'raw' ? 'card' : 'file', 2.2));
    if (!en.dir && (en.kind === 'image' || en.kind === 'raw' || en.kind === 'video')) lazyThumb(th, rel(en));
    const f = h('div', { class: 'f' + (FS.sel.has(en.name) ? ' sel' : ''), 'data-kind': en.dir ? 'dir' : en.kind, onclick: () => {
      if (FS.select) { FS.sel.has(en.name) ? FS.sel.delete(en.name) : FS.sel.add(en.name); f.classList.toggle('sel', FS.sel.has(en.name)); draw(); return; }
      if (en.dir) { if (FS.loc) FS.loc.at = start + entries.indexOf(en); FS.path = rel(en); clearFind(); load(); } else open(en);
    } }, th, h('div', { class: 'nm trunc' }, en.name), look === 'list' ? h('div', { class: 'inf num trunc' }, [en.dir ? t('folder') : (/\.([^.]+)$/.exec(en.name) || ['', ''])[1].toUpperCase(), en.dir ? '' : bytes(en.size), en.mtime > 0 ? fmtDate(en.mtime) : ''].filter(Boolean).join(' · ')) : null, en.new ? h('span', { class: 'tag' }, t('newTag')) : null, h('span', { class: 'ck' }, ico('check', 0.9)));
    f._n = en.name;
    const hold = e => { e.preventDefault(); if (!FS.select) pickMode(true, en.name); }; // a long press selects
    f.addEventListener('bbxhold', hold); f.addEventListener('contextmenu', hold);
    return f;
  }
  const io = 'IntersectionObserver' in window ? new IntersectionObserver(es => es.forEach(e => { if (e.isIntersecting) { io.unobserve(e.target); e.target._go && e.target._go(); } }), { root: sc, rootMargin: '200px' }) : null;
  function lazyThumb(el, p) {
    const sig = ab.signal;
    el._go = async () => {
      const url = '/api/v1/thumb?medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(p) + '&edge=' + (look === 'large' ? 480 : 240);
      for (let n = 0; n < 8; n++) {
        const r = await fetch(url, { signal: sig }).catch(() => null);
        if (sig.aborted) return;
        if (r && r.ok) { el.style.backgroundImage = 'url(' + URL.createObjectURL(await r.blob()) + ')'; el.replaceChildren(); return; }
        if (!r || r.status !== 503) return;
        await new Promise(x => setTimeout(x, 1500));
        if (!document.body.contains(el)) return;
      }
    };
    io ? io.observe(el) : el._go();
  }
  function setLook(k) { // at once, from what is loaded, and the file at the top stays there
    const line = () => head.getBoundingClientRect().bottom, i = sc.scrollTop > 10 ? [...g.children].findIndex(x => x.getBoundingClientRect().bottom > line() + 4) : -1;
    drop(); look = k; g.dataset.look = k; keep('files_view', k); g.replaceChildren(...entries.map(tile));
    if (i >= 0) sc.scrollTop += g.children[i].getBoundingClientRect().top - line() - 6;
    edges(); fillUp();
  }
  function viewDlg() {
    const s = sheet(t('view'), h('div', null, h('div', { class: 'looks' }, FVIEWS.map(([k, ic]) => h('button', { class: 'chip' + (look === k ? ' on' : ''), 'data-look': k, onclick: () => { s.close(); if (look === k) return; setLook(k); } }, ico(ic, 1.5), h('span', null, t('view_' + k))))),
      h('div', { class: 'setlabel' }, t('sort')), h('div', { class: 'chips' }, [['name', t('name')], ['date', t('date')], ['size', t('size')], ['type', t('ftype')]].map(([k, l]) => h('button', { class: 'chip' + (FS.sort === k ? ' on' : ''), 'data-sort': k, onclick: () => { if (FS.sort === k) FS.desc = !FS.desc; else { FS.sort = k; FS.desc = k === 'date' || k === 'size'; } s.close(); keep('files_sort', (FS.desc ? '-' : '') + k); clearFind(); load(); } }, l + (FS.sort === k ? (FS.desc ? ' ↓' : ' ↑') : ''))))), c => [h('button', { class: 'btn', onclick: c }, t('close'))]);
  }
  // the size of folders and files (paths), counted by the box
  // Name, place, date and size of what is selected, or of the open folder. Counting a big folder takes a moment, the rest is there at once.
  const place = p => { const d = media().find(x => x.id === FS.medium); return [d ? d.name : '', ...p.split('/').filter(Boolean)].filter(Boolean); };
  const hereInfo = () => sizeDlg([FS.path], null, { name: place(FS.path).pop(), at: place(FS.path).slice(0, -1).join(' › '), date: when });
  async function sizeDlg(paths, known, about) {
    const body = h('div', null, h('div', { class: 'big num' }, '…')), line = (k, v) => v ? h('div', { class: 'il' }, h('span', { class: 'muted' }, k), h('span', null, v)) : null;
    const s = sheet(about.name, h('div', { class: 'infodlg' }, line(t('place'), about.at), line(t('date'), about.date ? fmtDate(about.date) : ''), body), c => [h('button', { class: 'btn', onclick: c }, t('close'))]);
    const sum = Object.assign({ bytes: 0, files: 0, folders: 0 }, known); let err = '';
    for (const p of paths) {
      try {
        let tk = await api('files/size?medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(p));
        for (let n = 0; n < 80 && tk.state === 'running'; n++) { await new Promise(r => setTimeout(r, 500)); if (!body.isConnected) return; tk = await api('files/size?task=' + tk.id); }
        const r = tk.result; if (!r) { err = tk.error || ''; continue; }
        sum.bytes += r.bytes; sum.files += r.files; sum.folders += r.folders; sum.free = r.free; if (r.partial) sum.partial = true;
      } catch (e) { err = e.message; }
    }
    body.replaceChildren(...[h('div', { class: 'big num' }, bytes(sum.bytes)), h('div', { class: 'muted' }, sum.files + ' ' + t('filesCount') + ' · ' + sum.folders + ' ' + t('folders_') + (sum.partial ? ' +' : '')), sum.free != null ? h('div', { class: 'muted' }, bytes(sum.free) + ' ' + t('free')) : null, err ? h('div', null, err) : null].filter(Boolean));
  }
  function selInfo() {
    const es = [...FS.sel].map(n => seen.get(n)).filter(Boolean), fs = es.filter(e => !e.dir);
    sizeDlg(es.filter(e => e.dir).map(rel), { bytes: fs.reduce((a, e) => a + e.size, 0), files: fs.length, folders: es.length > 1 ? es.length - fs.length : 0 }, { name: es.length === 1 ? es[0].name : t('selected') + ': ' + es.length, at: place(FS.path).join(' › '), date: es.length === 1 ? es[0].mtime : 0 });
  }
  function actionBar() {
    const n = FS.sel.size;
    const run = async (op, extra) => { try { const tk = await api('files/op', Object.assign({ op, medium: FS.medium, paths: [...FS.sel].map(x => FS.path ? FS.path + '/' + x : x) }, extra)); FS.sel.clear(); tellWork(tk); workDlg(tk, op === 'copy' ? { medium: extra.dest_medium, path: extra.dest_path } : null); await watchWork(tk); if (tab === 'files' && root.isConnected) await load(); } catch (e) { fail(e); } };
    return h('div', { class: 'actionbar' },
      h('button', { class: 'btn small', onclick: () => newFolder(FS.medium, FS.path, reveal) }, t('newFolder')),
      h('button', { class: 'btn small', disabled: n !== 1, onclick: () => { const nm = [...FS.sel][0]; nameDlg(t('rename'), nm, v => api('files/op', { op: 'rename', medium: FS.medium, path: FS.path ? FS.path + '/' + nm : nm, name: v }).then(() => { FS.sel.clear(); load(); }).catch(fail)); } }, t('rename')),
      h('button', { class: 'btn small', disabled: !n, onclick: () => pickFolder(async (m, p) => run('copy', { dest_medium: m, dest_path: p })) }, t('copyTo')),
      h('button', { class: 'btn small', 'data-selsize': 1, onclick: () => n ? selInfo() : hereInfo() }, t('infoBtn')),
      h('button', { class: 'btn small danger', disabled: !n, onclick: () => confirmDlg(t('deleteQ'), t('selected') + ': ' + n + '. ' + t('deleteText'), t('delete_'), true, () => run('delete', {})) }, t('delete_')));
  }
  // Names that not every drive or computer can take are refused before the box tries; the window stays open to correct them.
  function newFolder(medium, path, then) {
    nameDlg(t('newFolder'), '', v => { if (/[\\/:*?"<>|]/.test(v) || /^\.|\.$/.test(v)) return t('badName'); api('files/op', { op: 'mkdir', medium, path, name: v }).then(() => then(v)).catch(e => toast(/exists/.test(e.message) ? t('nameTaken') : /read-only/.test(e.message) ? t('readOnly') : e.message, true)); });
  }
  async function reveal(n) { // shows the new folder in the list, wherever the sorting puts it
    clearFind(); tools();
    try { const l = await ask(0, 1, n); for (const i of (l.matches || []).slice(0, 40)) { const e = ((await ask(i, 1)).entries || [])[0]; if (e && e.name === n) return load(Math.max(0, i - 30), i); } } catch (e) { /* the list is shown anyway */ }
    load();
  }
  function nameDlg(title, val, cb) {
    const inp = h('input', { type: 'text', value: val, autocomplete: 'off', placeholder: title, 'data-names': 1, maxlength: 120 }), err = h('div', { class: 'small', style: 'color:var(--bad-text)' });
    const s = sheet(title, h('div', null, h('label', { class: 'field' }, inp), err), c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: () => { const x = inp.value.trim(); if (!x) return; const bad = cb(x); if (typeof bad === 'string') err.textContent = bad; else c(); } }, t('ok'))], { center: true });
    setTimeout(() => { inp.focus(); const dot = val.lastIndexOf('.'); inp.setSelectionRange(dot > 0 ? dot : val.length, dot > 0 ? dot : val.length); if (KIOSK) oskShow(); }, 50); // before the .jpg
  }
  function pickFolder(cb) {
    let m = FS.medium, p = '', cl = [];
    const from = FS.medium, picked = [...FS.sel].map(x => FS.path ? FS.path + '/' + x : x), card = (S.cards || []).some(c => c.id === from);
    if (!card) api('cloud').then(d => { cl = d.services.filter(x => x.in); if (cl.length) ld(); }).catch(() => {});
    const toCloud = async n => { s.close(); try { for (const x of picked) await api('cloud', { do: 'send', service: n, medium: from, path: x }); toast(t('clQueued')); FS.sel.clear(); FS.select = false; load(); } catch (e) { fail(e); } };
    const body = h('div'), s = sheet(t('chooseFolder'), body, c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: () => { c(); cb(m, p); } }, t('copyHere'))]);
    async function ld() {
      let l; try { l = await api('files?medium=' + encodeURIComponent(m) + '&path=' + encodeURIComponent(p) + '&limit=300'); } catch (e) { fail(e); return; }
      body.replaceChildren(h('div', { class: 'subtabs' }, media().map(x => h('button', { class: 'chip' + (x.id === m ? ' on' : ''), onclick: () => { m = x.id; p = ''; ld(); } }, x.name)), cl.map(x => h('button', { class: 'chip', 'data-tocloud': x.name, onclick: () => toCloud(x.name) }, ico('cloud'), '\u00a0' + CLOUDS[x.name]))),
        h('div', { class: 'small muted' }, '/' + p),
        h('div', { class: 'list' }, p ? h('div', { class: 'item tap', onclick: () => { p = p.split('/').slice(0, -1).join('/'); ld(); } }, ico('up', 1.4), h('span', { class: 'grow' }, t('back'))) : null,
          h('div', { class: 'item tap', 'data-newfolder': 'here', onclick: () => newFolder(m, p, n => { p = p ? p + '/' + n : n; ld(); }) }, ico('folderplus', 1.4), h('span', { class: 'grow' }, t('newFolder'))),
          (l.entries || []).filter(x => x.dir).map(x => h('div', { class: 'item tap', onclick: () => { p = p ? p + '/' + x.name : x.name; ld(); } }, ico('folder', 1.4), h('span', { class: 'grow trunc' }, x.name)))));
    }
    ld();
  }
  // One file on the whole screen; a swipe or the arrows go to the next one.
  function open(first) {
    let list = entries.filter(e => !e.dir), pos = list.indexOf(first), stop = () => {}, turn = 0;
    const stage = h('div', { class: 'stage' }), title = h('div', { class: 'grow trunc' });
    const close = viewer = () => { turn++; stop(); ov.remove(); viewer = null; };
    const dl = KIOSK ? h('span', { class: 'small muted num' }) : h('a', { class: 'btn small', style: 'text-decoration:none' }, ico('download'));
    const ov = h('div', { class: 'full' }, h('div', { class: 'bar2' }, h('button', { class: 'btn small', 'data-close': 1, onclick: close }, ico('close'), t('close')), title, dl), stage);
    const prev = h('button', { class: 'nav', style: 'left:0', onclick: () => step(-1) }, '‹'), next = h('button', { class: 'nav', 'data-next': 1, style: 'right:0', onclick: () => step(1) }, '›');
    const step = async d => {
      if (pos + d < 0 || pos + d >= list.length) { const cur = list[pos]; await more(d); if (!ov.isConnected) return; list = entries.filter(e => !e.dir); pos = list.indexOf(cur); }
      const np = pos + d; if (np >= 0 && np < list.length) { pos = np; show(); }
    };
    const urlOf = en => 'medium=' + encodeURIComponent(FS.medium) + '&path=' + encodeURIComponent(rel(en));
    const about = (en, why) => h('div', { class: 'about' }, ico(en.kind === 'video' ? 'video' : en.kind === 'audio' ? 'audio' : 'file', 2.6), h('b', null, en.name), h('div', { class: 'muted' }, [bytes(en.size), en.mtime ? fmtDate(en.mtime) : ''].filter(Boolean).join(' · ')), h('div', { class: 'muted' }, why));
    async function picture(en, edge, my) {
      for (let n = 0; n < 20 && my === turn; n++) {
        const r = await fetch('/api/v1/thumb?' + urlOf(en) + '&edge=' + edge).catch(() => null);
        if (r && r.ok) return URL.createObjectURL(await r.blob());
        if (!r || r.status !== 503) return null;
        await new Promise(x => setTimeout(x, 800));
      }
      return null;
    }
    async function showPicture(en, my) {
      const img = h('img', { alt: '' }), wait = h('div', { class: 'spin' }); let sharp = false;
      stage.prepend(img, wait);
      const put = u => { const old = img.src; img.src = u; if (old) URL.revokeObjectURL(old); };
      // the small picture of the folder at once, the sharp one as soon as it is ready
      picture(en, 240, my).then(u => { if (!u) return; if (my !== turn || sharp) URL.revokeObjectURL(u); else { img.classList.add('soft'); put(u); } });
      const u = await picture(en, 1600, my);
      if (my !== turn) { if (u) URL.revokeObjectURL(u); return; }
      sharp = true; wait.remove(); img.classList.remove('soft');
      if (u) { put(u); const nx = list[pos + 1]; if (nx && ['image', 'raw', 'heif'].includes(nx.kind)) fetch('/api/v1/thumb?' + urlOf(nx) + '&edge=1600').catch(() => null); } // the next one is ready then
      else if (!img.src) { img.remove(); stage.prepend(about(en, t('noPreview'))); }
    }
    function show() {
      stop(); stop = () => {}; const my = ++turn, en = list[pos], q = urlOf(en);
      title.textContent = en.name + ' · ' + bytes(en.size);
      if (KIOSK) dl.textContent = entries.length < total ? (start + entries.indexOf(en) + 1) + ' / ' + total : (pos + 1) + ' / ' + list.length; else { dl.href = '/api/v1/file?' + q + '&dl=1'; dl.setAttribute('download', en.name); }
      stage.replaceChildren(prev, next); prev.hidden = pos === 0 && start === 0; next.hidden = pos === list.length - 1 && start + entries.length >= total;
      if (['image', 'raw', 'heif'].includes(en.kind)) showPicture(en, my);
      else if (en.kind === 'video') {
        const own = () => { if (my === turn) stop = player(stage, q, () => stage.prepend(about(en, t('noPlay')))); };
        if (KIOSK) own(); else { const v = h('video', { src: '/api/v1/file?' + q, controls: true, autoplay: true }); v.onerror = () => { v.remove(); own(); }; stage.prepend(v); }
      } else if (en.kind === 'audio' && !KIOSK) stage.prepend(h('audio', { src: '/api/v1/file?' + q, controls: true, autoplay: true }));
      else if (en.kind === 'text') fetch('/api/v1/file?' + q, { headers: { Range: 'bytes=0-65535' } }).then(r => r.ok ? r.text() : Promise.reject()).then(x => { if (my === turn) stage.prepend(h('pre', { class: 'textview' }, x)); }).catch(() => { if (my === turn) stage.prepend(about(en, t('noPreview'))); });
      else stage.prepend(about(en, en.kind === 'audio' ? t('noSound') : t('noPreview')));
    }
    let sx = null;
    stage.addEventListener('bbxswipe', e => step(e.detail));
    stage.addEventListener('pointerdown', e => { sx = (KIOSK && e.pointerType !== 'mouse') || e.target.closest('input') ? null : e.clientX; });
    stage.addEventListener('pointerup', e => { if (sx != null && Math.abs(e.clientX - sx) > 60) step(e.clientX < sx ? 1 : -1); sx = null; });
    document.body.append(ov); show();
  }
  // A film as single pictures from the box: its browser has no video decoder. Returns the function that stops it.
  function player(stage, q, bad) {
    const cv = h('canvas'), wait = h('div', { class: 'spin' }), time = h('span', { class: 'num' }, '0:00'), all = h('span', { class: 'num' }, '');
    const bar = h('input', { type: 'range', min: 0, max: 1, step: 1, value: 0 }), btn = h('button', { class: 'btn small', 'data-play': 1 });
    const ctl = h('div', { class: 'play' }, btn, time, bar, all, h('span', { class: 'small muted' }, t('noSoundShort')));
    const mmss = x => { x = Math.max(0, Math.floor(x)); return Math.floor(x / 60) + ':' + String(x % 60).padStart(2, '0'); };
    let at = 0, len = 0, ac = null, dead = false, seek = 0;
    const face = () => btn.replaceChildren(ico(ac ? 'pause' : 'play', 1.2));
    const pause = () => { if (ac) { const x = ac; ac = null; x.abort(); } wait.remove(); face(); };
    async function run() {
      if (ac) { const x = ac; ac = null; x.abort(); }
      const me = ac = new AbortController(), from = at; let n = 0, buf = new Uint8Array(0), drawing = false;
      face(); stage.append(wait);
      try {
        const r = await fetch('/api/v1/play?' + q + '&from=' + from.toFixed(2), { signal: me.signal }); if (!r.ok) throw new Error('415');
        const rd = r.body.getReader();
        for (;;) {
          const { done, value } = await rd.read(); if (done || ac !== me) break;
          const b = new Uint8Array(buf.length + value.length); b.set(buf); b.set(value, buf.length); buf = b;
          let last = null;
          for (;;) { // "--ffmpeg / Content-type / Content-length: N / empty line / picture"
            const head = new TextDecoder('latin1').decode(buf.subarray(0, 200)), m = /Content-length: *(\d+)\r?\n\r?\n/i.exec(head); if (!m) break;
            const a = m.index + m[0].length, e = a + +m[1]; if (buf.length < e) break;
            last = buf.slice(a, e); buf = buf.slice(e); n++;
          }
          if (!last) continue;
          at = from + n / 25; time.textContent = mmss(at); bar.value = Math.floor(at);
          if (drawing) continue; // too slow for this one: take the next
          drawing = true; const u = URL.createObjectURL(new Blob([last], { type: 'image/jpeg' })), im = new Image();
          im.onload = () => { if (ac === me || !cv.width) { if (cv.width !== im.naturalWidth || cv.height !== im.naturalHeight) { cv.width = im.naturalWidth; cv.height = im.naturalHeight; } cv.getContext('2d').drawImage(im, 0, 0); wait.remove(); touched(); } URL.revokeObjectURL(u); drawing = false; };
          im.onerror = () => { URL.revokeObjectURL(u); drawing = false; }; im.src = u;
        }
        if (ac === me) { ac = null; wait.remove(); face(); if (!n && !from) throw new Error('empty'); if (n) at = 0; }
      } catch (e) { if (dead || me.signal.aborted) return; ac = null; wait.remove(); ctl.remove(); cv.remove(); bad(); }
    }
    btn.onclick = () => ac ? pause() : run();
    bar.oninput = () => { pause(); at = +bar.value; time.textContent = mmss(at); clearTimeout(seek); seek = setTimeout(run, 250); };
    stage.prepend(cv); stage.append(ctl);
    api('play?info=1&' + q).then(v => { len = v.seconds; bar.max = Math.max(1, Math.floor(len)); all.textContent = mmss(len); }).catch(() => {});
    run();
    return () => { dead = true; clearTimeout(seek); pause(); };
  }
  load();
  // a card was pulled out or put in: the page follows
  const sig = () => media().map(m => m.id + m.name).join('|'); let was = sig();
  return { status: () => {
    const s = sig(); if (s === was) return; was = s;
    if (FS.medium && media().some(m => m.id === FS.medium)) { if (!oskTarget) draw(); return; }
    FS.select = false; FS.sel.clear(); FS.path = ''; clearFind(); if (viewer) { viewer(); toast(t('mediumGone')); } load();
  } };
};

// ---------- SYSTEM ----------
const SYS = { part: 'status' };
VIEWS.system = function (root) {
  const sc = scroller(); root.append(sc);
  function draw() {
    sc.replaceChildren(h('div', { class: 'subtabs seg sysnav' }, [['status', 'status'], ['drives', 'drives'], ['settings', 'settings'], ['power', 'power']].map(([k, l]) => h('button', { class: 'chip' + (SYS.part === k ? ' on' : ''), 'data-part': k, onclick: () => { SYS.part = k; draw(); } }, t(l)))));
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
const askOff = () => confirmDlg(t('powerOffQ'), t('powerOffText'), t('powerOff'), true, () => api('power', { action: 'off' }).then(() => { }).catch(fail));
const askRestart = () => confirmDlg(t('restartQ'), t('restartText'), t('restart'), false, () => api('power', { action: 'reboot' }).then(() => showBig(t('restarting'))).catch(fail));
const PARTS = {
  status(b) {
    const bt = S.battery;
    if (S.under_voltage) b.append(note('bad', t('underVoltageText')));
    if (S.clock.suspect) b.append(note('warn', t('dateTimeSuspect'), h('button', { class: 'btn small', onclick: clockDlg }, t('setClock'))));
    b.append(h('div', { class: 'card pairs' }, kv(t('version'), S.version), kv(t('host'), S.hostname), kv(t('ipAddr'), (S.ips || []).join(', ') || t('noConn')), kv(t('uptime'), upText(S.uptime)), S.temp != null ? kv(t('temp'), Math.round(S.temp) + ' °C') : null, S.temp != null ? kv(t('fan'), !S.fan || !S.fan.present ? t('fanNone') : S.fan.percent === 0 ? t('fanOff') : S.fan.percent + ' %' + (S.fan.rpm ? ' · ' + S.fan.rpm + ' rpm' : '')) : null,
      bt && bt.present ? kv(t('battery'), bt.percent + '%' + (bt.state === 'charging' ? ' · ' + t('charging') : '') + (bt.minutes != null ? ' · ' + (bt.state === 'charging' ? t('fullIn') + ' ' + upText(bt.minutes * 60) : upText(bt.minutes * 60) + ' ' + t('eta')) : '')) : null,
      bt && bt.present ? kv(t('batteryNow'), bt.volts.toFixed(2) + ' V · ' + bt.watts.toFixed(1) + ' W') : null));
  },
  drives(b) {
    const all = [...(S.backup_drive ? [S.backup_drive] : []), ...(S.mirror_drive ? [S.mirror_drive] : []), ...S.drives.filter(d => d !== S.backup_drive && d !== S.mirror_drive), ...S.cards];
    const seen = new Set();
    for (const d of all) { if (seen.has(d.id)) continue; seen.add(d.id);
      b.append(h('div', { class: 'card' }, storageRow(d), h('div', { class: 'two three' },
        h('button', { class: 'btn', 'data-act': 'open', disabled: d.mounted === false, onclick: () => openFiles(d.id) }, ico('grid'), t('files')),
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
      btn('wifi', 'wifi', t('wifi'), wifiDlg),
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
        const up = h('div'); bx.append(up); updateCard(up);
        bx.append(row(t('updAutoCheck'), sw('update_auto_check')), row(t('updAutoInstall'), sw('update_auto_install')), row(t('updAutoRestart'), sw('update_auto_restart')), row(t('updChannel'), sel('update_channel', [['stable', 'Stable'], ['beta', 'Beta']])), h('div', { class: 'small muted' }, t('updAutoHint')));
      })),
      btn('language', 'globe', t('language'), () => window_(t('language'), bx => bx.append(row(t('language'), sel('language', [['en', 'English'], ['de', 'Deutsch'], ['es', 'Español'], ['fr', 'Français']]))))),
      btn('backup', 'drive', t('backup'), () => window_(t('backup'), bx => bx.append(row(t('backupDrive'), sel('backup_drive', dr())), row(t('deepVerify'), sw('deep_verify'))))),
      btn('cloud', 'cloud', 'Cloud', cloudDlg),
      btn('camera', 'camera', t('camTitle'), cameraDlg),
      btn('ftp', 'folder', t('transfer'), () => window_(t('transfer'), bx => {
        const ftpLine = h('div', { class: 'small muted' }), ftpErr = h('div', { class: 'small err' });
        const ftpShow = f => { f = f || {}; ftpLine.dataset.ftp = f.running ? 'on' : 'off'; ftpLine.textContent = f.running ? t('ftpRunning').replace('{p}', f.port) : t('ftpHint'); ftpErr.textContent = f.error || ''; };
        ftpShow(S.ftp);
        const ftpSw = h('div', { class: 'sw' + (CFG.ftp_enabled ? ' on' : ''), role: 'switch', 'data-sw': 'ftp', onclick: () => set('ftp_enabled', !CFG.ftp_enabled).then(async () => { ftpSw.classList.toggle('on', !!CFG.ftp_enabled); await new Promise(r => setTimeout(r, 200)); try { ftpShow((await api('status')).ftp); } catch (e) { } }) });
        bx.append(row(t('macMode'), sw('mac_mode')), h('div', { class: 'small muted' }, t('macHint')), row(t('ftpOn'), ftpSw), ftpErr, ftpLine);
      })),
    ];
    buttons.push(h('button', { class: 'btn', 'data-open': 'device', onclick: deviceDlg }, ico('info', 1.2), h('span', null, t('thisBox'))));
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
      h('button', { class: 'btn danger tall', id: 'poweroff', onclick: askOff }, ico('power', 1.3), t('powerOff')),
      h('button', { class: 'btn tall', onclick: askRestart }, ico('restart', 1.3), t('restart')))));
  }
};
// Date and time with + and -, in the time zone of the box; no typing.
// The box's time now, as a date whose UTC fields are the local ones.
function boxNow() {
  const base = clockBase ? clockBase.unix + Math.floor((Date.now() - clockBase.at) / 1000) : S.clock.unix, d = new Date((base + S.clock.offset) * 1000);
  d.setUTCSeconds(0); if (d.getUTCFullYear() < 2026) d.setUTCFullYear(2026); return d;
}
// Day, month, year (and time) with + and - above and below each value; changes d.
function datePicker(d, h24, time) {
  const pad = n => String(n).padStart(2, '0');
  let cols = [['day', () => d.getUTCDate(), n => d.setUTCDate(d.getUTCDate() + n)],
    ['month', () => d.toLocaleDateString(lang, { month: 'short', timeZone: 'UTC' }), n => { const x = d.getUTCDate(); d.setUTCDate(1); d.setUTCMonth(d.getUTCMonth() + n); d.setUTCDate(Math.min(x, new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 0)).getUTCDate())); }],
    ['year', () => d.getUTCFullYear(), n => { const x = d.getUTCDate(), m = d.getUTCMonth(); d.setUTCDate(1); d.setUTCFullYear(Math.max(2020, d.getUTCFullYear() + n)); d.setUTCDate(Math.min(x, new Date(Date.UTC(d.getUTCFullYear(), m + 1, 0)).getUTCDate())); }]];
  if (time) cols = cols.concat([['hour', () => h24 ? pad(d.getUTCHours()) : d.getUTCHours() % 12 || 12, n => d.setUTCHours(d.getUTCHours() + n)],
    ['minute', () => pad(d.getUTCMinutes()), n => d.setUTCMinutes(d.getUTCMinutes() + n)]]);
  if (time && !h24) cols.push(['ampm', () => d.getUTCHours() < 12 ? 'AM' : 'PM', () => d.setUTCHours((d.getUTCHours() + 12) % 24)]);
  const vals = cols.map(() => h('b')), show = () => cols.forEach((c, k) => { vals[k].textContent = c[1](); });
  const body = h('div', { class: 'picker' }, cols.map((c, k) => h('div', { 'data-pick': c[0] },
    h('button', { class: 'btn', 'aria-label': '+', onclick: () => { c[2](1); show(); } }, '+'), vals[k], h('button', { class: 'btn', 'aria-label': '-', onclick: () => { c[2](-1); show(); } }, '−'))));
  show(); return body;
}
function clockDlg() {
  const d = boxNow(), off = S.clock.offset;
  sheet(t('setClock'), datePicker(d, CFG.clock_24h, true), c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', 'data-act': 'setclock', onclick: async () => {
    try { await api('clock', { unix: Math.floor(d.getTime() / 1000) - off }); c(); refresh(); } catch (e) { fail(e); } } }, t('ok'))], { center: true });
}
// The date (and time) of an event. cb gets "2026-12-24 1830" or "2026-12-24": folders sort by it.
const STAMP = /^(\d{4})-(\d\d)-(\d\d)(?: (\d\d)(\d\d))?/;
function eventDateDlg(old, cb) {
  const d = boxNow(), m = STAMP.exec(old || ''), pad = n => String(n).padStart(2, '0'); let time = !m || !!m[4];
  if (m) d.setTime(Date.UTC(+m[1], m[2] - 1, +m[3], +(m[4] || 12), +(m[5] || 0))); else d.setUTCMinutes(0);
  const box = h('div'), draw = () => box.replaceChildren(h('div', { class: 'chips' }, h('button', { class: 'chip' + (time ? ' on' : ''), 'data-time': 1, onclick: () => { time = true; draw(); } }, t('withTime')), h('button', { class: 'chip' + (time ? '' : ' on'), 'data-time': 0, onclick: () => { time = false; draw(); } }, t('noTime'))), datePicker(d, (CFG || {}).clock_24h, time));
  draw();
  sheet(t('whenEvent'), box, c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', 'data-act': 'setdate', onclick: () => { c(); cb(d.getUTCFullYear() + '-' + pad(d.getUTCMonth() + 1) + '-' + pad(d.getUTCDate()) + (time ? ' ' + pad(d.getUTCHours()) + pad(d.getUTCMinutes()) : '')); } }, t('ok'))], { center: true });
}
// Names and passwords: shown, and changed with the pencil, on the box's own screen only.
async function credDlg() {
  let c; try { c = await api('credentials'); } catch (e) { fail(e); return; }
  const body = h('div'), app = t('appLogin'), tr = t('fileTransfer'), wf = t('ownWifi');
  const LINES = [[app, null], [t('user'), t('anyUser')], [t('password'), 'password'], [tr, null], [t('user'), 'smb_user'], [t('password'), 'smb_password']].concat(c.hotspot_ssid ? [[wf, null], [t('name'), 'hotspot_ssid'], [t('password'), 'hotspot_psk']] : []);
  const draw = () => { let head = ''; body.replaceChildren(...LINES.map(([label, key]) => {
    if (key === null) { head = label; return h('div', { class: 'loghead' }, label); }
    if (!(key in c)) return h('div', { class: 'logline' }, h('span', { class: 'muted' }, label), h('div', { class: 'grow' }, key));
    const title = head + ' · ' + label;
    return h('div', { class: 'logline' }, h('span', { class: 'muted' }, label), h('div', { class: 'grow pw' }, c[key]), h('button', { class: 'btn small', 'data-edit': key, onclick: () => editDlg(title, c[key], { hint: /user|ssid/.test(key) ? '' : t('pwRule') + (key === 'password' ? ' ' + t('pwApp') : ''), max: key === 'hotspot_ssid' ? 32 : key === 'smb_user' ? 31 : 63 }, async v => { c = await api('credentials', { [key]: v }); draw(); toast(t('saved')); }) }, t('change')));
  })); };
  draw(); sheet(t('loginTitle'), body, x => [h('button', { class: 'btn', onclick: x }, t('close'))]);
}
// One value with a field and Save; the window stays open and says why when the box does not take it.
function editDlg(title, val, o, save) {
  const inp = h('input', { type: 'text', value: val || '', autocomplete: 'off', autocapitalize: 'off', spellcheck: 'false', placeholder: title, maxlength: o.max || 60, id: 'editval' }), msg = h('div', { class: 'small muted' }, o.hint || '');
  let close; const go_ = async () => { const v = inp.value.trim(); if (!v && !o.empty) return; try { await save(v); close(); } catch (e) { msg.className = 'small err'; const k = 'e_' + e.message; msg.textContent = t(k) === k ? e.message : t(k); } };
  inp.addEventListener('keydown', e => { if (e.key === 'Enter') go_(); });
  sheet(title, h('div', null, h('label', { class: 'field' }, inp), msg), c => { close = c; return [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', 'data-act': 'saveval', onclick: go_ }, t('save'))]; }, { center: true });
  setTimeout(() => { inp.focus(); inp.setSelectionRange(inp.value.length, inp.value.length); if (KIOSK) oskShow(); }, 50);
}
// This box: its ID for service, and what is filled in when it is sold.
async function deviceDlg() {
  let r; try { r = await api('device'); } catch (e) { fail(e); return; }
  let d = r.device; const body = h('div');
  const date = v => v ? new Date(v + 'T00:00:00Z').toLocaleDateString(lang, { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }) : '';
  const put = async x => { d = (await api('device', Object.assign({ serial: d.serial, warranty_until: d.warranty_until, subscription: d.subscription }, x))).device; draw(); };
  const line = (label, v, key, edit) => h('div', { class: 'logline' }, h('span', { class: 'muted' }, label), h('div', { class: 'grow ' + (key ? '' : 'pw') }, v || h('span', { class: 'muted' }, t('notSet'))), key && KIOSK ? h('button', { class: 'btn small', 'data-edit': key, onclick: edit }, t('change')) : null);
  const draw = () => body.replaceChildren(line(t('deviceId'), d.id), line(t('model'), d.model || '–'),
    line(t('serialNo'), d.serial, 'serial', () => editDlg(t('serialNo'), d.serial, { empty: true }, v => put({ serial: v }))),
    line(t('warranty'), date(d.warranty_until), 'warranty', () => { const x = d.warranty_until ? new Date(d.warranty_until + 'T00:00:00Z') : boxNow(); sheet(t('warranty'), datePicker(x, false, false), c => [h('button', { class: 'btn', onclick: () => { c(); put({ warranty_until: '' }).catch(fail); } }, t('notSet')), h('button', { class: 'btn primary', 'data-act': 'savedate', onclick: () => { c(); put({ warranty_until: x.toISOString().slice(0, 10) }).catch(fail); } }, t('ok'))], { center: true }); }),
    line(t('subscription'), d.subscription, 'subscription', () => editDlg(t('subscription'), d.subscription, { empty: true }, v => put({ subscription: v }))),
    line(t('version'), r.version));
  draw(); sheet(t('thisBox'), body, x => [h('button', { class: 'btn', onclick: x }, t('close'))]);
}
// ---------- Wi-Fi ----------
const wifiSay = { 'wrong wifi password': 'wifiWrong', 'wifi does not answer': 'wifiNoAnswer', 'wifi gives no address': 'wifiNoAddr', 'wifi needs wpa3': 'wifiWpa3' };
let joining = false;
// ---------- cloud and cameras ----------
const CLOUDS = { onedrive: 'OneDrive', gdrive: 'Google Drive', dropbox: 'Dropbox' };
const boxAddr = () => 'http://' + (((S && S.ips) || [])[0] || (S && S.hostname) + '.local') + ':8080';
// A window that asks the box again every few seconds, but is only drawn when something is different and nobody types.
function liveDlg(title, get, draw, every) {
  const body = h('div', { class: 'col live' }); let key = '', on = true;
  const s = sheet(title, body, c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true, onclose: () => { on = false; } });
  const show = d => { const k = JSON.stringify(d); if (k === key || !on) return; key = k; const top = s.el.scrollTop; body.replaceChildren(...draw(d, act).filter(Boolean)); s.el.scrollTop = top; };
  const act = async (b, back) => { try { show(await api(get, b)); if (back) back(); } catch (e) { fail(e); } };
  const again = async () => { if (!on || !body.isConnected) return; if (!DARK() && !(body.contains(document.activeElement) && document.activeElement.matches('input'))) try { show(await api(get)); } catch (e) { } setTimeout(again, every || 2000); };
  again(); return s;
}
function cloudDlg() {
  liveDlg('Cloud', 'cloud', (d, act) => [
    h('div', { class: 'small muted' }, t('clHint')),
    ...d.services.map(x => cloudCard(x, act)),
    h('div', { class: 'setrow' }, h('div', { class: 'setlabel' }, t('clWhat')), h('div', { class: 'chips' }, [['jpg', t('clJpg')], ['all', t('clAll')]].map(([v, l]) => h('button', { class: 'chip' + (d.what === v ? ' on' : ''), 'data-what': v, onclick: () => act({ do: 'set', what: v }) }, l)))),
    h('div', { class: 'setlabel' }, t('clQueue')),
    d.now.state === 'waiting' && d.now.why ? note('info', t('cw_' + d.now.why)) : null,
    d.queue.length ? h('div', { class: 'card list' }, d.queue.slice(0, 12).map(j => h('div', { class: 'item', 'data-job': j.state }, h('div', { class: 'grow' }, h('b', { class: 'trunc blk' }, folderName(j.folder)),
      h('div', { class: 'small muted num' }, CLOUDS[j.service] + (j.files ? ' · ' + j.done + '/' + j.files + (j.state === 'sending' ? ' · ' + bytes(j.sent) + ' / ' + bytes(j.bytes) + (d.now.mbps ? ' · ' + d.now.mbps + ' MB/s' : '') : '') : '')),
      j.error ? h('div', { class: 'small err' }, j.error) : null, j.state === 'sending' ? h('div', { class: 'bar' }, h('i', { style: 'width:' + (j.bytes ? 100 * j.sent / j.bytes : 0) + '%' })) : null),
      j.state === 'failed' ? h('button', { class: 'btn small', 'data-retry': 1, onclick: () => act({ do: 'retry', job: j.id }) }, t('clRetry')) : badge(j.state === 'done' ? 'good' : 'warn', t('cs_' + j.state)),
      j.state === 'done' ? null : h('button', { class: 'btn small icon', 'data-drop': 1, 'aria-label': t('cancel'), onclick: () => act({ do: 'remove', job: j.id }) }, ico('close'))))) : h('div', { class: 'small muted' }, t('clNone')),
  ]);
}
function cloudCard(x, act) {
  const n = CLOUDS[x.name], g = x.sign_in, sp = x.space || {};
  const c = h('div', { class: 'card', 'data-service': x.name }, h('div', { class: 'row between' }, h('b', { class: 'grow' }, n),
    x.in ? h('button', { class: 'btn small', 'data-out': 1, onclick: () => confirmDlg(t('clSignOut') + '?', n + '. ' + t('clOutText'), t('clSignOut'), true, () => act({ do: 'out', service: x.name })) }, t('clSignOut'))
      : !x.app ? h('button', { class: 'btn small', 'data-setup': 1, onclick: () => cloudKeyDlg(x.name, act) }, t('clSetup'))
        : g ? null : h('button', { class: 'btn small', 'data-in': 1, onclick: () => act({ do: 'begin', service: x.name }) }, t('clSignIn'))));
  if (x.error) c.append(h('div', { class: 'small err' }, x.error));
  if (x.in) c.append(h('div', { class: 'opt' }, h('span', { class: 'grow' }, t('clAuto')), h('div', { class: 'sw' + (x.on ? ' on' : ''), role: 'switch', onclick: () => act({ do: 'set', service: x.name, on: !x.on }) })), sp.total ? h('div', { class: 'small muted num' }, bytes(Math.max(0, sp.total - sp.used)) + ' ' + t('free')) : null);
  else if (g && g.code) c.append(h('div', { class: 'signin' }, h('div', { class: 'small muted' }, t('clOpen')), h('b', null, g.url.replace(/^https:\/\/(www\.)?/, '')), h('div', { class: 'small muted' }, t('clType')), h('div', { class: 'big num code' }, g.code)));
  else if (g && KIOSK) c.append(h('div', { class: 'signin' }, h('div', { class: 'small muted' }, t('clPhone')), h('b', null, boxAddr()), h('div', { class: 'small muted' }, t('system') + ' › ' + t('settings') + ' › Cloud')));
  else if (g) {
    const inp = h('input', { type: 'text', autocomplete: 'off', placeholder: t('clPaste'), 'data-code': 1 });
    c.append(h('div', { class: 'signin' }, h('a', { class: 'btn', href: g.url, target: '_blank', rel: 'noopener noreferrer' }, t('clOpenBox')), h('label', { class: 'field' }, inp), h('button', { class: 'btn primary', 'data-act': 'code', onclick: () => { const v = inp.value.trim(); inp.blur(); if (v) act({ do: 'code', service: x.name, code: v }); } }, t('ok'))));
  }
  return c;
}
function cloudKeyDlg(name, act) {
  const id = h('input', { type: 'text', autocomplete: 'off', placeholder: t('clKey'), 'data-key-id': 1 }), sec = h('input', { type: 'text', autocomplete: 'off', placeholder: t('clSecret') });
  sheet(CLOUDS[name], h('div', { class: 'col' }, h('div', { class: 'small muted' }, t('clSetupText').replace('{s}', CLOUDS[name]) + (KIOSK ? ' ' + t('clEasier') + ' ' + boxAddr() : '')), h('label', { class: 'field' }, id), name === 'gdrive' ? h('label', { class: 'field' }, sec) : null),
    c => [h('button', { class: 'btn', onclick: c }, t('cancel')), h('button', { class: 'btn primary', onclick: () => { if (!id.value.trim()) return; c(); act({ do: 'app', service: name, id: id.value, secret: sec.value }); } }, t('save'))], { center: true });
}
function cameraDlg() {
  liveDlg(t('camTitle'), 'camera', d => {
    const sw = h('div', { class: 'sw' + (d.on ? ' on' : ''), role: 'switch', 'data-sw': 'camera', onclick: async () => { try { CFG = await api('settings', { camera_ftp: !d.on }); d.on = !d.on; sw.classList.toggle('on', d.on); } catch (e) { fail(e); } } });
    return [h('div', { class: 'opt' }, h('span', { class: 'grow' }, t('camOn')), sw), h('div', { class: 'small muted' }, t('camHint')),
      d.on && !d.drive ? note('warn', t('camNoDrive')) : null, S.ftp && d.on && S.ftp.error ? note('bad', S.ftp.error) : null,
      d.on ? h('div', { class: 'card pairs' }, kv(t('camServer'), ((S.ips || []).join(', ')) || t('noConn')), kv(t('camPort'), d.port), kv(t('camUser'), d.user), kv(t('camPass'), d.password), kv(t('camMode'), 'FTP'), kv(t('camPassive'), t('camYes'))) : null,
      d.on ? h('div', { class: 'small muted' }, 'Sony, Nikon, Canon: ' + t('camSteps')) : null,
      d.on ? h('div', { class: 'small muted' }, t('camOwn')) : null,
      d.received ? note('good', d.received + ' ' + t('camGot') + ' · ' + d.file) : null];
  });
}
function wifiDlg() { const body = h('div', { class: 'col' }); sheet(t('wifi'), body, c => [h('button', { class: 'btn', onclick: c }, t('close'))], { center: true }); wifiCard(body, true); }
async function wifiCard(box, first) {
  if (!box.childNodes.length) box.append(h('div', { class: 'card muted' }, '…'));
  let w; try { w = await api('wifi'); } catch (e) { fail(e); return; }
  const again = () => { if (box.isConnected) wifiCard(box); };
  const scan = async b => { if (b) { b.disabled = true; b.textContent = t('scanning'); } try { await api('wifi?scan=1'); } catch (e) {} if (!joining) again(); };
  const draw = () => {
    const card = h('div', { class: 'card' });
    if (!w.available) { card.append(h('div', { class: 'muted' }, t('noWifi'))); box.replaceChildren(card); return; }
    const own = h('div', { class: 'sw' + (w.hotspot_enabled ? ' on' : ''), role: 'switch', onclick: () => setCfg('hotspot_fallback', !own.classList.contains('on')).then(() => own.classList.toggle('on', !!CFG.hotspot_fallback)) });
    if (w.off) card.append(h('div', { 'data-wifioff': 1 }, note('warn', t(w.cable ? 'wifiOffCable' : 'wifiOffHand'), h('button', { class: 'btn small', 'data-act': 'wifion', onclick: async e => { e.target.disabled = true; try { await api('wifi/on', { on: true }); await new Promise(x => setTimeout(x, 3500)); } catch (x) { fail(x); } refresh(); scan(); } }, t('turnOn')))));
    if (w.hotspot) card.append(note('good', t('hotspotOn')));
    card.append(h('div', { class: 'list' }, (w.networks || []).map(n => h('div', { class: 'item' + (n.connected ? ' joined' : ''), 'data-net': n.ssid }, n.connected ? h('span', { style: 'color:var(--good-text)' }, ico('check', 1.3)) : null,
      h('div', { class: 'grow' }, h('div', { class: 'trunc' }, n.connected ? h('b', null, n.ssid) : n.ssid), h('div', { class: 'small muted' }, [n.connected ? t('connected') + (w.ip ? ' · ' + w.ip : '') : n.saved ? t('saved') : n.secure ? t('secured') : '', n.signal > -100 && n.signal ? t(n.signal > -60 ? 'sigGood' : n.signal > -72 ? 'sigOk' : 'sigWeak') : ''].filter(Boolean).join(' · '))),
      n.connected ? null : h('button', { class: 'btn small', 'data-act': 'join', onclick: () => joinDlg(n, again) }, t('connect')),
      n.saved ? h('button', { class: 'btn small', onclick: () => confirmDlg(t('forget') + '?', n.ssid, t('forget'), false, async () => { try { for (const x of (w.saved || []).filter(x => x.ssid === n.ssid)) await api('wifi/forget', { id: x.id }); } catch (e) { fail(e); } again(); refresh(); }) }, t('forget')) : null))));
    card.append(h('div', { class: 'opt' }, h('span', { class: 'grow' }, t('hotspot')), h('div', null, own)), h('div', { class: 'row end' }, h('button', { class: 'btn small', disabled: !!w.off || !!w.hotspot, onclick: e => scan(e.currentTarget) }, t('scan'))));
    box.replaceChildren(card);
  };
  draw();
  if (first && w.available && !w.off && !w.hotspot) scan(); // what was seen last is shown at once, the fresh list follows
}
// Joining: the window stays until the box really is on the network, or says why not. A saved or open network needs no second tap.
function joinDlg(n, done) {
  let ask = n.secure && !n.saved, busy = false, closed = false;
  const msg = h('div', { class: 'small', style: 'min-height:20px', 'data-join': 'idle' }), bar = h('div', { class: 'bar thick going', hidden: true }, h('i'));
  const inp = h('input', { type: 'password', placeholder: t('wifiPw'), autocomplete: 'off', maxlength: 63 }), field = h('label', { class: 'field', hidden: !ask }, inp);
  const say = (state, text) => { msg.dataset.join = state; msg.className = 'small ' + (state === 'bad' ? 'err' : 'muted'); msg.textContent = text; };
  const run = async () => {
    if (busy) return;
    if (ask && inp.value.length < 8) { say('bad', t('pwShort')); return; }
    const b = s.el.querySelector('.row.end .primary'); busy = joining = b.disabled = true; bar.hidden = false; say('busy', t('connecting'));
    if (KIOSK) { inp.blur(); oskClose(); }
    try { await api('wifi/connect', { ssid: n.ssid, psk: ask ? inp.value : '' }); joining = false; if (!closed) s.close(); toast(t('connectedTo') + ' ' + n.ssid); }
    catch (x) {
      const k = wifiSay[x.message], text = k ? t(k) : x.message; joining = false;
      if (closed) toast(n.ssid + ': ' + text, true); else say('bad', text);
      if (k === 'wifiWrong') { ask = true; field.hidden = false; }
    }
    busy = b.disabled = false; bar.hidden = true; refresh(); if (done) done();
  };
  const s = sheet(n.ssid, h('div', null, field, bar, msg), c => [h('button', { class: 'btn', onclick: c }, t('close')), h('button', { class: 'btn primary', 'data-act': 'dojoin', onclick: run }, t('connect'))], { center: true, onclose: () => { closed = true; } });
  inp.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); run(); } });
  if (ask) setTimeout(() => inp.focus(), 60); else run();
}
const setCfg = async (k, v) => { try { CFG = await api('settings', { [k]: v }); if (k === 'theme') theme(); } catch (e) { fail(e); } };

// ---------- control center: pulled down from the top bar on every page ----------
let cc = null;
function ccBuild() {
  const scrim = h('div', { class: 'ccscrim', onclick: () => ccClose() }), box = h('div', { class: 'cc' }), tiles = h('div', { class: 'cctiles' }), facts = h('div', { class: 'ccfacts num' });
  const br = h('input', { type: 'range', min: 5, max: 100, step: 5, value: CFG.brightness || 80, 'aria-label': t('brightness') }); let bt = 0;
  br.addEventListener('input', () => { clearTimeout(bt); bt = setTimeout(() => setCfg('brightness', +br.value), 120); });
  const tile = (id, icon, label, sub, on, fn, more) => h('div', { class: 'cctile' + (on ? ' on' : ''), 'data-tile': id }, h('button', { class: 'main', onclick: fn }, ico(icon, 1.35), h('span', { class: 'trunc' }, label), h('small', { class: 'trunc' }, sub || '')), more ? h('button', { class: 'more', 'aria-label': label, onclick: more }, '›') : null);
  const away = fn => () => { ccClose(); fn(); };
  let key = '';
  const draw = () => {
    const w = S.wifi || {}, tr = S.transfer || {}, b = S.battery, light = document.documentElement.dataset.theme === 'light';
    const k = JSON.stringify([w, tr.link, tr.active, cardsIn().map(c => c.id), light, CFG.hotspot_fallback, S.running, S.tasks.length, lang]);
    if (k !== key) {
      key = k;
      tiles.replaceChildren(...[
        tile('wifi', 'wifi', t('wifi'), w.joining ? t('connecting') : w.off ? t(w.cable ? 'ccCableOff' : 'ccOff') : w.hotspot ? t('ccOwn') : w.ssid || t('ccNoNet'), !w.off && w.available, w.available ? () => {
          const flip = () => api('wifi/on', { on: !!w.off }).then(refresh).catch(fail);
          if (!w.off && !KIOSK) confirmDlg(t('wifiOffQ'), t('wifiOffPhone'), t('turnOff'), true, flip); else flip();
        } : null, w.available ? away(wifiDlg) : null),
        tile('own', 'globe', t('ccOwn'), w.hotspot ? t('ccOnNow') : t(CFG.hotspot_fallback ? 'ccAuto' : 'ccOff'), CFG.hotspot_fallback, () => setCfg('hotspot_fallback', !CFG.hotspot_fallback).then(draw)),
        tile('theme', 'sun', t('look'), t(light ? 'light' : 'dark'), light, () => setCfg('theme', light ? 'dark' : 'light').then(draw)),
        cardsIn().length ? tile('eject', 'eject', t('ejectCard'), cardsIn().length > 1 ? cardsIn().length + ' ' + t('cards_') : cardsIn()[0].name, false, away(() => cardsIn().length > 1 ? go('home') : confirmEject(cardsIn()[0]))) : tile('files', 'folder', t('files'), '', false, away(() => go('files'))),
        KIOSK ? tile('sleep', 'clock', t('sleepNow'), '', false, away(() => setTimeout(() => api('power', { action: 'sleep' }).then(refresh).catch(fail), 350))) : null,
        tile('update', 'bolt', t('update'), S.version, false, away(updateDlg)),
        tile('restart', 'restart', t('restart'), '', false, away(askRestart)), tile('off', 'power', t('powerOff'), '', false, away(askOff))].filter(Boolean));
    }
    const f = S.backup_drive, txt = [tr.link ? t('ccCable') + (tr.active ? ' ' + Math.round(tr.mbps || 0) + ' MB/s' : '') : '', b && b.present ? t('battery') + ' ' + b.percent + '%' : '', S.temp != null ? Math.round(S.temp) + ' °C' : '', f ? f.name + ': ' + bytes(f.free) + ' ' + t('free') : ''].filter(Boolean).join('  ·  ');
    if (facts.textContent !== txt) facts.textContent = txt;
  };
  let sy = null; scrim.addEventListener('pointerdown', e => { sy = e.clientY; }); scrim.addEventListener('pointermove', e => { if (sy !== null && sy - e.clientY > 30) { sy = null; ccClose(); } });
  box.append(S.brightness != null || !KIOSK ? h('div', { class: 'ccbright' }, ico('sun', 1.3), br) : h('div'), tiles, facts, h('i', { class: 'grip' }));
  draw(); updViews.add(draw);
  // pushed up again: it follows the finger
  let y0 = null, dy = 0;
  box.addEventListener('pointerdown', e => { if (e.target !== br) { y0 = e.clientY; dy = 0; } });
  box.addEventListener('pointermove', e => { if (y0 === null) return; dy = Math.min(0, e.clientY - y0); if (dy < -8) { box.style.transition = 'none'; box.style.transform = 'translateY(' + dy + 'px)'; } });
  const up = () => { if (y0 === null) return; y0 = null; box.style.transition = ''; if (dy < -40) ccClose(); else box.style.transform = ''; };
  box.addEventListener('pointerup', up); box.addEventListener('pointercancel', up);
  box.addEventListener('click', e => { if (dy < -8) { e.stopPropagation(); e.preventDefault(); } }, true);
  document.body.append(scrim, box);
  return { box, scrim, end: () => updViews.delete(draw) };
}
function ccClose() {
  if (!cc) return; const c = cc; cc = null; c.end(); c.box.inert = true; /* the scrim still takes the end of the touch */ c.box.style.transition = ''; c.box.style.transform = 'translateY(-102%)'; c.scrim.style.opacity = 0; setTimeout(() => { c.box.remove(); c.scrim.remove(); }, 240);
}
function ccOpen() { if (cc || !S || !CFG) return; cc = ccBuild(); const b = cc.box; b.style.transition = 'none'; b.style.transform = 'translateY(-102%)'; void b.offsetHeight; b.style.transition = ''; b.style.transform = ''; }
{ const top = $('#top'); let y0 = null, dy = 0, t0 = 0, dragged = false;
  top.addEventListener('pointerdown', e => { if (e.button) return; y0 = e.clientY; dy = 0; t0 = performance.now(); dragged = false; });
  addEventListener('pointermove', e => {
    if (y0 === null) return; dy = e.clientY - y0;
    if (!dragged && dy > 8 && S && CFG && !cc) { dragged = true; cc = ccBuild(); cc.box.style.transition = 'none'; }
    if (dragged && cc) cc.box.style.transform = 'translateY(' + Math.min(0, dy - cc.box.offsetHeight) + 'px)';
  });
  const up = () => { if (y0 === null) return; const quick = dy / Math.max(1, performance.now() - t0) > 0.35; y0 = null; if (!dragged || !cc) return; cc.box.style.transition = ''; if (dy > 60 || quick) cc.box.style.transform = ''; else ccClose(); setTimeout(() => { dragged = false; }, 50); };
  addEventListener('pointerup', up); addEventListener('pointercancel', up);
  top.addEventListener('click', e => { if (dragged) { e.stopPropagation(); e.preventDefault(); } }, true);
  $('#clock').addEventListener('click', ccOpen); $('#grab').addEventListener('click', ccOpen); }

// ---------- drive maintenance: rename, check, repair, format ----------
let driveUI = null; // the drive work this page started: its window can be minimised to the pill
async function driveTask(action, d, extra, busyText) {
  let s = null; const wait = { close() { driveUI = null; if (s) s.close(); } };
  driveUI = { text: busyText, open() { if (s) return; s = sheet(busyText, h('div', null, h('div', { class: 'muted' }, d.name), h('div', { class: 'bar thick going' }, h('i'))), c => [h('button', { class: 'btn', 'data-act': 'hidework', onclick: () => { minimise(s.el); c(); } }, t('minim'))], { center: true, sticky: true, onclose: () => { s = null; } }); } };
  driveUI.open();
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
const updTask = () => S && S.tasks.find(x => x.kind === 'update');
const updViews = new Set(); // what shows the update now: drawn again with every status
const RING = 2 * Math.PI * 42;
// A ring that fills up; the percent or a picture in the middle.
function ring(kind, pct, icon) {
  const d = h('div', { class: 'ring ' + kind });
  d.innerHTML = '<svg viewBox="0 0 100 100" aria-hidden="true"><circle class="bg" cx="50" cy="50" r="42"/><circle class="fg" cx="50" cy="50" r="42" stroke-dasharray="' + RING.toFixed(1) + '" stroke-dashoffset="' + (RING * (1 - pct / 100)).toFixed(1) + '"/></svg>';
  d.append(icon ? h('span', null, ico(icon, 1.9)) : h('span', { class: 'num', 'data-pct': Math.round(pct) }, h('b', null, String(Math.round(pct))), h('small', null, '%')));
  return d;
}
// What changed, version by version.
// Once after the restart: updated, or the new version did not stay. It waits until nothing else is open.
let toldUpdate = false;
async function tellUpdate() {
  const n = S.update || {}; if (toldUpdate || !(n.updated || n.back) || cc || $('#layer').childNodes.length || !osk.hidden) return;
  toldUpdate = true;
  const list = n.updated ? await api('update/news').catch(() => []) || [] : [];
  let okd = false; // a new way to start the screen: only the button counts, not a blind tap beside it
  setTimeout(() => { const x = $('[data-told]'); if (x) x.closest('.sheet').classList.add('told'); });
  sheet(t(n.updated ? 'updDone' : 'updBack') + (n.updated ? ' ' + S.version : ''), h('div', { 'data-told': n.updated ? 'updated' : 'back' }, n.updated && n.eyes ? note('warn', t('updEyes')) : null, n.updated ? (list.length ? news(list) : h('div', { class: 'muted' }, t('upToDate'))) : h('div', { class: 'muted' }, t('updBackText').replace('%', n.other || ''))), c => [h('button', { class: 'btn primary', onclick: () => { okd = true; c(); } }, t('ok'))], { center: true, onclose: () => { if (n.eyes && !(okd && KIOSK)) { if (KIOSK) toldUpdate = false; return; } api('update/seen', { ok: okd }).catch(() => { }); } });
}
function news(list) {
  const by = new Map(); for (const e of list) { if (!by.has(e.version)) by.set(e.version, []); by.get(e.version).push(e); }
  return h('div', { class: 'news' }, h('h3', null, t('whatsNew')), [...by].map(([v, l]) => h('div', null, h('div', { class: 'ver' }, v), h('ul', null, l.map(e => h('li', null, h('b', null, e.title), e.text ? ': ' + e.text : ''))))));
}
// Everything about the update in one place: found, on its way, ready, failed. later: closes the window it is in.
async function updateCard(box, later) {
  const hero = h('div', { class: 'updhero' }), steps = h('div'), acts = h('div', { class: 'two' }), more = h('div'), card = h('div', { class: 'card update' }, hero, steps, acts, more);
  box.append(card);
  let last = '', found = null, looking = false, err = '';
  const btn = (act, label, fn, cls) => h('button', { class: 'btn tall ' + (cls || ''), 'data-act': act, onclick: fn }, label);
  const face = (r, title, sub, a) => {
    const old = hero.querySelector('.fg'), from = old && old.getAttribute('stroke-dashoffset');
    hero.replaceChildren(r, h('div', { class: 'grow' }, h('b', { class: 'big' }, title), h('div', { class: 'muted' }, sub)));
    const fg = hero.querySelector('.fg'); // the ring moves on from where it was
    if (from && fg) { const to = fg.getAttribute('stroke-dashoffset'); fg.setAttribute('stroke-dashoffset', from); void fg.getBoundingClientRect(); fg.setAttribute('stroke-dashoffset', to); }
    acts.className = a.length > 1 ? 'two' : 'col'; acts.replaceChildren(...a); acts.hidden = !a.length;
  };
  let shown = false;
  const mine = () => {
    if (card.isConnected && !card.closest('.closing')) shown = true; else if (shown) { updViews.delete(mine); return; }
    const tk = updTask(), n = S.update || {}, sig = JSON.stringify([tk, n, looking, found && found.latest, err, lang]);
    if (sig === last) return; last = sig;
    const lt = later ? [btn('later', t('later'), later)] : [], to = (found && found.latest) || n.latest || '', arrow = to && to !== S.version ? S.version + '  →  ' + to : t('installed') + ': ' + S.version;
    card.dataset.state = tk ? 'running' : n.pending ? 'ready' : n.error ? 'failed' : looking ? 'looking' : err ? 'offline' : found && found.available ? 'available' : 'latest';
    steps.replaceChildren();
    if (tk) {
      const at = Math.max(0, ['download', 'check', 'install'].indexOf(tk.stage)), names = [t('updDownload'), t('updCheck'), t('updInstall'), t('restart')];
      face(ring('run', tk.percent || 0), [t('updDownloading'), t('updChecking'), t('updInstalling')][at], tk.stage === 'download' && tk.total ? bytes(tk.done) + ' ' + t('of') + ' ' + bytes(tk.total) : arrow, later ? [btn('later', t('updHide'), later)] : []);
      steps.replaceChildren(h('div', { class: 'upsteps', 'data-stage': tk.stage || 'download' }, names.map((x, k) => h('div', { class: k < at ? 'ok' : k === at ? 'now' : '' }, h('i', null, k < at ? ico('check', .8) : String(k + 1)), h('span', null, x)))), h('div', { class: 'small muted updhint' }, t('updStay')));
    } else if (n.pending) face(ring('good', 100, 'check'), t('updReady'), h('span', null, arrow, h('br'), t('updReadyHint')), [...lt, btn('updrestart', t('restartNow'), restartGo, 'primary')]);
    else if (n.error) face(ring('bad', 100, 'warn'), t('updFailed'), h('span', { class: 'small' }, t('updFailedHint'), h('br'), n.error), [...lt, btn('install', t('tryAgain'), install, 'primary')]);
    else if (looking) face(ring('spin', 25, 'restart'), t('updLooking'), arrow, []);
    else if (err) face(ring('bad', 100, 'wifi'), t('updOffline'), h('span', { class: 'small' }, S.clock.suspect ? t('clockHint') : t('updOfflineHint'), h('br'), err), [...lt, btn('check', t('tryAgain'), check, 'primary')]);
    else if (found && found.available) face(ring('good', 100, 'download'), t('updAvail'), arrow, [...lt, btn('install', t('updNow'), install, 'primary')]);
    else face(ring('good', 100, 'check'), t('upToDate'), arrow, [...lt, btn('check', t('checkUpdate'), check)]);
    const list = found && found.whats_new || [];
    more.replaceChildren(...(list.length && !tk ? [news(list)] : []));
  };
  const restartGo = () => api('power', { action: 'reboot' }).then(() => showBig(t('updRestarting'))).catch(fail);
  let asked = false;
  async function install() {
    if (asked) return; asked = true;
    try { const tk = await api('update/install', {}); S.tasks = S.tasks.filter(x => x.kind !== 'update').concat(tk); S.update = Object.assign({}, S.update, { error: '' }); mine(); refresh(); } catch (e) { fail(e); }
    asked = false;
  }
  async function check() {
    if (looking) return; looking = true; err = ''; mine();
    try { found = await api('update'); err = found.error || ''; } catch (e) { err = e.message; }
    looking = false; mine();
  }
  updViews.add(mine); mine();
  check();
}
function updateDlg() { const s = sheet(null, h('div', { id: 'upddlg' }), null, { center: true }); s.el.classList.add('updsheet'); updateCard(s.el.querySelector('#upddlg'), s.close); }

// ---------- start ----------
async function boot() {
  { const l = $('#intro .ilogo'); if (l) shine(l); }
  try { CFG = await api('settings'); theme(); lang = CFG.language || 'en'; document.documentElement.lang = lang; } catch (e) {}
  drawTabs();
  await refresh();
  go('home');
  openIntro();
  connectWS();
  poll();
  if (KIOSK) document.addEventListener('pointerdown', touched, true);
  window.__bbx = { go, get S() { return S; } };
}
boot();
})();
