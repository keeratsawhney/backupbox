# What was tested, and what was not

The development sandbox cannot boot a Raspberry Pi 5. Everything below marked
"not tested" needs real hardware.

## Tested here
- `go vet`, `gofmt`, `go test ./...` and `-race`: all packages pass. Includes the copy engine (never overwrites, identical skip, resume, corrupt partial, cancel/resume, no space), the card registry (ID file and UUID lookup, persistence, corrupt file) and "same card returns with extra files so only new ones are copied".
- Static aarch64 cross-build and `go vet` for arm64. The arm64 binary was **not executed**.
- `appliance/tests/ui/ui-test.js` (Playwright) against the real daemon with a fake device directory: first-boot password shown once, all screens, backup flow with confirm, live MB/s, returning card, drag-scroll, sleep/wake, auto power-off countdown, phone-size LAN login. Viewports 533x320 @1.5 and 390x844. Checks no console errors, touch targets ≥ 44 px, no overflow, and no secrets in the daemon log. Screenshots are in `docs/screenshots`.
- Buildroot: `build-image.sh check` against the real Buildroot 2026.02.3: the defconfig resolves unchanged. Host genimage built and the real `post-image.sh` produced a GPT image (1 MiB aligned, 5 partitions, `autoboot.txt`), `.xz` and sha256.
- The grow-data commands (`sfdisk`, `resize2fs`) were verified on an image file.
- shellcheck, yamllint, actionlint on scripts and workflow.

## Not tested (needs hardware or a full build)
- The full Buildroot build and any boot of the image.
- **Boot time** (the 10 s figure is a budget only).
- DSI display and touch, backlight, cage/cog flags and `--scale`.
- Kernel config symbols and the Waveshare overlay name.
- Pi 5 bootloader with GPT and `autoboot.txt`.
- NVMe, SD, USB hotplug through netlink, real mounts, `ID_FS_*` from the udev db.
- Wi-Fi client, hotspot and captive portal (`iwctl` output and commands are assumed).
- INA231 battery module, temperature sensors.
- systemd units and the grow script on a real partition.
- Update (A/B) switching: not implemented.
- Verification of the Buildroot PGP signature (only the SHA256 matches the published value).

## The whole image in an emulator
`tests/boot-qemu.py SDCARD.IMG WORKDIR` starts the real image (its kernel, its system) on an emulated board with an
imitated Pi bootloader. `--screen 150` also starts the 800x480 screen and saves `WORKDIR/screen.png`;
`--bundle B --version V` installs an update and checks that it stays; add `--expect-rollback` for a broken bundle.
It is slow (an update takes about 25 minutes) and says nothing about the Pi's own hardware.

## Home
`tests/home.e2e.js`: every state of Home, four languages, both themes, box and phone size: nothing scrolls, nothing is
cut off, "Eject" is never the highlighted button after a failed backup, and no page of a brand-new box shows an error.
