# Parity checklist: Backup Box OS vs. the current Backup Box

Source of truth for the project. Rules:

* Every user-visible and background feature of the current box has a row. **Nothing is dropped silently.**
* Status values: `not started` · `done+tested` (an automated test or a recorded Playwright run exists) · `done, needs hardware test` (code and tests exist, behaviour on a real Pi 5 is unproven) · `deferred` (not started, backlog, **needs an owner decision**, see section 14).
* Never mark `done+tested` without naming the test. Hardware-dependent parts are always flagged.
* "Where it lives today" refers to the current code (read as a behaviour spec only; no code is reused).

Legend for "new implementation": `pkg/x` = Go package under `appliance/daemon/internal/x`; `ui` = embedded vanilla-JS UI; `br` = Buildroot external tree.

(Statuses are filled in at the end of each phase; see the "Phase log" at the bottom.)

## 1. Backup core

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| B01 | Backup from SD/CF/USB card readers to the NVMe drive | `backup.py`, `lib_storage.py` | `pkg/media` (device discovery via udev db + mounts), `pkg/backup` | TBD | One static daemon, no Python/rsync start-up, no shelling out |
| B02 | Folder structure client / event / crew / card | `touch-api.php` `projects`, `backup.py` TargetFolder (#89, #91) | `pkg/backup` layout, `pkg/projects` lists | TBD | Names sanitised once, one code path |
| B03 | Resumable copy | rsync `--partial` | `.part` files with verified-prefix resume in `pkg/backup` | TBD | Prefix is byte-compared with the source before resuming |
| B04 | Never overwrites; changed file keeps old version in `_replaced` | #41 (`_replaced/<date>`) | `pkg/backup` replace-flow (rename, never delete) | TBD | Same, plus atomic rename of finished files only |
| B05 | Checksum verification after copy | `lib_verify.py` (name/size/date), optional rsync checksum | SHA-256 of the source while copying; destination re-read after fsync with cache dropped, compared | TBD | Real content check by default (today: name+size+date only) |
| B06 | Backup history log | `data/backup-history.jsonl` (#125) | `pkg/history` JSONL in /data | TBD | Same |
| B07 | Per-backup report | #127 mail/summary, `tmp/verify-last.json` | JSON report in /data and readable `_reports/<stamp>.txt` next to the backup, served by API | TBD | Report lives with the data (survives drive swap) |
| B08 | Card identity: ID file on card + filesystem UUID | `lib_storage.py` `.lbbid`, `lib_cards.py` | `pkg/cards` | TBD | Same two keys |
| B09 | Registry of known cards (client, crew, card, folders) | `data/cards.json` (#137) | `pkg/cards` registry in /data | TBD | Atomic writes, one store |
| B10 | Known card: asks only the event | #137 | API `/api/v1/media` shows `known`; UI sheet asks only the event | TBD | |
| B11 | Copies only NEW files (compare against earlier folders of the same card on the same medium) | rsync `--compare-dest` | `pkg/backup` planner compares with earlier folders (name+size+mtime, FAT tolerance) | TBD | No 20-folder rsync limit |
| B12 | "N new, M already backed up" | #137 | plan + report fields | TBD | |
| B13 | Recognise old cards (legacy `*.id` / `*.lbbid`, legacy `cards.json`, `card_<UUID>`) | `lib_storage.py` | `pkg/cards` legacy import | TBD | Cards of the old box are recognised on the new OS |
| B14 | Card formatted in camera = new card | #137 | follows from identity rules | TBD | |
| B15 | Locked/read-only card: ID falls back to filesystem UUID | #41 | `pkg/cards` | TBD | |
| B16 | Stable progress: total from a dry run | #151 | planner measures the total before copying; total fixed | TBD | |
| B17 | Percent/ETA never jump back; MB/s; time left; files copied | #135, #151 | `pkg/backup` progress estimator (monotonic percent, EMA speed, rate-limited ETA) | TBD | Tested for monotonicity |
| B18 | "Cards left" estimate from drive space + history | #125 | `pkg/history` | TBD | Full backups only, like today |
| B19 | Second copy / mirror to another drive, automatic after backup | #129 `lib_copy.py --subpath` | `pkg/backup` mirror job (same engine) | TBD | Mirror re-verified with the same hashing |
| B20 | Verification of both copies | #129 | report has `mirror` section | TBD | |
| B21 | Copy-only from OLED / BLE (never deletes) | #21 | engine has no delete path at all for sources | TBD | Structural guarantee |
| B22 | Stop / cancel a running backup | `stop_backup.sh`, `stop` action | `POST /api/v1/backup/stop`, context cancel | TBD | Clean `.part` state |
| B23 | Never start a backup by accident | touch UI confirmations | start only via explicit confirm sheet; inserting a card never starts anything | TBD | |
| B24 | Last-backup row: all verified / "N files missing: do not format" | #127 | `last_backup` in status | TBD | |
| B25 | NEW tag on latest backup folders | #105 | `last_backup` path marks | TBD | |
| B26 | Remember last project; events per client (newest first); crews/cards counts | #89 #91 #121 | `pkg/projects` | TBD | |
| B27 | Backup free-space check before start | `backup.py` | planner refuses when total > free | TBD | |
| B28 | Lost device during backup detected | `backup.py __checkLostDevice` | read/write errors abort with explicit state `source lost` | TBD | |
| B29 | Phone as source (MTP/PTP) | `gphoto2` camera source | goal: `pkg/media` MTP via `go-mtpfs`-style or `gphoto2` in image | deferred | better-than-today goal |
| B30 | Camera (gphoto2) source | `backup.py` camera | see B29 | deferred | |
| B31 | Backup-drive free/used strip, card storage strip | home | `status.storages` | TBD | |
| B32 | Rename files after backup option | `RenameFiles` | not planned | deferred | |
| B33 | Move files (delete from card after backup) option | `conf_BACKUP_MOVE_FILES` | **intentionally absent in engine** (copy-only guarantee), owner decision | deferred | |
| B34 | Update EXIF in originals; rating write | `updateEXIF` | not planned (modifies originals) | deferred | |
| B35 | Photo database sync (SQLite gallery DB) | `syncDatabase` | not needed: browser reads the filesystem | deferred | no DB to rebuild |

## 2. Files browser (touch UI)

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| F01 | Drive list / browse folders with pages and first/last | `files` action, #73 #117 | `pkg/files` + ui | TBD | Streaming listing, no worker pool to exhaust |
| F02 | Thumbnails incl. JPEG, RAW, HEIF/HIF, video frame | `lib_thumb_fast.py`, `lib_thumbnails.py` | `pkg/thumbs` | TBD | |
| F03 | HEIF/HIF/RAW decode safe: one at a time, memory+time limit, embedded preview first, never hangs | `lib_heif.py` #151 #153 | `pkg/thumbs` sandboxed worker (rlimit AS/CPU, wall timeout, one slot, low priority) | TBD | Same limits, also for RAW |
| F04 | Viewer with swipe, sharp 1600 px preview, download | #85 | ui viewer + `/api/v1/preview` | TBD | |
| F05 | Multi-select (long press) | #14 | ui | TBD | |
| F06 | Copy to any drive (with verify, free-space check, never into itself) | #44 `lib_copy.py` | `pkg/files` copy task using the backup engine | TBD | |
| F07 | Rename | #14 | `pkg/files` | TBD | |
| F08 | Delete as task with progress, free space, re-check | #45 `lib_delete.py` | `pkg/files` delete task | TBD | |
| F09 | New folder | `file_mkdir` | `pkg/files` | TBD | |
| F10 | Folder size info (ⓘ) and size in selection menu, free space, counted lazily, cached 5 min | #161 #163 | `pkg/files` size task, cached | TBD | |
| F11 | Sorting | files list | `sort=name|date|size` | TBD | |
| F12 | Search in folder with jump | #115 | `find` param | TBD | |
| F13 | Drag-scroll with glide | #56 `lbb-dragscroll.js` | ui | TBD | |
| F14 | Hidden files, `tims`, `_replaced` hidden/handled | #42 | listing rules | TBD | |
| F15 | Path jail (only below mounted media, no `..`) | #87 | `pkg/files` | TBD | |
| F16 | Range requests so videos seek | #87 | `http.ServeContent` | TBD | |
| F17 | Back-gesture history per folder | #44 | ui history API | TBD | |
| F18 | Files "check files" after backup opens the Files tab | #105 | ui | TBD | |

## 3. File transfer mode and network

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| T01 | Ethernet file transfer mode: SMB share so a computer copies directly | `etc/samba_smb.conf`, NM dispatcher, #33 | `pkg/transfer` generates smb.conf; `br` Samba | TBD | Credentials unique per box |
| T02 | Live speed in MB/s big number, direction | #145 #147 #155 | `/proc/net/dev` sampler in `pkg/transfer` | TBD | Sampled continuously, short transfers not missed |
| T03 | Address + login shown, no QR | #93 #135 | status + ui card | TBD | |
| T04 | Wi-Fi off while cable connected; "Turn on Wi-Fi" for 30 min | #56 `cron_ip.sh` | `pkg/netmgr` policy | TBD | |
| T05 | Cable straight into a computer: box hands out addresses (10.42.0.1) | #40 | dnsmasq config generated by `pkg/netmgr` | TBD | |
| T06 | Auto sleep / power-off after a transfer finishes (setting) | new in the brief | `pkg/power` | TBD | |
| T07 | Idle power-off never fires during network copies | #145 | activity includes transfer bytes | TBD | Continuous, not "when screen asks" |
| T08 | Backup drive stays mounted while idle so it shows in the share | #33 | media manager keeps backup drive mounted | TBD | |
| T09 | SMB tuning (sendfile, aio, SMB2+, no xattr for exFAT, multichannel off) | #33 #38 | smb.conf template | TBD | |
| T10 | Link speed shown in Mb/s | #33 | sysfs `speed` | TBD | |
| T11 | Ethernet address on touch UI / hostname `lbb.local` mDNS | avahi | `br` avahi (unique hostname) | TBD | |

## 4. Touch UI (800x480 DSI, page scale 1.5, about 533x320 CSS px)

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| U01 | Home: Ready / Backup running card with a stable title | `touch.php`, #157 | ui home | TBD | |
| U02 | Drive and card storage strip, known-card row, last-backup row, quick actions | #125 #127 #137 | ui home | TBD | |
| U03 | System tab: Status / Drives / Settings / Power parts | #109 | ui system | TBD | |
| U04 | Dark studio theme, sage accent `#a9af90` | #99 #113 | ui CSS tokens | TBD | |
| U05 | 12-hour clock, AM/PM date-time picker, 24 h folder names | #119 #123 | ui picker | TBD | |
| U06 | MB/s everywhere | #155 | ui | TBD | |
| U07 | No QR codes | #135 | ui | TBD | |
| U08 | Drag scroll | #56 | ui | TBD | |
| U09 | On-screen keyboard in theme colours, auto-open, capitalised names | #77 #109 #113 | ui keyboard | TBD | |
| U10 | Status pills (battery, under-voltage, transfer, Bluetooth code) | #13 #75 #99 | ui topbar | TBD | |
| U11 | Log tab | `log` action | ui + `/api/v1/log` | TBD | |
| U12 | Backup tab wizard (source, target, options) | `services`, `start` | ui backup tab (card to NVMe; options) | TBD | |
| U13 | Boot splash in studio colours with progress line | #113 `install-boot-splash.sh` | `br` splash (kernel-fb image / cage background) | TBD | |
| U14 | Restart / power-off screen with ring and "you can unplug" | #107 | ui power overlay | TBD | |
| U15 | UI also reachable from a phone | `touch.php` responsive | same ui, responsive | TBD | |
| U16 | Cable/DSI screens, calibration, rotation | `touch_cal_web.py`, `conf_SCREEN_*` | cage/libinput config in `br`; calibration deferred | TBD | |
| U17 | Language switch en/de/es/fr in UI | `lang/*.json` | ui i18n (own strings) | TBD | |

## 5. Settings

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| S01 | Screen brightness (5-100 %), hidden if no backlight | #111 | `pkg/power` backlight | TBD | |
| S02 | Screen-off timeout Never/1/2/5/10; first touch only wakes | #131 | `pkg/power` + ui wake-guard | TBD | |
| S03 | Light sleep: cores off, powersave, LED slow blink, wake on touch | `sleep-mode.sh` #141 | `pkg/power` | TBD | Same sysfs actions, no sudo script |
| S04 | Never sleep in first 180 s or during backup/transfer | #155 | `pkg/power` | TBD | |
| S05 | After-backup action nothing/sleep/off, 30 s cancelable countdown | #143 | `pkg/power` + ui countdown | TBD | Runs in daemon, no kiosk browser needed |
| S06 | Idle power-off 30 min/1 h/2 h | #143 | `pkg/power` | TBD | |
| S07 | Wi-Fi: scan, saved networks, connect, forget | #56 #58 #159 | `pkg/wifi` | TBD | |
| S08 | Hotspot fallback switchable; lists networks while in hotspot | #139 #159 | `pkg/wifi` own hotspot manager | TBD | No comitup |
| S09 | Language en/de/es/fr | `lang/` | ui i18n + setting | TBD | |
| S10 | Clock/timezone, sync status, set from phone, RTC write | #123 | `pkg/clock` | TBD | |
| S11 | Restart / power off | `power` action | `pkg/power` | TBD | |
| S12 | Update with What's new | #73 #149 | `pkg/update` | TBD | |
| S13 | Theme | `set_theme` | single theme | TBD | |
| S14 | Settings persisted atomically | `data/*.json` | `pkg/settings` | TBD | |
| S15 | Password for web UI | `conf_PASSWORD` | generated per box, shown on screen/System; no default | TBD | |
| S16 | Keyboard on/off, popups | `conf_VIRTUAL_KEYBOARD_ENABLED` | ui | TBD | |

## 6. Updates

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| UP1 | Check for new version (online) | #73 | `pkg/update` | TBD | |
| UP2 | What's new: changelog entries newer than installed (up to 25; newest 6 if none) | #149 | `pkg/update` changelog parser | TBD | |
| UP3 | Safe atomic A/B image update, data partition preserved | git pull + installer | `br` RAUC A/B + `pkg/update` driver | TBD | Atomic, roll-back |
| UP4 | Update runs as task with log, screen restarts | #73 | WS events | TBD | |

## 7. Power, battery, health

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| P01 | INA231/226/230/219 chip detect (ID reg 0xFE=0x5449), shunt, addresses 0x40-0x4F | `lib_battery.py` #99 #101 | `pkg/battery` over `/dev/i2c-N` ioctl | TBD | |
| P02 | Percent from Li-ion curve per cell, charging, minutes left | #99 | `pkg/battery` | TBD | |
| P03 | Power-bank module, settings (cells, shunt, capacity, correction, shutdown %) | `data/battery.json` | settings | TBD | |
| P04 | Low-battery warning (20 %/10 %) and safe shutdown | #99 | `pkg/battery` + `pkg/power` | TBD | |
| P05 | CPU temperature | status | `pkg/sysinfo` | TBD | |
| P06 | Under-voltage warning pill | #13 | `pkg/sysinfo` (`hwmon` / `get_throttled`) | TBD | |
| P07 | Fan at full speed from 60 C | `install-fan.sh` #29 | `br` config.txt `dtparam=fan_temp*` | TBD | |
| P08 | Drive health (SMART), 80 % wear, 70 C | #125 | `pkg/sysinfo` via `smartctl -j` | TBD | |
| P09 | Power-save: unused services off | #133 | minimal image has none of them | TBD | |
| P10 | RTC support | #123 | `br` dtoverlay | TBD | |
| P11 | System info page (version, uptime, IP, drives, kernel) | `sysinfo` | `/api/v1/sysinfo` | TBD | |

## 8. Android app and remote control

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| A01 | App finds box: `GET http://<ip>:8080/touch-api.php?action=ping` -> `{"ok":true,"box":"backupbox"}` | `BoxFinder.kt` | compat route + `/api/v1/ping` | TBD | |
| A02 | App WebView loads `https://<ip>/touch.php` (falls back to `http://<ip>:8080/touch.php`) | `MainActivity.kt` | same paths served (alias to the UI) on 443 and 8080 | TBD | |
| A03 | Self-signed TLS, pinned by SHA-256 fingerprint by the app | `BoxTrust.kt` | per-box generated cert, stable across updates | TBD | Key never printed |
| A04 | Downloads via `file?dl=1` with Content-Disposition | `Downloader.kt` | `/api/v1/file?dl=1` (+ compat `touch-api.php?action=file`) | TBD | |
| A05 | Hotspot 10.41.0.1 | `BoxFinder.HOTSPOT` | hotspot address kept | TBD | |
| A06 | BLE GATT service 7a6b0001..: status (read/notify), command (start/stop/reboot/poweroff), wifi (read), passkey pairing | `lib_ble.py`, `BleBox.kt` | `pkg/ble` payloads + handler; BlueZ transport | TBD | |
| A07 | Bluetooth pairing code shown on screen | #75 | status `pairing` | TBD | |
| A08 | Remote start from phone/LAN | `start` action | `POST /api/v1/backup/start` | TBD | |
| A09 | Wi-Fi settings in the app view | #20 | same ui | TBD | |
| A10 | Compat shims `status`, `files`, `thumb`, `file` actions (WebView of an old app) | `touch-api.php` | only what the app itself calls is shimmed; the UI is new | TBD | |

## 9. Security

| ID | Feature | New implementation | Status |
|---|---|---|---|
| X01 | Unique hostname generated at first boot (`bbx-xxxx`) | `pkg/identity` | TBD |
| X02 | Credentials (UI/SMB password) generated at first boot, shown only on the box's screen | `pkg/identity` | TBD |
| X03 | Nothing shared baked into the image (no key, password, cert, host keys) | `br` + first-boot | TBD |
| X04 | TLS key generated on the box, mode 0600, never printed or logged | `pkg/identity` | TBD |
| X05 | SSH off by default | `br` (dropbear not enabled; flag file on /data) | TBD |
| X06 | No default password | `pkg/identity` | TBD |
| X07 | Auth on the API (cookie/bearer), localhost kiosk trusted | `pkg/api` | TBD |
| X08 | Thumbnail decoders sandboxed | `pkg/thumbs` | TBD |
| X09 | Installer no longer prints TLS key (#8) | not applicable, no installer | TBD |

## 10. System / platform

| ID | Feature | New implementation | Status |
|---|---|---|---|
| Y01 | Flash image, power on, fast boot straight into UI (about 10 s target) | `br` Buildroot external tree | TBD |
| Y02 | Read-only root, /data partition with first-boot resize | `br` genimage + `pkg/firstboot` | TBD |
| Y03 | Kiosk: cage + browser | `br` | TBD |
| Y04 | Single static daemon | `appliance/daemon` | TBD |
| Y05 | Auto-mount drives (exFAT, FAT, NTFS, ext4, HFS+) | `pkg/media` mount via syscall | TBD |
| Y06 | Drive actions: mount/unmount, use as backup drive, rename, check, repair, format | `drive_action` | TBD |
| Y07 | Safely remove / eject | `umount` | TBD |
| Y08 | Boot timing measurement | `appliance/docs` script + marker | TBD |
| Y09 | CI image build workflow | `.github/workflows/appliance.yml` | TBD |
| Y10 | NTP time sync | `br` chrony/ntpd | TBD |
| Y11 | Locale/timezone | `pkg/clock` | TBD |

## 11. Display hardware extras (OLED etc.)

| ID | Feature | Where it lives today | New implementation | Status |
|---|---|---|---|---|
| D01 | OLED/LCD HAT status display (SSD1306, SH1106, ST7735, …) | `lib_display.py`, `display.py` | goal: `pkg/oled` I2C SSD1306/SH1106 first | deferred |
| D02 | OLED/GPIO buttons menu, start backup copy-only | `displaymenu.py`, `buttons.cfg` | `pkg/gpio` (character device ioctl) | deferred |
| D03 | Buttons started backup never deletes | #21 | structural (B21) | TBD |
| D04 | OLED shows IP/hotspot/battery | `lib_cron_ip.py` | with D01 | deferred |

## 12. Notifications and integrations (not in the new-OS brief, must not be lost silently)

| ID | Feature | Where it lives today | Status |
|---|---|---|---|
| N01 | Mail after backup (SMTP, HTML) | `lib_mail.py` | deferred |
| N02 | Social/messenger: Telegram, Matrix, Bluesky, Mastodon | `lib_socialmedia_*.py` | deferred |
| N03 | Cloud backup (rclone) / rsync-server target | `lib_backup.py`, `conf_RSYNC_*` | deferred |
| N04 | VPN (OpenVPN/WireGuard) for cloud | `lib_vpn.py` | deferred |
| N05 | ProFTPD FTP server source | `lib_proftpd.py` | deferred |
| N06 | Tiny File Manager, rclone GUI, classic gallery web UI | `install-tinyfilemanager.sh`, `gallery.php` | deferred (replaced by new Files browser) |
| N07 | Git-based update | `lib_git.py` | replaced by UP1-UP4 |

## 13. Phase log

(filled in as phases complete)

## 14. Owner decisions needed

Items marked `deferred` are not started and are **not** claimed as removed. They need a decision: keep (schedule) or retire. Items that conflict with the brief are called out explicitly: B33 (move files / delete from card) conflicts with "copy-only, never delete" for BLE/OLED; the engine currently has no delete path.
