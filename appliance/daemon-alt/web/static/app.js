'use strict';
/* Backup Box UI. Vanilla JS, no dependencies, no network except the device's own API. */

// ---------- helpers ----------
const $ = (s, el = document) => el.querySelector(s);
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'text') el.textContent = v;
    else if (v === true) el.setAttribute(k, '');
    else el.setAttribute(k, v);
  }
  for (const kid of kids.flat()) if (kid != null && kid !== false) el.append(kid.nodeType ? kid : document.createTextNode(kid));
  return el;
}
const icon = (id, cls) => { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); if (cls) s.setAttribute('class', cls);
  const u = document.createElementNS('http://www.w3.org/2000/svg', 'use'); u.setAttribute('href', '#i-' + id); s.append(u); return s; };
const setText = (el, t) => { if (el && el.textContent !== String(t)) el.textContent = t; };

function fmtBytes(n) {
  if (n == null || isNaN(n)) return '–';
  const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0;
  while (n >= 1000 && i < u.length - 1) { n /= 1000; i++; }
  return (i === 0 ? n.toFixed(0) : n >= 100 ? n.toFixed(0) : n.toFixed(1)) + ' ' + u[i];
}
const fmtMBs = bps => ((bps || 0) / 1e6).toFixed(1);
function fmtETA(s) {
  if (s == null || s < 0) return '…';
  if (s < 10) return 'a few seconds';
  if (s < 60) return Math.round(s / 5) * 5 + ' s';
  const m = Math.floor(s / 60), r = Math.round(s % 60);
  if (m >= 60) return Math.floor(m / 60) + ' h ' + (m % 60) + ' min';
  return m + ' min ' + (m < 10 ? r + ' s' : '');
}
function fmt12h(ms, tzMin) {
  const d = new Date(ms + tzMin * 60000);
  let hr = d.getUTCHours(); const mi = d.getUTCMinutes(), ap = hr >= 12 ? 'PM' : 'AM';
  hr = hr % 12 || 12;
  return hr + ':' + String(mi).padStart(2, '0') + ' ' + ap;
}
function fmtDate12(iso, tzMin) { // "Dec 10, 2:41 PM"
  const t = Date.parse(iso); if (isNaN(t)) return '';
  const d = new Date(t + tzMin * 60000);
  const mon = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'][d.getUTCMonth()];
  return mon + ' ' + d.getUTCDate() + ', ' + fmt12h(t, tzMin);
}

// ---------- state ----------
const S = {
  st: null,            // latest status
  settings: null,
  view: 'home',
  local: false,
  clockBase: 0,
  history: null,
  pickedSource: null,
  form: { client: '', event: '', crew: '', card: '' },
  files: { path: '/', entries: null, error: null },
  setPage: null,       // settings sub page
  wifiList: null, wifiBusy: false, wifiSel: null,
  tf: { samples: [] },
  lastPhase: null,
  authed: false,
};

// ---------- API ----------
async function api(method, path, body) {
  const opt = { method, headers: { 'X-BBX': '1' }, credentials: 'same-origin' };
  if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
  const r = await fetch(path, opt);
  let data = null; try { data = await r.json(); } catch (_) {}
  if (r.status === 401) { showLogin(); throw new Error('login required'); }
  if (!r.ok) throw new Error((data && data.error) || ('HTTP ' + r.status));
  return data;
}
const act = async (fn, okMsg) => { try { const r = await fn(); if (okMsg) toast(okMsg, true); return r; } catch (e) { toast(e.message); return null; } };

let toastT = 0;
function toast(msg, info) {
  const t = $('#toast'); t.textContent = msg; t.className = 'toast' + (info ? ' info' : ''); t.hidden = false;
  clearTimeout(toastT); toastT = setTimeout(() => { t.hidden = true; }, 3500);
}

function confirmDialog({ title, body, ok = 'OK', cancel = 'Cancel', danger = false }) {
  return new Promise(res => {
    const m = $('#modal');
    const done = v => { m.hidden = true; m.replaceChildren(); res(v); };
    m.replaceChildren(h('div', { class: 'sheet', role: 'dialog' },
      h('div', { class: 'title' }, title), body ? h('div', { class: 'muted' }, body) : null,
      h('div', { class: 'btns' },
        h('button', { class: 'btn', onclick: () => done(false) }, cancel),
        h('button', { class: 'btn ' + (danger ? 'danger' : 'primary'), onclick: () => done(true) }, ok))));
    m.hidden = false;
  });
}

// ---------- drag scrolling (any .scroll area; mouse, pen and touch) ----------
(function dragScroll() {
  let el = null, startY = 0, startTop = 0, lastY = 0, lastT = 0, vel = 0, moved = false, raf = 0, pid = null;
  const THRESH = 6;
  function scrollable(t) { let e = t; while (e && e !== document.body) { if (e.classList && e.classList.contains('scroll')) return e; e = e.parentElement; } return null; }
  addEventListener('pointerdown', ev => {
    if (ev.target.closest('input[type=range], canvas.noscroll') || (ev.pointerType === 'mouse' && ev.button !== 0)) return;
    const s = scrollable(ev.target); if (!s) return;
    cancelAnimationFrame(raf);
    el = s; startY = lastY = ev.clientY; startTop = s.scrollTop; lastT = ev.timeStamp; vel = 0; moved = false; pid = ev.pointerId;
  }, { passive: true });
  addEventListener('pointermove', ev => {
    if (!el || ev.pointerId !== pid) return;
    const dy = ev.clientY - startY;
    if (!moved && Math.abs(dy) < THRESH) return;
    moved = true;
    el.scrollTop = startTop - dy;
    const dt = ev.timeStamp - lastT; if (dt > 0) vel = 0.8 * vel + 0.2 * ((lastY - ev.clientY) / dt);
    lastY = ev.clientY; lastT = ev.timeStamp;
  }, { passive: true });
  function end(ev) {
    if (!el || ev.pointerId !== pid) return;
    const s = el; el = null;
    if (moved) {
      // swallow the click that would follow a drag
      const stop = e => { e.stopPropagation(); e.preventDefault(); };
      addEventListener('click', stop, { capture: true, once: true });
      setTimeout(() => removeEventListener('click', stop, { capture: true }), 60);
      let v = vel * 16;
      const step = () => { if (Math.abs(v) < 0.3) return; s.scrollTop += v; v *= 0.95; raf = requestAnimationFrame(step); };
      raf = requestAnimationFrame(step);
    }
  }
  addEventListener('pointerup', end, { passive: true });
  addEventListener('pointercancel', end, { passive: true });
})();

