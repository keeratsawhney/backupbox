# Android app protocol and Bluetooth

What the Android app needs (from `android/`, read as a spec):
* find the box: `GET http://<ip>:8080/touch-api.php?action=ping` -> JSON containing `"ok"`; implemented and tested.
* WebView: `https://<ip>/touch.php` with fallback `http://<ip>:8080/touch.php`; HTTP Basic auth; implemented.
* BLE GATT service `7a6b0001-1b2c-4d3e-8f40-6c6262626f78`: status `...0002...` (read/notify JSON `{s,l,d,ip,h,t,v,m}`),
  command `...0003...` (write `{"c":"start|stop|reboot|poweroff"}`), wifi `...0004...` (`{ssid,pw,ip,lan}`),
  pairing with a 6-digit passkey.

`internal/ble` implements the payloads, the command handler, the passkey and a `Transport` interface; all tested.
**The BlueZ transport (GATT server over D-Bus) is not written**, so Bluetooth control does not work yet. BlueZ and
`bluetoothd` are in the image. See remaining-work.md.
