# Roadmap: gaps versus the current Little Backup Box product

Status: **not done** unless stated.

## Needed before a first real flash
1. Run the full Buildroot build (WPE WebKit and Mesa take hours) and fix what breaks.
2. Boot on a Pi 5; confirm GPT boot with `autoboot.txt`, kernel config symbols, Waveshare overlay name, DSI port.
3. Confirm `cage`/`cog` flags (`--scale=1.5`), touch, rotation.
4. Measure boot time.
5. Hotplug of NVMe/SD/USB; confirm udev-db `ID_FS_*` keys exist without udevd tuning.
6. iwd AP mode and captive portal with a real phone.

## Parity gaps
| Area | Current product | Appliance |
|---|---|---|
| Android app, BLE pairing | yes | none; HTTPS API is the starting point |
| OLED + joystick / BLE start | yes | none (touch only) |
| Phones over MTP/PTP, gPhoto2 cameras | yes | none; USB mass-storage and cards only |
| Wi-Fi hotspot | yes | written, hardware-untested |
| Second-copy mirror drive | yes | none |
| Previews, thumbnails, EXIF, database, gallery | yes | none (file browser only) |
| Drive management: format, check, repair | yes | none; the backup drive must be prepared beforehand |
| Cloud/remote targets | yes | none |
| Languages / themes | yes | English, one theme |
| Over-the-air update | n/a | A/B layout exists, updater missing |
| Boot splash | yes | none |
| Fan / power-save control | partly | none |
| Status LED | yes | none |
| SMB share | yes | none (HTTPS upload/download in Transfer mode only) |
| RTC / time without network | n/a | none; set time via NTP |
| INA231 battery | yes | reading code and percent curve written; unverified on hardware |