// ---------- on-screen keyboard (device screen only; phones use their own) ----------
const OSK = (() => {
  const L = {
    abc: ['qwertyuiop', 'asdfghjkl', '^zxcvbnm<', '#_ .@-\n'],
    sym: ['1234567890', '-/:;()&@"', '^.,?!\'%+<', '#_ =*#\n'],
  };
  let mode = 'abc', shift = false, target = null;
  const root = () => $('#osk');
  function key(label, cls, fn) {
    const b = h('button', { class: 'k ' + (cls || ''), type: 'button', tabindex: '-1' }, h('span', {}, label));
    b.addEventListener('pointerdown', e => e.preventDefault()); // keep focus in the input
    b.addEventListener('click', e => { e.preventDefault(); fn(); });
    return b;
  }
  function type(ch) {
    if (!target) return;
    const t = target;
    t.setRangeText(ch, t.selectionStart ?? t.value.length, t.selectionEnd ?? t.value.length, 'end');
    t.dispatchEvent(new Event('input', { bubbles: true }));
    if (shift && mode === 'abc') { shift = false; draw(); }
  }
  function back() {
    if (!target) return;
    const t = target, a = t.selectionStart ?? t.value.length, b = t.selectionEnd ?? t.value.length;
    if (a !== b) t.setRangeText('', a, b, 'end'); else if (a > 0) t.setRangeText('', a - 1, a, 'end');
    t.dispatchEvent(new Event('input', { bubbles: true }));
  }
  function draw() {
    const r = root(); r.replaceChildren();
    for (const row of L[mode]) {
      const kr = h('div', { class: 'krow' });
      for (const c of row) {
        if (c === '^') kr.append(key(icon('shift'), 'wide' + (shift ? ' on' : ''), () => { shift = !shift; draw(); }));
        else if (c === '<') kr.append(key(icon('bksp'), 'wide', back));
        else if (c === '#') kr.append(key(mode === 'abc' ? '?123' : 'ABC', 'wide', () => { mode = mode === 'abc' ? 'sym' : 'abc'; draw(); }));
        else if (c === ' ') kr.append(key('space', 'space', () => type(' ')));
        else if (c === '\n') kr.append(key('Done', 'wide go', hide));
        else kr.append(key(shift && mode === 'abc' ? c.toUpperCase() : c, '', () => type(shift && mode === 'abc' ? c.toUpperCase() : c)));
      }
      r.append(kr);
    }
  }
  function show(input) { target = input; mode = 'abc'; shift = !input.value; draw(); root().hidden = false; setTimeout(() => input.scrollIntoView({ block: 'center' }), 30); }
  function hide() { root().hidden = true; if (target) target.blur(); target = null; }
  document.addEventListener('focusin', e => {
    if (!S.local) return;
    const t = e.target;
    if (t.matches && t.matches('input.in')) { t.setAttribute('inputmode', 'none'); show(t); }
  });
  document.addEventListener('focusout', e => { if (S.local && !document.activeElement?.matches?.('input.in')) setTimeout(() => { if (!document.activeElement || !document.activeElement.matches('input.in')) root().hidden = true; }, 50); });
  return { hide };
})();

// ---------- screens ----------
const NAV = [['home', 'Home', 'home'], ['backup', 'Backup', 'backup'], ['files', 'Files', 'files'], ['transfer', 'Transfer', 'transfer'], ['settings', 'Settings', 'settings']];
const views = {};
let curKey = null;

function go(view) {
  if (view !== S.view) { S.view = view; curKey = null; if (view === 'settings') S.setPage = null; OSK.hide(); }
  render();
}

function buildRail() {
  const r = $('#rail'); r.replaceChildren();
  for (const [id, label, ic] of NAV) {
    r.append(h('button', { 'data-nav': id, onclick: () => go(id), 'aria-label': label }, icon(ic), h('span', {}, label), h('i', { class: 'dot', hidden: true })));
  }
}

