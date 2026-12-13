# Backup Box OS: architecture and decisions

Status: written alongside the code. Everything here marked **(unverified)** needs a real Raspberry Pi 5.

## What it is

A small appliance OS for the photographer's backup station: flash an image, power on, the touch screen
shows the UI within seconds. It replaces the PHP/Apache/shell-script stack of the current Backup Box
with one program and a very small Linux. Nothing in `appliance/` uses or depends on Little Backup Box code;
the old scripts were read only as a description of behaviour (see `parity-checklist.md`).

```
 DSI touch 800x480                 phone / computer / Android app
        |                                      |
  cage (Wayland) -> cog (WPE WebKit)      browser / WebView
        \_____________  http://127.0.0.1:8080  ____/  https://bbx-xxxx.local  (Basic auth)
                         |
                       bbxd  (one static Go binary)
   udev-db discovery - mount - card registry - copy engine (SHA-256, resume, _replaced)
   thumbnail worker (sandboxed re-exec) - files - Wi-Fi/hotspot - transfer mode - power - battery - updates
                         |
   kernel (Raspberry Pi 6.6) - eudev - wpa_supplicant - chrony - avahi - seatd - bluez
   on demand only: smbd, hostapd, dnsmasq, heif-dec, ffmpeg      A/B root (RAUC)  +  /data
```

## Decisions

### Buildroot external tree (not Yocto, not Debian/Alpine)
* One config file defines the whole image; a change to the config rebuilds only what changed. The tree is
  `appliance/buildroot` (a BR2_EXTERNAL), the defconfig is `bbx_rpi5_defconfig`.
* Small and fast to boot: BusyBox init, no systemd, a read-only ext4 root, no package manager on the device.
  A Debian image boots in 20+ s and carries hundreds of packages nobody audits; Yocto gives the same result as
  Buildroot with a far heavier build for one board.
* Trade-off: no `apt` on the box and a 1-2 h cold build (WebKit, Mesa, Samba). CI caches downloads and ccache.
* Verified: the defconfig and the `bbxd` package are accepted by Buildroot 2025.02.1's Kconfig
  (`appliance/tests/check-defconfig.sh`). **Not verified:** a full build, any boot.

### One static Go daemon
* `bbxd` does hotplug, mounting, the card registry, the copy engine, thumbnails, Wi-Fi/hotspot, the transfer
  mode, sleep/power logic, battery, updates, drive rename/check/format, an optional FTP server, the Bluetooth LE
  service for the Android app, the boot splash (`bbxd splash`), the HTTP + WebSocket API and serves the embedded UI.
* Standard library only, with ONE exception: `github.com/godbus/dbus/v5` (BSD-2, vendored in `daemon/vendor/`) for
  the BlueZ GATT server (see ble.md). A static arm64 ELF of about 12 MB before Buildroot strips it
  (Go 1.23.8, the version Buildroot 2025.02 ships; built and tested with it).
* Goroutines instead of a web server with a worker pool: the old box could hang when thumbnail jobs took all
  PHP workers. Here one thumbnail runs at a time in its own process and everything else stays responsive.
* Helpers that are better as separate programs stay separate and are started by the daemon only when needed:
  `smbd`, `hostapd`, `dnsmasq`, `heif-dec`, `ffmpeg`, `rauc`, `wpa_cli`, `smartctl`.

### Safe previews
HEIF/HIF/RAW decoding is the risky part of any photo box. `bbxd thumb-worker` is the same binary re-executed
for each preview with `RLIMIT_DATA`, `RLIMIT_CPU`, nice 19, its own process group (killed with all children on
a wall-clock timeout) and one worker at a time. It tries the embedded JPEG first (EXIF/TIFF IFDs, Fuji RAF,
ISO-BMFF Exif item), then `heif-dec` or `ffmpeg` under the same limits. `RLIMIT_AS` was tried first and fails
for Go (the runtime reserves address space it never uses); found by running it, fixed, tested.

