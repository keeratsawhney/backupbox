# Android app protocol and Bluetooth

What the Android app needs (from `android/`, read as a spec):
* find the box: `GET http://<ip>:8080/touch-api.php?action=ping` -> JSON containing `"ok"`; implemented and tested.
* WebView: `https://<ip>/touch.php` with fallback `http://<ip>:8080/touch.php`; HTTP Basic auth; implemented.
* BLE GATT service `7a6b0001-1b2c-4d3e-8f40-6c6262626f78`: status `...0002...` (read/notify JSON `{s,l,d,ip,h,t,v,m}`),
  command `...0003...` (write `{"c":"start|stop|reboot|poweroff"}`), wifi `...0004...` (`{ssid,pw,ip,lan}`),
  pairing with a 6-digit passkey.

## How it is built
`internal/ble`:
* `ble.go`: the payloads, the command handler, the passkey. Independent of the Bluetooth stack.
* `bluez.go`: `Server`, a GATT server over D-Bus for BlueZ. It
  * switches the first LE-capable adapter on (Powered, Alias "Backup Box", Pairable),
  * registers a pairing agent with capability `DisplayOnly`; BlueZ generates the passkey, the agent hands it to
    `App.ShowPairing`, the top bar shows "Bluetooth code 123 456" for a minute (on the box's own screen only),
  * registers the GATT application (service + 3 characteristics) with the same flags as the old box:
    `encrypt-authenticated-read` (+`notify`) for status, `encrypt-authenticated-write` for command,
    `encrypt-authenticated-read` for wifi, so BlueZ refuses every read and write until the phone is passkey-paired,
  * registers the LE advertisement (with the name; if the 31-byte advertising data is too small it registers again
    without the name, as the old box did),
  * sends a status notification when the state changed (every 2 s check, and 0.5 s after a command),
  * keeps trying every 10 s until `bluetoothd` and an adapter exist.
* `internal/app/ble.go` connects it to the box. `start` backs up the **one** inserted card **only if the box already knows
  it** and the last backup named an event; otherwise it answers `no_default`. It never guesses a project and the engine has
  no delete path, so Bluetooth cannot delete anything. `stop`, `reboot`, `poweroff` do what the buttons do.

Started by `bbxd` only on the box (`-real`), not in development mode.

## Dependency
This is the one third-party Go module in the daemon: `github.com/godbus/dbus/v5` v5.1.0 (BSD-2-Clause), vendored in
`daemon/vendor/` because Buildroot builds Go packages without network access. Everything else is the standard library.
A hand-written D-Bus wire protocol would have been more risk than the library.

## What is tested, and what is not
Tested (`go test ./internal/ble`, a real `dbus-daemon` on a private bus with a fake BlueZ on it):
object tree, flags, registration order, adapter setup, advertisement fallback, reads (with offset), command writes
(unknown and oversized refused), notifications only after `StartNotify` and only on change, agent behaviour
(shows the code once, refuses "just works" and passkey entry), starting later when BlueZ appears. And in
`internal/app`: the start/stop/no_default rules.

**Not tested, needs the real box:** BlueZ itself accepting this application; the Pi 5 Bluetooth radio, firmware
(`BCM4345C0.hcd` via `brcmfmac_sdio-firmware-rpi-bt`) and kernel options in `linux.fragment`; actual passkey pairing
with an Android phone; the real Android app talking to it; range and reconnect behaviour. Until that has been done on
hardware, Bluetooth must be treated as unproven.