function render() {
  const st = S.st; if (!st) return;
  // top bar
  const bat = st.battery;
  const tb = $('#top-bat');
  tb.hidden = !bat.present; if (bat.present) { setText(tb, (bat.charging ? '⚡' : '') + bat.percent + '%'); tb.className = 'chip' + (bat.percent <= 10 && !bat.charging ? ' bad' : bat.percent <= 25 && !bat.charging ? ' warn' : ''); }
  const tt = $('#top-temp'); tt.hidden = st.temp_c == null;
  if (st.temp_c != null) { setText(tt, Math.round(st.temp_c) + '°C'); tt.className = 'chip' + (st.temp_c >= 80 ? ' bad' : st.temp_c >= 70 ? ' warn' : ''); }
  const tn = $('#top-net'); const ip = st.net.ips[0];
  tn.hidden = !ip && !st.wifi.hotspot; setText(tn, st.wifi.hotspot ? 'Hotspot' : (st.net.ethernet_up ? 'LAN' : 'Wi-Fi'));
  setText($('#top-title'), NAV.find(n => n[0] === S.view)[1]);
  // rail state
  for (const b of $('#rail').children) {
    const id = b.dataset.nav; b.setAttribute('aria-current', id === S.view ? 'page' : 'false');
    const dot = $('.dot', b); let on = false, busy = false;
    if (id === 'backup') { busy = st.job.phase === 'running' || st.job.phase === 'scanning'; on = busy || st.sources.length > 0 || st.job.phase === 'ready'; }
    if (id === 'transfer') on = st.transfer.enabled;
    dot.hidden = !on; dot.className = 'dot' + (busy ? ' busy' : '');
  }
  // banners
  const bn = $('#banner');
  if (st.auto_off) {
    bn.hidden = false;
    bn.replaceChildren(h('span', { class: 'grow' }, 'Powering off in ' + st.auto_off.seconds + ' s'), h('button', { class: 'btn', onclick: () => act(() => api('POST', '/api/power/cancel')) }, 'Cancel'));
  } else if (!st.time_ok && S.view !== 'settings') {
    bn.hidden = false; bn.replaceChildren(h('span', { class: 'grow' }, 'Clock not set yet'));
  } else bn.hidden = true;

  // first-boot password / wake overlay (device screen only)
  if (st.local) {
    $('#wake').hidden = st.screen === 'on';
    if (st.password_pending && $('#pw').hidden) showPassword();
  }

  // job finished → refresh history
  if (S.lastPhase !== st.job.phase) {
    if (['done', 'error', 'cancelled'].includes(st.job.phase)) loadHistory();
    S.lastPhase = st.job.phase;
  }

  tickClock();
  const v = views[S.view];
  const key = v.key(st);
  const main = $('#main');
  if (key !== curKey) { curKey = key; const keep = main.scrollTop; main.replaceChildren(v.build(st)); if (v.keepScroll) main.scrollTop = keep; else main.scrollTop = 0; }
  v.update && v.update(st, main);
}

// ---------- Home ----------
views.home = {
  key: st => 'home:' + st.sources.map(s => s.name + s.error).join(',') + ':' + st.target.present + ':' + (S.history ? S.history.length : 'x') + ':' + st.job.phase,
  build(st) {
    const src = st.sources[0];
    const cardTile = h('div', { class: 'tile' },
      h('div', { class: 'row' }, icon('card', 'ico'), h('h2', { class: 'grow' }, 'Card')),
      src ? [
        h('div', { class: 'big ellip' }, src.label || src.name),
        h('div', { class: 'muted small' }, fmtBytes(src.size) + ' · ' + src.fs_type + (st.sources.length > 1 ? ' · +' + (st.sources.length - 1) + ' more' : '')),
        src.error ? h('div', { class: 'badc small' }, 'Could not read card') : null,
        h('button', { class: 'btn primary block', disabled: !st.target.present || !!src.error, onclick: () => { S.pickedSource = src.name; go('backup'); } }, 'Back up…'),
      ] : [h('div', { class: 'big muted' }, 'No card'), h('div', { class: 'muted small' }, 'Insert a card or drive')]);
    const free = st.target.free, total = st.target.total, used = total ? 1 - free / total : 0;
    const driveTile = h('div', { class: 'tile' },
      h('div', { class: 'row' }, icon('drive', 'ico'), h('h2', { class: 'grow' }, 'Backup drive')),
      st.target.present ? [
        h('div', { class: 'big' }, fmtBytes(free), h('span', { class: 'unit' }, 'free')),
        h('div', { class: 'bar' + (used > .95 ? ' bad' : used > .85 ? ' warn' : '') }, (() => { const i = h('i'); i.style.width = Math.round(used * 100) + '%'; return i; })()),
        h('div', { class: 'muted small' }, fmtBytes(total) + ' · ' + st.target.fs),
      ] : [h('div', { class: 'big badc' }, 'Not found'), h('div', { class: 'muted small' }, 'Connect the NVMe drive')]);
    const last = S.history && S.history[0];
    const lastTile = h('div', { class: 'tile' },
      h('h2', {}, 'Last backup'),
      last ? [
        h('div', { class: 'big ellip' }, last.card_name),
        h('div', { class: 'muted small ellip' }, last.result.copied + ' files · ' + fmtBytes(last.result.bytes) + (last.result.failed ? ' · ' + last.result.failed + ' failed' : '')),
        h('div', { class: 'muted small' }, fmtDate12(last.finished, st.tz_offset_min)),
      ] : [h('div', { class: 'muted' }, 'None yet')]);
    const sysTile = h('div', { class: 'tile', id: 'home-sys' }, h('h2', {}, 'System'), h('div', { id: 'home-sys-body' }));
    return h('div', { class: 'view' }, h('div', { class: 'grid2' }, cardTile, driveTile), h('div', { class: 'grid2' }, lastTile, sysTile));
  },
  update(st) {
    const b = $('#home-sys-body'); if (!b) return;
    const bat = st.battery;
    const lines = [];
    lines.push(bat.present ? 'Battery ' + bat.percent + '%' + (bat.charging ? ' · charging' : ' · ' + bat.watts.toFixed(1) + ' W') : 'No battery module');
    if (st.temp_c != null) lines.push('CPU ' + Math.round(st.temp_c) + '°C');
    lines.push(st.net.ips.length ? st.net.ips[0] : 'No network');
    const txt = lines.join('\n');
    if (b.dataset.t !== txt) { b.dataset.t = txt; b.replaceChildren(...lines.map(l => h('div', { class: 'small' }, l))); }
  },
};

async function loadHistory() { try { S.history = await api('GET', '/api/history'); curKey = null; render(); } catch (_) {} }

