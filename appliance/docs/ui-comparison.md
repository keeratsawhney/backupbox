# Old touch UI vs the new UI (box screen, 800x480, page scale 1.5)

Old = `scripts/touch.php` + `css/lbb-touch.css` (screenshots from `docs/screenshots/`, taken by its authors, not re-rendered
here: the old UI needs the old box's PHP stack). New = `daemon/internal/server/ui`, rendered by `tests/ui.e2e.js`.
Pictures: `docs/screens/compare/` (old-home, new-home, old-system, new-settings).

| | Old | New (now) |
|---|---|---|
| Theme | light sage | dark studio, sage accent (the brief) |
| Navigation | left rail, 6 entries incl. Photos | left rail on the 800x480 screen, bottom bar on phones; Home, Backup, Log, Files (with thumbnails and viewer), System |
| Status | "Ready" pill, OLED mirror image | Ready / Backing up N % pill; no OLED mirror (no OLED, copy-only item deferred) |
| Primary action | big "Start backup" + "New backup" on Home | Home is one "Ready" card with two checks (backup drive, card) and two big 68 px buttons ("Back up..." and "Eject card"), all visible without scrolling; "Back up..." opens the wizard and nothing starts without a confirm |
| Tap targets | 48 px (`--tap`) | buttons 46, small 44, chips 44, list rows 52, switches 52x30 with a larger hit area, rail 50+. Checked by `tests/touch.e2e.js` (nothing under 44 px) |
| Type size | larger, fewer items per screen | smaller (14 px base): more per screen, but less glanceable than the old Home |
| Drag scroll | from anywhere, glides after a flick | the same now: starts on buttons too, a drag never presses, glide after a flick (was missing) |
| Real touch | native | native (`touch-action: pan-y`), tested with real touch streams: swipe, tap, swipe starting on a switch |
| Keyboard | on-screen, box screen only | the same; keys 38 px tall (kept low so the form stays visible) |

What I changed after this comparison (Home reworked as the one-card, two-button layout): bigger targets, drag from buttons, flick glide, the left rail, the status pill.
What is still weaker than the old UI, honestly: text is smaller; no
Photos-style grid on its own tab (it is under Files); no OLED mirror. None of this was judged on a real 7" panel with
fingers; that needs the hardware.
