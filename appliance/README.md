# BackupBox Appliance

A purpose-built OS for a Raspberry Pi 5 photo backup station. Flash it, power
on, and it boots into a touch UI. It is independent of Little Backup Box.

**Status: development preview. It has never been booted on real hardware.**
See [docs/testing.md](docs/testing.md) and [docs/roadmap.md](docs/roadmap.md).

Layout: `daemon/` (Go, stdlib only), `buildroot-external/`, `scripts/`,
`tests/ui/`, `docs/` ([architecture](docs/architecture.md)).

## Flash the appliance

1. Run the GitHub Action **appliance-image** (Actions tab, *Run workflow*, enable `build_image`). Download the artifact: `backupbox-rpi5.img.xz` and its `.sha256`.
2. Verify: `sha256sum -c backupbox-rpi5.img.xz.sha256`
3. Flash the `.img.xz` to an SD card or NVMe with Raspberry Pi Imager ("Use custom") or `xzcat image.img.xz | sudo dd of=/dev/sdX bs=4M conv=fsync`.
4. Attach the backup NVMe drive, pre-formatted ext4 or exFAT (label it `BBX-BACKUP` if it is not on the NVMe bus). The appliance does not format drives yet.
5. Power on. First boot creates a unique hostname, secrets, and grows `/data` to fill the disk.
6. The admin password is shown **once** on the device screen. Write it down and tap acknowledge; it is not shown again. It is needed to open `https://backupbox-xxxx.local` from a phone or laptop (self-signed certificate warning).
7. SSH is off; enable it in Settings if needed.

## Develop locally

```bash
cd appliance/daemon && go test ./...
go build -o backupboxd ./cmd/backupboxd
mkdir -p /tmp/bbx-fake/sources/MyCard/DCIM && cp some.jpg /tmp/bbx-fake/sources/MyCard/DCIM/
./backupboxd serve -data /tmp/bbx -fake-root /tmp/bbx-fake -lan-addr ""
```
Open http://127.0.0.1:8080. Each folder under `sources/` in the fake root acts as an inserted card; the fake backup target is also created under the fake root. UI test (needs Playwright and the built `backupboxd`): `node appliance/tests/ui/ui-test.js`. Lint: `appliance/scripts/lint.sh`. Image config check: `appliance/scripts/build-image.sh check`.