// ---------- Backup ----------
views.backup = {
  key(st) {
    const j = st.job;
    if (!st.sources.find(s => s.name === S.pickedSource)) S.pickedSource = st.sources.length ? st.sources[0].name : null; // normalise before keying: the key must be stable across renders
    if (j.phase === 'idle') return 'b:idle:' + st.sources.map(s => s.name).join(',') + ':' + st.target.present + ':' + S.pickedSource;
    return 'b:' + j.phase + ':' + (j.prepared ? j.prepared.id : '');
  },
  build(st) {
    const j = st.job;
    switch (j.phase) {
      case 'scanning': return h('div', { class: 'view' }, h('div', { class: 'empty' }, h('div', { class: 'spin' }), h('div', {}, 'Reading card…')));
      case 'ready': return this.ready(st);
      case 'running': return this.running(st);
      case 'done': case 'error': case 'cancelled': return this.finished(st);
    }
    return this.form(st);
  },
  form(st) {
    if (!st.target.present) return h('div', { class: 'view' }, h('div', { class: 'empty' }, icon('drive'), h('div', {}, 'No backup drive')));
    if (!st.sources.length) return h('div', { class: 'view' }, h('div', { class: 'empty' }, icon('card'), h('div', {}, 'Insert a card')));
    if (!S.formLoaded && S.settings) { const b = S.settings.backup; Object.assign(S.form, { client: b.last_client || '', event: b.last_event || '', crew: b.last_crew || '' }); S.formLoaded = true; }
    const inp = (key, label, ph) => h('label', { class: 'f' }, label, h('input', { class: 'in', value: S.form[key], placeholder: ph, autocomplete: 'off', autocapitalize: 'words', maxlength: '64', oninput: e => { S.form[key] = e.target.value; } }));
    const sel = st.sources.length > 1 ? h('div', { class: 'seg' }, st.sources.map(s => h('button', { 'aria-pressed': String(s.name === S.pickedSource), onclick: () => { S.pickedSource = s.name; curKey = null; render(); } }, s.label || s.name))) : null;
    const src = st.sources.find(s => s.name === S.pickedSource);
    return h('div', { class: 'view' },
      h('div', { class: 'row' }, icon('card', 'ico'), h('div', { class: 'grow ellip' }, h('b', {}, src.label || src.name), h('span', { class: 'muted' }, ' · ' + fmtBytes(src.size)))),
      sel,
      h('div', { class: 'grid2' }, inp('client', 'Client', 'Client'), inp('event', 'Event', 'Event')),
      h('div', { class: 'grid2' }, inp('crew', 'Crew', 'Crew'), inp('card', 'Card', src.label || 'Card name')),
      h('button', { class: 'btn primary block', disabled: !!src.error, onclick: () => { OSK.hide(); act(() => api('POST', '/api/backup/prepare', { source: S.pickedSource, client: S.form.client, event: S.form.event, crew: S.form.crew, card_name: S.form.card })); } }, 'Check card'));
  },
  ready(st) {
    const p = st.job.prepared;
    const none = p.new_files === 0;
    return h('div', { class: 'view' },
      h('div', { class: 'tile' },
        h('div', { class: 'row' }, h('div', { class: 'grow' }, h('h2', {}, p.returning ? 'Returning card' : 'New card'), h('div', { class: 'title ellip' }, p.card_name))),
        none ? h('div', { class: 'big ok' }, 'Nothing new') : h('div', { class: 'big' }, p.new_files + ' new files', h('span', { class: 'unit' }, fmtBytes(p.new_bytes))),
        p.known_files ? h('div', { class: 'muted small' }, p.known_files + ' already backed up (' + fmtBytes(p.known_bytes) + ') — skipped') : null,
        h('div', { class: 'small mono ellip muted' }, '→ ' + p.dest)),
      h('div', { class: 'row' },
        h('button', { class: 'btn grow', onclick: () => act(() => api('POST', '/api/backup/discard')) }, 'Back'),
        h('button', { class: 'btn primary grow', disabled: none, onclick: async () => {
          const ok = await confirmDialog({ title: 'Start backup?', body: p.new_files + ' files · ' + fmtBytes(p.new_bytes) + ' → ' + p.dest, ok: 'Start backup' });
          if (ok) act(() => api('POST', '/api/backup/start', { id: p.id, confirm: true }));
        } }, 'Start…')));
  },
  running(st) {
    return h('div', { class: 'view' },
      h('div', { class: 'row' }, h('div', { class: 'huge', id: 'bk-speed' }, '0.0'), h('span', { class: 'unit' }, 'MB/s'), h('span', { class: 'grow' }), h('div', { class: 'big', id: 'bk-pct' }, '0%')),
      h('div', { class: 'bar' }, h('i', { id: 'bk-bar' })),
      h('div', { class: 'kv' }, h('span', { class: 'muted' }, 'Time left'), h('b', { id: 'bk-eta' }, '…')),
      h('div', { class: 'kv' }, h('span', { class: 'muted' }, 'Copied'), h('b', { id: 'bk-bytes' }, '')),
      h('div', { class: 'kv' }, h('span', { class: 'muted' }, 'Files'), h('b', { id: 'bk-files' }, '')),
      h('div', { class: 'small muted ellip', id: 'bk-cur' }, ''),
      h('span', { class: 'grow' }),
      h('button', { class: 'btn danger block', onclick: async () => { if (await confirmDialog({ title: 'Stop backup?', body: 'You can continue later. Finished files are kept.', ok: 'Stop', danger: true })) act(() => api('POST', '/api/backup/cancel')); } }, 'Stop'));
  },
  finished(st) {
    const j = st.job, r = j.result || {};
    const good = j.phase === 'done';
    return h('div', { class: 'view' },
      h('div', { class: 'tile' },
        h('div', { class: 'row' }, icon(good ? 'check' : 'backup', 'ico ' + (good ? 'ok' : 'warnc')), h('div', { class: 'title' }, good ? 'Backup complete' : j.phase === 'cancelled' ? 'Stopped' : 'Finished with problems')),
        h('div', { class: 'kv' }, h('span', { class: 'muted' }, 'Copied & verified'), h('b', {}, (r.copied || 0) + ' files · ' + fmtBytes(r.bytes))),
        r.identical ? h('div', { class: 'kv' }, h('span', { class: 'muted' }, 'Already on drive'), h('b', {}, r.identical)) : null,
        r.renamed ? h('div', { class: 'kv' }, h('span', { class: 'muted' }, 'Kept both (same name)'), h('b', {}, r.renamed)) : null,
        r.failed ? h('div', { class: 'kv badc' }, h('span', {}, 'Failed'), h('b', {}, r.failed)) : null,
        j.error ? h('div', { class: 'small badc' }, j.error) : null),
      h('span', { class: 'grow' }),
      h('div', { class: 'row' },
        h('button', { class: 'btn grow', onclick: () => act(async () => { const src = st.sources[0]; if (src) await api('POST', '/api/source/eject', { name: src.name }); await api('POST', '/api/backup/reset'); }, 'Safe to remove the card') }, 'Eject card'),
        h('button', { class: 'btn primary grow', onclick: () => act(() => api('POST', '/api/backup/reset')) }, 'Done')));
  },
  update(st) {
    const j = st.job; if (j.phase !== 'running' || !j.progress) return;
    const p = j.progress, pct = p.bytes_total ? Math.min(100, p.bytes_done / p.bytes_total * 100) : 100;
    setText($('#bk-speed'), fmtMBs(p.rate_bps)); setText($('#bk-pct'), Math.floor(pct) + '%');
    const bar = $('#bk-bar'); if (bar) bar.style.width = pct.toFixed(1) + '%';
    setText($('#bk-eta'), p.phase === 'verifying' ? 'Verifying…' : fmtETA(p.eta_s));
    setText($('#bk-bytes'), fmtBytes(p.bytes_done) + ' / ' + fmtBytes(p.bytes_total));
    setText($('#bk-files'), p.files_done + ' / ' + p.files_total);
    setText($('#bk-cur'), p.current || '');
  },
};

