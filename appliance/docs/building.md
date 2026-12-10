# Building and testing

## The daemon (any Linux, Go 1.23+)

```bash
cd appliance/daemon
go vet ./... && go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-s -w" -o bbxd-arm64 ./cmd/bbxd   # what goes into the image
```

## Run it on a laptop with fake drives

```bash
sh appliance/tests/make-fixture.sh /tmp/fx        # backup/, mirror/ and a card with 6 JPEGs (needs python3 + pillow)
go -C appliance/daemon run ./cmd/bbxd -dev /tmp/fx -data /tmp/fx/data -http 127.0.0.1:18080 -https ""
# open http://localhost:18080/ ; resize the window to 533x320 for the box's screen
```

`-dev` swaps udev and mounts for folders: `backup/` is the backup drive, `cards/*` are cards, `mirror/` is the second
drive (a `.bbx-uuid` file in each gives the stable ID). Everything else (copy, verify, thumbnails, API, UI, power
countdown) is the real code. Power off/reboot do nothing without `-real`.

## UI check (Playwright)

```bash
npm i playwright && npx playwright install chromium
BBX_OUT=shots node appliance/tests/ui.e2e.js       # 533x320 @2x and 390x844 @2x, fails on any console error or HTTP error
```
Screenshots of a recorded run are in `appliance/docs/screens/`.

## The image (needs a Linux build machine, 1-2 h the first time)

```bash
curl -fsSL https://buildroot.org/downloads/buildroot-2025.02.1.tar.xz | tar xJ
cd buildroot-2025.02.1
make O=$PWD/../out BR2_EXTERNAL=$PWD/../appliance/buildroot bbx_rpi5_defconfig
make O=$PWD/../out -j$(nproc)
# ../out/images/sdcard.img  (flash with any imager)
```
Optional, for update bundles: `BBX_RAUC_KEY`, `BBX_RAUC_CERT` (signing) and `BBX_RAUC_CA` (the certificate the box trusts)
as environment variables; `BBX_VERSION` names the build. Without them the image is made but cannot install updates.
CI does the same in `.github/workflows/appliance.yml` (job `image`, manual or on a tag `appliance-*`).

## Checks that run without hardware
* `appliance/tests/check-defconfig.sh <buildroot dir>`: every defconfig symbol is accepted by Buildroot's Kconfig.
* `shellcheck -s sh` on every script of the image; `yamllint` on the workflow (the `lint` job).

## Measuring boot time on the first real image
1. Boot, wait for the UI. 2. On the box's screen: System > Log shows
   `boot: first page requested N s after the kernel started`; that is the number to compare with the 10 s target.
3. For the kernel/user-space split use `dmesg` timestamps over a serial console (enable_uart is off by default).
