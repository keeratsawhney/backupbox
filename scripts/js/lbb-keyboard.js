// On-screen keyboard for the box's own screen (the kiosk browser): KioskBoard on every text field, also the ones that
// appear later (the Wi-Fi password, a new folder name). Loaded from the pages themselves (sub-kiosk-keyboard.php) for
// the box's own browser only; it does not depend on a browser add-on. The add-on of the kiosk uses the same marks, so
// a field never gets two keyboards.
(function () {
	'use strict';

	if (typeof KioskBoard === 'undefined') return;
	const root = document.documentElement;
	if (!root || root.dataset.lbbPageKeyboard) return;
	root.dataset.lbbPageKeyboard = '1';

	const layouts = { de: 'german', en: 'english', fr: 'french', es: 'spanish' };
	const config = window.LBB_KEYBOARD || {};
	const layout = layouts[config.layout] ? config.layout : 'en';

	const SELECTOR = [
		'textarea', 'input:not([type])', 'input[type="text"]', 'input[type="search"]', 'input[type="email"]',
		'input[type="url"]', 'input[type="tel"]', 'input[type="number"]', 'input[type="password"]',
	].join(',');

	const options = {
		keysArrayOfObjects: null,
		keysJsonUrl: 'js/vendor/kioskboard/keys/kioskboard-keys-' + layouts[layout] + '.json',
		keysSpecialCharsArrayOfStrings: [
			'@', '.', '-', '_', '/', ':', ';', '?', '!', '#', '+', '*', '=', '&',
			'ä', 'ö', 'ü', 'Ä', 'Ö', 'Ü', 'ß', 'é', 'è', 'ê', 'ë', 'ç',
			'á', 'à', 'â', 'í', 'ì', 'î', 'ó', 'ò', 'ô', 'ú', 'ù', 'û', 'ñ', '¿', '¡',
		],
		keysNumpadArrayOfNumbers: null,
		language: layout,
		theme: root.dataset.theme === 'light' || root.dataset.theme === 'sage' ? 'light' : 'dark',
		autoScroll: true,
		capsLockActive: false,
		allowRealKeyboard: true,
		allowMobileKeyboard: false,
		cssAnimations: false,
		keysAllowSpacebar: true,
		keysSpacebarText: 'Space',
		keysEnterText: 'Enter',
		keysFontFamily: 'sans-serif',
		keysFontSize: '18px',
		keysFontWeight: 'normal',
	};

	function usable(node) {
		return node instanceof HTMLElement && node.matches(SELECTOR) && !node.readOnly && !node.disabled && !node.closest('[data-lbb-kioskboard-ignore]');
	}

	function prepare(node) {
		if (!usable(node) || node.dataset.lbbKioskboardInitialized === '1') return;
		node.classList.add('js-lbb-kioskboard-input');
		node.dataset.kioskboardType = node.dataset.kioskboardType || (node.tagName === 'TEXTAREA' ? 'all' : ((node.getAttribute('type') || '').toLowerCase() === 'number' ? 'numpad' : 'all'));
		node.dataset.kioskboardPlacement = node.dataset.kioskboardPlacement || 'bottom';
		node.dataset.kioskboardSpecialcharacters = node.dataset.kioskboardSpecialcharacters || 'true';
		try {
			KioskBoard.run(node, options);
			node.dataset.lbbKioskboardInitialized = '1';
		} catch (e) {
			console.warn('keyboard:', e);
		}
	}

	function tree(node) {
		if (!node) return;
		if (usable(node)) prepare(node);
		if (node.querySelectorAll) node.querySelectorAll(SELECTOR).forEach(prepare);
	}

	// the pages move out of the way while the keyboard is open (a dialog goes to the top)
	function markOpen() {
		if (document.querySelector('.kioskboard-wrapper')) root.dataset.lbbKeyboard = '1';
		else delete root.dataset.lbbKeyboard;
	}

	let lastInput = null;
	// the field the keyboard types into: the last one focused or tapped
	['focusin', 'click'].forEach((type) => document.addEventListener(type, (event) => { if (usable(event.target)) lastInput = event.target; }, true));

	// Enter on the keyboard: the field's own Enter (a dialog confirms with it)
	document.addEventListener('click', (event) => {
		if (!(event.target instanceof Element) || !event.target.closest('.kioskboard-key-enter')) return;
		const field = lastInput || document.activeElement;
		if (!field || field.tagName === 'TEXTAREA') return;
		['keydown', 'keyup'].forEach((type) => field.dispatchEvent(new KeyboardEvent(type, { key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true })));
	}, true);

	// Backspace held down: repeats (a name is corrected quickly); the tap that ends a hold is not one more delete
	let holdTimer = null;
	let holdRepeat = null;
	let held = false;
	const stopHold = () => {
		clearTimeout(holdTimer);
		clearInterval(holdRepeat);
		holdTimer = holdRepeat = null;
	};
	document.addEventListener('pointerdown', (event) => {
		const key = event.target instanceof Element ? event.target.closest('.kioskboard-key-backspace') : null;
		if (!key) return;
		held = false;
		holdTimer = setTimeout(() => {
			held = true;
			holdRepeat = setInterval(() => key.click(), 70);
		}, 450);
	}, true);
	['pointerup', 'pointercancel', 'pointerleave'].forEach((type) => document.addEventListener(type, stopHold, true));
	document.addEventListener('click', (event) => {
		if (held && event.isTrusted && event.target instanceof Element && event.target.closest('.kioskboard-key-backspace')) {
			held = false;
			event.stopPropagation();
			event.preventDefault();
		}
	}, true);

	// names: the first letter of every word is a capital (opt-in per field: data-lbb-capitalize, not for file names)
	// (the keyboard tells the field about a key with a "change" event, a real keyboard with "input")
	const capitalize = (event) => {
		const field = event.target;
		if (!(field instanceof HTMLInputElement) || !field.dataset.lbbCapitalize) return;
		const text = field.value;
		const fixed = text.replace(/(^|[\s(\-_/])(\p{Ll})/gu, (all, before, letter) => before + letter.toUpperCase());
		if (fixed !== text) {
			const caret = field.selectionStart;
			field.value = fixed;
			field.setSelectionRange(caret, caret);
		}
	};
	['input', 'change'].forEach((type) => document.addEventListener(type, capitalize, true));

	tree(document);
	document.addEventListener('focusin', (event) => prepare(event.target), true);
	new MutationObserver((mutations) => {
		mutations.forEach((mutation) => mutation.addedNodes.forEach((node) => { if (node instanceof HTMLElement) tree(node); }));
		markOpen();
	}).observe(root, { childList: true, subtree: true });
})();