// ---------- Files ----------
views.files = {
  keepScroll: false,
  key(st) { return 'f:' + st.target.present + ':' + S.files.path + ':' + (S.files.entries ? S.files.entries.length : 'x') + ':' + (S.files.error || ''); },
  build(st) {
    if (!st.target.present) return h('div', { class: 'view' }, h('div', { class: 'empty' }, icon('drive'), h('div', {}, 'No backup drive')));
    if (S.files.entries == null && !S.files.error) { loadDir(S.files.path); return h('div', { class: 'view' }, h('div', { class: 'empty' }, h('div', { class: 'spin' }))); }
    const parts = S.files.path.split('/').filter(Boolean);
    const crumbs = h('div', { class: 'crumbs' }, h('button', { class: 'crumb', onclick: () => navDir('/') }, 'Drive'));
    let acc = '';
    for (const p of parts) { acc += '/' + p; const to = acc; crumbs.append(icon('chev', 'ico'), h('button', { class: 'crumb', onclick: () => navDir(to) }, p)); }
    crumbs.querySelectorAll('svg').forEach(s => { s.style.width = '14px'; s.style.height = '14px'; s.style.color = 'var(--muted)'; });
    const list = S.files.error ? h('div', { class: 'empty' }, h('div', { class: 'badc' }, S.files.error)) :
      !S.files.entries.length ? h('div', { class: 'empty' }, icon('files'), h('div', {}, 'Empty')) :
      h('div', {}, S.files.entries.map(e => h('div', { class: 'frow' + (e.dir ? '' : ' file'), onclick: () => e.dir ? navDir(S.files.path.replace(/\/$/, '') + '/' + e.name) : fileSheet(e) },
        icon(e.dir ? 'folder' : 'file'), h('span', { class: 'grow ellip' }, e.name), e.dir ? icon('chev', 'ico') : h('span', { class: 'sz' }, fmtBytes(e.size)))));
    const up = parts.length ? h('button', { class: 'btn iconbtn', 'aria-label': 'Up', onclick: () => navDir('/' + parts.slice(0, -1).join('/')) }, icon('back')) : null;
    return h('div', { class: 'view' }, h('div', { class: 'row' }, up, crumbs), list);
  },
};
function navDir(p) { S.files.path = p || '/'; S.files.entries = null; S.files.error = null; curKey = null; render(); }
async function loadDir(p) {
  try { const r = await api('GET', '/api/files?path=' + encodeURIComponent(p)); S.files.entries = r.entries; S.files.error = null; }
  catch (e) { S.files.entries = []; S.files.error = e.message; }
  curKey = null; render();
}
function fileSheet(e) {
  const path = S.files.path.replace(/\/$/, '') + '/' + e.name;
  const raw = '/api/files/raw?path=' + encodeURIComponent(path);
  const isImg = /\.(jpe?g|png|webp|gif)$/i.test(e.name) && e.size < 20e6;
  const m = $('#modal'); const close = () => { m.hidden = true; m.replaceChildren(); };
  const body = [h('div', { class: 'title ellip' }, e.name), h('div', { class: 'muted small' }, fmtBytes(e.size) + ' · ' + fmtDate12(new Date(e.mtime * 1000).toISOString(), S.st.tz_offset_min))];
  if (isImg) body.push(h('div', { id: 'pv' }, h('button', { class: 'btn block', onclick: ev => { const d = $('#pv'); d.replaceChildren(h('img', { class: 'preview', src: raw + '&inline=1', alt: e.name })); } }, 'Preview')));
  const btns = [h('button', { class: 'btn', onclick: close }, 'Close')];
  if (!S.local) btns.push(h('a', { class: 'btn primary', href: raw, download: e.name, onclick: () => { if (!S.st.transfer.enabled) { toast('Turn on file transfer first'); return false; } } }, 'Download'));
  m.replaceChildren(h('div', { class: 'sheet' }, ...body, h('div', { class: 'btns' }, ...btns))); m.hidden = false;
}

