Backup Box appliance image 2026.12.2, Raspberry Pi 5

On a Mac: download the three files bbx-rpi5.zip.part00, part01 and part02 into Downloads, then in Terminal:

  cd ~/Downloads && cat bbx-rpi5.zip.part00 bbx-rpi5.zip.part01 bbx-rpi5.zip.part02 > bbx-rpi5.zip && shasum -a 256 bbx-rpi5.zip

  must print  0a3b9472b8cc614bef040a58a1df2c44727099cf3ae590932ea1b7ed60dbf41e

Flash: Raspberry Pi Imager > device Raspberry Pi 5 > OS "Use custom" > bbx-rpi5.zip > your SD card (8 GB or more).
       If Imager asks about customisation settings, choose "No". The card is erased completely.
sdcard.img inside the zip (4.3 GB): sha256 e014e210b14eee4603d0d8a60df07be33fc47f93c8b85d1bf3cf488759016cf0

Tested: the image starts in an emulator with its own kernel, shows its screen, installs an update, and goes back to the
old version by itself when an update is broken. NOT tested yet on a real Raspberry Pi: the real touch screen, Wi-Fi,
Bluetooth, NVMe, fan, battery sensor and the Pi's own A/B start ("tryboot"). Keep the card of the old box until it works.
