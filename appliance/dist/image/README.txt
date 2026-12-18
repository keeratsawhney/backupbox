Backup Box appliance image, Raspberry Pi 5 (UNTESTED ON HARDWARE)

Reassemble:   cat bbx-rpi5.zip.part* > bbx-rpi5.zip
Check:        sha256sum bbx-rpi5.zip   -> b602b707e6b91137e94f4a5bdcf784a2e61bbe1b2b9414057ec769ee8b60b72b
Unzip:        unzip bbx-rpi5.zip       -> sdcard.img (4.3 GB)
              sha256 of sdcard.img     -> 2175b79a7e982a7fa6089d62e2565c0a049f6306a72ce1a9e40c2b08ec67a854
Flash:        Raspberry Pi Imager > Use custom, or: sudo dd if=sdcard.img of=/dev/rdiskN bs=4m
Needs a Pi 5 with up-to-date EEPROM (tryboot A/B) and an SD card of 8 GB or more.

This image built successfully but has never been booted. Expect first-boot fixes.