// ---------- Transfer ----------
views.transfer = {
  key: st => 'tf:' + st.transfer.enabled + ':' + S.local,
  build(st) {
    const t = st.transfer;
    const head = h('div', { class: 'tile' },
      h('div', { class: 'setrow' }, h('div', { class: 'grow' }, h('div', { class: 'title' }, 'File transfer'), h('div', { class: 'muted small' }, t.enabled ? 'On — computers can connect' : 'Off')),
        h('button', { class: 'switch', role: 'switch', 'aria-checked': String(t.enabled), 'aria-label': 'File transfer', onclick: () => act(() => api('POST', '/api/transfer/enable', { on: !t.enabled })) })));
    if (!t.enabled) return h('div', { class: 'view' }, head, h('div', { class: 'empty' }, icon('transfer'), h('div', {}, 'Off')));
    const addrs = [...(st.hostname ? ['https://' + st.hostname + '.local'] : []), ...st.net.ips.map(ip => 'https://' + ip)];
    const canvas = h('canvas', { class: 'spark noscroll', id: 'tf-spark', width: '440', height: '88' });
    return h('div', { class: 'view' }, head,
      h('div', { class: 'tile' }, h('h2', {}, 'Open on your computer'), addrs.map(a => h('div', { class: 'mono ellip' }, a))),
      h('div', { class: 'grid2' },
        h('div', { class: 'tile' }, h('h2', {}, 'To computer'), h('div', { class: 'huge' }, h('span', { id: 'tf-down' }, '0.0'), h('span', { class: 'unit' }, 'MB/s'))),
        h('div', { class: 'tile' }, h('h2', {}, 'From computer'), h('div', { class: 'huge' }, h('span', { id: 'tf-up' }, '0.0'), h('span', { class: 'unit' }, 'MB/s')))),
      canvas,
      h('div', { class: 'kv small' }, h('span', { class: 'muted' }, 'Sent / received'), h('b', { id: 'tf-tot' }, '')),
      uploadControl(),
      h('div', { class: 'setrow' }, h('div', { class: 'grow' }, 'Power off when done'), h('button', { id: 'tf-off', class: 'switch', role: 'switch', 'aria-checked': String(!!(S.settings && S.settings.power.off_after_transfer)), onclick: ev => togglePower('off_after_transfer', ev.currentTarget) })));
  },
  update(st) {
    const t = st.transfer; if (!t.enabled) return;
    setText($('#tf-down'), fmtMBs(t.down_bps)); setText($('#tf-up'), fmtMBs(t.up_bps));
    setText($('#tf-tot'), fmtBytes(t.total_down) + ' / ' + fmtBytes(t.total_up));
    const s = S.tf.samples; s.push((t.down_bps || 0) + (t.up_bps || 0)); if (s.length > 60) s.shift();
    const c = $('#tf-spark'); if (!c) return; const g = c.getContext('2d'); g.clearRect(0, 0, c.width, c.height);
    const max = Math.max(5e6, ...s); g.strokeStyle = '#8fb08a'; g.lineWidth = 3; g.beginPath();
    s.forEach((v, i) => { const x = i / 59 * c.width, y = c.height - 4 - v / max * (c.height - 8); i ? g.lineTo(x, y) : g.moveTo(x, y); }); g.stroke();
  },
};
function uploadControl() {
  if (S.local) return null; // no file picker on the device screen
  const prog = h('div', { class: 'muted small', id: 'up-status' }, '');
  const inp = h('input', { type: 'file', multiple: true, class: 'sprite', id: 'up-file', onchange: async e => {
    for (const f of e.target.files) {
      await new Promise(res => {
        const x = new XMLHttpRequest(); x.open('PUT', '/api/transfer/upload?name=' + encodeURIComponent(f.name)); x.setRequestHeader('X-BBX', '1');
        x.upload.onprogress = ev => setText(prog, f.name + ' ' + Math.round(ev.loaded / ev.total * 100) + '%');
        x.onload = () => { setText(prog, x.status === 200 ? f.name + ' uploaded' : (JSON.parse(x.responseText || '{}').error || 'Upload failed')); res(); };
        x.onerror = () => { setText(prog, 'Upload failed'); res(); }; x.send(f);
      });
    }
  } });
  return h('div', { class: 'tile' }, h('label', { class: 'btn block', for: 'up-file' }, 'Send files to the drive'), inp, prog);
}
async function togglePower(key, el) {
  const on = el.getAttribute('aria-checked') !== 'true';
  const r = await act(() => api('PUT', '/api/settings', { power: { [key]: on } }));
  if (r) { S.settings = r; el.setAttribute('aria-checked', String(on)); }
}

// ---------- Settings ----------
const chipsOf = (opts, cur, onPick) => h('div', { class: 'seg' }, opts.map(([v, l]) => h('button', { 'aria-pressed': String(v === cur), onclick: () => onPick(v) }, l)));
// brightness is excluded so dragging the slider does not rebuild it mid-drag
const settingsKey = () => { if (!S.settings) return 'x'; const c = JSON.parse(JSON.stringify(S.settings)); delete c.screen.brightness; return JSON.stringify(c); };
async function saveSetting(patch) { const r = await act(() => api('PUT', '/api/settings', patch)); if (r) { S.settings = r; curKey = null; render(); } return r; }
const sw = (on, fn, label) => h('button', { class: 'switch', role: 'switch', 'aria-checked': String(!!on), 'aria-label': label, onclick: fn });
const setrow = (label, ctrl, sub) => h('div', { class: 'setrow' }, h('div', { class: 'grow' }, h('div', {}, label), sub ? h('div', { class: 'muted small' }, sub) : null), ctrl);

