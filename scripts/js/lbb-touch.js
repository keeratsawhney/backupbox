// Little Backup Box - touchscreen UI (touch.php)
// Talks to touch-api.php. No dependencies, works in Firefox ESR kiosk mode.

(function () {
	'use strict';

	const T = window.LBB_TOUCH.strings;
	const API = 'touch-api.php';
	// the box's small screens show one page without scrolling, phones and tablets a scrolling grid
	// a folder of the Files tab comes in pages of this size; the next one loads by itself at the end of the list
	const FILES_PER_PAGE = 300;
	const STATUS_INTERVAL_MS = 3000;
	const STATUS_IDLE_INTERVAL_MS = 5000;

	const $ = (id) => document.getElementById(id);

	const state = {
		page: 'home',
		running: false,
		services: null,
		wizard: { step: 0, source: null, target: null, options: {} },
		// medium: storage picked by the user; empty lets the box choose (attached NVMe/USB first)
		viewerIndex: -1,
		files: { medium: '', path: '', entries: [], selecting: false, selected: new Set() },
		failures: 0,
		powering: false,
	};

	// ---------- helpers ----------

	function el(tag, attrs, children) {
		const node = document.createElement(tag);
		for (const [key, value] of Object.entries(attrs || {})) {
			if (key === 'class') node.className = value;
			else if (key === 'text') node.textContent = value;
			else if (key.startsWith('on')) node.addEventListener(key.slice(2), value);
			else if (value !== false && value !== null && value !== undefined) node.setAttribute(key, value === true ? '' : value);
		}
		for (const child of [].concat(children || [])) {
			if (child) node.append(child);
		}
		return node;
	}

	function icon(name) {
		const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
		const use = document.createElementNS('http://www.w3.org/2000/svg', 'use');
		use.setAttribute('href', '#i-' + name);
		svg.append(use);
		return svg;
	}

	function formatBytes(bytes) {
		if (bytes === null || bytes === undefined) return '?';
		const units = ['B', 'KB', 'MB', 'GB', 'TB'];
		let i = 0;
		while (bytes >= 1000 && i < units.length - 1) {
			bytes /= 1000;
			i++;
		}
		return (bytes >= 100 || i === 0 ? Math.round(bytes) : bytes.toFixed(1)) + ' ' + units[i];
	}

	function formatUptime(seconds) {
		const d = Math.floor(seconds / 86400);
		const h = Math.floor((seconds % 86400) / 3600);
		const m = Math.floor((seconds % 3600) / 60);
		return (d ? d + 'd ' : '') + h + 'h ' + m + 'm';
	}

	async function api(action, params, method) {
		const options = { method: method || 'GET', cache: 'no-store', headers: {} };
		let url = API + '?action=' + encodeURIComponent(action);

		if (options.method === 'POST') {
			const body = new URLSearchParams(params || {});
			body.set('action', action);
			options.body = body;
			options.headers['X-LBB-Touch'] = '1';
		} else if (params) {
			url += '&' + new URLSearchParams(params).toString();
		}

		const response = await fetch(url, options);
		let data;
		try {
			data = await response.json();
		} catch (e) {
			throw new Error('HTTP ' + response.status);
		}
		if (!data.ok) throw new Error(data.error || ('HTTP ' + response.status));
		return data;
	}

	function batteryTime(minutes) {
		return minutes >= 60 ? Math.floor(minutes / 60) + ' h ' + String(minutes % 60).padStart(2, '0') + ' min' : minutes + ' min';
	}

	function showBattery(battery) {
		const pill = $('battery-pill');
		pill.hidden = !battery;
		if (!battery) return;
		$('battery-text').textContent = battery.percent + '%' + (battery.state === 'charging' ? ' ⚡' : '');
		$('battery-fill').setAttribute('width', String(Math.round(13 * battery.percent / 100)));
		pill.classList.toggle('low', battery.percent <= 20 && battery.state !== 'charging');
		pill.classList.toggle('critical', battery.percent <= 10 && battery.state !== 'charging');
		pill.title = batteryDetail(battery);
	}

	function batteryDetail(battery) {
		const parts = [battery.voltage.toFixed(2) + ' V', Math.abs(battery.current).toFixed(2) + ' A', battery.power.toFixed(1) + ' W', T['battery_' + battery.state] || battery.state];
		if (battery.minutes !== null && battery.minutes !== undefined) {
			parts.push((battery.state === 'charging' ? T.battery_full_in : T.battery_left).replace('{time}', batteryTime(battery.minutes)));
		}
		return parts.join('  ·  ');
	}

	// what goes wrong in the box's own browser (no console there): tmp/touch-js.log, read by support
	let logged = 0;
	function jslog(text) {
		if (logged++ > 40) return;
		try {
			api('jslog', { text: text }, 'POST').catch(() => {});
		} catch (e) {
			// nothing to do
		}
	}
	window.addEventListener('error', (event) => jslog('error: ' + event.message + ' @' + String(event.filename || '').split('/').pop() + ':' + event.lineno));
	window.addEventListener('unhandledrejection', (event) => jslog('rejected: ' + (event.reason && event.reason.message ? event.reason.message : event.reason)));

	// the first taps, as the page receives them: does a tap on a file reach the page at all?
	let tapsLogged = 0;
	document.addEventListener('click', (event) => {
		if (tapsLogged++ >= 12) return;
		const node = event.target instanceof Element ? event.target.closest('button, a, .file-row') || event.target : null;
		const row = node && node.closest ? node.closest('.file-row') : null;
		jslog('click: ' + (node ? node.tagName + '.' + String(node.className).slice(0, 40) : '?') + (row ? ' row=' + row.dataset.path : '') + ' selecting=' + !!(state.files && state.files.selecting));
	}, true);

	let toastTimer = null;
	function toast(message, isError) {
		const node = $('toast');
		node.textContent = message;
		node.classList.toggle('error', !!isError);
		node.hidden = false;
		clearTimeout(toastTimer);
		toastTimer = setTimeout(() => { node.hidden = true; }, isError ? 5000 : 3000);
	}

	function confirmDialog(text, sub, okLabel, okClass, inputValue, capitalize) {
		// with inputValue (a string): a text field, the promise gives its value (null when cancelled);
		// capitalize: the first letter of every word is made a capital while typing (names of clients, events, crews)
		const withInput = typeof inputValue === 'string';
		return new Promise((resolve) => {
			const input = $('modal-input');
			input.hidden = !withInput;
			input.value = withInput ? inputValue : '';
			input.dataset.lbbCapitalize = withInput && capitalize ? '1' : '';
			$('modal-text').textContent = text;
			$('modal-sub').textContent = sub || '';
			$('modal-sub').hidden = !sub;
			$('modal-cancel').textContent = T.cancel;
			$('modal-ok').textContent = okLabel || T.ok;
			$('modal-ok').className = 'btn ' + (okClass || 'btn-primary');
			$('modal').hidden = false;

			const onBack = () => close(withInput ? null : false);
			const close = (result) => {
				closeOverlay(onBack);
				$('modal').hidden = true;
				$('modal-ok').onclick = null;
				$('modal-cancel').onclick = null;
				resolve(result);
			};
			$('modal-ok').onclick = () => close(withInput ? input.value.trim() : true);
			$('modal-cancel').onclick = () => close(withInput ? null : false);
			input.onkeydown = (event) => { if (event.key === 'Enter') $('modal-ok').click(); };
			openOverlay(onBack);
			if (withInput) {
				// the name without its extension is selected: typing replaces it
				const dot = inputValue.lastIndexOf('.');
				const select = () => {
					input.focus();
					input.setSelectionRange(0, dot > 0 ? dot : inputValue.length);
				};
				select();
				// the on-screen keyboard of the box's screen opens by itself (it opens on a tap on the field)
				setTimeout(() => {
					select();
					if (!$('modal').hidden) input.dispatchEvent(new MouseEvent('click', { bubbles: true }));
				}, 120);
			}
		});
	}

	function fill(text, values) {
		return String(text).replace(/\{(\w+)\}/g, (match, key) => (key in values ? values[key] : match));
	}

	// ---------- back button (phones, web views) ----------
	// tabs are history entries; an open viewer or dialog is one more, so "back" closes it first

	// open overlays, innermost last (a dialog over the drive panel): each has its own history entry
	const overlays = [];
	let ignorePop = 0;
	const afterBack = [];

	// run when the history steps of closed overlays are done (switching tabs earlier would be undone)
	function whenSettled(fn) {
		if (ignorePop > 0) afterBack.push(fn);
		else fn();
	}

	function openOverlay(close) {
		overlays.push(close);
		history.pushState({ overlay: true }, '', location.hash);
	}

	function closeOverlay(close) {
		// closed by its own button: drop its history entry (closed by "back": already gone, nothing to do)
		const index = overlays.lastIndexOf(close);
		if (index < 0) return;
		overlays.splice(index, 1);
		if (history.state && history.state.overlay) {
			ignorePop++;
			history.back();
		}
	}

	window.addEventListener('popstate', () => {
		if (ignorePop > 0) {
			ignorePop--;
			if (!ignorePop) afterBack.splice(0).forEach((fn) => fn());
			return;
		}
		if (overlays.length) {
			overlays.pop()();
			return;
		}
		const page = location.hash.slice(1) || 'home';
		const step = history.state && typeof history.state.files === 'string' ? history.state : null;
		if (page !== state.page) {
			// back to the Files tab: the folder it was showing
			if (page === 'files' && step) {
				state.files.path = step.files;
				if (step.medium) state.files.medium = step.medium;
			}
			showPage(page);
		} else if (page === 'files') {
			// back inside the Files tab: the folder (or drive) before
			const path = step ? step.files : '';
			const medium = step && step.medium ? step.medium : state.files.medium;
			if (path !== state.files.path || medium !== state.files.medium) {
				state.files.path = path;
				state.files.medium = medium;
				loadFiles();
			}
		}
	});

	// every folder (and drive) the Files tab shows is a step in the history: the back gesture or button of the phone
	// goes back to the folder before, like in a file manager
	function filesStep() {
		const now = history.state;
		if (now && now.files === state.files.path && now.medium === state.files.medium) return;
		history.pushState({ files: state.files.path, medium: state.files.medium }, '', location.hash);
	}

	// scrolling by dragging for a screen that acts like a mouse: js/lbb-dragscroll.js (loaded by touch.php)

	// buttons must not fire twice while a request is running (resistive screens bounce)
	async function busy(button, task) {
		if (button.disabled) return;
		button.disabled = true;
		button.classList.add('loading');
		try {
			await task();
		} catch (e) {
			toast(e.message, true);
		} finally {
			button.disabled = false;
			button.classList.remove('loading');
		}
	}

	// ---------- navigation ----------

	function showPage(page, push) {
		if (!$('page-' + page)) page = 'home';
		const changed = page !== state.page;
		state.page = page;
		document.querySelectorAll('.tab').forEach((tab) => tab.classList.toggle('active', tab.dataset.page === page));
		document.querySelectorAll('.page').forEach((node) => node.classList.toggle('active', node.id === 'page-' + page));
		if (location.hash !== '#' + page) {
			if (push && changed) history.pushState(null, '', '#' + page);
			else history.replaceState(null, '', '#' + page);
		}
		if (page === 'backup') loadServices().then(renderWizard);
		if (page === 'log') loadLog(true);
		if (page === 'files') {
			loadFiles();
			resumeTask();
		}
		if (page === 'system') loadSystem();
	}

	// ---------- status (home) ----------

	function renderStatus(data) {
		state.running = data.running;
		const display = data.display || {};
		const lines = display.lines || [];
		const progress = display.progress;

		const pill = $('state-pill');
		pill.classList.toggle('running', data.running);
		pill.classList.remove('offline');
		$('state-text').textContent = data.running ? T.running : T.idle;

		// a running backup is titled "Backup running", always: the title used to be the first line of the hardware display, which
		// changes with every message of the box ("USB storages", mounting, thumbnails ...) and made the card switch
		$('status-title').textContent = data.running ? T.running : T.idle;
		$('status-percent').textContent = data.running && progress !== null && progress !== undefined ? Math.round(progress) + '%' : '';

		const bar = $('progress');
		bar.hidden = !data.running;
		bar.classList.toggle('indeterminate', data.running && (progress === null || progress === undefined));
		$('progress-bar').style.width = progress !== null && progress !== undefined ? progress + '%' : '';

		$('status-card').classList.toggle('alert', !!display.alert);
		$('status-card').classList.toggle('running', data.running);

		// live copy of the hardware display (an OLED): never while it shows a picture of a message (the QR code of the
		// address), and no QR code or other picture of a message on the touch UI at all
		const oled = $('oled');
		const picture = data.oled && !display.image ? data.oled.url : null;
		if (picture) {
			if (oled.dataset.url !== picture) {
				oled.dataset.url = picture;
				oled.src = picture;
			}
			oled.hidden = false;
		} else {
			oled.hidden = true;
		}

		const linesNode = $('status-lines');
		linesNode.replaceChildren();
		if (data.running) {
			// the numbers of the copy (bar, speed, time left) tell it better than the display's text: while they come in, only
			// an alert is shown from the display
			const live = data.copying && data.copying.live && data.copying.live.percent !== undefined && data.copying.now && data.copying.updated && data.copying.now - data.copying.updated <= 8;
			if (!live || display.alert) lines.forEach((line) => linesNode.append(el('div', { text: line })));
		} else if (lines.length) {
			// idle: the message was split into short lines for the hardware display
			linesNode.append(el('div', { text: T.last_message + ': ' + lines.join(' ') }));
		}

		$('btn-stop').hidden = !data.running;
		$('btn-new-backup').hidden = data.running;

		if (data.temp !== null && data.temp !== undefined) {
			$('temp').textContent = Math.round(data.temp) + '°C';
			$('temp').classList.toggle('hot', data.temp >= 75);
		}

		// weak power supply: drives disconnect during backups. A pill in the top bar (tap: the full message),
		// a banner would cover the tab bar on phones
		const power = data.power || {};
		$('power-pill').hidden = !(power.undervoltage || power.undervoltage_since_boot);
		$('power-pill').classList.toggle('now', !!power.undervoltage);
		if ($('power-pill').hidden) showPowerNote(false);

		// file transfer mode: a network cable is connected, the box shares its drives (Windows \\box\media, Mac smb://box/media)
		const transfer = data.transfer;
		state.hasTransfer = !!transfer;
		$('transfer-pill').hidden = !transfer;
		$('transfer-card').hidden = !transfer;
		if (transfer) {
			// the speed of the files that are copied to or from the box over the cable (a computer on the network)
			const moving = transfer.down + transfer.up > 300000;
			// the speed of the files in MB/s (what a file copy shows on a computer)
			const mbs = (bytes) => formatBytes(bytes) + '/s';
			$('transfer-pill-text').textContent = T.transfer_pill + (moving ? ' · ' + mbs(transfer.down + transfer.up) : '');
			const card = $('transfer-card');
			const rate = moving
				? [transfer.down > 300000 ? '↓ ' + T.transfer_in : '', transfer.up > 300000 ? '↑ ' + T.transfer_out : ''].filter(Boolean).join('   ')
				: T.transfer_idle;
			const big = moving ? mbs(transfer.down + transfer.up) : '0 MB/s';
			const signature = JSON.stringify([transfer, rate, big]);
			if (card.dataset.signature !== signature) {
				card.dataset.signature = signature;
				const line = (label, value) => el('div', { class: 'transfer-line' }, [el('span', { text: label }), el('b', { text: value })]);
				// the speed on the left, where to connect on the right: the card stays low
				card.replaceChildren(
					el('div', { class: 'transfer-head' }, [icon('folder'), el('span', { text: T.transfer_mode }), el('small', { text: (transfer.speed ? transfer.speed + ' Mb/s · ' : '') + T.transfer_hint })]),
					el('div', { class: 'transfer-body' }, [
						el('div', { class: 'transfer-big' + (moving ? ' moving' : '') }, [el('b', { text: big }), el('small', { text: rate })]),
						el('div', { class: 'transfer-lines' }, [
							line(T.transfer_windows, `\\\\${transfer.ip}\\${transfer.name}`),
							line(T.transfer_mac, `smb://${transfer.ip}/${transfer.name}`),
							line(T.transfer_login, `${transfer.user} · ${transfer.password || T.share_box_password}`),
						]),
					]),
				);
			}
		}

		// battery (INA231 / INA219): charge in the top bar, charging with a bolt; the details are in the System tab
		showBattery(data.battery);

		// Bluetooth pairing of the app: the code to type on the phone, a pill in the top bar while it is asked for
		$('pair-pill').hidden = !data.pairing;
		if (data.pairing) $('pair-pill-text').textContent = T.ble_pair_short + ' ' + data.pairing;

		// thumbnails and database after a backup (background.py): the card can already be removed
		const background = data.background;
		$('bg-pill').hidden = !background;
		if (background) $('bg-pill-text').textContent = `${T.background_short} ${background.done}/${background.total}`;

		// names of the files being copied, live while a backup runs
		renderCopying(data.running ? data.copying : null);
		if (data.running && !state.copyingTimer) {
			state.copyingTimer = setInterval(() => {
				if (document.hidden || !state.running) return;
				api('copying').then((result) => renderCopying(state.running ? result.copying : null)).catch(() => {});
			}, 500);
		} else if (!data.running && state.copyingTimer) {
			clearInterval(state.copyingTimer);
			state.copyingTimer = null;
		}

		state.lastProject = data.last_project || null;
		state.lastBackup = data.last_backup || null;
		state.mirror = data.mirror || null;
		state.flow = data.flow || null;
		renderFlow(data.flow, data.running);

		// drives plugged in or removed: the possible sources and targets change (e.g. NVMe becomes available)
		const drives = data.flow ? JSON.stringify([data.flow.target.state, data.flow.target.id, data.flow.sources.length, data.flow.candidates.length]) : '';
		if (state.drives !== undefined && drives !== state.drives) {
			loadServices(true).then(() => { if (state.page === 'backup') renderWizard(); }).catch(() => {});
		}
		state.drives = drives;
		// idle: target and source are shown in the flow; while copying the free space matters
		$('storage-strip').hidden = !data.running && !!data.flow;
		renderStorageStrip(data.storages || []);

		// backup just finished: offer to look at the newest files on the target
		if (state.wasRunning && !data.running) {
			state.finished = true;
			// the second copy after every backup, when it is switched on and the drive is there (from the box's own screen)
			setTimeout(async () => {
				try {
					let fresh = (await api('status')).last_backup;
					const checked = () => fresh && fresh.missing === 0 && Date.now() / 1000 - fresh.time < 600;
					if (state.mirror && state.mirror.auto && state.mirror.ready && fresh && fresh.mirror === 'none' && fresh.missing === 0) {
						const result = await api('mirror_start', {}, 'POST');
						toast(T.mirror_started);
						openTaskSheet(result.task);
						// sleep or power off only when the second copy is done and checked too
						for (let i = 0; i < 1440 && (i === 0 || (fresh && fresh.mirror === 'running')); i++) {
							await new Promise((resolve) => setTimeout(resolve, 5000));
							fresh = (await api('status')).last_backup;
						}
						if (!fresh || fresh.mirror !== 'done') return;
					}
					// every file of the card is on the backup drive: sleep or power off, as chosen in the settings
					if (checked() && !state.running) afterBackup();
				} catch (e) {
					// (a task is running, or the drive is gone: the row on the home screen offers it again)
				}
			}, 4000);
		}
		if (data.running) state.finished = false;
		state.wasRunning = data.running;
		$('btn-check').hidden = !state.finished;
	}

	function storageLabel(id) {
		return (T.storages && T.storages[id]) || id;
	}

	let flowSignature = '';
	function renderFlow(flow, running) {
		// guided home screen of a portable box: 1. choose the backup drive, 2. insert the source, 3. start
		const node = $('flow');
		node.hidden = running || !flow;
		const start = $('btn-default-backup');
		start.hidden = node.hidden || flow.target.state !== 'ready' || !flow.sources.length;
		// the project of the last backup is the suggestion: its next card is on the start button, one tap starts it
		// a new card never gets the next card of the last backup suggested: the picker asks. A card that was backed up
		// before is recognised: only its event is asked
		const known = flow.sources.length ? flow.sources[0].known || null : null;
		$('btn-default-change').hidden = true;
		if (!start.hidden && known) {
			$('default-label').textContent = T.start;
			$('default-sub').textContent = [known.client, known.crew, known.card].join(' / ');
		}
		if (node.hidden) return;

		// only redraw on changes, buttons must not be replaced while they are tapped
		const signature = JSON.stringify([flow, Math.round((flow.target.free || 0) / 1e8), state.lastBackup, state.mirror]);
		if (signature === flowSignature) return;
		flowSignature = signature;

		const target = flow.target;
		const row = (ok, waiting, label, text, kind) => el('div', { class: 'flow-row' + (ok ? ' ok' : '') + (waiting ? ' waiting' : '') }, [
			el('span', { class: 'flow-mark' }, ok ? icon('check') : icon(kind)),
			el('span', { class: 'flow-text' }, [el('small', { text: label }), el('b', { text: text })]),
		]);

		const rows = [];
		if (target.state === 'choose') {
			// step 1: which attached drive receives the backup
			rows.push(row(false, !flow.candidates.length, '1 · ' + T.target, flow.candidates.length ? T.choose_target : T.connect_target, 'usb'));
			if (flow.candidates.length) {
				const list = el('div', { class: 'flow-choices' });
				flow.candidates.forEach((drive) => {
					const button = el('button', { class: 'btn' }, [icon(drive.kind), el('span', { text: drive.name + ' · ' + formatBytes(drive.size) })]);
					button.addEventListener('click', () => busy(button, async () => {
						const result = await api('choose_target', { path: drive.path }, 'POST');
						if (!result.storages.some((x) => x.id.endsWith('_target'))) toast(T.mount_failed, true);
						flowSignature = '';
						refreshStatusSoon();
					}));
					list.append(button);
				});
				rows.push(list);
			}
		} else {
			const ready = target.state === 'ready';
			const text = target.name + ' · ' + (ready ? formatBytes(target.free) + ' ' + T.free + (target.cards_left ? '  ·  ' + fill(T.cards_left, { n: target.cards_left }) : '') : T.mounting);
			const targetRow = row(ready, !ready, '1 · ' + T.drive_backup, text, target.id.split('_')[0]);
			const change = el('button', { class: 'btn flow-change', text: T.change });
			change.addEventListener('click', () => busy(change, async () => {
				await api('change_target', {}, 'POST');
				flowSignature = '';
				refreshStatusSoon();
			}));
			targetRow.append(change);
			rows.push(targetRow);

			// step 2: the card or drive to back up
			const sourceText = flow.sources.length ? flow.sources.map((x) => x.name + ' · ' + formatBytes(x.size)).join(', ') : T.insert_source;
			rows.push(row(flow.sources.length > 0, flow.sources.length === 0, '2 · ' + T.drive_source, sourceText, 'usb'));
			// the last backup: what it was and whether the card is safe to format
			const done = state.lastBackup;
			if (done && !flow.sources.length) {
				const tail = done.folder.split('/').slice(-2).join(' / ');
				const text = tail + '  ·  ' + (done.earlier ? fill(T.card_new_files, { n: done.ok - done.earlier, m: done.earlier }) : fill(T.files_n, { n: done.ok }) + '  ·  ' + formatBytes(done.bytes));
				const second = { running: T.mirror_running, done: T.mirror_done, failed: T.mirror_failed }[done.mirror] || '';
				const mark = row(done.missing === 0 && done.mirror !== 'failed', false, T.last_backup + '  ·  ' + (done.missing ? fill(T.missing_format, { n: done.missing }) : (second || T.all_verified + ': ' + T.safe_format)), text, 'usb');
				if (done.missing || done.mirror === 'failed') mark.classList.add('bad');
				// a second drive is connected: one tap copies this backup to it
				if (!done.missing && state.mirror && state.mirror.ready && (done.mirror === 'none' || done.mirror === 'failed')) {
					const copy = el('button', { class: 'btn flow-change', text: T.mirror_button });
					copy.addEventListener('click', () => busy(copy, async () => {
						const result = await api('mirror_start', {}, 'POST');
						openTaskSheet(result.task);
					}));
					mark.append(copy);
				}
				rows.push(mark);
			}
			// where the card goes: the project of the last backup with its next card (the start button takes it)
			if (ready && flow.sources.length && known) rows.push(row(true, false, '3 · ' + T.card_known, [known.client, known.crew, known.card].join(' / '), 'folder'));
		}
		node.replaceChildren(...rows);

		// step 3
		if (target.state === 'ready' && flow.sources.length && !known) {
			$('default-label').textContent = T.start;
			$('default-sub').textContent = flow.sources[0].name + ' → ' + target.name;
		}
	}

	function formatLeft(seconds) {
		if (seconds < 60) return '< 1 min';
		const minutes = Math.round(seconds / 60);
		return minutes < 60 ? minutes + ' min' : Math.floor(minutes / 60) + ' h ' + String(minutes % 60).padStart(2, '0') + ' min';
	}

	// the bar and the numbers of the copy as rsync reports them (bytes, not files): live, also when a big file is copied or
	// the display shows something else (the Wi-Fi manager connecting ...)
	function applyLive(copying) {
		const speed = $('status-speed');
		const live = copying && copying.live && copying.live.percent !== undefined ? copying.live : null;
		const stale = live && copying.now && copying.updated && copying.now - copying.updated > 8;
		if (!live) {
			speed.hidden = true;
			return;
		}
		$('progress').classList.remove('indeterminate');
		$('progress-bar').style.width = Math.min(100, live.percent) + '%';
		$('status-percent').textContent = Math.round(live.percent) + '%';
		const parts = [];
		if (!stale && live.rate) parts.push(formatBytes(live.rate) + '/s');
		if (!stale && live.eta !== null && live.eta !== undefined) parts.push(fill(T.copy_left, { time: formatLeft(live.eta) }));
		if (live.total) parts.push(fill(T.copy_of, { done: formatBytes(live.bytes), total: formatBytes(live.total) }));
		speed.textContent = parts.join('  ·  ');
		speed.hidden = !parts.length;
	}

	function renderCopying(copying) {
		applyLive(copying);
		// current file and the ones just before it
		const node = $('status-files');
		node.hidden = !copying || !copying.current;
		if (node.hidden) return;
		const recent = copying.recent.filter((name) => name !== copying.current).slice(-3).reverse();
		node.replaceChildren(
			el('div', { class: 'copying-current' }, [icon('file'), el('span', { text: copying.current })]),
			...recent.map((name) => el('div', { class: 'copying-done', text: name })),
		);
	}

	function storageChip(storage, role) {
		const used = storage.total ? (storage.total - storage.free) / storage.total : 0;
		const meter = el('i', { class: used > 0.9 ? 'full' : '' });
		meter.style.width = Math.round(used * 100) + '%';
		return el('div', { class: 'chip chip-' + role }, [
			el('b', { text: storageLabel(storage.id) }),
			storage.name ? el('small', { text: storage.name }) : null,
			el('div', { class: 'meter' }, meter),
			el('span', { text: formatBytes(storage.free) + ' ' + T.free }),
		]);
	}

	let stripSignature = '';
	function renderStorageStrip(storages) {
		// shown while a backup runs: target first, then source.
		// Only redrawn on changes.
		const signature = JSON.stringify(storages.map((x) => [x.id, x.name, Math.round((x.free || 0) / 1e8)]));
		if (signature === stripSignature) return;
		stripSignature = signature;

		const strip = $('storage-strip');
		strip.replaceChildren();
		storages.filter((x) => x.id.endsWith('_target')).forEach((x) => strip.append(storageChip(x, 'target')));
		storages.filter((x) => x.id.endsWith('_source')).forEach((x) => strip.append(storageChip(x, 'source')));
	}

	let statusTimer = null;
	async function pollStatus() {
		clearTimeout(statusTimer);
		if (state.powering) return;
		try {
			if (!document.hidden) {
				renderStatus(await api('status'));
			}
			state.failures = 0;
			$('offline').hidden = true;
		} catch (e) {
			state.failures++;
			if (state.failures >= 2) {
				$('offline').textContent = T.connection_lost;
				$('offline').hidden = false;
				$('state-pill').classList.add('offline');
			}
		}
		// idle: every 5 s is enough (actions refresh at once), every 2 s while a backup runs
		// (a screen that is off asks every 30 s: every request starts several programs on the box)
		const dark = typeof sleepState !== 'undefined' && sleepState.asleep && !state.running;
		statusTimer = setTimeout(pollStatus, dark ? (state.hasTransfer ? 8000 : 30000) : (state.failures ? Math.min(10000, STATUS_INTERVAL_MS * state.failures) : (state.running ? STATUS_INTERVAL_MS : STATUS_IDLE_INTERVAL_MS)));
	}

	function refreshStatusSoon() {
		setTimeout(pollStatus, 700);
	}

	// ---------- services / backup ----------

	async function loadServices(force) {
		if (state.services && !force) return state.services;
		state.services = await api('services');
		state.wizard.options = Object.assign({}, state.services.defaults);
		delete state.wizard.options.source;
		delete state.wizard.options.target;
		return state.services;
	}

	function serviceById(list, id) {
		return (list || []).find((service) => service.id === id);
	}

	// ---------- date and time picker (new event, clock) ----------
	// day, month and year (and a time) with - / + buttons: a button held down repeats, days roll over into the next month,
	// months into the next year. Answer: {y, m, d, h, min, withTime, stamp} or null for back.
	function dateTimePicker(options) {
		return new Promise((resolve) => {
			const body = $('sheet-body');
			$('sheet-title').textContent = options.title;
			$('sheet-sub').textContent = options.sub || '';
			if ($('drive-sheet').hidden) {
				$('drive-sheet').hidden = false;
				openOverlay(sheetBack);
			}
			const start = options.initial || new Date();
			const w = { y: start.getFullYear(), m: start.getMonth(), d: start.getDate(), h: start.getHours(), min: (Math.round(start.getMinutes() / 5) * 5) % 60, time: !options.optionalTime };
			const pad = (n) => String(n).padStart(2, '0');
			const monthName = (m) => new Intl.DateTimeFormat(document.documentElement.lang || undefined, { month: 'short' }).format(new Date(2000, m, 1));
			const daysIn = (y, m) => new Date(y, m + 1, 0).getDate();
			// the stamp (the folder name) has 24 hours, so that the folders sort by time; the picker shows 12 hours
			const stamp = () => w.y + '-' + pad(w.m + 1) + '-' + pad(w.d) + (w.time ? ' ' + pad(w.h) + pad(w.min) : '');
			const hour12 = () => w.h % 12 || 12;
			const period = () => (w.h < 12 ? 'AM' : 'PM');

			// a button that repeats while it is held down
			const stepButton = (symbol, step) => {
				const button = el('button', { class: 'btn btn-icon step-btn', type: 'button', 'aria-label': symbol, text: symbol });
				let timer = null;
				let repeat = null;
				const stop = () => { clearTimeout(timer); clearInterval(repeat); timer = repeat = null; };
				button.addEventListener('pointerdown', () => {
					step();
					// (never runs on once the button is gone: the sheet was closed)
					timer = setTimeout(() => { repeat = setInterval(() => { if (!button.isConnected) stop(); else step(); }, 90); }, 420);
				});
				['pointerup', 'pointercancel', 'pointerleave'].forEach((type) => button.addEventListener(type, stop));
				return button;
			};
			// the buttons stay where they are (a held button repeats): only the values are written again
			const values = {};
			const stepper = (name, change) => {
				values[name] = el('b');
				return el('div', { class: 'stepper' }, [stepButton('−', () => { change(-1); refresh(); }), values[name], stepButton('+', () => { change(1); refresh(); })]);
			};
			const clamp = () => { w.d = Math.min(w.d, daysIn(w.y, w.m)); };
			const preview = el('p', { class: 'when-preview' });
			const folderName = el('p', { class: 'sheet-note when-folder' });
			const note = el('p', { class: 'sheet-note warn', hidden: true });
			const periodButton = el('button', { class: 'btn when-period', type: 'button' });
			const timeToggle = el('button', { class: 'btn when-label-btn', type: 'button' });
			const timeRow = el('div', { class: 'when-row' });

			const refresh = () => {
				values.d.textContent = pad(w.d);
				values.m.textContent = monthName(w.m);
				values.y.textContent = String(w.y);
				values.h.textContent = String(hour12());
				values.min.textContent = pad(w.min);
				periodButton.textContent = period();
				timeToggle.textContent = w.time ? T.project_time : T.project_no_time;
				timeRow.classList.toggle('off', !w.time);
				preview.textContent = w.d + ' ' + monthName(w.m) + ' ' + w.y + (w.time ? '  ·  ' + hour12() + ':' + pad(w.min) + ' ' + period() : '');
				folderName.textContent = options.optionalTime ? T.project_folder + ': ' + stamp() : '';
			};

			const date = el('div', { class: 'when-row' }, [
				el('span', { class: 'when-label', text: T.project_date }),
				stepper('d', (n) => { const next = new Date(w.y, w.m, w.d + n); w.y = next.getFullYear(); w.m = next.getMonth(); w.d = next.getDate(); }),
				stepper('m', (n) => { const total = w.y * 12 + w.m + n; w.y = Math.floor(total / 12); w.m = total % 12; clamp(); }),
				stepper('y', (n) => { w.y += n; clamp(); }),
			]);
			if (options.optionalTime) {
				timeToggle.onclick = () => { w.time = !w.time; refresh(); };
			} else {
				timeToggle.textContent = T.project_time;
				timeToggle.disabled = true;
			}
			// AM / PM: the other half of the day, the same hour
			periodButton.onclick = () => { w.time = true; w.h = (w.h + 12) % 24; refresh(); };
			timeRow.replaceChildren(
				timeToggle,
				stepper('h', (n) => { w.time = true; w.h = (w.h + n + 24) % 24; }),
				stepper('min', (n) => { w.time = true; w.min = (w.min + n * (options.optionalTime ? 5 : 1) + 60) % 60; }),
				periodButton,
			);
			body.replaceChildren(
				date,
				timeRow,
				preview,
				folderName,
				note,
				el('div', { class: 'btn-row' }, [
					sheetButton('left', T.back, '', async () => resolve(null)),
					sheetButton('calendar', T.project_today, '', async () => {
						const t = new Date();
						w.y = t.getFullYear(); w.m = t.getMonth(); w.d = t.getDate();
						refresh();
					}),
					sheetButton('right', options.nextLabel, 'btn-primary', async () => resolve({ y: w.y, m: w.m, d: w.d, h: w.h, min: w.min, withTime: w.time, stamp: stamp() })),
				]),
			);
			refresh();
			// a clock that may be wrong makes the date wrong: said where the date is picked
			if (options.clockNote) {
				api('clock').then((data) => {
					if (data.clock && !data.clock.synced) {
						note.textContent = T.clock_warning.replace('{time}', new Date(data.clock.time * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short', hour12: true }));
						note.hidden = false;
					}
				}).catch(() => {});
			}
		});
	}

	// ---------- second copy ----------

	async function openMirror() {
		$('sheet-title').textContent = T.mirror;
		$('sheet-sub').textContent = '';
		const body = $('sheet-body');
		body.replaceChildren(el('p', { class: 'sheet-note', text: T.loading }));
		if ($('drive-sheet').hidden) {
			$('drive-sheet').hidden = false;
			openOverlay(sheetBack);
		}
		let data;
		try {
			data = await api('mirror');
		} catch (e) {
			body.replaceChildren(el('p', { class: 'sheet-note warn', text: e.message }));
			return;
		}
		const config = data.config;
		const save = async (id, auto) => {
			await api('mirror_set', { id: id, auto: auto ? '1' : '0' }, 'POST');
			await openMirror();
		};
		const list = el('div', { class: 'list' });
		data.candidates.forEach((drive) => list.append(sheetButton(config.id === drive.id ? 'check' : 'usb', drive.name + ' · ' + formatBytes(drive.size), 'btn-wide' + (config.id === drive.id ? ' btn-primary' : ''), async () => save(drive.id, config.auto))));
		const toggle = el('button', { class: 'toggle', role: 'switch', 'aria-checked': String(!!config.auto) }, [el('span', { class: 'switch' }), el('span', { text: T.mirror_auto })]);
		toggle.addEventListener('click', () => busy(toggle, async () => save(config.id, !config.auto)));
		body.replaceChildren(...[
			el('p', { class: 'sheet-note', text: T.mirror_note }),
			el('h4', { text: T.mirror_pick }),
			data.candidates.length ? list : el('p', { class: 'sheet-note warn', text: T.mirror_none }),
			config.id ? toggle : null,
			data.ready && data.last && data.last.folder ? sheetButton('copy', T.mirror_now, 'btn-wide', async () => {
				const result = await api('mirror_start', {}, 'POST');
				openTaskSheet(result.task);
			}) : null,
			config.id ? sheetButton('close', T.mirror_off, '', async () => save('', false)) : null,
			sheetButton('check', T.close, '', async () => closeDriveSheet()),
		].filter(Boolean));
	}

	// ---------- clock ----------

	async function openClock() {
		$('sheet-title').textContent = T.clock;
		$('sheet-sub').textContent = '';
		const body = $('sheet-body');
		body.replaceChildren(el('p', { class: 'sheet-note', text: T.loading }));
		if ($('drive-sheet').hidden) {
			$('drive-sheet').hidden = false;
			openOverlay(sheetBack);
		}
		let clock;
		try {
			clock = (await api('clock')).clock;
		} catch (e) {
			body.replaceChildren(el('p', { class: 'sheet-note warn', text: e.message }));
			return;
		}
		const close = () => sheetButton('check', T.close, '', async () => closeDriveSheet());
		const set = async (params) => {
			const result = await api('set_time', params, 'POST');
			toast(T.clock_done);
			clock = result.clock;
			await openClock();
		};
		const show = [
			el('p', { class: 'when-preview', text: new Date(clock.time * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short', hour12: true }) }),
			el('p', { class: 'sheet-note ' + (clock.synced ? 'ok' : 'warn'), text: clock.synced ? T.clock_synced : T.clock_not_synced }),
			el('p', { class: 'sheet-note', text: T.clock_tz + ': ' + clock.tz + (clock.rtc ? '' : '  ·  ' + T.clock_battery) }),
		];
		const buttons = [];
		if (!clock.local) {
			// a phone / the app: its own clock is the right one
			buttons.push(sheetButton('check', T.clock_use_device, 'btn-primary btn-wide', async () => set({ epoch: Math.floor(Date.now() / 1000), tz: Intl.DateTimeFormat().resolvedOptions().timeZone || '' })));
		}
		buttons.push(sheetButton('calendar', T.clock_set, clock.local ? 'btn-primary btn-wide' : 'btn-wide', async () => {
			const picked = await dateTimePicker({ title: T.clock_set, sub: clock.tz, optionalTime: false, nextLabel: T.ok, initial: new Date(clock.time * 1000) });
			if (picked === null) {
				await openClock();
				return;
			}
			await set({ year: picked.y, month: picked.m + 1, day: picked.d, hour: picked.h, minute: picked.min });
		}));
		body.replaceChildren(...show, ...buttons, close());
	}

	// ---------- project: client / event / crew / card ----------
	// A backup goes to <client>/<event>/<crew>/<card> on the backup drive. The sheet offers the saved ones or a new name
	// (typed with the on-screen keyboard); the answer is {client, event, crew, card}, {} for "without" or null when closed.

	let sheetOnClose = null;

	function chooseProject(targetKind, fixed) {
		// fixed: {client, crew, card, event} of a card that is known: only its event is asked
		// local backup drives only (a cloud target has its own folders)
		if (!['usb', 'nvme', 'flow'].includes(targetKind)) return Promise.resolve({});
		return new Promise((resolve) => {
			const body = $('sheet-body');
			const pick = { client: '', event: '', crew: '' };
			let finished = false;
			const finish = (value) => {
				if (finished) return;
				finished = true;
				sheetOnClose = null;
				if (!$('drive-sheet').hidden) closeDriveSheet();
				resolve(value);
			};
			// closed by its X or the back gesture: nothing is started
			sheetOnClose = () => {
				if (finished) return;
				finished = true;
				resolve(null);
			};
			const show = (title, sub) => {
				$('sheet-title').textContent = title;
				$('sheet-sub').textContent = sub || '';
				if ($('drive-sheet').hidden) {
					$('drive-sheet').hidden = false;
					openOverlay(sheetBack);
				}
			};
			const askName = async (label) => {
				const name = await confirmDialog(label, '', T.ok, 'btn-primary', '', true);
				return name || null;
			};
			const fail = (e) => {
				toast(e.message, true);
				finish(null);
			};

			// the date (and a time) of a new event: the picker below; null for back
			const askWhen = async () => {
				const result = await dateTimePicker({ title: T.project_when, sub: pick.client, optionalTime: true, nextLabel: T.project_next, clockNote: true });
				if (result === null) return null;
				return result.stamp;
			};

			async function stepClient() {
				show(T.project_choose_client);
				body.replaceChildren(el('p', { class: 'sheet-note', text: '…' }));
				let data;
				try {
					data = await api('projects', { target: targetKind });
				} catch (e) {
					fail(e);
					return;
				}
				const list = el('div', { class: 'list' });
				data.clients.forEach((name) => list.append(sheetButton('folder', name, 'btn-wide', async () => {
					pick.client = name;
					await stepEvent();
				})));
				const last = data.last;
				body.replaceChildren(...[
					false ? sheetButton('right', T.project_same.replace('{name}', [last.client, last.event, last.crew, last.next].join(' · ')), 'btn-primary btn-wide same-project', async () => finish({ client: last.client, event: last.event, crew: last.crew, card: last.next })) : null,
					sheetButton('plus', T.project_new_client, 'btn-primary btn-wide', async () => {
						const name = await askName(T.project_client_name);
						if (!name) return;
						pick.client = (await api('project_create', { target: targetKind, client: name }, 'POST')).client;
						await stepEvent();
					}),
					data.clients.length ? list : el('p', { class: 'sheet-note', text: T.project_none }),
					sheetButton('right', T.project_skip, 'btn-wide', async () => finish({})),
				].filter(Boolean));
			}

			async function stepEvent() {
				show(T.project_choose_event.replace('{client}', pick.client));
				body.replaceChildren(el('p', { class: 'sheet-note', text: '…' }));
				let data;
				try {
					data = await api('projects', { target: targetKind, client: pick.client });
				} catch (e) {
					fail(e);
					return;
				}
				const list = el('div', { class: 'list' });
				const counts = data.counts || {};
				data.events.forEach((name) => list.append(sheetButton('folder', name + (counts[name] ? '  ·  ' + (counts[name] === 1 ? T.project_card_one : T.project_card_many).replace('{n}', String(counts[name])) : ''), 'btn-wide', async () => {
					pick.event = name;
					await afterEvent();
				})));
				// a new event: the date (and a time) are picked with buttons, then the name is typed (it can stay empty)
				body.replaceChildren(...[
					sheetButton('plus', T.project_new_event, 'btn-primary btn-wide', async () => {
						const when = await askWhen();
						if (when === null) {
							await stepEvent();
							return;
						}
						const name = await confirmDialog(T.project_event_label, when, T.ok, 'btn-primary', '', true);
						if (name === null) {
							await stepEvent();
							return;
						}
						pick.event = (await api('project_create', { target: targetKind, client: pick.client, event: name ? when + ' ' + name : when }, 'POST')).event;
						await afterEvent();
					}),
					fixed && fixed.event && data.events.includes(fixed.event) ? sheetButton('right', T.project_same_event.replace('{name}', fixed.event), 'btn-primary btn-wide same-project', async () => {
						pick.event = fixed.event;
						await afterEvent();
					}) : null,
					data.events.length ? list : el('p', { class: 'sheet-note', text: T.project_event_none }),
					fixed ? null : sheetButton('left', T.back, '', async () => stepClient()),
				].filter(Boolean));
			}

			// a known card has its crew and card: nothing more is asked
			async function afterEvent() {
				if (fixed) finish({ client: fixed.client, event: pick.event, crew: fixed.crew, card: fixed.card });
				else await stepCrew();
			}

			async function stepCrew() {
				show(T.project_choose_crew.replace('{client}', pick.client), pick.event);
				body.replaceChildren(el('p', { class: 'sheet-note', text: '…' }));
				let data;
				try {
					data = await api('projects', { target: targetKind, client: pick.client, event: pick.event });
				} catch (e) {
					fail(e);
					return;
				}
				const crews = data.crews.slice();
				// crews of other clients are offered too (the same crew often works for several clients)
				(data.saved_crews || []).forEach((name) => {
					if (!crews.some((crew) => crew.name === name)) crews.push({ name: name, cards: [], other: true });
				});
				const list = el('div', { class: 'list' });
				const count = (n) => (n === 1 ? T.project_card_one : T.project_card_many).replace('{n}', String(n));
				crews.forEach((crew) => list.append(sheetButton('folder', crew.name + (crew.cards.length ? '  ·  ' + count(crew.cards.length) : ''), 'btn-wide' + (crew.other ? ' muted' : ''), async () => {
					pick.crew = crew.name;
					await stepCard(crew.cards);
				})));
				body.replaceChildren(
					sheetButton('plus', T.project_new_crew, 'btn-primary btn-wide', async () => {
						const name = await askName(T.project_crew_name);
						if (!name) return;
						pick.crew = (await api('project_create', { target: targetKind, client: pick.client, event: pick.event, crew: name }, 'POST')).crew;
						await stepCard([]);
					}),
					crews.length ? list : el('div'),
					sheetButton('left', T.back, '', async () => stepEvent()),
				);
			}

			async function stepCard(cards) {
				show(T.project_choose_card.replace('{crew}', pick.crew), pick.client + ' / ' + pick.event + ' / ' + pick.crew);
				// Card 1, Card 2 ...: the next number is offered, a card already backed up can be continued
				const numbers = cards.map((name) => Number((/^card (\d+)$/i.exec(name) || [])[1] || 0));
				const next = 'Card ' + (Math.max(0, ...numbers) + 1);
				const choose = (card) => finish({ client: pick.client, event: pick.event, crew: pick.crew, card: card });
				const list = el('div', { class: 'list' });
				cards.forEach((name) => list.append(sheetButton('folder', T.project_card_again.replace('{name}', name), 'btn-wide', async () => choose(name))));
				body.replaceChildren(
					sheetButton('plus', T.project_new_card.replace('{name}', next), 'btn-primary btn-wide', async () => choose(next)),
					cards.length ? list : el('div'),
					sheetButton('edit', T.project_other_card, 'btn-wide', async () => {
						const name = await askName(T.project_card_name);
						if (name) choose(name);
					}),
					sheetButton('left', T.back, '', async () => stepCrew()),
				);
			}

			if (fixed) {
				pick.client = fixed.client;
				stepEvent();
			} else {
				stepClient();
			}
		});
	}

	async function startBackup(source, target, options) {
		if (state.running) {
			const ok = await confirmDialog(T.start + '?', T.busy_warning, T.start);
			if (!ok) return;
		}
		const project = await chooseProject(target);
		if (project === null) return;
		const params = Object.assign({ source: source, target: target }, project);
		for (const [key, value] of Object.entries(options)) {
			params[key] = value ? '1' : '0';
		}
		const result = await api('backup', params, 'POST');
		toast(result.message);
		state.running = true;
		resetWizard();
		showPage('home');
		refreshStatusSoon();
	}

	function resetWizard() {
		state.wizard.step = 0;
		state.wizard.source = null;
		state.wizard.target = null;
		if (state.services) {
			state.wizard.options = Object.assign({}, state.services.defaults);
			delete state.wizard.options.source;
			delete state.wizard.options.target;
		}
	}

	function renderWizard() {
		const s = state.services;
		const w = state.wizard;
		const body = $('wizard-body');
		body.replaceChildren();
		body.scrollTop = 0;

		document.querySelectorAll('.step').forEach((node) => node.classList.toggle('done', Number(node.dataset.step) <= w.step));
		$('wizard-back').disabled = w.step === 0;
		$('wizard-foot').hidden = w.step !== 2;

		if (w.step === 0) {
			$('wizard-title').textContent = T.choose_source;
			const grid = el('div', { class: 'tile-grid' });
			s.sources.forEach((service) => {
				// a camera that is not connected, an FTP server that is not running: the tile says so (tap: what to do)
				const blocked = !!service.needs;
				grid.append(el('button', {
					class: 'tile' + (w.source === service.id ? ' selected' : '') + (blocked ? ' needs' : ''),
					disabled: !blocked && !(s.allowed[service.id] || []).length,
					onclick: () => {
						if (blocked) {
							toast(service.needs, true);
							return;
						}
						w.source = service.id; w.target = null; w.step = 1; renderWizard();
					},
				}, [icon(service.kind), el('span', { text: service.label }), blocked ? el('small', { class: 'tile-hint', text: T.needs_setup }) : null]));
			});
			body.append(grid);
		}

		if (w.step === 1) {
			$('wizard-title').textContent = T.choose_target;
			body.append(el('div', { class: 'summary' }, [icon(serviceById(s.sources, w.source).kind), el('span', { text: serviceById(s.sources, w.source).label + ' →' })]));
			const grid = el('div', { class: 'tile-grid' });
			const allowed = s.allowed[w.source] || [];
			s.targets.forEach((service) => {
				grid.append(el('button', {
					class: 'tile' + (w.target === service.id ? ' selected' : ''),
					disabled: !allowed.includes(service.id),
					onclick: () => { w.target = service.id; w.step = 2; renderWizard(); },
				}, [icon(service.kind), el('span', { text: service.label })]));
			});
			body.append(grid);
		}

		if (w.step === 2) {
			$('wizard-title').textContent = T.options;
			body.append(el('div', { class: 'summary' }, [
				icon(serviceById(s.sources, w.source).kind),
				el('span', { text: serviceById(s.sources, w.source).label + ' → ' + serviceById(s.targets, w.target).label }),
			]));
			Object.keys(T.option_labels).forEach((key) => {
				const toggle = el('button', { class: 'toggle', role: 'switch', 'aria-checked': String(!!w.options[key]) }, [
					el('span', { class: 'switch' }),
					el('span', { text: T.option_labels[key] }),
				]);
				toggle.addEventListener('click', () => {
					w.options[key] = !w.options[key];
					toggle.setAttribute('aria-checked', String(w.options[key]));
				});
				body.append(toggle);
			});
		}
	}

	function openViewer(index) {
		// the photos and videos of the folder of the Files tab (state.viewerFiles)
		const list = state.viewerFiles || [];
		const item = list[index];
		if (!item) return;
		state.viewerIndex = index;
		if ($('viewer').hidden) openOverlay(hideViewer);
		$('viewer-download').hidden = !item.url;
		if (item.url) {
			$('viewer-download').href = item.url + (item.url.includes('action=file') ? '&dl=1' : '');
			$('viewer-download').setAttribute('download', item.name);
		}
		const caption = item.name + (item.date ? '  ·  ' + formatDate(item.date) : '');
		const img = $('viewer-img');
		const video = $('viewer-video');
		stopVideo();
		if (item.video && item.file) {
			// play right away; fall back to the low resolution copy, then explain
			img.hidden = true;
			video.hidden = false;
			$('viewer').classList.add('playing');
			video.poster = item.thumb || '';
			let fallback = item.preview;
			video.onerror = () => {
				if (fallback) {
					video.src = fallback;
					fallback = null;
					video.play().catch(() => {});
				} else {
					video.hidden = true;
					$('viewer').classList.remove('playing');
					img.hidden = !item.thumb;
					$('viewer-caption').textContent = caption + '  ·  ' + T.video_unsupported;
				}
			};
			video.src = item.file;
			video.play().catch(() => {});
		} else {
			// the preview is made on the box when the file has none yet: that takes a moment for a big picture or a RAW file
			img.hidden = !item.thumb;
			$('viewer-caption').textContent = caption;
			if (item.thumb) {
				const note = (text) => { $('viewer-caption').textContent = caption + '  ·  ' + text; };
				const webImage = ['jpg', 'jpeg', 'png', 'gif', 'webp'].includes((item.ext || '').toLowerCase());
				let triedOriginal = false;
				note(T.preview_loading);
				// the sharp picture of the file follows the thumbnail (large=1: the full-screen size)
				const sharp = () => {
					// a 1600 px preview made by the box for every kind of file: light for the Pi (a 24 MP original would take long
					// to decode), sharp on the 800 x 480 screen
					if (!state.viewerFiles || !state.files.medium || !item.path) return;
					const source = 'touch-api.php?action=thumb&medium=' + encodeURIComponent(state.files.medium) + '&path=' + encodeURIComponent(item.path) + '&large=1';
					const big = new Image();
					big.onload = () => {
						if (state.viewerIndex === index && !$('viewer').hidden && img.dataset.sharp === item.name) img.src = source;
					};
					big.src = source;
				};
				img.onload = () => {
					$('viewer-caption').textContent = caption;
					if (img.dataset.sharp !== item.name) {
						img.dataset.sharp = item.name;
						sharp();
					}
				};
				let retries = 0;
				img.onerror = () => {
					jslog('picture failed: ' + img.getAttribute('src'));
					// a HEIF / HIF picture waits for its turn (one decode at a time): asked again a moment later
					if (['heic', 'heif', 'hif'].includes((item.ext || '').toLowerCase()) && retries < 2 && state.viewerIndex === index && !$('viewer').hidden) {
						retries += 1;
						note(T.preview_loading);
						setTimeout(() => { if (state.viewerIndex === index && !$('viewer').hidden) img.src = item.thumb + (item.thumb.includes('?') ? '&' : '?') + 'r=' + retries; }, 2500);
						return;
					}
					// the preview could not be made: a picture the browser can show itself is shown as it is
					if (webImage && item.url && !triedOriginal) {
						triedOriginal = true;
						img.src = item.url;
						return;
					}
					img.hidden = true;
					note(T.preview_failed);
				};
				img.src = item.thumb;
			}
		}
		if (item.video && item.file) $('viewer-caption').textContent = caption;
		$('viewer').hidden = false;
		jslog('viewer open: ' + item.name + ' ' + img.hidden + ' ' + (img.getAttribute('src') || ''));
		$('viewer-prev').disabled = index <= 0;
		$('viewer-next').disabled = index >= list.length - 1 && !filesHaveMore();
	}

	function stopVideo() {
		const video = $('viewer-video');
		video.onerror = null;
		video.pause();
		video.removeAttribute('src');
		video.load();
		video.hidden = true;
		$('viewer').classList.remove('playing');
	}

	function showPowerNote(open) {
		$('power-note').hidden = !open;
		$('power-pill').setAttribute('aria-expanded', String(!!open));
	}

	function hideViewer() {
		stopVideo();
		$('viewer').hidden = true;
		state.viewerFiles = null;
	}

	async function stepViewer(delta) {
		// previous / next file of the folder; at the end of the files loaded so far the next page of the folder comes in
		const list = state.viewerFiles || [];
		const index = state.viewerIndex + delta;
		if (index < 0) return;
		if (index >= list.length) {
			if (!filesHaveMore()) return;
			await loadFiles(true);
			state.viewerFiles = state.files.entries.filter((x) => x.type === 'file' && x.media);
			if (index >= state.viewerFiles.length) return;
		}
		openViewer(index);
	}

	function filesHaveMore() {
		return (state.files.start || 0) + state.files.entries.length < (state.files.total || 0);
	}

	// ---------- files ----------

	function fileRow(entry) {
		let preview;
		if (entry.type === 'dir') {
			preview = el('span', { class: 'file-icon folder' }, icon('folder'));
		} else if (entry.thumb) {
			// a preview is made when the row comes into view (fast: no full decode, a raw file's embedded preview)
			preview = el('img', { class: 'file-thumb', src: entry.thumb, alt: '', loading: 'lazy' });
			preview.addEventListener('error', () => preview.replaceWith(el('span', { class: 'file-icon' }, el('b', { text: entry.ext }))), { once: true });
		} else {
			preview = el('span', { class: 'file-icon' }, el('b', { text: entry.ext || '' }));
		}
		const sub = entry.type === 'dir' ? '' : formatBytes(entry.size) + '  ·  ' + formatDate(entry.date);
		const row = el('button', { class: 'file-row', 'data-path': entry.path }, [
			el('span', { class: 'file-check' }, icon('check')),
			preview,
			// the folder of the latest backup (and the folders that lead to it) carries the tag
			el('span', { class: 'file-text' }, [el('b', { text: entry.name }), sub ? el('small', { text: sub }) : null]),
			entry.new ? el('span', { class: 'new-tag', text: T.files_new }) : null,
			entry.type === 'dir' ? icon('right') : null,
		]);
		onLongPress(row, () => startSelection(entry.path));
		row.addEventListener('click', () => {
			if (row.dataset.longPressed) {
				delete row.dataset.longPressed;
				return;
			}
			if (state.files.selecting) {
				toggleSelected(entry.path);
				return;
			}
			if (entry.type === 'dir') {
				state.files.path = entry.path;
				filesStep();
				loadFiles();
			} else if (entry.media) {
				jslog('file tap: ' + entry.name + ' media=' + entry.media + ' thumb=' + entry.thumb);
				// every photo and video of the folder loaded so far
				const media = state.files.entries.filter((x) => x.type === 'file' && x.media);
				state.viewerFiles = media;
				openViewer(media.indexOf(entry));
			} else {
				// other files: what it is, then download (the box's own screen can not save a file: it only shows the line)
				toast(entry.name + '  ·  ' + formatBytes(entry.size) + '  ·  ' + formatDate(entry.date));
				const link = el('a', { href: entry.url + (entry.url.includes('action=file') ? '&dl=1' : ''), download: entry.name });
				document.body.append(link);
				link.click();
				link.remove();
			}
		});
		return row;
	}

	async function loadFiles(more, jump) {
		// browse the folders of the mounted drives (hidden files are left out by the box);
		// a folder comes in pages: the next one is added by scrolling to the end (more === true), or the list starts at
		// the first or the last page (jump 'start' / 'end')
		const append = more === true;
		let offset = 0;
		if (append) offset = (state.files.start || 0) + state.files.entries.length;
		else if (jump === 'end') offset = Math.max(0, (state.files.total || 0) - FILES_PER_PAGE);
		else if (typeof jump === 'number') offset = Math.max(0, jump);
		if (state.files.observer) state.files.observer.disconnect();
		let data;
		try {
			data = await api('files', { medium: state.files.medium, path: state.files.path, offset: offset, limit: FILES_PER_PAGE });
		} catch (e) {
			toast(e.message, true);
			return;
		}
		state.files.medium = data.medium || '';
		state.files.path = data.path;
		state.files.drives = data.drives || [];
		state.files.total = data.total || 0;
		const start = append ? (state.files.start || 0) : (data.offset || 0);
		state.files.start = start;

		// every attached drive; tapping one that is not mounted opens it (read only, no backup role;
		// the backup drive chosen on the home screen is opened as target)
		const drives = $('files-drives');
		drives.replaceChildren();
		data.drives.forEach((drive) => {
			const text = [drive.name, drive.label || formatBytes(drive.size)].filter(Boolean).join(' · ');
			const button = el('button', { class: 'btn' + (drive.id === data.medium ? ' selected' : '') + (drive.mounted ? '' : ' unmounted'), text: text });
			button.addEventListener('click', () => busy(button, async () => {
				if (!drive.mounted) {
					const result = await api('open_drive', { path: drive.path }, 'POST');
					drive.id = result.medium;
				}
				state.files.medium = drive.id;
				state.files.path = '';
				filesStep();
				await loadFiles();
			}));
			drives.append(button);
		});

		const current = data.drives.find((x) => x.id === data.medium) || {};
		const label = current.name || current.label || '';
		const shown = (append ? state.files.entries.length : 0) + (data.entries || []).length;
		const count = data.total > FILES_PER_PAGE ? (start + 1) + '–' + (start + shown) + ' / ' + data.total : data.total;
		// the end of the path stays visible (the folder you are in), the drive's long name gives way; the count is never cut off
		$('crumb-path').textContent = data.path ? label + ' / ' + data.path.split('/').join(' / ') : label;
		$('crumb-count').textContent = data.total ? count : '';
		// jump to the first or the last files: for every folder with more than a screen of files (several pages: the
		// first / last page is loaded, else the list is scrolled to its start / end)
		$('files-info').hidden = !data.medium;
		$('files-first').hidden = !(data.total > 5);
		$('files-last').hidden = !(data.total > 5);
		$('files-up').disabled = !data.path;

		const list = $('files-list');
		if (append) {
			state.files.entries = state.files.entries.concat(data.entries || []);
			list.querySelector('.files-more')?.remove();
		} else {
			state.files.entries = data.entries || [];
			endSelection();
			list.replaceChildren();
			list.scrollTop = 0;
		}
		if (!data.drives.length) {
			list.append(el('div', { class: 'empty' }, [icon('folder'), el('span', { text: T.no_drive })]));
			return;
		}
		if (!data.medium) {
			list.append(el('div', { class: 'empty' }, [icon('folder'), el('span', { text: T.open_drive })]));
			return;
		}
		if (!data.entries.length) {
			list.append(el('div', { class: 'empty' }, [icon('folder'), el('span', { text: T.empty_folder })]));
			return;
		}

		data.entries.forEach((entry) => list.append(fileRow(entry)));

		if (data.truncated) {
			const more = el('button', { class: 'btn files-more', text: fill(T.files_more, { n: data.total - start - state.files.entries.length }) });
			more.addEventListener('click', () => busy(more, () => loadFiles(true)));
			list.append(more);
			// the next page loads by itself when the end of the list comes into view (no need to press it again and again)
			if ('IntersectionObserver' in window) {
				state.files.observer = new IntersectionObserver((items) => {
					if (!items.some((item) => item.isIntersecting) || state.files.loadingMore) return;
					state.files.loadingMore = true;
					loadFiles(true).finally(() => { state.files.loadingMore = false; });
				}, { root: list, rootMargin: '400px' });
				state.files.observer.observe(more);
			}
		}
		if (!append) {
			addEarlier();
			// (a list that starts at a found file: the view is set by the search)
			list.scrollTop = jump === 'end' ? list.scrollHeight : 0;
		}
	}

	// the files before the first one that is loaded (after a jump into the middle of a folder): they come in when the top of
	// the list is reached, the view stays where it is
	function updateFilesCount() {
		const f = state.files;
		$('crumb-count').textContent = f.total ? (f.total > FILES_PER_PAGE ? (f.start + 1) + '–' + (f.start + f.entries.length) + ' / ' + f.total : f.total) : '';
	}

	function addEarlier() {
		const list = $('files-list');
		const f = state.files;
		if (f.topObserver) f.topObserver.disconnect();
		list.querySelector('.files-earlier')?.remove();
		if (!(f.start > 0) || !f.entries.length) return;
		const earlier = el('button', { class: 'btn files-earlier', text: fill(T.files_earlier, { n: f.start }) });
		earlier.addEventListener('click', () => busy(earlier, loadFilesBefore));
		list.prepend(earlier);
		if ('IntersectionObserver' in window) {
			f.topObserver = new IntersectionObserver((items) => {
				if (!items.some((item) => item.isIntersecting) || f.loadingMore) return;
				f.loadingMore = true;
				loadFilesBefore().finally(() => { f.loadingMore = false; });
			}, { root: list, rootMargin: '300px' });
			f.topObserver.observe(earlier);
		}
	}

	async function loadFilesBefore() {
		const f = state.files;
		if (!(f.start > 0)) return;
		const newStart = Math.max(0, f.start - FILES_PER_PAGE);
		let data;
		try {
			data = await api('files', { medium: f.medium, path: f.path, offset: newStart, limit: f.start - newStart });
		} catch (e) {
			toast(e.message, true);
			return;
		}
		const list = $('files-list');
		const anchor = list.querySelector('.file-row');
		const top = anchor ? anchor.getBoundingClientRect().top : 0;
		list.querySelector('.files-earlier')?.remove();
		const first = list.firstChild;
		(data.entries || []).forEach((entry) => list.insertBefore(fileRow(entry), first));
		f.entries = (data.entries || []).concat(f.entries);
		f.start = newStart;
		// the rows that were in view stay where they were
		if (anchor) list.scrollTop += anchor.getBoundingClientRect().top - top;
		updateFilesCount();
		addEarlier();
	}

	// ---------- search in a folder ----------

	const find = { matches: [], pos: -1, timer: null, run: 0 };

	function openFind() {
		// the drives and the folder bar make room: the search bar is at the top, above the keyboard
		$('files-drives').hidden = true;
		$('files-bar').hidden = true;
		$('files-find').hidden = false;
		const input = $('find-input');
		input.placeholder = T.files_search_hint;
		input.focus();
		// the on-screen keyboard of the box's screen opens on a tap on the field
		setTimeout(() => input.dispatchEvent(new MouseEvent('click', { bubbles: true })), 100);
	}

	function closeFind() {
		$('files-find').hidden = true;
		$('files-bar').hidden = false;
		$('files-drives').hidden = false;
		$('find-input').value = '';
		find.matches = [];
		find.pos = -1;
		$('find-count').textContent = '';
		document.querySelectorAll('.file-row.found').forEach((row) => row.classList.remove('found'));
	}

	function showFindCount() {
		const n = find.matches.length;
		$('find-count').textContent = $('find-input').value.trim() ? (n ? (find.pos + 1) + ' / ' + n : T.files_no_match) : '';
		$('find-prev').disabled = n < 2;
		$('find-next').disabled = n < 2;
	}

	async function runFind() {
		const text = $('find-input').value.trim();
		const run = ++find.run;
		if (!text) {
			find.matches = [];
			find.pos = -1;
			showFindCount();
			return;
		}
		let data;
		try {
			data = await api('files', { medium: state.files.medium, path: state.files.path, find: text });
		} catch (e) {
			toast(e.message, true);
			return;
		}
		if (run !== find.run) return;
		find.matches = data.matches || [];
		find.pos = -1;
		if (find.matches.length) await goToMatch(0);
		else showFindCount();
	}

	async function goToMatch(position) {
		const n = find.matches.length;
		if (!n) return;
		find.pos = (position + n) % n;
		showFindCount();
		const place = find.matches[find.pos];
		// a match that is not loaded yet: the page around it comes in
		if (place < (state.files.start || 0) || place >= (state.files.start || 0) + state.files.entries.length) {
			await loadFiles(false, Math.max(0, place - 8));
		}
		const rows = $('files-list').querySelectorAll('.file-row');
		const row = rows[place - (state.files.start || 0)];
		document.querySelectorAll('.file-row.found').forEach((x) => x.classList.remove('found'));
		if (row) {
			row.classList.add('found');
			// at the top of the list: the part of it above the on-screen keyboard shows the file
			row.scrollIntoView({ block: 'start' });
		}
	}

	// long press (touch, mouse, resistive stylus) and the context menu of a long tap start the selection
	function onLongPress(node, callback) {
		let timer = null;
		let start = null;
		const cancel = () => { clearTimeout(timer); timer = null; };
		node.addEventListener('pointerdown', (event) => {
			start = [event.clientX, event.clientY];
			cancel();
			timer = setTimeout(() => {
				timer = null;
				node.dataset.longPressed = '1';
				callback();
			}, 550);
		});
		node.addEventListener('pointermove', (event) => {
			if (timer && start && Math.hypot(event.clientX - start[0], event.clientY - start[1]) > 10) cancel();
		});
		['pointerup', 'pointercancel', 'pointerleave'].forEach((type) => node.addEventListener(type, cancel));
		node.addEventListener('contextmenu', (event) => {
			event.preventDefault();
			if (!node.dataset.longPressed && !state.files.selecting) {
				cancel();
				node.dataset.longPressed = '1';
				callback();
			}
		});
	}

	function startSelection(path) {
		// the search bar gives way to the selection bar
		if (!$('files-find').hidden) closeFind();
		if (!state.files.selecting) {
			state.files.selecting = true;
			state.files.selected = new Set();
		}
		if (!state.files.selected.has(path)) toggleSelected(path);
	}

	function toggleSelected(path) {
		const selected = state.files.selected;
		if (selected.has(path)) selected.delete(path);
		else selected.add(path);
		if (!selected.size) {
			endSelection();
			return;
		}
		renderSelection();
	}

	function endSelection() {
		state.files.selecting = false;
		state.files.selected = new Set();
		renderSelection();
	}

	function renderSelection() {
		const f = state.files;
		$('files-list').classList.toggle('selecting', f.selecting);
		document.querySelectorAll('#files-list .file-row').forEach((row) => row.classList.toggle('selected', f.selected.has(row.dataset.path)));
		$('files-select').hidden = !f.selecting;
		// (while the search bar is open it takes the place of the folder bar)
		$('files-bar').hidden = f.selecting || !$('files-find').hidden;
		$('sel-count').textContent = fill(T.selected, { n: f.selected.size });
		$('sel-rename').disabled = f.selected.size !== 1;
	}

	async function fileOperation(op, extra) {
		const f = state.files;
		const params = Object.assign({ op: op, medium: f.medium, paths: JSON.stringify([...f.selected]) }, extra || {});
		await api('file_op', params, 'POST');
		endSelection();
		await loadFiles();
	}

	// ---------- copy to another folder or drive ----------

	function copyWhere() {
		const c = state.copy;
		return (c.name || '') + (c.path ? ' / ' + c.path.split('/').join(' / ') : '');
	}

	function openCopy() {
		const f = state.files;
		const paths = [...f.selected];
		state.copy = { paths: paths, source: f.medium, drives: f.drives || [], medium: '', path: '', name: '' };
		$('sheet-title').textContent = T.copy_to;
		$('sheet-sub').textContent = fill(T.selected, { n: paths.length }) + ': ' + paths.slice(0, 3).map((x) => x.split('/').pop()).join(', ') + (paths.length > 3 ? ' …' : '');
		renderCopyDrives();
		if ($('drive-sheet').hidden) {
			$('drive-sheet').hidden = false;
			openOverlay(sheetBack);
		}
	}

	function renderCopyDrives() {
		// 1. the drive: any attached drive, also the one the files are on; one that is not open yet is opened (read only)
		const c = state.copy;
		const body = $('sheet-body');
		body.replaceChildren(el('p', { class: 'sheet-note', text: T.copy_choose_drive }));
		const list = el('div', { class: 'list' });
		c.drives.forEach((drive) => {
			const text = [drive.name, drive.label || formatBytes(drive.size)].filter(Boolean).join(' · ') + (drive.id === c.source ? '  (' + T.copy_this_drive + ')' : '');
			list.append(sheetButton('usb', text, 'btn-wide', async () => {
				const medium = drive.mounted ? drive.id : (await api('open_drive', { path: drive.path }, 'POST')).medium;
				c.medium = medium;
				c.path = '';
				c.name = drive.name || drive.label || '';
				await renderCopyFolders();
			}));
		});
		body.append(list);
	}

	async function renderCopyFolders() {
		// 2. the folder on that drive: browse, make a new one, "Copy here"
		const c = state.copy;
		let data;
		try {
			data = await api('files', { medium: c.medium, path: c.path, limit: 1000 });
		} catch (e) {
			toast(e.message, true);
			return;
		}
		c.path = data.path;
		const body = $('sheet-body');
		const row = el('div', { class: 'btn-row' });
		row.append(sheetButton('left', T.back, '', async () => {
			if (c.path) {
				c.path = c.path.split('/').slice(0, -1).join('/');
				await renderCopyFolders();
			} else {
				renderCopyDrives();
			}
		}));
		row.append(sheetButton('plus', T.copy_new_folder, '', async () => {
			const name = await confirmDialog(T.copy_new_folder, '', T.ok, 'btn-primary', '');
			if (!name) return;
			c.path = (await api('file_mkdir', { medium: c.medium, path: c.path, name: name }, 'POST')).path;
			await renderCopyFolders();
		}));
		body.replaceChildren(
			el('p', { class: 'sheet-note', text: copyWhere() }),
			row,
			sheetButton('check', T.copy_here, 'btn-primary btn-wide', startCopy),
		);
		const list = el('div', { class: 'list' });
		const folders = (data.entries || []).filter((x) => x.type === 'dir');
		folders.forEach((entry) => list.append(sheetButton('folder', entry.name, 'btn-wide', async () => {
			c.path = entry.path;
			await renderCopyFolders();
		})));
		if (!folders.length) list.append(el('p', { class: 'sheet-note', text: T.copy_folders_empty }));
		body.append(list);
	}

	// update of the box from GitHub (needs internet): looks for a newer version, installs it as a task with a log window
	async function openUpdate() {
		$('sheet-title').textContent = T.update;
		$('sheet-sub').textContent = '';
		const body = $('sheet-body');
		body.replaceChildren(el('p', { class: 'sheet-note', text: T.update_checking }));
		if ($('drive-sheet').hidden) {
			$('drive-sheet').hidden = false;
			openOverlay(sheetBack);
		}
		const close = () => sheetButton('check', T.close, '', async () => closeDriveSheet());
		let data;
		try {
			data = await api('update_check');
		} catch (e) {
			body.replaceChildren(el('p', { class: 'sheet-note warn', text: e.message }), close());
			return;
		}
		if (!data.online) {
			body.replaceChildren(el('p', { class: 'sheet-note warn', text: T.update_offline }), close());
			return;
		}
		const install = (label, cls) => sheetButton('reboot', label, cls, async () => {
			if (!(await confirmDialog(T.update_confirm, '', T.update_install, 'btn-primary'))) return;
			const result = await api('update_start', {}, 'POST');
			showTask(result.task);
		});
		const version = data.installed ? data.installed + '  →  ' + data.remote : data.remote;
		if (data.current) {
			body.replaceChildren(el('p', { class: 'sheet-note ok', text: T.update_latest }), el('p', { class: 'sheet-note', text: version }), install(T.update_again, ''), close());
		} else {
			// what is new since the installed version (from the changelog on GitHub)
			const news = (data.news || []).length ? [el('h4', { text: T.update_whats_new }), el('div', { class: 'list' }, data.news.map((item) => el('div', { class: 'row news-row' }, [el('div', { class: 'row-label' }, [el('b', { text: item.title }), item.text ? el('small', { text: item.text }) : null])])))] : [];
			body.replaceChildren(el('p', { class: 'sheet-note', text: data.installed ? T.update_available : T.update_unknown }), el('p', { class: 'sheet-note', text: version }), install(T.update_install, 'btn-primary btn-wide'), close(), ...news);
		}
	}

	function openTaskSheet(task) {
		$('sheet-title').textContent = task.title;
		$('sheet-sub').textContent = '';
		showTask(task);
		if ($('drive-sheet').hidden) {
			$('drive-sheet').hidden = false;
			openOverlay(sheetBack);
		}
	}

	async function startCopy() {
		// 3. confirm, then the copy runs on the box as a task (progress in this sheet, verified file by file)
		const c = state.copy;
		if (!(await confirmDialog(fill(T.copy_confirm, { n: c.paths.length, where: copyWhere() }), T.copy_safe, T.copy, 'btn-primary'))) return;
		const result = await api('copy_start', { medium: c.source, paths: JSON.stringify(c.paths), dest_medium: c.medium, dest_path: c.path }, 'POST');
		endSelection();
		openTaskSheet(result.task);
	}

	function driveName() {
		const button = document.querySelector('#files-drives .btn.selected');
		return button ? button.textContent : '';
	}

	// ---------- log ----------

	async function loadLog(scrollToEnd) {
		const node = $('log');
		const atEnd = node.scrollTop + node.clientHeight >= node.scrollHeight - 20;
		try {
			const data = await api('log', { lines: 300 });
			node.textContent = data.lines.join('\n');
		} catch (e) {
			toast(e.message, true);
			return;
		}
		if (scrollToEnd || atEnd) node.scrollTop = node.scrollHeight;
	}

	// ---------- system ----------

	function showSystemSection(name) {
		state.systemSection = name;
		document.querySelectorAll('#system-seg .seg-btn').forEach((button) => {
			const on = button.dataset.section === name;
			button.classList.toggle('active', on);
			button.setAttribute('aria-selected', String(on));
		});
		document.querySelectorAll('.sys-section').forEach((section) => { section.hidden = section.dataset.section !== name; });
		$('system-scroll').scrollTop = 0;
	}

	// brightness of the screen (settings): the saved value is set again by the box's own screen after a start
	let brightnessTimer = null;

	function showBrightness(percent) {
		$('brightness-range').value = String(percent);
		$('brightness-value').textContent = percent + '%';
	}

	async function loadBrightness() {
		try {
			const data = await api('brightness');
			$('brightness-row').hidden = !data.available;
			if (data.available) showBrightness(data.percent);
			sleepState.after = data.after || sleepState.after;
			if (data.uptime !== undefined && !sleepState.bootedAt) sleepState.bootedAt = Date.now() - data.uptime * 1000;
			showSleep(data.sleep, data.local);
		} catch (e) {
			$('brightness-row').hidden = true;
		}
	}

	// ---- the screen goes off after some minutes without a touch (the box's own screen only); a touch wakes it
	const sleepState = { minutes: 0, local: false, last: Date.now(), asleep: false, timer: null, after: { done: 'stay', idle: 0 } };

	function showSleep(minutes, local) {
		sleepState.minutes = minutes || 0;
		sleepState.local = !!local;
		// the choice is for the box's own screen: a phone has its own
		$('sleep-row').hidden = !sleepState.local;
		$('sleep-label').textContent = T.screen_off;
		const choices = $('sleep-choices');
		choices.replaceChildren(...[0, 1, 2, 5, 10].map((n) => {
			const button = el('button', { class: 'btn sleep-btn' + (n === sleepState.minutes ? ' selected' : ''), type: 'button', text: n ? fill(T.screen_min, { n: n }) : T.screen_never });
			button.addEventListener('click', async () => {
				sleepState.minutes = n;
				await api('set_sleep', { minutes: n }, 'POST').catch((e) => toast(e.message, true));
				showSleep(n, true);
			});
			return button;
		}));
		// what happens when a backup is finished, and the power off when the box is left alone
		const choice = (rowId, labelId, choicesId, label, items, current, key) => {
			$(rowId).hidden = !sleepState.local;
			$(labelId).textContent = label;
			$(choicesId).replaceChildren(...items.map(([value, text]) => {
				const button = el('button', { class: 'btn sleep-btn' + (value === current ? ' selected' : ''), type: 'button', text: text });
				button.addEventListener('click', async () => {
					sleepState.after[key] = value;
					await api('set_after', { done: sleepState.after.done, idle: sleepState.after.idle }, 'POST').catch((e) => toast(e.message, true));
					showSleep(sleepState.minutes, sleepState.local);
				});
				return button;
			}));
		};
		choice('after-row', 'after-label', 'after-choices', T.after_done, [['stay', T.after_stay], ['sleep', T.after_sleep], ['off', T.after_off]], sleepState.after.done, 'done');
		choice('idle-row', 'idle-label', 'idle-choices', T.after_idle, [[0, T.after_idle_never], [30, fill(T.after_idle_min, { n: 30 })], [60, fill(T.after_idle_hour, { n: 1 })], [120, fill(T.after_idle_hour, { n: 2 })]], sleepState.after.idle, 'idle');
		startSleepWatch();
	}

	// the screen and the box go to sleep at once (a touch wakes them)
	function sleepNow() {
		if (sleepState.asleep) return;
		sleepState.asleep = true;
		$('sleep-cover').hidden = false;
		api('screen_power', { on: '0' }, 'POST').catch(() => {});
	}

	// a backup is finished and checked: sleep, or power off after a countdown that can be cancelled
	function afterBackup() {
		if (!sleepState.local || sleepState.after.done === 'stay') return;
		if (sleepState.after.done === 'sleep') {
			sleepNow();
			return;
		}
		let left = 30;
		const text = el('div', { class: 'power-title' });
		const cancel = el('button', { class: 'btn btn-primary', text: T.after_cancel });
		const box = el('div', { class: 'overlay', role: 'alertdialog' }, el('div', { class: 'power-box' }, [text, cancel]));
		let timer = null;
		const close = () => { clearInterval(timer); box.remove(); };
		cancel.addEventListener('click', close);
		const show = () => { text.textContent = fill(T.after_countdown, { n: left }); };
		show();
		document.body.append(box);
		timer = setInterval(() => {
			left -= 1;
			if (left > 0) { show(); return; }
			close();
			powerOff();
		}, 1000);
	}

	function wake() {
		sleepState.last = Date.now();
		if (!sleepState.asleep) return;
		sleepState.asleep = false;
		$('sleep-cover').hidden = true;
		// the screen is up again: the state at once
		clearTimeout(statusTimer);
		pollStatus();
		api('screen_power', { on: '1' }, 'POST').catch(() => {});
	}

	function startSleepWatch() {
		if (sleepState.timer || !sleepState.local) return;
		['pointerdown', 'keydown', 'touchstart'].forEach((type) => document.addEventListener(type, () => { if (!sleepState.asleep) sleepState.last = Date.now(); }, true));
		// the first touch of a sleeping screen wakes it and does nothing else
		$('sleep-cover').addEventListener('pointerdown', (event) => { event.preventDefault(); event.stopPropagation(); wake(); });
		$('sleep-cover').addEventListener('click', (event) => { event.preventDefault(); event.stopPropagation(); });
		// a screen that starts is awake: whatever sleep state an earlier page left (cores, speed, LED, backlight) is undone
		api('screen_power', { on: '1' }, 'POST').catch(() => {});
		sleepState.timer = setInterval(() => {
			// a backup or a task on a drive is running: the screen stays on
			const busy = state.running || (state.drives && state.drives.task && state.drives.task.running) || !$('modal').hidden;
			// not while the box is still starting (the first minutes after the power came): the time counts from then
			if (sleepState.bootedAt && Date.now() - sleepState.bootedAt < 180000) sleepState.last = Date.now();
			if (!sleepState.minutes || sleepState.asleep || busy) {
				if (busy) sleepState.last = Date.now();
				return;
			}
			if (Date.now() - sleepState.last > sleepState.minutes * 60000) {
				sleepNow();
			}
		}, 5000);
		// left alone for the chosen time (nobody at the screen, no phone or computer on the box): power off
		setInterval(async () => {
			const idle = sleepState.after.idle;
			const busy = state.running || (state.drives && state.drives.task && state.drives.task.running) || !$('modal').hidden;
			if (busy) sleepState.last = Date.now();
			if (!idle || busy || state.powering || Date.now() - sleepState.last < idle * 60000) return;
			try {
				const result = await api('idle_off', {}, 'POST');
				if (result.off) powerOff();
				else sleepState.last = Date.now() - idle * 60000 + 5 * 60000;	// asked again in 5 minutes
			} catch (e) {
				// try again later
			}
		}, 30000);
	}

	function setBrightness(percent) {
		percent = Math.max(5, Math.min(100, Math.round(percent / 5) * 5));
		showBrightness(percent);
		clearTimeout(brightnessTimer);
		brightnessTimer = setTimeout(() => api('set_brightness', { percent: percent }, 'POST').catch((e) => toast(e.message, true)), 120);
	}

	async function loadSystem() {
		let data;
		try {
			data = await api('sysinfo');
		} catch (e) {
			toast(e.message, true);
			return;
		}

		const info = $('sysinfo');
		info.replaceChildren();
		const add = (label, value) => info.append(el('div', { class: 'info' }, [el('small', { text: label }), el('b', { text: value })]));
		// the address to type in a browser: IPv4 (the IPv6 addresses many routers add only when there is no IPv4)
		const ipv4 = data.ips.filter((ip) => !ip.includes(':'));
		const ips = ipv4.length ? ipv4 : data.ips;
		add(T.ip, ips.length ? ips.join(', ') : T.no_network);
		if (data.battery) add(T.battery, data.battery.percent + '%  ·  ' + batteryDetail(data.battery));
		if (data.ethernet) add(T.ethernet, data.ethernet.speed ? data.ethernet.speed + ' Mb/s' : T.ethernet_connected);
		// network share: copy files to a computer (Windows \\box\media, Mac smb://box/media)
		if (data.share && ipv4.length) {
			add(T.share, `\\\\${ipv4[0]}\\${data.share.name}  ·  smb://${ipv4[0]}/${data.share.name}`);
			add(T.share_login, `${data.share.user}  ·  ${data.share.password || T.share_box_password}`);
		}
		// the check after the last backup: every file of the card against the backup drive
		if (data.verify) {
			add(T.verify_last, (data.verify.missing ? fill(T.verify_missing, { n: data.verify.missing }) : fill(T.verify_ok, { n: data.verify.ok })) + '  ·  ' + formatDate(data.verify.date));
		}
		add(T.temperature, data.temp !== null ? data.temp + ' °C' : '–');
		add(T.uptime, formatUptime(data.uptime));
		if (data.clock) add(T.clock, new Date(data.clock.time * 1000).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short', hour12: true }) + (data.clock.synced ? '' : '  ⚠'));
		if (data.mem_total) add(T.memory, formatBytes(data.mem_total - data.mem_avail) + ' / ' + formatBytes(data.mem_total));
		if (data.model) add(T.model, data.model);
		if (data.version) add(T.system_version, data.version);
		if (data.branch && data.branch !== 'main') add('Branch', data.branch);

		// Wi-Fi settings: the button names the network the box is on
		$('btn-wifi').hidden = !data.wifi;
		$('wifi-label').textContent = data.wifi && data.wifi.connection ? T.wifi + ': ' + (data.wifi.ssid || data.wifi.connection) : T.wifi;

		loadBrightness();
		loadDrives();
	}

	// ---------- Wi-Fi ----------

	let wifiTimer = null;
	let wifiConnecting = null;

	function openWifi() {
		$('wifi-body').replaceChildren(el('p', { class: 'sheet-note', text: T.loading }));
		$('wifi-sub').textContent = '';
		$('wifi-sheet').hidden = false;
		openOverlay(wifiBack);
		loadWifi(false);
	}

	function closeWifi(fromBack) {
		clearTimeout(wifiTimer);
		$('wifi-sheet').hidden = true;
		$('wifi-body').replaceChildren();
		if (!fromBack) closeOverlay(wifiBack);
		if (state.page === 'system') loadSystem();
	}

	function wifiBack() {
		closeWifi(true);
	}

	async function loadWifi(scan) {
		clearTimeout(wifiTimer);
		let data;
		try {
			data = await api('wifi', scan ? { scan: 1 } : null);
		} catch (e) {
			if ($('wifi-sheet').hidden) return;
			if (wifiConnecting) {
				// the box changed networks: the phone has to follow it
				$('wifi-body').replaceChildren(el('p', { class: 'sheet-note warn', text: fill(T.wifi_lost, { ssid: wifiConnecting }) }));
				wifiTimer = setTimeout(() => loadWifi(false), 4000);
			} else {
				$('wifi-body').replaceChildren(el('p', { class: 'sheet-note warn', text: e.message }));
			}
			return;
		}
		if ($('wifi-sheet').hidden) return;
		renderWifi(data);
	}

	function wifiRow(iconName, title, sub, onClick, extra) {
		const row = el(onClick ? 'button' : 'div', { class: 'row wifi-row' }, [
			el('span', { class: 'drive-icon' }, icon(iconName)),
			el('div', { class: 'row-label' }, [el('b', { text: title }), sub ? el('small', { text: sub }) : null]),
			extra || (onClick ? icon('right') : null),
		]);
		if (onClick) row.addEventListener('click', onClick);
		return row;
	}

	function renderWifi(data) {
		const body = $('wifi-body');
		body.replaceChildren();
		$('wifi-scan').hidden = !data.available || data.hotspot;
		// (the list is built the same way in hotspot mode: what was seen before, no new scan)

		if (!data.available) {
			$('wifi-sub').textContent = '';
			body.append(el('p', { class: 'sheet-note', text: T.wifi_unavailable }));
			return;
		}

		if (data.hotspot) {
			// the radio runs the hotspot and can not scan: comitup's page has the networks it saw before
			// the networks it saw before and the saved ones are listed below (a tap connects, the hotspot is left); only when
			// there is no list at all, the setup page of the hotspot (comitup) is shown
			$('wifi-sub').textContent = fill(T.wifi_hotspot, { ssid: data.hotspot_ssid });
			if (!data.networks.length && !data.saved.length) {
				body.append(el('p', { class: 'sheet-note', text: T.wifi_hotspot_hint }));
				if (data.wifi_setup) {
					// a new frame each time: its first page adds no history step (back closes the pop-up)
					const frame = el('iframe', { id: 'wifi-frame', title: T.wifi });
					frame.src = '/comitup/';
					body.append(frame);
				}
				return;
			}
		}

		if (data.state === 'unavailable') {
			// the box keeps the Wi-Fi off while a network cable is connected (file transfer mode)
			$('wifi-sub').textContent = '';
			$('wifi-scan').hidden = true;
			body.append(el('p', { class: 'sheet-note', text: T.wifi_cable }), sheetButton('wifi', T.wifi_turn_on, 'btn-primary btn-wide', async () => {
				await api('wifi_radio', {}, 'POST');
				body.replaceChildren(el('p', { class: 'sheet-note', text: T.loading }));
				wifiTimer = setTimeout(() => loadWifi(true), 4000);
			}));
			return;
		}

		const task = data.task;
		$('wifi-sub').textContent = data.hotspot ? fill(T.wifi_hotspot, { ssid: data.hotspot_ssid }) : (data.current ? fill(T.wifi_connected_to, { ssid: data.current.ssid }) + (data.ip ? '  ·  ' + data.ip : '') : T.wifi_not_connected);

		if (task && task.running) {
			body.append(el('p', { class: 'sheet-note', text: fill(T.wifi_connecting, { ssid: task.ssid }) }));
			wifiTimer = setTimeout(() => loadWifi(false), 3000);
		} else if (wifiConnecting && task && task.ssid === wifiConnecting) {
			if (task.ok) toast(fill(T.wifi_connect_ok, { ssid: task.ssid }));
			else body.append(el('p', { class: 'sheet-note warn', text: T.wifi_failed + (task.message ? ' ' + task.message.split('\n').pop() : '') }));
			wifiConnecting = null;
		}

		body.append(el('h4', { text: T.wifi_networks }));
		const list = el('div', { class: 'list' });
		if (!data.networks.length) list.append(el('div', { class: 'empty' }, [icon('wifi'), el('span', { text: T.wifi_none })]));
		data.networks.forEach((network) => {
			const marks = el('span', { class: 'wifi-marks' }, [network.security ? icon('lock') : null, network.in_use ? icon('check') : null]);
			const row = wifiRow('wifi', network.ssid, network.in_use ? T.wifi_connected : (network.saved ? T.wifi_saved_tag : ''), network.in_use ? null : () => connectWifi(network), marks);
			// the signal: a weaker network has a dimmer icon
			row.querySelector('.drive-icon').style.opacity = network.signal >= 67 ? 1 : (network.signal >= 34 ? 0.7 : 0.45);
			list.append(row);
		});
		body.append(list);

		// the setup hotspot (comitup) as a fallback: on or off
		if (data.comitup && data.comitup.installed) {
			const on = data.comitup.enabled;
			const toggle = el('button', { class: 'btn' + (on ? '' : ' btn-primary'), text: on ? T.wifi_fallback_toggle_off : T.wifi_fallback_toggle_on });
			toggle.addEventListener('click', () => busy(toggle, async () => {
				if (on && !(await confirmDialog(T.wifi_fallback_off_confirm, T.wifi_fallback_off_hint, T.wifi_fallback_toggle_off))) return;
				try {
					await api('comitup_set', { on: on ? '' : '1' }, 'POST');
				} catch (e) {
					toast(e.message, true);
					return;
				}
				loadWifi(false);
			}));
			body.append(el('h4', { text: T.wifi_fallback }), wifiRow('wifi', on ? T.wifi_fallback_on : T.wifi_fallback_off, '', null, toggle));
		}

		if (data.saved.length) {
			body.append(el('h4', { text: T.wifi_saved }));
			const savedList = el('div', { class: 'list' });
			data.saved.forEach((saved) => {
				const forget = el('button', { class: 'btn btn-icon', 'aria-label': T.wifi_forget }, icon('trash'));
				forget.addEventListener('click', () => forgetWifi(saved));
				// a saved network connects with a tap (also from the hotspot)
				savedList.append(wifiRow('wifi', saved.ssid, saved.active ? T.wifi_connected : '', saved.active ? null : () => connectWifi({ ssid: saved.ssid, security: '', saved: true }), forget));
			});
			body.append(savedList);
		}
	}

	async function connectWifi(network) {
		let password = '';
		const hint = fill(T.wifi_switch_hint, { ssid: network.ssid });
		if (network.security && !network.saved) {
			password = await confirmDialog(fill(T.wifi_password, { ssid: network.ssid }), hint, T.wifi_connect, 'btn-primary', '');
			if (password === null) return;
			if (password.length < 8 || password.length > 63) {
				toast(T.wifi_password_length, true);
				return;
			}
		} else if (!(await confirmDialog(fill(T.wifi_switch, { ssid: network.ssid }), hint, T.wifi_connect))) {
			return;
		}
		try {
			await api('wifi_connect', { ssid: network.ssid, password: password }, 'POST');
		} catch (e) {
			toast(e.message, true);
			return;
		}
		wifiConnecting = network.ssid;
		$('wifi-body').replaceChildren(el('p', { class: 'sheet-note', text: fill(T.wifi_connecting, { ssid: network.ssid }) }));
		clearTimeout(wifiTimer);
		wifiTimer = setTimeout(() => loadWifi(false), 3000);
	}

	async function forgetWifi(saved) {
		if (!(await confirmDialog(fill(T.wifi_forget_confirm, { ssid: saved.ssid }), saved.active ? T.wifi_forget_active : '', T.wifi_forget, 'btn-danger'))) return;
		try {
			await api('wifi_forget', { name: saved.name }, 'POST');
		} catch (e) {
			toast(e.message, true);
			return;
		}
		loadWifi(false);
	}

	// ---------- drives (system page) ----------

	const fsChoices = ['exfat', 'vfat', 'ext4', 'ntfs'];
	let taskTimer = null;

	function roleText(drive) {
		if (drive.role_label) return drive.role_label;
		if (drive.role === 'browse') return T.role_browse;
		if (drive.role === 'other') return T.role_other;
		return drive.chosen ? T.chosen_backup : T.role_none;
	}

	async function loadDrives() {
		let data;
		try {
			data = await api('drives');
		} catch (e) {
			toast(e.message, true);
			return;
		}
		state.drives = data;
		const list = $('drive-list');
		list.replaceChildren();
		if (!data.drives.length) list.append(el('div', { class: 'empty' }, [icon('usb'), el('span', { text: T.no_drive })]));
		data.drives.forEach((drive) => {
			const usage = drive.total ? formatBytes(drive.free) + ' ' + T.free + ' / ' + formatBytes(drive.total) : formatBytes(drive.size);
			const row = el('button', { class: 'row drive-row' + (drive.mounted ? ' mounted' : '') }, [
				el('span', { class: 'drive-icon' }, icon(drive.kind === 'nvme' ? 'nvme' : 'usb')),
				el('div', { class: 'row-label' }, [
					el('b', { text: drive.name }),
					el('small', { text: [roleText(drive), usage, drive.fstype].filter(Boolean).join('  ·  ') }),
				]),
				icon('right'),
			]);
			row.addEventListener('click', () => openDriveSheet(drive));
			list.append(row);
			// the health of a drive that is not a card (SMART: wear, temperature), written under its name when it is known
			if (drive.size >= 100e9) {
				api('drive_health', { path: drive.path }).then((result) => {
					const h = result.health;
					if (!h || !h.available) return;
					const parts = [h.warn ? T.health_warn : T.health_ok];
					if (h.used !== null && h.used !== undefined) parts.push(fill(T.health_used, { n: h.used }));
					if (h.temp !== null && h.temp !== undefined) parts.push(h.temp + ' °C');
					const line = el('small', { class: 'drive-health' + (h.warn ? ' warn' : ''), text: T.health + ': ' + parts.join('  ·  ') });
					row.querySelector('.row-label').append(line);
				}).catch(() => {});
			}
		});
		// a task started earlier (check, repair, format) is shown again
		if (data.task && data.task.running && $('drive-sheet').hidden) {
			const drive = data.drives.find((x) => x.path === data.task.device);
			if (drive) openDriveSheet(drive);
		}
	}

	function closeDriveSheet(fromBack) {
		clearTimeout(taskTimer);
		taskTimer = null;
		$('drive-sheet').hidden = true;
		if (sheetOnClose) {
			const callback = sheetOnClose;
			sheetOnClose = null;
			callback();
		}
		if (!fromBack) closeOverlay(sheetBack);
		if (state.page === 'system') loadDrives();
	}

	function sheetBack() {
		closeDriveSheet(true);
	}

	function sheetButton(iconName, text, cls, onClick) {
		const button = el('button', { class: 'btn ' + (cls || '') }, [icon(iconName), el('span', { text: text })]);
		button.addEventListener('click', () => busy(button, onClick));
		return button;
	}

	// how much data a folder holds (counted when asked: a big folder of a slow card takes a while)
	async function openFolderSize(selection) {
		// selection: the paths chosen in the Files tab (the menu of a long press); else the folder that is open
		const medium = state.files.medium;
		const path = state.files.path || '';
		const query = Array.isArray(selection) && selection.length ? { medium: medium, paths: JSON.stringify(selection) } : { medium: medium, path: path };
		$('sheet-title').textContent = T.folder_size;
		$('sheet-sub').textContent = Array.isArray(selection) && selection.length ? (selection.length === 1 ? selection[0].split('/').pop() : fill(T.selected, { n: selection.length })) : (path ? path.split('/').pop() : T.files);
		const body = $('sheet-body');
		body.replaceChildren(el('p', { class: 'sheet-note', text: T.folder_size_counting }));
		if ($('drive-sheet').hidden) {
			$('drive-sheet').hidden = false;
			openOverlay(sheetBack);
		}
		let data;
		try {
			data = await api('folder_size', query);
		} catch (e) {
			body.replaceChildren(el('p', { class: 'sheet-note warn', text: e.message }), sheetButton('check', T.close, '', async () => closeDriveSheet()));
			return;
		}
		const line = (label, value) => el('div', { class: 'transfer-line' }, [el('span', { text: label }), el('b', { text: value })]);
		body.replaceChildren(...[
			el('div', { class: 'transfer-big moving' }, [el('b', { text: formatBytes(data.bytes) }), el('small', { text: data.files || data.folders ? '' : T.folder_size_empty })]),
			data.partial ? el('p', { class: 'sheet-note warn', text: T.folder_size_partial }) : null,
			...(data.items || []).map((item) => line(item.name, formatBytes(item.bytes))),
			line(fill(T.folder_size_files, { n: data.files.toLocaleString() }), ''),
			data.folders ? line(fill(T.folder_size_folders, { n: data.folders.toLocaleString() }), '') : null,
			data.total ? el('p', { class: 'sheet-note', text: fill(T.folder_size_drive, { free: formatBytes(data.free), total: formatBytes(data.total) }) }) : null,
			sheetButton('reboot', T.refresh || 'Refresh', '', async () => {
				body.replaceChildren(el('p', { class: 'sheet-note', text: T.folder_size_counting }));
				await api('folder_size', Object.assign({ again: '1' }, query));
				closeDriveSheet();
				openFolderSize(selection);
			}),
			sheetButton('check', T.close, '', async () => closeDriveSheet()),
		].filter(Boolean));
	}

	function openDriveSheet(drive) {
		$('sheet-title').textContent = drive.name;
		$('sheet-sub').textContent = [roleText(drive), formatBytes(drive.size), drive.fstype, drive.path].filter(Boolean).join('  ·  ');
		const body = $('sheet-body');
		body.replaceChildren();
		const task = state.drives && state.drives.task;
		// a task still running on this drive (a finished one was shown while it ran)
		if (task && task.device === drive.path && task.running) {
			showTask(task);
		} else {
			renderDriveActions(drive);
		}
		if ($('drive-sheet').hidden) {
			$('drive-sheet').hidden = false;
			openOverlay(sheetBack);
		}
	}

	function renderDriveActions(drive) {
		const body = $('sheet-body');
		const busyNow = state.drives && state.drives.running;
		if (busyNow) body.append(el('p', { class: 'sheet-note warn', text: T.running }));

		const use = el('div', { class: 'btn-row' });
		if (!drive.role.startsWith('target_')) {
			use.append(sheetButton('check', T.use_as_backup, 'btn-primary', async () => {
				await api('choose_target', { path: drive.path }, 'POST');
				toast(T.use_as_backup + ': ' + drive.name);
				closeDriveSheet();
				refreshStatusSoon();
			}));
		}
		use.append(sheetButton('folder', T.open_in_files, '', async () => {
			let medium = drive.medium;
			if (!medium) medium = (await api('open_drive', { path: drive.path }, 'POST')).medium;
			state.files.medium = medium;
			state.files.path = '';
			closeDriveSheet();
			whenSettled(() => showPage('files', true));
		}));
		if (drive.mounted) {
			use.append(sheetButton('close', T.unmount_drive, '', async () => {
				const result = await api('drive_action', { path: drive.path, do: 'unmount' }, 'POST');
				toast(result.message);
				closeDriveSheet();
				refreshStatusSoon();
			}));
		}
		body.append(use);

		body.append(el('h4', { text: T.photo_tasks }));
		const photos = el('div', { class: 'btn-row' });
		Object.keys(T.functions).forEach((func) => {
			photos.append(sheetButton('photos', T.functions[func], '', async () => {
				if (!(await confirmDialog(T.functions[func] + ': ' + drive.name + '?', '', T.ok))) return;
				const result = await api('drive_action', { path: drive.path, do: func }, 'POST');
				toast(result.message);
				closeDriveSheet();
				whenSettled(() => showPage('home', true));
				refreshStatusSoon();
			}));
		});
		body.append(photos);

		body.append(el('h4', { text: T.disk_tasks }));
		const disk = el('div', { class: 'btn-row' });
		if (drive.check) {
			disk.append(sheetButton('check', T.check, '', () => startDiskTask(drive, { do: 'check' })));
			disk.append(sheetButton('tool', T.repair, 'btn-warn', () => startDiskTask(drive, { do: 'repair' })));
		}
		disk.append(sheetButton('trash', T.format, 'btn-danger', () => chooseFormat(drive)));
		body.append(disk);
		if (drive.check) body.append(el('p', { class: 'sheet-note', text: T.check_hint }));
	}

	function chooseFormat(drive) {
		// 1. the file system, 2. what will be erased, 3. really
		const body = $('sheet-body');
		body.replaceChildren(el('h4', { text: T.format_choose }), el('p', { class: 'sheet-note warn', text: fill(T.format_warning, { name: drive.name, size: formatBytes(drive.size) }) }));
		const list = el('div', { class: 'list' });
		fsChoices.forEach((fs) => {
			list.append(sheetButton('trash', T['fs_' + fs], 'btn-wide', async () => {
				if (!(await confirmDialog(fill(T.format_warning, { name: drive.name, size: formatBytes(drive.size) }), T['fs_' + fs], T.format, 'btn-danger'))) return;
				if (!(await confirmDialog(fill(T.format_really, { name: drive.name }), '', T.format, 'btn-danger'))) return;
				await startDiskTask(drive, { do: 'format', fs: fs, confirm: drive.name });
			}));
		});
		body.append(list, sheetButton('left', T.back, '', async () => {
			body.replaceChildren();
			renderDriveActions(drive);
		}));
	}

	async function startDiskTask(drive, params) {
		const result = await api('drive_action', Object.assign({ path: drive.path }, params), 'POST');
		showTask(result.task);
	}

	async function resumeTask() {
		// a copy or deletion still running (the window was closed): shown again
		try {
			const task = (await api('disk_task')).task;
			if (task && task.running && $('drive-sheet').hidden) openTaskSheet(task);
		} catch (e) {}
	}

	function taskProgress(task) {
		// bar, files and free space of a copy or a deletion
		const p = task.progress;
		if (!p) return null;
		const parts = [];
		if (p.item) parts.push(p.item);
		if (p.total) parts.push(fill(p.kind === 'delete' ? T.task_files : T.task_items, { done: Math.min(p.done, p.total), total: p.total }));
		const second = [fill(p.kind === 'delete' ? T.task_freed : T.task_copied, { n: formatBytes(p.change) })];
		if (p.size) second.push(fill(T.task_free, { free: formatBytes(p.free), size: formatBytes(p.size) }));
		return el('div', { class: 'task-progress' }, [
			el('div', { class: 'task-bar' }, el('span', { style: 'width:' + Math.max(0, Math.min(100, p.percent)) + '%' })),
			el('p', { class: 'task-line', text: Math.round(p.percent) + '%' + (parts.length ? '  ·  ' + parts.join('  ·  ') : '') }),
			el('p', { class: 'task-line', text: second.join('  ·  ') }),
		]);
	}

	function showTask(task) {
		const body = $('sheet-body');
		const done = !task.running;
		// the list behind the window shows the result as soon as the task is over (deleted folders are gone)
		if (done && state.page === 'files' && state.taskShown !== task.started) {
			state.taskShown = task.started;
			loadFiles();
		}
		const ok = task.exit === 0;
		const status = done ? (ok ? T.task_done : fill(T.task_failed, { code: task.exit === null ? '?' : task.exit })) : T.task_running;
		const log = el('pre', { class: 'task-log', text: (task.log || []).join('\n') });
		body.replaceChildren(
			el('h4', { text: task.title }),
			el('p', { class: 'sheet-note' + (done ? (ok ? ' ok' : ' warn') : ''), text: status }),
			...[taskProgress(task), log, done ? sheetButton('check', T.close, 'btn-primary', async () => closeDriveSheet()) : null].filter(Boolean),
		);
		log.scrollTop = log.scrollHeight;
		clearTimeout(taskTimer);
		if (!done) {
			taskTimer = setTimeout(async () => {
				if ($('drive-sheet').hidden) return;
				try {
					showTask((await api('disk_task')).task);
				} catch (e) {
					taskTimer = setTimeout(() => showTask(task), 2000);
				}
			}, 1000);
		}
	}

	const powerOff = () => power('poweroff', true);

	async function power(mode, skipConfirm) {
		const ok = skipConfirm || await confirmDialog(mode === 'reboot' ? T.reboot_confirm : T.shutdown_confirm, state.running ? T.busy_warning : '', mode === 'reboot' ? T.reboot : T.shutdown, mode === 'reboot' ? 'btn-warn' : 'btn-danger');
		if (!ok) return;
		state.powering = true;
		clearTimeout(statusTimer);
		// the screen at once: the logo in a turning ring, what happens and what to do (no name, no page to click)
		const overlay = $('overlay');
		overlay.classList.remove('done');
		$('power-title').textContent = (mode === 'reboot' ? T.power_restarting : T.power_shutting_down) + ' …';
		$('power-sub').textContent = mode === 'reboot' ? T.power_back_soon : T.power_wait;
		overlay.hidden = false;
		try {
			await api('power', { mode: mode }, 'POST');
		} catch (e) {
			// the box may already be going down
		}

		if (mode === 'reboot') {
			// wait until the box answers again, then reload
			const waitForBox = async () => {
				try {
					await api('status');
					location.reload();
				} catch (e) {
					setTimeout(waitForBox, 3000);
				}
			};
			setTimeout(waitForBox, 15000);
		} else {
			// shut down: when the box has stopped answering and some seconds have passed (the drives are written),
			// the ring stops: powered off, the power can be unplugged
			let silentSince = 0;
			const watch = async () => {
				try {
					await api('status');
					silentSince = 0;
				} catch (e) {
					silentSince = silentSince || Date.now();
				}
				if (silentSince && Date.now() - silentSince > 15000) {
					overlay.classList.add('done');
					$('power-title').textContent = T.power_off_done;
					$('power-sub').textContent = T.power_unplug_now;
					return;
				}
				setTimeout(watch, 2000);
			};
			setTimeout(watch, 4000);
		}
	}

	function applyTheme(theme, remember) {
		document.documentElement.dataset.theme = theme;
		$('theme-label').textContent = T.theme + ': ' + (T.themes[theme] || theme);
		if (!remember) return;
		// only a theme picked on this screen overrides the configured one
		try {
			localStorage.setItem('lbb-touch-theme', theme);
		} catch (e) {
			// storage not available (private window): the box keeps it (below)
		}
		// the kiosk browser forgets everything at each start: the box's own screen keeps the choice on the box
		api('set_theme', { theme: theme }, 'POST').catch(() => {});
	}

	// ---------- init ----------

	function initLabels() {
		const tabLabels = { home: T.home, backup: T.backup, log: T.log, files: T.files, system: T.system };
		document.querySelectorAll('.tab').forEach((tab) => {
			tab.querySelector('span').textContent = tabLabels[tab.dataset.page];
			tab.addEventListener('click', () => {
				if (tab.dataset.page === 'backup' && state.page === 'backup') resetWizard();
				showPage(tab.dataset.page, true);
			});
		});
		$('new-backup-label').textContent = T.new_backup;
		$('stop-label').textContent = T.stop;
		$('check-label').textContent = T.check_files;
		$('wizard-start-label').textContent = T.start;
		$('log-refresh-label').textContent = T.refresh;
		$('log-clear-label').textContent = T.clear_log;
		// the parts of the System tab
		const sections = { status: T.system_status, drives: T.drives, settings: T.settings, power: T.power };
		document.querySelectorAll('#system-seg .seg-btn').forEach((button) => {
			button.textContent = sections[button.dataset.section];
			button.addEventListener('click', () => showSystemSection(button.dataset.section));
		});
		$('h-storage').textContent = T.drives;
		[['sel-all', T.select_all], ['sel-info', T.folder_size], ['sel-copy', T.copy_to], ['sel-rename', T.rename], ['sel-delete', T.delete], ['sel-cancel', T.cancel], ['sheet-close', T.close]].forEach(([id, label]) => {
			$(id).setAttribute('aria-label', label);
			$(id).title = label;
		});
		$('h-settings').textContent = T.settings;
		$('h-power').textContent = T.power;
		$('power-pill-text').textContent = T.power_short;
		$('power-note-text').textContent = T.power_warning;
		$('power-note-close').setAttribute('aria-label', T.cancel);
		$('power-pill').title = T.power_warning;
		$('bg-pill').title = T.background_note;
		$('classic-label').textContent = T.classic_ui;
		$('update-label').textContent = T.update;
		$('clock-label').textContent = T.clock;
		$('mirror-label').textContent = T.mirror;
		$('wifi-label').textContent = T.wifi;
		$('wifi-title').textContent = T.wifi;
		$('wifi-close').setAttribute('aria-label', T.close);
		$('wifi-scan').setAttribute('aria-label', T.wifi_scan);
		$('reboot-label').textContent = T.reboot;
		$('shutdown-label').textContent = T.shutdown;
	}

	function initEvents() {
		// the full power message: opened from the pill, closed with x, the pill or a tap anywhere else
		// Files: selection actions
		$('sel-cancel').addEventListener('click', () => endSelection());
		$('sel-all').addEventListener('click', () => {
			const f = state.files;
			f.selected = f.selected.size === f.entries.length ? new Set() : new Set(f.entries.map((x) => x.path));
			if (!f.selected.size) endSelection();
			else renderSelection();
		});
		$('sel-copy').addEventListener('click', openCopy);
		$('sel-info').addEventListener('click', () => openFolderSize([...state.files.selected]));
		$('sel-rename').addEventListener('click', (event) => busy(event.currentTarget, async () => {
			const path = [...state.files.selected][0];
			const current = path.split('/').pop();
			const name = await confirmDialog(T.rename, '', T.rename, 'btn-primary', current);
			if (!name || name === current) return;
			await fileOperation('rename', { name: name });
		}));
		$('sel-delete').addEventListener('click', (event) => busy(event.currentTarget, async () => {
			const f = state.files;
			const names = [...f.selected].map((x) => x.split('/').pop());
			const sub = fill(T.delete_sub, { drive: driveName() }) + '\n' + names.slice(0, 5).join(', ') + (names.length > 5 ? ' …' : '');
			if (!(await confirmDialog(fill(T.delete_confirm, { n: names.length }), sub, T.delete, 'btn-danger'))) return;
			// a task on the box, with its own window: progress, and the free space to see that it is gone
			const result = await api('delete_start', { medium: f.medium, paths: JSON.stringify([...f.selected]) }, 'POST');
			endSelection();
			openTaskSheet(result.task);
		}));

		$('sheet-close').addEventListener('click', () => closeDriveSheet());
		$('btn-wifi').addEventListener('click', openWifi);
		$('btn-update').addEventListener('click', openUpdate);
		$('btn-clock').addEventListener('click', openClock);
		$('btn-mirror').addEventListener('click', openMirror);
		$('files-search').addEventListener('click', openFind);
		$('files-info').addEventListener('click', openFolderSize);
		$('find-close').addEventListener('click', closeFind);
		['input', 'change'].forEach((type) => $('find-input').addEventListener(type, () => {
			clearTimeout(find.timer);
			find.timer = setTimeout(runFind, 90);
		}));
		$('find-input').addEventListener('keydown', (event) => {
			// Enter closes the keyboard and shows the file that was found
			if (event.key === 'Enter') {
				event.target.blur();
				goToMatch(Math.max(0, find.pos));
			}
		});
		$('find-next').addEventListener('click', () => goToMatch(find.pos + 1));
		$('find-prev').addEventListener('click', () => goToMatch(find.pos - 1));
		$('files-first').addEventListener('click', () => {
			if (state.files.total > FILES_PER_PAGE) loadFiles(false, 'start');
			else $('files-list').scrollTo({ top: 0, behavior: 'smooth' });
		});
		$('files-last').addEventListener('click', () => {
			if (state.files.total > FILES_PER_PAGE) loadFiles(false, 'end');
			else $('files-list').scrollTo({ top: $('files-list').scrollHeight, behavior: 'smooth' });
		});
		$('wifi-close').addEventListener('click', () => closeWifi());
		$('wifi-scan').addEventListener('click', () => {
			$('wifi-body').replaceChildren(el('p', { class: 'sheet-note', text: T.loading }));
			loadWifi(true);
		});

		$('power-pill').addEventListener('click', (event) => {
			event.stopPropagation();
			showPowerNote($('power-note').hidden);
		});
		$('power-note-close').addEventListener('click', () => showPowerNote(false));
		$('power-note').addEventListener('click', (event) => event.stopPropagation());
		document.addEventListener('click', () => showPowerNote(false));

		$('btn-new-backup').addEventListener('click', () => {
			resetWizard();
			showPage('backup', true);
		});

		const startDefault = async (project) => {
			if (project === null) return;
			const result = await api('start', project, 'POST');
			toast(result.message);
			state.running = true;
			refreshStatusSoon();
		};
		// one tap: the next card of the last project (shown on the button); the pencil picks another
		$('btn-default-backup').addEventListener('click', (event) => busy(event.currentTarget, async () => {
			const last = state.lastProject;
			const flow = state.flow;
			const known = flow && flow.sources && flow.sources.length ? flow.sources[0].known || null : null;
			await startDefault(await chooseProject('flow', known));
		}));
		$('btn-default-change').addEventListener('click', (event) => busy(event.currentTarget, async () => startDefault(await chooseProject('flow'))));

		$('btn-check').addEventListener('click', () => {
			// the files just copied: the Files tab (the latest copied folder carries the "New" tag)
			state.finished = false;
			$('btn-check').hidden = true;
			showPage('files', true);
		});

		$('btn-stop').addEventListener('click', (event) => busy(event.currentTarget, async () => {
			if (!(await confirmDialog(T.stop_confirm, '', T.stop, 'btn-danger'))) return;
			const result = await api('stop', {}, 'POST');
			toast(result.message);
			refreshStatusSoon();
		}));

		$('wizard-back').addEventListener('click', () => {
			if (state.wizard.step > 0) {
				state.wizard.step--;
				renderWizard();
			}
		});

		$('wizard-start').addEventListener('click', (event) => busy(event.currentTarget, () =>
			startBackup(state.wizard.source, state.wizard.target, state.wizard.options)));

		$('viewer-close').addEventListener('click', () => {
			hideViewer();
			closeOverlay(hideViewer);
		});
		$('files-up').addEventListener('click', () => {
			state.files.path = state.files.path.split('/').slice(0, -1).join('/');
			filesStep();
			loadFiles();
		});
		$('viewer-prev').addEventListener('click', () => stepViewer(-1));
		$('viewer-next').addEventListener('click', () => stepViewer(1));

		const log = $('log');
		$('log-up').addEventListener('click', () => { log.scrollTop -= log.clientHeight * 0.8; });
		$('log-down').addEventListener('click', () => { log.scrollTop += log.clientHeight * 0.8; });
		$('log-refresh').addEventListener('click', () => loadLog(true));
		$('log-clear').addEventListener('click', (event) => busy(event.currentTarget, async () => {
			if (!(await confirmDialog(T.clear_log_confirm, '', T.clear_log, 'btn-danger'))) return;
			await api('clearlog', {}, 'POST');
			await loadLog(true);
		}));

		$('btn-theme').addEventListener('click', () => {
			const themes = Object.keys(T.themes);
			applyTheme(themes[(themes.indexOf(document.documentElement.dataset.theme) + 1) % themes.length], true);
		});
		$('brightness-label').textContent = T.brightness;
		$('brightness-range').addEventListener('input', (event) => setBrightness(Number(event.target.value)));
		$('brightness-down').addEventListener('click', () => setBrightness(Number($('brightness-range').value) - 10));
		$('brightness-up').addEventListener('click', () => setBrightness(Number($('brightness-range').value) + 10));
		// the saved brightness is applied at the start of the box's own screen (the server sets it for a local browser)
		loadBrightness();
		$('btn-reboot').addEventListener('click', () => power('reboot'));
		$('btn-shutdown').addEventListener('click', () => power('poweroff'));

		// long press on touchscreens opens the context menu, which is useless in a kiosk
		document.addEventListener('contextmenu', (event) => event.preventDefault());

		document.addEventListener('visibilitychange', () => { if (!document.hidden) pollStatus(); });

		// keep the log page live while it is visible
		setInterval(() => { if (state.page === 'log' && !document.hidden) loadLog(false); }, 3000);

		setInterval(updateClock, 10000);
	}

	function formatTime(hours, minutes) {
		// 12 hour clock: 7:05 PM
		return ((hours % 12) || 12) + ':' + String(minutes).padStart(2, '0') + ' ' + (hours < 12 ? 'AM' : 'PM');
	}

	function formatDate(text) {
		// "2026-10-21 19:05" -> "2026-10-21 7:05 PM"
		const match = /^(\d{4}-\d{2}-\d{2})[ T](\d{2}):(\d{2})/.exec(text || '');
		return match ? match[1] + ' ' + formatTime(Number(match[2]), Number(match[3])) : (text || '');
	}

	function updateClock() {
		const now = new Date();
		$('clock').textContent = formatTime(now.getHours(), now.getMinutes());
	}

	let savedTheme = null;
	try {
		savedTheme = localStorage.getItem('lbb-touch-theme');
	} catch (e) {
		savedTheme = null;
	}

	initLabels();
	initEvents();
	applyTheme(savedTheme && T.themes[savedTheme] ? savedTheme : window.LBB_TOUCH.theme);
	updateClock();
	pollStatus();
	loadServices().catch((e) => toast(e.message, true));
	// a reload keeps the folder the Files tab was showing (it is in the history entry)
	if (history.state && typeof history.state.files === 'string') {
		state.files.path = history.state.files;
		if (history.state.medium) state.files.medium = history.state.medium;
	}
	showPage(location.hash.slice(1) || 'home');
})();
