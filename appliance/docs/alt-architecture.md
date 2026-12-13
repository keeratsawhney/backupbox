# Architecture

BackupBox Appliance is a purpose-built OS image for a Raspberry Pi 5 photo
backup station. It shares no code with the Little Backup Box scripts: the old
project was only read to understand what photographers expect.

```
 power on ─ Pi firmware ─ kernel ─ systemd ─┬─ bbx-identity   (first boot only: hostname, secrets)
                                            ├─ bbx-grow-data  (first boot only: grow /data)
                                            ├─ backupboxd     (the one daemon)
                                            └─ bbx-kiosk      (cage + cog → http://127.0.0.1:8080)
```

## Decisions and why

| Topic | Choice | Reason |
|---|---|---|
| Build system | Buildroot external tree | Small, reproducible, one defconfig. Yocto is far heavier to maintain for one board; Raspberry Pi OS / Alpine are general-purpose distributions we would have to strip down and cannot make read-only cleanly. |
| Init | systemd | Needed for networkd, resolved (mDNS), seatd and clean unit ordering. A minimal init would save little boot time compared with trimming units, and would mean writing our own supervision. |
| Root filesystem | squashfs (zstd), read-only, tmpfs `/var` | Pulling the plug cannot corrupt the OS. |
| Writable data | separate ext4 `/data` | Settings, secrets, TLS key, job logs. Grown to fill the disk on first boot. |
| Updates | GPT A/B layout + `autoboot.txt` tryboot | **Layout and design only. The updater is not implemented** (see roadmap). |
| Daemon | One static Go binary, standard library only | One thing to supervise, no runtime, no dependencies to audit. |
| Copy engine | Own implementation, not rsync | We need per-file SHA-256 verification by re-reading the destination, resume from a verified prefix, never overwrite, a history log, and live progress. rsync gives none of these in the form we need. |
| Browser | WPE WebKit via `cog`, inside `cage` | Chromium and Firefox are not in mainline Buildroot; WPE is. Fully lightweight, no desktop. |
| On-screen keyboard | Own, in the web UI | No OSK ships with cage/cog. Only shown on the local kiosk. |
| Network | systemd-networkd (Ethernet), iwd (Wi-Fi), resolved mDNS | Small and well supported. |

## The daemon (`appliance/daemon`)

Packages under `internal/`:

- `devices` – hotplug via kernel uevent netlink, sysfs and udev-db probing, read-only mounting (nosuid,nodev,noexec). `Policy.Classify` ignores the OS disk, loop/zram devices and unknown filesystems; the NVMe bus or the label `BBX-BACKUP` is the backup target; everything else is a source. A `Fake` backend (a watched directory) drives development and tests.
- `registry` – card identity (below).
- `copyengine` – the copy engine.
- `jobs` – Prepare (scan and plan, copies nothing) → explicit `Start(confirm)` → run.
- `api` – HTTP + WebSocket (hand-written RFC 6455 server), embedded UI.
- `security`, `settings`, `sensors`, `power`, `wifi`, `transfer`, `files`, `system`.

### Card identity

The registry lives on the backup drive (`.backupbox/registry.json`), so recognition travels with the drive. A card is recognised by, in order: a `.backupbox-id` file on the card, then the filesystem UUID. A label alone is never an identity (many cards are called `EOS_DIGITAL`). Per card the registry remembers each copied file by relative path + size + mtime. When the same card returns with extra files, only the new ones are copied. It keeps its card folder name (`Card-001`) and its last client/event/crew.
A corrupt registry is reported as an error, never silently reset.
After a successful backup the daemon writes the ID file (remount rw then ro); if the card is write-protected it falls back to the UUID.

### Copy engine guarantees

- Writes to `name.bbx-part`, hashing the source while copying; fsync; re-reads the destination and compares SHA-256 before the final rename.
- Never overwrites. Identical content is recorded as identical; different content with the same name gets `_N`.
- Resume only from a prefix whose hash is verified; a corrupt partial restarts.
- Free-space check before starting. History is JSONL on the target.
- Layout on the target: `Client/Event/Crew/CardName`.

### Power loss

The OS is read-only, so only `/data` and the backup drive can be mid-write. Copies go to `.bbx-part` files and are renamed only after verification, so a cut leaves resumable partials, not half files with a final name. The registry is written after each file is verified.

## Security model

- First boot generates a unique hostname (`backupbox-xxxx`), admin password, hotspot SSID/passphrase and session key. Nothing shared is baked in; there is no default password; the root account is locked.
- The admin password is stored as PBKDF2 (210k iterations). The clear text lives in a 0600 file until it is acknowledged on the device screen, then it is gone.
- Two listeners: kiosk `127.0.0.1:8080` (no login, local only), LAN HTTPS `:443` (login, rate-limited, HMAC session cookie, SameSite=Strict). Writes need an `X-BBX: 1` header; WebSocket Origin is checked. Credential, hotspot-password and SSH endpoints are local-only.
- TLS: self-signed ECDSA, key mode 0600, never logged (checked in the UI test by scanning the daemon log).
- SSH is off by default (dropbear, key-only, unit not enabled).
- CSP forbids inline styles and external sources; the UI has no CDN.

## Boot time

Target: about 10 s from power to UI. **This is a budget, not a measurement.** Contributors to keep small: firmware + kernel (no initramfs, quiet), squashfs root, only five units, the daemon notifying readiness (`sd_notify`), and a single browser start. It must be measured on hardware with `systemd-analyze` and the first-frame time.

## Hotspot

If there is no Ethernet or known Wi-Fi, the daemon can start an access point through iwd plus its own catch-all DNS and a port-80 captive redirect (auto/off/on, 40 s grace). This logic is unit-tested with a fake; the iwd commands are untested on hardware.