views.settings = {
  keepScroll: true,
  key(st) { return 's:' + (S.setPage || '') + ':' + settingsKey() + ':' + st.wifi.ssid + st.wifi.hotspot + ':' + (S.wifiList ? S.wifiList.length : 'x') + ':' + S.wifiSel + ':' + S.wifiBusy + ':' + st.ssh + ':' + S.local; },
  build(st) {
    const s = S.settings; if (!s) { api('GET', '/api/settings').then(r => { S.settings = r; curKey = null; render(); }); return h('div', { class: 'view' }, h('div', { class: 'empty' }, h('div', { class: 'spin' }))); }
    const back = () => h('button', { class: 'btn ghost', onclick: () => { S.setPage = null; curKey = null; render(); } }, icon('back'), 'Settings');
    switch (S.setPage) {
      case 'screen': return h('div', { class: 'view' }, back(),
        setrow('Brightness', null), (() => { const r = h('input', { type: 'range', min: '10', max: '100', value: s.screen.brightness }); let t; r.addEventListener('input', () => { clearTimeout(t); t = setTimeout(() => api('PUT', '/api/settings', { screen: { brightness: +r.value } }).then(x => { S.settings = x; }).catch(e => toast(e.message)), 200); }); return r; })(),
        h('h2', {}, 'Dim after'), chipsOf([[0, 'Never'], [15, '15 s'], [30, '30 s'], [60, '1 min'], [120, '2 min']], s.screen.dim_after_s, v => saveSetting({ screen: { dim_after_s: v } })),
        h('h2', {}, 'Sleep after'), chipsOf([[0, 'Never'], [60, '1 min'], [180, '3 min'], [300, '5 min'], [600, '10 min']], s.screen.sleep_after_s, v => saveSetting({ screen: { sleep_after_s: v } })),
        h('div', { class: 'muted small' }, 'Touch the screen to wake it.'));
      case 'wifi': return this.wifi(st, s, back);
      case 'power': return h('div', { class: 'view' }, back(),
        setrow('Power off after backup', sw(s.power.off_after_backup, () => saveSetting({ power: { off_after_backup: !s.power.off_after_backup } }), 'Power off after backup')),
        setrow('Power off after file transfer', sw(s.power.off_after_transfer, () => saveSetting({ power: { off_after_transfer: !s.power.off_after_transfer } }), 'Power off after file transfer')),
        h('div', { class: 'row' },
          h('button', { class: 'btn danger grow', onclick: async () => { if (await confirmDialog({ title: 'Power off?', ok: 'Power off', danger: true })) act(() => api('POST', '/api/power/off', { confirm: true })); } }, 'Power off'),
          h('button', { class: 'btn grow', onclick: async () => { if (await confirmDialog({ title: 'Restart?', ok: 'Restart' })) act(() => api('POST', '/api/power/reboot', { confirm: true })); } }, 'Restart')));
      case 'access': return h('div', { class: 'view' }, back(),
        setrow('Name', h('span', { class: 'mono' }, st.hostname + '.local')),
        S.local ? setrow('Login password', h('button', { class: 'btn', onclick: async () => { if (await confirmDialog({ title: 'New password?', body: 'The old one stops working.', ok: 'Create new' })) { await act(() => api('POST', '/api/auth/reset', { confirm: true })); } } }, 'Reset…'), 'Shown once on this screen') : null,
        S.local ? setrow('SSH', sw(st.ssh, () => act(() => api('POST', '/api/ssh', { enabled: !st.ssh })), 'SSH'), st.ssh ? 'On — keys only' : 'Off') : setrow('SSH', h('span', { class: 'muted' }, st.ssh ? 'On' : 'Off')),
        S.local ? null : h('div', { class: 'tile' }, h('h2', {}, 'Add SSH key'), (() => { const i = h('input', { class: 'in mono', placeholder: 'ssh-ed25519 AAAA…' }); return h('div', { class: 'row' }, i, h('button', { class: 'btn', onclick: () => act(() => api('POST', '/api/ssh/key', { key: i.value }), 'Key added') }, 'Add')); })()),
        S.local ? null : h('button', { class: 'btn', onclick: async () => { await api('POST', '/api/logout').catch(() => {}); location.reload(); } }, 'Log out'));
      case 'backup': return h('div', { class: 'view' }, back(),
        setrow('Mark cards with an ID file', sw(s.backup.write_card_id, () => saveSetting({ backup: { write_card_id: !s.backup.write_card_id } }), 'Write card ID file'), 'Lets the box recognise a card even after it is re-formatted into a new volume'));
      case 'about': return h('div', { class: 'view' }, back(),
        setrow('Version', h('span', { class: 'mono' }, st.version)), setrow('Name', h('span', { class: 'mono' }, st.hostname)),
        setrow('Address', h('span', { class: 'mono' }, st.net.ips.join('  ') || '–')), setrow('Backup drive', h('span', {}, st.target.present ? fmtBytes(st.target.total) + ' ' + st.target.fs : 'None')));
    }
    const row = (id, label, sub) => h('button', { class: 'listrow', onclick: () => { S.setPage = id; curKey = null; render(); } }, h('div', { class: 'grow' }, h('div', {}, label), sub ? h('div', { class: 'muted small' }, sub) : null), icon('chev', 'chev'));
    return h('div', { class: 'view' }, h('div', { class: 'list' },
      row('screen', 'Screen', 'Brightness · sleep'),
      row('wifi', 'Wi-Fi', st.wifi.hotspot ? 'Hotspot ' + (st.wifi.hotspot_ssid || '') : (st.wifi.ssid || 'Not connected')),
      row('power', 'Power', s.power.off_after_backup ? 'Off after backup' : null),
      row('backup', 'Backup'),
      row('access', 'Access', 'Name · password · SSH'),
      row('about', 'About')));
  },
  wifi(st, s, back) {
    const w = st.wifi;
    const hs = h('div', { id: 'hs-box' });
    const nets = S.wifiList ? S.wifiList.map(n => h('button', { class: 'listrow', onclick: () => { S.wifiSel = n.ssid; if (n.security === 'open') connectWifi(n.ssid, ''); else { curKey = null; render(); } } },
      h('div', { class: 'grow ellip' }, n.ssid), h('span', { class: 'muted small' }, n.connected ? 'Connected' : n.security === 'open' ? 'Open' : '●'.repeat(Math.max(1, n.signal))))) : null;
    const pw = S.wifiSel ? h('div', { class: 'tile' }, h('div', { class: 'ellip' }, 'Password for ', h('b', {}, S.wifiSel)),
      h('input', { class: 'in', id: 'wifi-pw', placeholder: 'Password', autocomplete: 'off', autocapitalize: 'off' }),
      h('div', { class: 'row' }, h('button', { class: 'btn grow', onclick: () => { S.wifiSel = null; curKey = null; render(); } }, 'Cancel'), h('button', { class: 'btn primary grow', disabled: S.wifiBusy, onclick: () => connectWifi(S.wifiSel, $('#wifi-pw').value) }, S.wifiBusy ? 'Connecting…' : 'Connect'))) : null;
    return h('div', { class: 'view' }, back(),
      setrow('Status', h('span', { class: 'ellip' }, w.hotspot ? 'Hotspot on' : w.ssid ? w.ssid + ' · ' + w.ip : w.available ? 'Not connected' : 'No Wi-Fi adapter')),
      h('h2', {}, 'Setup hotspot'), chipsOf([['auto', 'Auto'], ['off', 'Off'], ['on', 'On']], s.wifi.hotspot, v => saveSetting({ wifi: { hotspot: v } })),
      S.local ? h('button', { class: 'btn', onclick: async () => { const r = await act(() => api('GET', '/api/wifi/hotspot')); if (r) { const b = $('#hs-box'); b.replaceChildren(h('div', { class: 'tile' }, h('div', { class: 'muted small' }, 'Network'), h('div', { class: 'mono' }, r.ssid), h('div', { class: 'muted small' }, 'Password'), h('div', { class: 'mono' }, r.passphrase))); } } }, 'Show hotspot password') : null, hs,
      h('div', { class: 'row' }, h('h2', { class: 'grow' }, 'Networks'), h('button', { class: 'btn', disabled: S.wifiBusy, onclick: async () => { S.wifiBusy = true; curKey = null; render(); const r = await act(() => api('POST', '/api/wifi/scan')); S.wifiBusy = false; if (r) S.wifiList = r; curKey = null; render(); } }, S.wifiBusy && !S.wifiSel ? 'Scanning…' : 'Scan')),
      pw, nets ? h('div', { class: 'list' }, nets) : null);
  },
};
async function connectWifi(ssid, pass) {
  S.wifiBusy = true; curKey = null; render();
  const r = await act(() => api('POST', '/api/wifi/connect', { ssid, passphrase: pass }), 'Connected to ' + ssid);
  S.wifiBusy = false; if (r) S.wifiSel = null; curKey = null; render();
}

