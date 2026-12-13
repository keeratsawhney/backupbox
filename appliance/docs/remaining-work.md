# What remains

## Before the first real flash (a Pi 5 + a build machine)
1. **Build the image** (`docs/building.md`). Nothing past Buildroot's configuration check has ever run. Expect build
   fixes: package options (for example whether WPE WebKit/`cog` need extra Mesa or font options), the Pi kernel
   tarball pin (the commit in the defconfig is the one Buildroot's own raspberrypi5 config uses), `mkfs.ext4` /
   `sfdisk` / `partx` availability for the first-boot script, hash files for the local `bbxd` package.
2. **Boot it and measure.** Boot time (target 10 s; unmeasured), kiosk start, DSI touch and scale 1.5 in WPE WebKit,
   the glyphs of the arrows used by the on-screen keyboard (DejaVu is in the image; the rest of the UI uses drawn icons).
3. **Real drives**: NVMe and USB hotplug, exFAT/NTFS/ext4 mounts, card readers, read-only card + ID-file remount,
   eject while busy, a unplug during a copy (`ErrSourceLost`).
4. **Thumbnails of real files**: Canon/Sony/Fuji/Nikon RAW, HIF/HEIC, video frames; memory/time limits on the Pi.
5. **Wi-Fi**: scan/connect/forget with `wpa_cli`, hotspot (`hostapd`/`dnsmasq`, 10.41.0.1), fallback policy timing.
6. **Transfer mode**: Ethernet cable to a Mac and a Windows PC, DHCP vs 192.168.7.1, Samba throughput (MB/s), Finder
   copy to exFAT (the old box's error 100060 fix is carried over as settings, not yet proven).
7. **Power**: INA231 on I2C, light sleep (cores/LED), backlight, after-backup countdown with a real power-off,
   RTC, fan curve, under-voltage.
8. **Updates**: generate a signing key pair (keep the key out of the repo), build a bundle, install, tryboot,
   deliberate failure and rollback. There is no update server or manifest yet.
9. **Android app**: install the current app, let it find the box (ping), load `touch.php`, pin the TLS fingerprint,
   download a file. The app was read, not run.
10. **Security review of the built image**: no SSH, no getty, locked root, no key in the image, file permissions.

## Before the new OS can replace the current one
* Owner decisions on every `deferred` row in `parity-checklist.md` (mail, social posting, cloud/rclone, VPN,
  OLED/buttons, gphoto2/MTP sources, rename/move/EXIF options). None is removed silently; none is built.
* Built since, but only checked in software (need the real box): Bluetooth GATT service (`docs/ble.md`), boot splash,
  drive rename/check/repair/format, FTP server.
* Not built yet although in scope: "check files" shortcut after a backup, per-folder back history, battery settings screen, SMART/wear warnings in the UI,
  an `ssh_enabled` effect (the setting exists; the image has no SSH server), HFS+ in the kernel fragment.
* Soak tests: days of hotplug cycles, 256 GB card backups, power loss during copy and during an update.
* An update server and a release process that signs bundles.
* A migration note for people moving from the old box (cards already known are recognised through the legacy ID files
  and `cards.json` import, `TestCardWithLegacyIDFileIsKnownThroughImportedRegistry`).
