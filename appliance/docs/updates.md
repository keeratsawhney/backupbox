# Updates

* The UI (System > Settings > Update) asks the update server for a small manifest
  (`version`, `bundle_url`, `sha256`, `size`, `changelog_url`), shows "What's new" from the embedded changelog
  (entries newer than the installed version, newest 6), downloads the bundle, verifies the SHA-256 and runs
  `rauc install`. A damaged download is never installed (`TestDamagedDownloadIsNeverInstalled`).
* RAUC verifies the bundle signature against `/etc/rauc/ca.cert.pem` in the image.
* After a successful install the UI offers a restart; the restart uses `reboot "0 tryboot"` so the Pi 5 bootloader
  starts the new slot once. The daemon calls `rauc status mark-good` after 90 s. If the new slot never does, the
  next restart returns to the old one.
* The update server URL is `BBX_UPDATE_URL` in `/data/bbx.conf` (no server exists yet; see remaining-work.md).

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
  slot when no backup or task runs. It never restarts by itself; the top bar then says "Restart to update".
* **Channel** stable/beta: sent to the server as `?channel=beta` on the manifest URL.
Tested: `TestAutoUpdateChecksTwiceADayInstallsOnlyWhenAskedAndNeverRestarts` (fake server and installer).

**Unverified on hardware:** `tryboot` selection, the custom RAUC backend, the hook, rollback after a bad update.