// ---------- first boot password / login ----------
async function showPassword() {
  const o = $('#pw'); if (!o.hidden) return;
  const r = await api('GET', '/api/auth/first-password').catch(() => null);
  if (!r || !r.pending) return;
  o.hidden = false;
  o.replaceChildren(h('div', { class: 'title' }, 'Your login'), h('div', { class: 'muted small' }, 'For phone or computer — write it down'),
    h('div', { class: 'mono small' }, r.hostname + '.local'), h('div', { class: 'pwbox mono' }, r.password),
    h('button', { class: 'btn primary', onclick: async () => { await act(() => api('POST', '/api/auth/ack')); o.hidden = true; o.replaceChildren(); } }, 'I have written it down'));
}
function showLogin() {
  const o = $('#login'); if (!o.hidden) return; o.hidden = false;
  const i = h('input', { class: 'in mono', type: 'password', placeholder: 'Password', autocomplete: 'current-password', style: null });
  const err = h('div', { class: 'badc small' }, '');
  const submit = async () => {
    try { await fetch('/api/login', { method: 'POST', headers: { 'X-BBX': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ password: i.value }) }).then(async r => { if (!r.ok) throw new Error((await r.json()).error); });
      location.reload(); } catch (e) { setText(err, e.message); }
  };
  i.addEventListener('keydown', e => { if (e.key === 'Enter') submit(); });
  o.replaceChildren(h('div', { class: 'title' }, 'Backup Box'), h('div', { class: 'sheet' }, i, err, h('button', { class: 'btn primary block', onclick: submit }, 'Log in')));
}

// ---------- activity / wake ----------
let lastAct = 0;
function activity(force) {
  const now = Date.now(); if (!force && now - lastAct < 1000) return; lastAct = now;
  if (ws && ws.readyState === 1) ws.send('wake'); else api('POST', '/api/activity').catch(() => {});
}
addEventListener('pointerdown', () => activity(false), { passive: true, capture: true });
$('#wake').addEventListener('pointerdown', e => { e.preventDefault(); e.stopPropagation(); $('#wake').hidden = true; activity(true); });

// ---------- connection ----------
let ws = null, backoff = 500;
function connect() {
  ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/api/ws');
  ws.onopen = () => { backoff = 500; };
  ws.onmessage = ev => {
    const m = JSON.parse(ev.data); if (m.type !== 'status') return;
    S.st = m; S.local = m.local; S.clockBase = m.now_ms - performance.now();
    render();
  };
  ws.onclose = () => { setTimeout(connect, backoff); backoff = Math.min(backoff * 2, 5000); };
  ws.onerror = () => ws.close();
}
const tickClock = () => { if (S.st) setText($('#top-clock'), S.st.time_ok ? fmt12h(S.clockBase + performance.now(), S.st.tz_offset_min) : '--:--'); };
setInterval(tickClock, 1000);

(async function init() {
  buildRail();
  try {
    const a = await fetch('/api/auth').then(r => r.json());
    S.authed = a.authed;
    if (a.required && !a.authed) { showLogin(); return; }
  } catch (_) {}
  try { S.settings = await api('GET', '/api/settings'); } catch (_) {}
  loadHistory();
  connect();
})();
