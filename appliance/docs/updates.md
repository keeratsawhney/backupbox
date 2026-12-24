# Updates

* The UI (System > Settings > Update) asks the update server for a small manifest
  (`version`, `bundle_url`, `sha256`, `size`, `changelog_url`), shows "What's new" from the embedded changelog
  (entries newer than the installed version, newest 6), downloads the bundle, verifies the SHA-256 and runs
  `rauc install`. A damaged download is never installed (`TestDamagedDownloadIsNeverInstalled`).
* RAUC verifies the bundle signature against `/etc/rauc/ca.cert.pem` in the image.
* After a successful install the UI offers a restart; the restart uses `reboot "0 tryboot"` so the Pi 5 bootloader
  starts the new slot once. The daemon calls `rauc status mark-good` after 90 s. If the new slot never does, the
  next restart returns to the old one.
* The addresses are in `BBX_UPDATE_URL` (`/etc/default/bbx`, can be overridden in `/data/bbx.conf`). There are two, the
  one with the newest version wins: GitHub Releases, and `appliance/dist/updates/` on the development branch.
  **Do not delete or rename that branch while boxes still read it**, unless the Releases address is in use.

Slot layout: p1 `bootsel` (autoboot.txt) - p2/p3 boot A/B - p5/p6 root A/B (ext4, read-only) - p7 `/data`.
The boot slots carry their own `cmdline.txt` (root=p5 / root=p6); the bundle's install hook rewrites it for slot B.

## What is updated over the air
One signed RAUC bundle replaces the whole system slot: kernel, device tree and firmware files of the boot slot, the root
file system with `bbxd` (daemon, UI, all its languages, the changelog), BlueZ, Samba, drive tools and every init
script. `/data` (settings, card registry, history, identity, certificate) is never touched, so an update keeps the
box's name, passwords and known cards. Only the Pi's own EEPROM bootloader and the slot partition table are outside it.

## Automatic updates (System > Settings > Automatic updates)
* **Look for updates** (on by default, only when an update server is configured): twice a day the box asks the manifest
  and shows "Update 2027.1.0" in the top bar.
* **Install them when the box is idle** (off by default): downloads, checks the SHA-256 and installs into the other
  slot when no backup or task runs. The top bar then says "Restart to update".
* **Restart by itself when idle** (off by default, on in developer images): restarts into the installed version after
  10 minutes without a backup, a task or a card, and only while the update server can be reached.
* **Channel** stable/beta: sent to the server as `?channel=beta` on the manifest URL.
Tested: `TestAutoUpdateChecksTwiceADayInstallsOnlyWhenAskedAndNeverRestarts` (fake server and installer).

**Tested in the emulator** (`tests/boot-qemu.py`, real kernel and system, imitated Pi bootloader): a good update is
installed, tried and kept; a broken one is undone without help.
**Unverified on hardware:** `tryboot` selection, the custom RAUC backend, the hook, rollback after a bad update.

## Channels, signing and publishing (developer setup)
* **Signing:** the image trusts one **root certificate** (`/etc/rauc/ca.cert.pem`). Bundles are signed with a signing
  key whose certificate comes from that root. If the signing key leaks or is lost, the root makes a new one and no box
  needs to be touched. If **both** private keys are lost, no box can ever be updated again without re-flashing: keep
  copies of them outside this repo (`*.key.pem` is git-ignored).
* **Channels:** `stable.json` for everyone, `beta.json` for test users. A box reads the beta manifest when its Update
  channel is Beta (Settings > Update). A developer image starts on beta (`BBX_DEFAULT_CHANNEL` in `/etc/default/bbx`).
  The box writes its channel down at its first start, so a later bundle never moves it to another channel.
* **Hosting on the branch (in use now):** `tools/publish-branch.sh <beta|stable> <bundle.raucb> <version>`, then commit
  and push `dist/updates`. Bundles are cut into 80 MB parts (GitHub takes no file over 100 MB); the box joins them, and
  checks the SHA-256 and the signature of the whole.
* **Hosting on GitHub Releases:** no server. Bundles are assets of release `v<version>` (beta: `v<version>-beta`,
  pre-release); both manifests are assets of the fixed release `updates`
  (`https://github.com/keeratsawhney/backupbox/releases/download/updates/stable.json`).
* **Publishing:** `tools/release.sh <beta|stable> <bundle.raucb> <version>` on a machine with the `gh` CLI. A beta
  publish never touches `stable.json`.
* **Hotfixes:** versions are numbers only (no `-beta` suffix: it would sort wrongly). A hotfix adds a last number,
  `2026.12.1` -> `2026.12.1.1`, which sorts above the release and below the next one. Publish it to beta first,
  check it on a test box, then publish the same bundle to stable. A bad update rolls back by itself when the new slot
  fails to boot (unverified on hardware).

## Why a bad update does not need anybody at the box
| What goes wrong | What brings the old version back |
|---|---|
| kernel panic, root file system missing | `panic=10` restarts; a normal restart starts the old slot |
| the system hangs after init has started | hardware watchdog (15 s) |
| the daemon does not start or crashes | it never marks the slot good; `bbx-trial` (independent script) restarts after 10 min |
| the new version cannot get online | it is not marked good (only after a restart the box did by itself while online) |
| download breaks, card nearly full, power cut | the running slot is not touched; the download goes on where it stopped |

A version that was rolled back is not installed again by itself; publish a higher number.

**Not covered:** a hang of the new kernel before init runs (needs a power cycle), a dead SD card, the Pi's own EEPROM,
a changed partition table, a Wi-Fi whose password was changed (enter the new one on the screen or over the hotspot).
