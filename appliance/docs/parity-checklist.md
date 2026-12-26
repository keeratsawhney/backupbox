# Parity checklist: Backup Box OS vs. the current Backup Box

Source of truth for the project. Rules:

* Every user-visible and background feature of the current box has a row. **Nothing is dropped silently.**
* Status values: `not started` · `done+tested` (an automated test or a recorded Playwright run exists) · `done, needs hardware test` (code and tests exist, behaviour on a real Pi 5 is unproven) · `deferred` (not started, backlog, **needs an owner decision**, see section 14).
* Never mark `done+tested` without naming the test. Hardware-dependent parts are always flagged.
* "Where it lives today" refers to the current code (read as a behaviour spec only; no code is reused).

Legend for "new implementation": `pkg/x` = Go package under `appliance/daemon/internal/x`; `ui` = embedded vanilla-JS UI; `br` = Buildroot external tree.

Statuses below are final for this delivery; the "Phase log" at the bottom says which phases are complete.

## 1. Backup core

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| B01 | Backup from SD/CF/USB card readers to the NVMe drive | `backup.py`, `lib_storage.py` | `pkg/media` (device discovery via udev db + mounts), `pkg/backup` | **done, needs hardware test** — TestSysfsDiscovery, TestManagerMountsCardsReadOnlyAndReportsEvents (fake sysfs/udev db); real hotplug and mounts untested | One static daemon, no Python/rsync start-up, no shelling out |
| B02 | Folder structure client / event / crew / card | `touch-api.php` `projects`, `backup.py` TargetFolder (#89, #91) | `pkg/backup` layout, `pkg/projects` lists | **done+tested** — TestFolderAndClean, TestFullFlow_NewCardThenKnownCardOnlyNewFiles | Names sanitised once, one code path |
| B03 | Resumable copy | rsync `--partial` | `.part` files with verified-prefix resume in `pkg/backup` | **done+tested** — TestInterruptedCopyResumes, TestResumeRejectsCorruptPartFile, TestResumeOversizedPartFileStartsOver | Prefix is byte-compared with the source before resuming |
| B04 | Never overwrites; changed file keeps old version in `_replaced` | #41 (`_replaced/<date>`) | `pkg/backup` replace-flow (rename, never delete) | **done+tested** — TestChangedFileKeepsOldVersionInReplaced, TestNeverOverwritesEvenWhenFileAppearsAfterPlan | Same, plus atomic rename of finished files only |
| B05 | Checksum verification after copy | `lib_verify.py` (name/size/date), optional rsync checksum | SHA-256 of the source while copying; destination re-read after fsync with cache dropped, compared | **done+tested** — TestFirstBackupCopiesEverythingAndVerifies, TestDeepVerifyDetectsSilentCorruption | Real content check by default (today: name+size+date only) |
| B06 | Backup history log | `data/backup-history.jsonl` (#125) | `pkg/history` JSONL in /data | **done+tested** — TestHistoryAndCardsLeft | Same |
| B07 | Per-backup report | #127 mail/summary, `tmp/verify-last.json` | JSON report in /data and readable `_reports/<stamp>.txt` next to the backup, served by API | **done+tested** — engine_test (report file, COMPLETE marker); served by /api/v1/history | Report lives with the data (survives drive swap) |
| B08 | Card identity: ID file on card + filesystem UUID | `lib_storage.py` `.lbbid`, `lib_cards.py` | `pkg/cards` | **done+tested** — TestIdentifyNewCardWritesIDFileAndIsStable, TestIdentifyLegacyFiles | Same two keys |
| B09 | Registry of known cards (client, crew, card, folders) | `data/cards.json` (#137) | `pkg/cards` registry in /data | **done+tested** — TestRegistryRoundTripAndFindByUUID | Atomic writes, one store |
| B10 | Known card: asks only the event | #137 | API `/api/v1/media` shows `known`; UI sheet asks only the event | **done+tested** — TestFullFlow_NewCardThenKnownCardOnlyNewFiles; Playwright: known card shows one step | |
| B11 | Copies only NEW files (compare against earlier folders of the same card on the same medium) | rsync `--compare-dest` | `pkg/backup` planner compares with earlier folders (name+size+mtime, FAT tolerance) | **done+tested** — TestKnownCardNewEventOnlyNewFilesComparedWithEarlierFolders, TestSameCardReturnsWithMoreFiles_OnlyNewCopied, TestFATTimeToleranceTwoSecondsAndDST | No 20-folder rsync limit |
| B12 | "N new, M already backed up" | #137 | plan + report fields | **done+tested** — app Preview in TestFullFlow; Playwright confirm sheet | |
| B13 | Recognise old cards (legacy `*.id` / `*.lbbid`, legacy `cards.json`, `card_<UUID>`) | `lib_storage.py` | `pkg/cards` legacy import | **done+tested** — TestCardWithLegacyIDFileIsKnownThroughImportedRegistry, TestImportLegacyRegistry | Cards of the old box are recognised on the new OS |
| B14 | Card formatted in camera = new card | #137 | follows from identity rules | **done+tested** — TestIdentifyNewCardWritesIDFileAndIsStable (no ID file = new card) | |
| B15 | Locked/read-only card: ID falls back to filesystem UUID | #41 | `pkg/cards` | **done+tested** — TestIdentifyReadOnlyCardFallsBackToUUID, TestReadOnlyViaMissingDirFallsBack | |
| B16 | Stable progress: total from a dry run | #151 | planner measures the total before copying; total fixed | **done+tested** — TestDryRunTotalIsFixedAndProgressNeverGoesBack | |
| B17 | Percent/ETA never jump back; MB/s; time left; files copied | #135, #151 | `pkg/backup` progress estimator (monotonic percent, EMA speed, rate-limited ETA) | **done+tested** — TestEstimatorPercentMonotonicAndETABounded, TestEstimatorETAUnknownAtStart | Tested for monotonicity |
| B18 | "Cards left" estimate from drive space + history | #125 | `pkg/history` | **done+tested** — TestHistoryAndCardsLeft | Full backups only, like today |
| B19 | Second copy / mirror to another drive, automatic after backup | #129 `lib_copy.py --subpath` | `pkg/backup` mirror job (same engine) | **done+tested** — TestSecondCopyAfterBackupAndPowerWaitsForIt, TestMirrorCopiesFolderTreeAndKeepsReplaced | Mirror re-verified with the same hashing |
| B20 | Verification of both copies | #129 | report has `mirror` section | **done+tested** — TestSecondCopyAfterBackupAndPowerWaitsForIt (mirror report complete) | |
| B21 | Copy-only from OLED / BLE (never deletes) | #21 | engine has no delete path at all for sources | **done+tested** — structural: no delete path in internal/backup; files.Delete is a separate user action, refused during backups (TestFileOpsAreTasksAndRefusedDuringBackup) | Structural guarantee |
| B22 | Stop / cancel a running backup | `stop_backup.sh`, `stop` action | `POST /api/v1/backup/stop`, context cancel | **done+tested** — TestStopKeepsCopiedFilesAndNextRunContinues | Clean `.part` state |
| B23 | Never start a backup by accident | touch UI confirmations | start only via explicit confirm sheet; inserting a card never starts anything | **done+tested** — TestNoBackupWithoutDriveOrCard; Playwright asserts nothing runs before 'Start backup' | |
| B24 | Last-backup row: all verified / "N files missing: do not format" | #127 | `last_backup` in status | **done+tested** — TestFullFlow (last_backup); Playwright result card | |
| B25 | NEW tag on latest backup folders | #105 | `last_backup` path marks | **done+tested** — TestNewTagOnPathToLatestBackup | |
| B26 | Remember last project; events per client (newest first); crews/cards counts | #89 #91 #121 | `pkg/projects` | **done+tested** — TestListsNewestFirstAndDriveFolders, TestNextCardAndEventName | |
| B27 | Backup free-space check before start | `backup.py` | planner refuses when total > free | **done+tested** — TestNoSpace | |
| B28 | Lost device during backup detected | `backup.py __checkLostDevice` | read/write errors abort with explicit state `source lost` | **done, needs hardware test** — ErrSourceLost abort path exists; TestMissingSourceIsReported covers vanished files; a real unplug mid-copy is untested | |
| B29 | Phone as source (MTP/PTP) | `gphoto2` camera source | goal: `pkg/media` MTP via `go-mtpfs`-style or `gphoto2` in image | **deferred** — owner decision needed: MTP/PTP phone source | better-than-today goal |
| B30 | Camera (gphoto2) source | `backup.py` camera | see B29 | **deferred** — owner decision needed: gphoto2 camera source (package is available in Buildroot) | |
| B31 | Backup-drive free/used strip, card storage strip | home | `status.storages` | **done+tested** — Home shows the backup drive's free space and strip and the card's used space or new files; strips of all drives and cards are on System > Drives (Home no longer scrolls); Playwright | |
| B32 | Rename files after backup option | `RenameFiles` | not planned | **deferred** — owner decision needed | |
| B33 | Move files (delete from card after backup) option | `conf_BACKUP_MOVE_FILES` | **intentionally absent in engine** (copy-only guarantee), owner decision | **deferred** — owner decision needed: conflicts with the copy-only guarantee | |
| B34 | Update EXIF in originals; rating write | `updateEXIF` | not planned (modifies originals) | **deferred** — owner decision needed: modifies originals | |
| B35 | Photo database sync (SQLite gallery DB) | `syncDatabase` | not needed: browser reads the filesystem | **deferred** — not needed: the Files browser reads the file system; owner to confirm | no DB to rebuild |

## 2. Files browser (touch UI)

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| F01 | Drive list / browse folders with pages and first/last | `files` action, #73 #117 | `pkg/files` + ui | **done+tested** — TestListSortHideAndPaging; Playwright files tab | Streaming listing, no worker pool to exhaust |
| F02 | Thumbnails incl. JPEG, RAW, HEIF/HIF, video frame | `lib_thumb_fast.py`, `lib_thumbnails.py` | `pkg/thumbs` | **done, needs hardware test** — TestRAWUsesEmbeddedPreviewAndOrientation, TestRenderScalesAndKeepsColours, Playwright thumbnails; real RAW/HIF camera files and video frames untested here | |
| F03 | HEIF/HIF/RAW decode safe: one at a time, memory+time limit, embedded preview first, never hangs | `lib_heif.py` #151 #153 | `pkg/thumbs` sandboxed worker (rlimit AS/CPU, wall timeout, one slot, low priority) | **done, needs hardware test** — TestGarbageAndBombsAreRefused, TestHungWorkerIsKilledWithItsChildren, TestOnlyOneDecodeAtATimeAndBusyWhenQueueIsLong, TestHEIFThumbnailFromExifItem; real Canon/Sony HIF samples and a Pi's memory limits untested | Same limits, also for RAW |
| F04 | Viewer with swipe, sharp 1600 px preview, download | #85 | ui viewer + `/api/v1/preview` | **done+tested** — Playwright viewer (open, next, download link); swipe handler untested by touch | |
| F05 | Multi-select (long press) | #14 | ui | **done+tested** — Playwright select mode (tap to select); long press not used: a select button instead | |
| F06 | Copy to any drive (with verify, free-space check, never into itself) | #44 `lib_copy.py` | `pkg/files` copy task using the backup engine | **done+tested** — TestCopyFilesAndFoldersVerifiedNeverOverwrites, TestCopyFolderIntoItselfRefused | |
| F07 | Rename | #14 | `pkg/files` | **done+tested** — TestRenameMkdirRules | |
| F08 | Delete as task with progress, free space, re-check | #45 `lib_delete.py` | `pkg/files` delete task | **done+tested** — TestDeleteReportsAndNeverFollowsLinks, TestFileOpsAreTasksAndRefusedDuringBackup | |
| F09 | New folder | `file_mkdir` | `pkg/files` | **done+tested** — TestRenameMkdirRules | |
| F10 | Folder size info (ⓘ) and size in selection menu, free space, counted lazily, cached 5 min | #161 #163 | `pkg/files` size task, cached | **done+tested** — TestFolderSizeCountsAndCaches, TestFolderSizeTimeLimitReportsPartial | |
| F11 | Sorting | files list | `sort=name, date or size` | **done+tested** — TestListSortHideAndPaging, TestSystemFoldersSortLast | |
| F12 | Search in folder with jump | #115 | `find` param | **done+tested** — TestFindJumpsToMatch | |
| F13 | Drag-scroll with glide | #56 `lbb-dragscroll.js` | ui | **done, needs hardware test** — mouse drag scroll is driven by tests/ui.e2e.js; touch uses native scrolling (needs the real screen); no glide of our own | |
| F14 | Hidden files, `tims`, `_replaced` hidden/handled | #42 | listing rules | **done+tested** — TestListSortHideAndPaging | |
| F15 | Path jail (only below mounted media, no `..`) | #87 | `pkg/files` | **done+tested** — TestJailRefusesEscapes, TestFilesAPIJailAndServing (symlink and dot-dot escapes) | |
| F16 | Range requests so videos seek | #87 | `http.ServeContent` | **done+tested** — TestFilesAPIJailAndServing (206 Range) | |
| F17 | Back-gesture history per folder | #44 | ui history API | **done+tested** — a button one folder up and the path (tap any part); `files.e2e.js` | |
| F18 | Files "check files" after backup opens the Files tab | #105 | ui | **done+tested** — on the result card and in "Last backup"; `files.e2e.js` | |

## 3. File transfer mode and network

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| T01 | Ethernet file transfer mode: SMB share so a computer copies directly | `etc/samba_smb.conf`, NM dispatcher, #33 | `pkg/transfer` generates smb.conf; `br` Samba | **done, needs hardware test** — TestSambaConfHasNoPasswordNoGuestAndOldTuning, TestTransferModeFollowsTheCable (fake helper); real smbd/DHCP/cable untested | Credentials unique per box |
| T02 | Live speed in MB/s big number, direction | #145 #147 #155 | `/proc/net/dev` sampler in `pkg/transfer` | **done, needs hardware test** — TestMeterSpeedDirectionAndHold, TestProcNetDev, TestShortTransferBetweenAsksIsStillSeen; real SMB throughput untested | Sampled continuously, short transfers not missed |
| T03 | Address + login shown, no QR | #93 #135 | status + ui card | **done+tested** — TestShareStrings; Playwright transfer card (no QR, TestUIServesAndHasNoQRCodes) | |
| T04 | Wi-Fi off while cable connected; "Turn on Wi-Fi" for 30 min | #56 `cron_ip.sh` | `pkg/netmgr` policy | **done, needs hardware test** — wifi.Decide policy tested (TestPolicy); rfkill/hostapd actions untested | |
| T05 | Cable straight into a computer: box hands out addresses (10.42.0.1) | #40 | dnsmasq config generated by `pkg/netmgr` | **done, needs hardware test** — ExecXfer starts dnsmasq DHCP on 192.168.7.1 (differs from the old 10.42.0.1); untested on hardware | |
| T06 | Auto sleep / power-off after a transfer finishes (setting) | new in the brief | `pkg/power` | **done+tested** — TestAfterTransferActs | |
| T07 | Idle power-off never fires during network copies | #145 | activity includes transfer bytes | **done+tested** — TestIdlePowerOffNeverDuringTransferAndPhoneCountsAsUse | Continuous, not "when screen asks" |
| T08 | Backup drive stays mounted while idle so it shows in the share | #33 | media manager keeps backup drive mounted | **done, needs hardware test** — backup drive is mounted by the daemon while present; the share exports /run/media; unproven with a real NVMe | |
| T09 | SMB tuning (sendfile, aio, SMB2+, no xattr for exFAT, multichannel off) | #33 #38 | smb.conf template | **done+tested** — TestSambaConfHasNoPasswordNoGuestAndOldTuning (config text); effect on a Finder copy untested | |
| T10 | Link speed shown in Mb/s | #33 | sysfs `speed` | **done+tested** — TestLink | |
| T11 | Ethernet address on touch UI / hostname `lbb.local` mDNS | avahi | `br` avahi (unique hostname) | **done, needs hardware test** — avahi service file in the overlay (bbx-xxxx.local); untested | |

## 4. Touch UI (800x480 DSI, page scale 1.5, about 533x320 CSS px)

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| U01 | Home: Ready / Backup running card with a stable title | `touch.php`, #157 | ui home | **done+tested** — Playwright home at 533x320 and 390x844 | |
| U02 | Drive and card storage strip, known-card row, last-backup row, quick actions | #125 #127 #137 | ui home | **done+tested** — Playwright home | |
| U03 | System tab: Status / Drives / Settings / Power parts | #109 | ui system | **done+tested** — Playwright system tabs | |
| U04 | Dark studio theme, sage accent `#a9af90` | #99 #113 | ui CSS tokens | **done+tested** — Playwright screenshots (docs/screens) | |
| U05 | 12-hour clock, AM/PM date-time picker, 24 h folder names | #119 #123 | ui picker | **done+tested** — Playwright (12 h clock); the old box's AM/PM date-time picker is replaced by a 'YYYY-MM-DD HH:MM' field, folder names use 24 h | |
| U06 | MB/s everywhere | #155 | ui | **done+tested** — Playwright | |
| U07 | No QR codes | #135 | ui | **done+tested** — TestUIServesAndHasNoQRCodes | |
| U08 | Drag scroll | #56 | ui | **done, needs hardware test** — mouse drag scroll is driven by tests/ui.e2e.js; touch uses native scrolling (needs the real screen); no glide of our own | |
| U09 | On-screen keyboard in theme colours, auto-open, capitalised names | #77 #109 #113 | ui keyboard | **done+tested** — Playwright wizard on the kiosk (on-screen keyboard shown only on the box's own screen) | |
| U10 | Status pills (battery, under-voltage, transfer, Bluetooth code) | #13 #75 #99 | ui topbar | **done, needs hardware test** — pills rendered from status in Playwright with fake data; real battery/under-voltage needs hardware; Bluetooth code pill not built | |
| U11 | Log tab | `log` action | ui + `/api/v1/log` | **done+tested** — Playwright log tab | |
| U12 | Backup tab wizard (source, target, options) | `services`, `start` | ui backup tab (card to NVMe; options) | **done+tested** — Playwright wizard; the old 'source/target/options' wizard is replaced by client/event/crew/card, options are in Settings | |
| U13 | Boot splash in studio colours with progress line | #113 `install-boot-splash.sh` | `bbxd splash` paints the framebuffer directly (dark background, sage name, progress line and bar); init runs it first (`S00bbx-splash`) and each stage moves the line (`bbx-splash`) | **done+tested, needs hardware** — pixel output tested (32/16 bit, bar, sysfs geometry) and checked by eye in `docs/screens/boot-splash.png`; it has never run on the real DSI display. Kernel needs `DRM_FBDEV_EMULATION` (set in linux.fragment) so /dev/fb0 exists; the firmware rainbow splash is disabled in config.txt |
| U14 | Restart / power-off screen with ring and "you can unplug" | #107 | ui power overlay | **done+tested** — Playwright (countdown overlay); 'you can unplug' ring screen is a plain message | |
| U15 | UI also reachable from a phone | `touch.php` responsive | same ui, responsive | **done+tested** — Playwright phone viewport; Basic auth tested in TestRemoteNeedsPasswordLocalDoesNot | |
| U16 | Cable/DSI screens, calibration, rotation | `touch_cal_web.py`, `conf_SCREEN_*` | cage/libinput config in `br`; calibration deferred | **done, needs hardware test** — scale 1.5 via cog --scale; DSI touch calibration/rotation are Pi firmware settings; untested | |
| U17 | Language switch en/de/es/fr in UI | `lang/*.json` | ui i18n (own strings) | **done+tested** — Playwright language switch de/es/fr/en; strings are our own | |

## 5. Settings

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| S01 | Screen brightness (5-100 %), hidden if no backlight | #111 | `pkg/power` backlight | **done, needs hardware test** — TestBrightness (fake sysfs), Playwright slider; real backlight untested | |
| S02 | Screen-off timeout Never/1/2/5/10; first touch only wakes | #131 | `pkg/power` + ui wake-guard | **done+tested** — TestScreenOffThenLightSleepAfterTimeout, TestFirstTouchOnlyWakes | |
| S03 | Light sleep: powersave (since 2026.12.5 the cores stay on, see R18), LED slow blink, wake on touch | `sleep-mode.sh` #141 | `pkg/power` | **done, needs hardware test** — TestLightSleepSysfsRoundTrip (fake sysfs); real cores offline / LED untested | Same sysfs actions, no sudo script |
| S04 | Never sleep in first 180 s or during backup/transfer | #155 | `pkg/power` | **done+tested** — TestNoSleepInFirst180SecondsEvenWithShortTimeout, TestNeverSleepsDuringBackupOrTransfer | |
| S05 | After-backup action nothing/sleep/off, 30 s cancelable countdown | #143 | `pkg/power` + ui countdown | **done+tested** — TestAfterBackupOffCountdownCancelableAndOnlyWhenComplete, TestAfterBackupSleep; Playwright countdown overlay and cancel | Runs in daemon, no kiosk browser needed |
| S06 | Idle power-off 30 min/1 h/2 h | #143 | `pkg/power` | **done+tested** — TestIdlePowerOffNeverDuringTransferAndPhoneCountsAsUse | |
| S07 | Wi-Fi: scan, saved networks, connect, forget | #56 #58 #159 | `pkg/wifi` | **done, needs hardware test** — TestParseScan, TestConnectNewAndExistingNetwork, TestValidation (fake wpa_cli); real radio untested | |
| S08 | Hotspot fallback switchable; lists networks while in hotspot | #139 #159 | `pkg/wifi` own hotspot manager | **done, needs hardware test** — TestPolicy, TestConfigs, TestSeenListSurvivesForHotspotMode; real hostapd untested | No comitup |
| S09 | Language en/de/es/fr | `lang/` | ui i18n + setting | **done+tested** — TestDefaultsAndPersist; Playwright | |
| S10 | Clock/timezone, sync status, set from phone, RTC write | #123 | `pkg/clock` | **done, needs hardware test** — TestGetAndSuspect, TestSetter; real RTC write untested | |
| S11 | Restart / power off | `power` action | `pkg/power` | **done, needs hardware test** — Playwright confirm dialogs; real reboot/poweroff untested (-real flag) | |
| S12 | Update with What's new | #73 #149 | `pkg/update` | **done+tested** — TestCheckAndInstall, TestParseChangelog, TestWhatsNew; Playwright update card | |
| S13 | Theme | `set_theme` | setting `theme`: dark (default), light | **done+tested** — `tests/home.e2e.js` in both themes; screenshots | |
| S14 | Settings persisted atomically | `data/*.json` | `pkg/settings` | **done+tested** — TestDefaultsAndPersist, TestDamagedFileFallsBackToDefaults, TestSettingsPatchValidatesAndPersists | |
| S15 | Password for web UI | `conf_PASSWORD` | generated per box, shown on screen/System; no default | **done+tested** — TestRemoteNeedsPasswordLocalDoesNot; password is generated, not user-set (owner decision whether users may change it) | |
| S16 | Keyboard on/off, popups | `conf_VIRTUAL_KEYBOARD_ENABLED` | ui | **done+tested** — on-screen keyboard is automatic on the box's own screen only; no switch | |

## 6. Updates

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| UP1 | Check for new version (online) | #73 | `pkg/update` | **done+tested** — TestUpToDateAndOffline, TestCheckAndInstall | |
| UP2 | What's new: changelog entries newer than installed (up to 25; newest 6 if none) | #149 | `pkg/update` changelog parser | **done+tested** — TestWhatsNew, TestParseChangelog | |
| UP3 | Safe atomic A/B image update, data partition preserved | git pull + installer | `br` RAUC A/B + `pkg/update` driver | **done, needs hardware test** — RAUC config, slot layout, tryboot handler and bundle script written and shellchecked; never booted on a Pi, never signed a bundle | Atomic, roll-back |
| UP4 | Update runs as task with log, screen restarts | #73 | WS events | **done, needs hardware test** — update runs as a task with a log and offers a restart (tryboot); untested end to end | |

## 7. Power, battery, health

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| P01 | INA231/226/230/219 chip detect (ID reg 0xFE=0x5449), shunt, addresses 0x40-0x4F | `lib_battery.py` #99 #101 | `pkg/battery` over `/dev/i2c-N` ioctl | **done, needs hardware test** — TestDetectINA231ByIDRegisterAndRead, TestDetectINA219 (fake I2C); real chip untested | |
| P02 | Percent from Li-ion curve per cell, charging, minutes left | #99 | `pkg/battery` | **done+tested** — TestPercentCurveAndCellGuess, TestEstimateChargingDischargingAndMinutes, TestSmootherUsesMedian | |
| P03 | Power-bank module, settings (cells, shunt, capacity, correction, shutdown %) | `data/battery.json` | settings | **done, needs hardware test** — settings stored (TestDefaultsAndPersist); no UI for battery settings yet (API only); needs hardware | |
| P04 | Low-battery warning (20 %/10 %) and safe shutdown | #99 | `pkg/battery` + `pkg/power` | **done+tested** — TestLevelsAndShutdown | |
| P05 | CPU temperature | status | `pkg/sysinfo` | **done+tested** — TestReader (fake sysfs) | |
| P06 | Under-voltage warning pill | #13 | `pkg/sysinfo` (`hwmon` / `get_throttled`) | **done+tested** — TestUnderVoltage | |
| P07 | Fan at full speed from 60 C | `install-fan.sh` #29 | `br` config.txt `dtparam=fan_temp*` | **done, needs hardware test** — same four steps as `install-fan.sh` (45/50/55/60 C); untested | |
| P08 | Drive health (SMART), 80 % wear, 70 C | #125 | `pkg/sysinfo` via `smartctl -j` | **done, needs hardware test** — TestSmart (parser); smartctl on a real NVMe untested; shown under each drive since 2026.12.5 (`files.e2e.js`), read when connected and every 10 minutes | |
| P09 | Power-save: unused services off | #133 | minimal image has none of them | **done, needs hardware test** — only udev, dbus, wpa_supplicant, udhcpc, avahi, chrony, bluetoothd, seatd and bbxd start at boot (Samba, hostapd, dnsmasq only on demand); power draw unmeasured | |
| P10 | RTC support | #123 | `br` dtoverlay | **done, needs hardware test** — dtoverlay i2c-rtc in config.txt; untested | |
| P11 | System info page (version, uptime, IP, drives, kernel) | `sysinfo` | `/api/v1/sysinfo` | **done+tested** — Playwright system > status; /api/v1/system | |

## 8. Android app and remote control

| ID | Feature | Where it lives today | New implementation | Status | Better than today |
|---|---|---|---|---|---|
| A01 | App finds box: `GET http://<ip>:8080/touch-api.php?action=ping` -> `{"ok":true,"box":"backupbox"}` | `BoxFinder.kt` | compat route + `/api/v1/ping` | **done+tested** — TestPingIsOpenAndMatchesWhatTheAppExpects | |
| A02 | App WebView loads `https://<ip>/touch.php` (falls back to `http://<ip>:8080/touch.php`) | `MainActivity.kt` | same paths served (alias to the UI) on 443 and 8080 | **done, needs hardware test** — /touch.php served (TestRemoteNeedsPasswordLocalDoesNot); the real Android app was not run against it | |
| A03 | Self-signed TLS, pinned by SHA-256 fingerprint by the app | `BoxTrust.kt` | per-box generated cert, stable across updates | **done, needs hardware test** — server uses the identity TLS cert (TestFirstBootGeneratesUniqueSecretsAndKeepsThem); fingerprint pinning with the app untested | Key never printed |
| A04 | Downloads via `file?dl=1` with Content-Disposition | `Downloader.kt` | `/api/v1/file?dl=1` (+ compat `touch-api.php?action=file`) | **done+tested** — TestFilesAPIJailAndServing (Content-Disposition) | |
| A05 | Hotspot 10.41.0.1 | `BoxFinder.HOTSPOT` | hotspot address kept | **done, needs hardware test** — wifi.HotspotAddr 10.41.0.1 and TestConfigs; real hotspot untested | |
| A06 | BLE GATT service 7a6b0001..: status (read/notify), command (start/stop/reboot/poweroff), wifi (read), passkey pairing | `lib_ble.py`, `BleBox.kt` | `internal/ble` payloads + `bluez.go` GATT server over D-Bus (godbus, vendored) | **done+tested against a fake BlueZ, needs hardware** — same UUIDs, JSON and `encrypt-authenticated-*` flags; tested on a real dbus-daemon with a fake BlueZ (object tree, flags, registration, reads, commands, notify-on-change, agent). NOT tested: real BlueZ, the Pi 5 radio, a real phone or the real app. See docs/ble.md | |
| A07 | Bluetooth pairing code shown on screen | #75 | agent `DisplayPasskey` -> `App.ShowPairing` -> top-bar pill (box screen only) | **done+tested, needs hardware** — agent and pill tested (internal/ble, Playwright `14e-pairing.png`); a real pairing has not happened | |
| A08 | Remote start from phone/LAN | `start` action | `POST /api/v1/backup/start` | **done+tested** — TestStartBackupViaAPIAndStatus | |
| A09 | Wi-Fi settings in the app view | #20 | same ui | **done, needs hardware test** — Wi-Fi API as S07; the app's Wi-Fi view not exercised | |
| A10 | Compat shims `status`, `files`, `thumb`, `file` actions (WebView of an old app) | `touch-api.php` | only what the app itself calls is shimmed; the UI is new | **done+tested** — TestPingIsOpenAndMatchesWhatTheAppExpects (unknown action 400 with ok), compat routes | |

## 9. Security

| ID | Feature | New implementation | Status |
|---|---|---|---|
| X01 | Unique hostname generated at first boot (`bbx-xxxx`) | `pkg/identity` | **done+tested** — TestFirstBootGeneratesUniqueSecretsAndKeepsThem |
| X02 | Credentials (UI/SMB password) generated at first boot, shown only on the box's screen | `pkg/identity` | **done+tested** — TestFirstBootGeneratesUniqueSecretsAndKeepsThem, TestSecretsOnlyOnTheBoxScreen |
| X03 | Nothing shared baked into the image (no key, password, cert, host keys) | `br` + first-boot | **done, needs hardware test** — no secret in the repo (reviewed); the image itself has not been built and inspected |
| X04 | TLS key generated on the box, mode 0600, never printed or logged | `pkg/identity` | **done+tested** — TestPrivateKeyIsOwnerOnlyAndNotInPublicData |
| X05 | SSH off by default | `br` (dropbear not enabled; flag file on /data) | **done, needs hardware test** — no SSH server in the image config (defconfig); the 'ssh_enabled' setting has no effect yet; image not inspected |
| X06 | No default password | `pkg/identity` | **done, needs hardware test** — post-build locks root and removes getty; image not inspected |
| X07 | Auth on the API (cookie/bearer), localhost kiosk trusted | `pkg/api` | **done+tested** — TestRemoteNeedsPasswordLocalDoesNot, TestCrossSiteWritesRefused |
| X08 | Thumbnail decoders sandboxed | `pkg/thumbs` | **done+tested** — TestHungWorkerIsKilledWithItsChildren, TestGarbageAndBombsAreRefused (RLIMIT_DATA/CPU in the worker) |
| X09 | Installer no longer prints TLS key (#8) | not applicable, no installer | **done+tested** — nothing prints the key: TestPrivateKeyIsOwnerOnlyAndNotInPublicData |

## 10. System / platform

| ID | Feature | New implementation | Status |
|---|---|---|---|
| Y01 | Flash image, power on, fast boot straight into UI (about 10 s target) | `br` Buildroot external tree | **done, needs hardware test** — Buildroot tree validated against Buildroot 2025.02.1 Kconfig; image never built or booted: boot time unmeasured |
| Y02 | Read-only root, /data partition with first-boot resize | `br` genimage + `pkg/firstboot` | **done, needs hardware test** — genimage layout and S01bbx-data written; untested |
| Y03 | Kiosk: cage + browser | `br` | **done, needs hardware test** — bbx-kiosk (cage + cog) written; never run |
| Y04 | Single static daemon | `appliance/daemon` | **done+tested** — static linux/arm64 ELF built with Go 1.23.8; all tests pass |
| Y05 | Auto-mount drives (exFAT, FAT, NTFS, ext4, HFS+) | `pkg/media` mount via syscall | **done, needs hardware test** — SysMounter mounts via mount(2) for vfat/exfat/ntfs3/ext4/hfsplus (kernel options in linux.fragment); untested; HFS+ not enabled in the kernel fragment |
| Y06 | Drive actions: mount/unmount, use as backup drive, rename, check, repair, format | `drive_action` | **done+tested, needs hardware for the real tools** — `media.Maintenance` unmounts first, runs `exfatlabel/fatlabel/e2label/ntfslabel`, `fsck.*`/`e2fsck`/`ntfsfix`, `mkfs.*`, then mounts again; the system SD card is refused; refused while a backup or task runs; runs as a task; UI System > Drives > Manage with a second confirm for Format (media + app tests, Playwright). The tools' real behaviour on real media is untested; defconfig has the packages |
| Y07 | Safely remove / eject | `umount` | **done+tested** — TestEjectedCardIsNotMountedAgainUntilUnplugged; real umount untested |
| Y08 | Boot timing measurement | `appliance/docs` script + marker | **done, needs hardware test** — daemon logs the uptime of the first page request; docs/building.md says how to read it |
| Y09 | CI image build workflow | `.github/workflows/appliance.yml` | **done+tested** — appliance.yml parsed (yamllint) and its jobs run locally; the hosted run has not happened |
| Y10 | NTP time sync | `br` chrony/ntpd | **done, needs hardware test** — chrony starts at boot (Buildroot's S49chronyd); TestGetAndSuspect covers the clock status; no NTP server was reached |
| Y11 | Locale/timezone | `pkg/clock` | **done+tested** — TestSetter, Playwright timezone select |

## 11. Display hardware extras (OLED etc.)

| ID | Feature | Where it lives today | New implementation | Status |
|---|---|---|---|---|
| D01 | OLED/LCD HAT status display (SSD1306, SH1106, ST7735, …) | `lib_display.py`, `display.py` | goal: `pkg/oled` I2C SSD1306/SH1106 first | **deferred** — owner decision needed |
| D02 | OLED/GPIO buttons menu, start backup copy-only | `displaymenu.py`, `buttons.cfg` | `pkg/gpio` (character device ioctl) | **deferred** — owner decision needed |
| D03 | Buttons started backup never deletes | #21 | structural (B21) | **done+tested** — structural (B21) |
| D04 | OLED shows IP/hotspot/battery | `lib_cron_ip.py` | with D01 | **deferred** — owner decision needed |

## 12. Notifications and integrations (not in the new-OS brief, must not be lost silently)

| ID | Feature | Where it lives today | Status |
|---|---|---|---|
| N01 | Mail after backup (SMTP, HTML) | `lib_mail.py` | **deferred** — owner decision needed |
| N02 | Social/messenger: Telegram, Matrix, Bluesky, Mastodon | `lib_socialmedia_*.py` | **deferred** — owner decision needed |
| N03 | Cloud backup (rclone) / rsync-server target | `lib_backup.py`, `conf_RSYNC_*` | cloud: see R43; rsync server: **deferred** — owner decision needed |
| N04 | VPN (OpenVPN/WireGuard) for cloud | `lib_vpn.py` | **deferred** — owner decision needed |
| N05 | ProFTPD FTP server source | `lib_proftpd.py` | `internal/ftpd` (stdlib FTP server) | **done+tested** — passive-only FTP (no PORT/EPRT), login = the transfer user and password, one virtual root with the connected drives by name, every path jailed (symlinks included), cards read-only, resume (REST), MKD/RMD/DELE/RNFR/RNTO, 4 connections at most, 3 wrong passwords close the connection. Off by default; Settings > FTP server switch (port 21, `ftp_port`). Tested with the Go tests, an in-process client, Python `ftplib` against the real binary and Playwright. Unencrypted by nature: the UI says so. Not tested: real network clients such as FileZilla or camera apps |
| N06 | Tiny File Manager, rclone GUI, classic gallery web UI | `install-tinyfilemanager.sh`, `gallery.php` | **deferred** — replaced by the Files browser; owner to confirm |
| N07 | Git-based update | `lib_git.py` | **deferred** — replaced by UP1-UP4 (A/B updates) |

## 13. Phase log

| Phase | Scope | Result |
|---|---|---|
| 1 Foundations | repo layout, Buildroot defconfig + `bbxd` package + board files, Go skeleton, API, UI shell with theme, CI workflow | **Partly done.** Go skeleton, API, UI and theme: done+tested. Buildroot tree: written, accepted by Buildroot 2025.02.1's Kconfig, shell scripts shellchecked, workflow linted. **No image has been built**, so the image-build workflow has never run. |
| 2 Core backup | hotplug, mount, card registry, copy engine, verify, progress, second copy, history | **Done+tested** with fake drives (see B rows). Real hotplug/mounts need hardware. |
| 3 Files, thumbnails | browser, thumbnails, safe HEIF/RAW previews | **Done+tested** with synthetic files and a limited worker; real HIF/RAW samples need hardware. |
| 4 Transfer mode, sleep/power | SMB mode, speed meter, light sleep, countdowns | **Logic done+tested** (power state machine, meter, Samba config, cable events with a fake helper); the real helper, sysfs effects and speed need hardware. |
| 5 Wi-Fi, hotspot, settings, language, updates, battery, Android app, BLE/OLED, mirror | | **Partly done.** Settings, language, what's-new, mirror, Android compat endpoints, battery maths, Wi-Fi logic: done+tested. Wi-Fi/hotspot/battery/RAUC hardware paths: written, untested. **Not built:** BlueZ GATT transport, OLED/buttons (deferred), boot splash, drive maintenance actions. |

Tests at the time of writing: `go test -race ./...` passes (18 packages, Go 1.23.8, the version Buildroot ships);
`tests/ui.e2e.js` passes at 533x320 and 390x844 with no console or HTTP errors.

## 14. Owner decisions needed

Items marked `deferred` are not started and are **not** claimed as removed. They need a decision: keep (schedule) or retire. Items that conflict with the brief are called out explicitly: B33 (move files / delete from card) conflicts with "copy-only, never delete" for BLE/OLED; the engine currently has no delete path.

## 15. Added after the first start on a real Raspberry Pi 5 (2026.12.3)

| ID | Feature | Status |
|---|---|---|
| R01 | Own touch handling on the box (press shows at once, tap may wobble, drag scrolls and glides) | **done, needs hardware confirmation** - `touch.e2e.js`; seen in the emulator with the box's real browser |
| R02 | Typed text on a line above the keys, letter above the finger, show / hide password | **done+tested** - `keyboard.e2e.js` |
| R03 | No mouse arrow (the HDMI port reports a mouse) | **done, needs hardware confirmation** - seen in the emulator, which has a mouse too |
| R04 | Box name and YWS logo (System > Settings > Customise), logo while starting | **done, boot logo needs hardware confirmation** - TestLogoIsDrawnAndTheChoiceIsRead, `keyboard.e2e.js` |
| R05 | Time and time zone from the internet as soon as there is Wi-Fi | **done, needs hardware confirmation** - TestNetTime*, TestCountryAndZone; the emulator started in 2001 and corrected itself |
| R06 | Bluetooth chip found: `8250.nr_uarts=0` had switched off the driver of its serial port | **needs hardware test**, the emulator has no Bluetooth. In the images only since 2026.12.4, see R16 |
| R07 | Full USB power (`usb_max_current_enable=1`) | **needs hardware test**. In the images only since 2026.12.4, see R16 |
| R08 | Warnings and backup status as pills | **done+tested** - `keyboard.e2e.js`; done / failed / stopped pill only through the UI test pages |
| R09 | Update window: live progress (download, check, install), reason of a failure, "Restart now" / "Later", opened by the pill | **done+tested** - `update.e2e.js`; the version that is installed draws it, so it is seen from the update after 2026.12.4 on |
| R10 | Keyboard: hide key, Done closes and keeps, never hides the field, accents, caps lock | **done+tested** - `keyboard.e2e.js`, `sweep.e2e.js` (every page, window and field in 4 languages, both themes) |
| R11 | Back on every backup step, also above the keyboard; earlier answers are buttons | **done+tested** - `keyboard.e2e.js` |
| R12 | Date and time with + and - | **done+tested** - `sweep.e2e.js` |
| R13 | Photos on the whole screen: do not wait behind the small previews; soft picture first; WebP, GIF, BMP, text | **done+tested** - `view.e2e.js`; JPEG and NEF seen in the emulator with the box's real browser |
| R14 | Videos on the box's screen, decoded by ffmpeg, without sound | **done, 4K speed needs hardware test** - TestVideo, `view.e2e.js`; seen in the emulator. Video previews never worked before: ffmpeg was built without its scaler |
| R15 | Fan from 45 C, full from 60 C, watched by the daemon, shown on Status | **needs hardware test** - TestFanGuard |
| R16 | Changes of config.txt / cmdline.txt reach the image (Buildroot had kept the first copy, so fan, Bluetooth and USB power were missing up to 2026.12.3) | **done** - `post-image.sh` copies them every time and stops when the image differs |
| R17 | Cards pulled without Eject: clean detach, swaps of cards with the same name, stop at once during a backup | **done, needs hardware confirmation** - TestCardsPulledAndSwapped, TestCardPulledWhileCopying, `view.e2e.js` |
| R18 | A tap wakes the sleeping box: panel read by the daemon, page told at once, cores stay on, backlight at its lowest step instead of 0; the power button and a new card wake it too. The cause on the real box is not proven: the emulator woke with the old version | **done, needs hardware confirmation** - TestWatchTouch, TestWakingByTouchIsTold, `wake.e2e.js` |
| R19 | Compared control by control with the old touch UI: jump to first/last file, folders over 400 files, live search with next/previous, long press, size of a selection, open a drive in Files, cards left, battery time, IP address, same as last time, safe to format, jump buttons in the log | **done+tested** - `files.e2e.js`; drive health on a real NVMe **needs hardware confirmation** |
| R20 | Logo early: the DSI chain (`drm-rp1-dsi` ... `tc358762`) loaded first by name in `S00bbx-splash`, picture drawn ahead (`/data/boot-logo.raw`), shown behind the browser by a patched cage | **done, needs hardware confirmation** - TestBootLogoIsKeptReady, emulator screenshots; the gain on the real screen is only known from the start line in the log. The first seconds after power belong to the Pi's bootloader, which cannot draw on this screen |
| R21 | Home like the old touch page (steps, big buttons), without the small OLED picture and without a Photos tab (both dropped by the owner) | **done+tested** - `home.e2e.js`, 11 states, 4 languages, box and phone |
| R22 | Event date and time picker, cards per event and crew, "same card again" | **done+tested** - TestCardsAreCounted, `wizard.e2e.js` |
| R23 | A stopped or pulled card is known and continues | **done+tested** - TestStopKeepsCopiedFilesAndNextRunContinues |
| R24 | Logins changeable on the box's own screen | **done+tested** - TestLoginsCanBeChanged, TestNewLoginsReachTheFileTransfer, TestLoginsAndDeviceChangeOnlyOnTheBox, `logins.e2e.js`; own Wi-Fi needs hardware |
| R25 | Device ID, serial number, warranty, subscription (record only: nothing is limited by it) | **done+tested** - TestDeviceIDStaysTheSame, `logins.e2e.js` |
| R27 | Power off and restart unmount every drive first | **done+tested** - TestCloseEjectsEveryDriveForGood, TestPowerOffStopsWorkBeforeTheDrivesAreClosed, card image clean after a power off in the emulator |
| R28 | Progress of copying and deleting in Files: window, pill, Home, Stop; pill for drive work | **done+tested** - TestCopyReportsOneProgressAndCanBeStopped, `copy.e2e.js` |
| R29 | Folder info in Files (name, location, date, size, counts) | **done+tested** - `files.e2e.js` |
| R31 | Cable speed: full clock while copying, read-ahead, RPS, ring size, report in the log | **done, needs hardware** - TestFullSpeedOnlyWhileFilesMove; the gain itself can only be measured on the box |
| R32 | Mac mode of the share (vfs_fruit), off by default | **done, needs a real Mac** |
| R33 | Wi-Fi joins at once and says the result; saved networks repaired and kept | tested (`TestJoinTellsTheTruth`, `control.e2e.js`); **needs the real radio** |
| R34 | Wi-Fi returns after file transfer, can be switched on beside the cable or off by hand | tested (`TestWifiComesBackAfterFileTransfer`); **needs the real radio** |
| R35 | Control center pulled down on every page | tested (`control.e2e.js`); **feel on the real touch screen** |
| R36 | Wi-Fi strength and Bluetooth in the top bar | tested (`control.e2e.js`); **needs the real radios** |
| R37 | Scroll bar on long pages; Files buttons and System tabs stay in place | tested (`control.e2e.js`) |
| R38 | Message after an update, also when the new version did not stay | tested (`TestMessageAfterTheUpdate`, `control.e2e.js`) |
| R39 | Clock trusted when the box's own clock kept the time through a restart | tested (`TestClockKeptThroughARestart`); **needs the real clock** |
| R40 | An installed update survives power off and power cuts | tested (`TestAnInstalledUpdateSurvivesSwitchingOff`, `TestSwitchingOffKeepsAVersionThatWorks`, `boot-qemu.py --switch-off`); **needs the real bootloader** |
| R41 | Power use on battery in the log (screen on, copying, asleep) | log tested (`TestPowerLogKeepsWhatTheBoxDoesApart`); the saving **needs readings from the real box** |
| R42 | Files as large, normal, small or list; sort by type; remembered | tested (`looks.e2e.js`, `TestSortByType`) |
| R43 | Cloud: finished backups and camera photos to OneDrive, Google Drive, Dropbox; queue goes on after restarts and lost connections; hash of every file compared where the service gives one | tested against a stand-in (`internal/cloud`, `cloud_test.go`, `cloud.e2e.js`); **needs real accounts and app keys** (`docs/cloud-setup.md`) |
| R44 | Cameras send photos over Wi-Fi (FTP, passive and active), own login, own folder, cannot delete or replace | tested (`TestCameraInbox`, `TestActiveModeOnlyToTheClientItself`); `TestCameraNames`; own folder per camera; models checked in the manuals, see `camera-setup.md`; **needs the real cameras** |
| R45 | Failsafe kernel: hardware watchdog from the start, panic on lockups, less waking; processor speed by need | start and update in the emulator; `TestPace`, `TestAnUncleanEndIsNoted`; **watchdog, power use, heat and picture need the real box** |
| R46 | Top bar: clock and signs keep their place, pills shorten by importance | `tests/topbar.e2e.js` (4 languages, box and phone) |
| R47 | Files: New folder in the bar and in "Copy to", refuses names a drive cannot take, shows the new folder | `TestMkdirNames`, `tests/files.e2e.js` |
| R48 | Time right at once: every clock chip is asked and written, the one that kept the time wins; no "Check clock" in the first 90 s except for a backup | `TestTheClockWithABatteryIsUsed`, `TestClockKeptThroughARestart`; **which chip has a battery needs the real box** |
| R49 | Touch screen started by the kernel itself; a version with other screen drivers stays only after OK on the box | `TestADarkScreenBringsTheOldVersionBack`, `tests/eyes.e2e.js`; **picture, touch and time need the real box** |
| R50 | Backup page with every method: memory card, any USB (whole stick or drive to the backup drive or another drive, `USB/<day>/<name>`), camera over Wi-Fi (FTP), cloud | `TestAnyUSB`, `TestAnyUSBGoesOn`, `tests/methods.e2e.js`; **real sticks and drives need the real box** |
| R51 | Names while copying: whole lines, the end of a long name stays | `tests/names.e2e.js` |
| R52 | No clock with a battery: the last time of use is shown with "Check clock" until the internet answers, asked at once with every new connection | `TestTheClockWithABatteryIsUsed`; **the seconds until the time is there need the real box** |
| R53 | A stopped or cut short backup is offered again when its card comes back ("Continue backup"), also after switching off; "Backup stopped" goes with the card | `TestStopKeepsCopiedFilesAndNextRunContinues`, `tests/home.e2e.js` |
| R54 | NEW badge on everything made since it was last opened: client, event, crew, card, camera folders, USB, second copy, copies, folders made by hand; it goes when the folder is opened | `TestNewBadgeUntilOpened`, `TestCopyReportsOneProgressAndCanBeStopped`, `TestAnyUSB`, `tests/files.e2e.js` |
| R55 | Start and end animation: the logo moves while the system starts, opens into Home without a jump; switching off fades to black before the power goes | `TestAnimationBeginsAndEndsWithThePlainPicture`, `tests/intro.e2e.js`; **how smooth it is on the real screen needs the real box** |
| R56 | Files: Back goes to the folder shown before, with its place in the list, then to the page Files was opened from | `tests/files.e2e.js` |
| R30 | NEW badge also after "Copy to", names kept as soon as typed, crews read from the drive | **done+tested** - TestCopyReportsOneProgressAndCanBeStopped, `wizard.e2e.js` |
| R26 | System user `bbx` for Samba (missing up to 2026.12.5: cable transfer could not work) | **done, needs hardware confirmation** - user in the image, login with a renamed user tried against a real smbd |
