# Backup Box OS (`appliance/`)

A new appliance OS for the Backup Box, written from scratch: a small Buildroot image for the Raspberry Pi 5 that boots
into a touch UI, and one static Go daemon that does everything. The current Backup Box (`scripts/`, the PHP UI, the
installer) is untouched and keeps working; nothing here uses its code.

| Path | What |
|---|---|
| `docs/parity-checklist.md` | **Source of truth**: every feature of the current box, where the new one implements it, status, evidence |
| `docs/architecture.md` | Decisions and why |
| `docs/building.md` | Build, run on a laptop with fake drives, UI check, image build, boot-time measurement |
| `docs/updates.md`, `docs/ble.md` | A/B updates; Android app protocol and Bluetooth |
| `docs/remaining-work.md` | What is left before a first flash and before replacing the current box |
| `docs/screens/` | Screenshots from the Playwright run (533x320 box screen and a phone) |
| `daemon/` | The Go daemon (`cmd/bbxd`, `internal/*`, embedded UI in `internal/server/ui`) |
| `buildroot/` | BR2_EXTERNAL tree: defconfig, `bbxd` package, board files, rootfs overlay, RAUC |
| `tests/` | `ui.e2e.js` (Playwright), `make-fixture.sh`, `check-defconfig.sh` |

Honesty note: everything that needs a Raspberry Pi is marked `done, needs hardware test` in the checklist. The image has
started only in an emulator so far, never on a real Pi.