### Copy engine
SHA-256 while copying; resumable `.bbx-part` files (the existing prefix is byte-compared with the source before it
is trusted); read-back verification with the page cache dropped; atomic rename of finished files; a changed file
keeps the old version in `_replaced/<stamp>/`; the planner compares with earlier folders of the same card on the
same medium (name + size + mtime with FAT 2 s / 1 h DST tolerance). There is no code path that deletes from a
source, which makes "copy-only from the OLED/BLE" structural, not a setting. Cards are mounted read-only and
remounted read-write only to write the card ID file.

### Kiosk: cage + cog (WPE WebKit)
* `cage` shows exactly one application full screen and needs no desktop; `cog` is the WPE WebKit launcher built
  for embedded kiosks. Both are Buildroot packages, WPE needs no X11, GTK or Qt.
* Chromium is bigger and slower to start, and its Buildroot support is out of tree. A Qt WebEngine app would add
  Qt. WPE gives touch, CSS, WebSocket and `fetch` that the UI needs.
* Page scale 1.5 (`cog --scale=1.5`) makes the 800x480 panel a 533x320 CSS-pixel page. The UI was tested at exactly
  that size in Chromium. **Unverified:** the same page in WPE WebKit, and the `cog` flags, on the real screen.
* Possible later speed-up: `cog --platform=drm` without a compositor.

### Updates: RAUC, A/B
Two boot and two root partitions (`genimage.cfg`), the Pi 5 bootloader's `tryboot` selects the new slot for one
boot; the daemon marks the slot good after 90 s of healthy running (`rauc status mark-good`); if it never does,
the next restart falls back to the old slot. `/data` is never touched. `bbx-rauc-bootloader` is the custom RAUC
backend (autoboot.txt + state files). Bundles are signed; the public certificate goes in the image
(`BBX_RAUC_CA`), the private key lives only in CI secrets. **Unverified end to end.**

### Network
* Normal Wi-Fi: `wpa_supplicant` + `udhcpc`, controlled over `wpa_cli` by the daemon.
* Own hotspot (Android app needs it): the daemon stops the station and starts `hostapd` + `dnsmasq` at 10.41.0.1
  (the address the Android app expects) when no known network is in range (`wifi.Decide`, tested).
* Transfer mode: when the Ethernet cable comes up the daemon takes a DHCP address, or (cable straight to a
  computer) takes 192.168.7.1 and runs a tiny DHCP server, then starts `smbd` bound to the cable only.
  Deviation from today: the old box used 10.42.0.1 via NetworkManager's shared mode. The SMB password is set over
  stdin into Samba's own database, never in a config file or on a command line. Samba settings were carried over
  from the old box (SMB2+, sendfile, aio, no xattr, no guest, multichannel off).
* Phones/computers reach the UI over HTTP on 8080 and HTTPS on 443 (self-signed, key generated on the box) with
  HTTP Basic auth, the one scheme the Android app already remembers. The box's own screen (loopback) needs no
  login. `ping` is open so the app can find the box.

### Security
No password or key is in the image or the repo. First boot generates a unique `bbx-xxxx` name, the web password,
the SMB password, the hotspot passphrase and the TLS key (0600, never printed, never logged). The login is shown
only on the box's own screen. There is no SSH server, no getty and root has a locked password.
Cross-site POSTs are refused (Origin check); the file API is jailed to mounted drives (symlink and `..` escapes
are tested).

### Boot time (target 10 s or less)
**Not measured.** Design choices aimed at it: no initramfs, BusyBox init with 6 short scripts, no systemd, a
stripped kernel fragment, `quiet`, no splash from the firmware, and the daemon and the kiosk start in parallel
(the kiosk waits for the first successful ping). `bbxd` logs "first page requested N s after the kernel started";
`docs/building.md` explains how to read it. Expect WebKit's first paint to dominate.

### Idle power
Light sleep (screen off, extra cores offline, `powersave` governor, slow LED) is implemented as sysfs writes
(tested against a fake sysfs). Samba, hostapd and dnsmasq do not run when not needed; nothing polls faster
than once a second. **Not measured.**
