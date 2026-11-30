<p align="center">
  <img src="scripts/img/brand/logo-sage.png" alt="Backup Box" height="110">
</p>

<h1 align="center">Backup Box</h1>

<p align="center">
  <b>A pocket backup station for photographers.</b><br>
  Copy memory cards to an SSD on location, without a computer.<br>
  Control it from the box's display, any browser, or the Android app.
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#original-vs-now">Original vs now</a> ·
  <a href="#the-app-view-touch-ui">App view</a> ·
  <a href="#oled-display-and-joystick">OLED</a> ·
  <a href="#android-app">Android app</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

---

Backup Box runs on a Raspberry Pi. You plug in a camera card and an SSD, and the box copies the photos and
videos, checks them, makes previews, and shows you what it has. It runs on its own in the field: it has its own
Wi-Fi hotspot, Bluetooth for the phone, a small OLED display with a joystick, and it never needs internet.

This project builds on **[Little Backup Box](https://github.com/outdoorbits/little-backup-box)** by Stefan Saam
(outdoorbits). Its proven backup engine (rsync, cameras over gPhoto2, cloud targets with rclone, databases,
EXIF, thumbnails) is still at the heart of the box. This repository adds:
- a new interface on every screen, from the 1.3" OLED to phones and desktops;
- an Android app with Bluetooth;
- copy-only safety;
- power saving;
- many fixes found on a Raspberry Pi 5.

## Highlights

- **App view (touch UI):** one interface for the box's touchscreen, phones and tablets.
  - Start a backup in two taps.
  - See the latest photos and browse every drive.
  - Manage drives: check, repair, format, thumbnails, database, EXIF.
  - Wi-Fi settings and a sage theme.
- **Full web interface:** the original pages, redesigned and tidy at every width. The gallery works like the app's.
- **OLED display with joystick:**
  - a home screen with the backup drive's fill level;
  - a graphic menu (start, choose source and target, status, network, power);
  - backup progress with a real progress bar;
  - it sleeps when idle.
- **Android app:**
  - finds the box nearby over Bluetooth and pairs it like headphones;
  - shows its state and starts or stops a backup;
  - opens the touch UI over Wi-Fi, joining the box's hotspot by itself;
  - downloads photos into the phone's gallery.
- **Copy only from the box's buttons and the app:** a button press never deletes anything on the card.
- **Field-ready networking:**
  - the box's hotspot works without forced sign-in pages;
  - the box's address opens the app if it is installed.
- **Power and heat:**
  - lighter background jobs;
  - a display that sleeps;
  - under-voltage shown at once.
- **Backups finish sooner:** the box reports done as soon as the files are copied (and checked).
  - Thumbnails and the photo database follow in the background, shown as a *Previews* pill in the app's top bar.
  - Remove the card at once. If you switch the box off before the previews are done, the next backup to that drive finishes them.
- **Faster previews:**
  - thumbnails from the camera's embedded previews, several at a time;
  - JPEGs decoded at a reduced size;
  - videos get their first frame.

## Original vs now

**Start page in a browser**

![Original and new start page on a desktop](docs/screenshots/compare-web-desktop.png)

**On a phone:** the original page and the new app view

<p align="center"><img src="docs/screenshots/compare-phone.png" alt="Original and new start page on a phone" width="600"></p>

**Gallery**

![Original and new gallery](docs/screenshots/compare-gallery.png)

**OLED display:** the same moments, drawn by the box's old and new display code

<p align="center"><img src="docs/screenshots/compare-oled.png" alt="Original and new OLED screens" width="760"></p>

## The app view (touch UI)

It is made for fingers: on the box's own touchscreen, on phones and in the Android app. Open the box's address
(`http://<box>/`) and you are there. The full web interface is one tap away.

| Home | Photos | Files | Backup |
|:---:|:---:|:---:|:---:|
| <img src="docs/screenshots/touch-phone-home.png" width="200"> | <img src="docs/screenshots/touch-phone-photos.png" width="200"> | <img src="docs/screenshots/touch-phone-files.png" width="200"> | <img src="docs/screenshots/touch-phone-backup.png" width="200"> |
| **Ready at a glance:** backup drive, source, the OLED mirrored, the latest files | **Latest files from every drive:** photos, RAW, videos, newest first, full-screen viewer with download | **Browse any drive:** long-press to select, rename or delete | **Choose source and target**, options, live progress |

| System | One drive | Wi-Fi |
|:---:|:---:|:---:|
| <img src="docs/screenshots/touch-phone-system.png" width="200"> | <img src="docs/screenshots/touch-phone-drive.png" width="200"> | <img src="docs/screenshots/touch-phone-wifi.png" width="200"> |
| **The box:** address, temperature, drives, theme, update, power | **Per drive:** use as backup drive, open, thumbnails, database, EXIF, rename, check, repair, format (asks twice) | **Networks nearby:** connect, forget saved ones; in hotspot mode the box's Wi-Fi setup |

**On the box's own 480×320 touchscreen**

| Home | Photos | System |
|:---:|:---:|:---:|
| <img src="docs/screenshots/touch-box-home.png" width="280"> | <img src="docs/screenshots/touch-box-photos.png" width="280"> | <img src="docs/screenshots/touch-box-system.png" width="280"> |

**Backups by client, event, crew and card:** *Backup* asks for the client, the event (a name and/or a date, the field starts with today's date), the crew and the card before it starts, and the files go to `<drive>/<client>/<event>/<crew>/<card>/`. Clients, events and crews are saved as names and offered again, a new one is typed with the on-screen keyboard; **a folder is only made when data is copied into it** (a name that is never used leaves no empty folder on the drive); the card is offered as *Card 1*, *Card 2* … (or a card already backed up is continued). *Without client* keeps the folders named after the card.

**Second copy:** *System › Settings › Second copy* chooses a second drive (a USB SSD or hard disk). Every backup can then be copied to it as well, with the same folders (`Client/Event/Crew/Card`), automatically or with one tap on the *Last backup* row of the home screen, and every file is checked. The card is only *safe to format* when the backup is verified; with the second copy you have two copies.

**Files tab:** browse any drive. Long-press to select folders and files, then **copy them to any folder of any drive** (for example from the SSD to an external hard disk): choose the drive and the folder (or make a new one) and the box copies and checks every file, with progress. Copy only: nothing is deleted or overwritten, an older version of a changed file goes to `_replaced`. The back gesture of the phone goes back folder by folder. A folder of thousands of files loads page by page by itself while you scroll, and two buttons jump to its first and last files.

Themes: dark, light, sepia and **sage**. Under-voltage (a weak power supply) shows as a pill in the top bar,
and a tap explains it.

## Full web interface

All the original pages: backup, gallery, files, tools, settings and system, now with a tidy layout from phone to
desktop. The source and target pickers are compact, there's a maintenance table per drive, and the gallery
works like the app's.

| Backup | Gallery | Settings |
|:---:|:---:|:---:|
| <img src="docs/screenshots/classic-home.png" width="280"> | <img src="docs/screenshots/classic-gallery.png" width="280"> | <img src="docs/screenshots/classic-settings.png" width="280"> |

## OLED display and joystick

Made for the **Waveshare 1.3" OLED HAT** (SH1106, 128×64), and it also works on other displays the box supports.

<p align="center"><img src="docs/screenshots/oled-screens.png" alt="OLED screens" width="900"></p>

- **Home screen:**
  - state, IP address and online state, temperature;
  - the backup drive with its fill and size, also while it is not mounted (read without mounting it).
- **Messages** (comitup, backup progress, power off and so on) use the same title bar.
  - QR codes for the address and the Wi-Fi stay full screen so phones can scan them.
  - The home screen comes back by itself: 8 s after a message, 60 s after a backup so you can read the result, never while a backup runs.
- **Menu** (any joystick direction opens it):
  - **Start backup:** the default backup, copy only, with a confirm screen.
  - **Backup:** choose a source, then a target.
  - **Stop backup:** only while one runs.
  - **Status:** state, drives with fill, IP, temperature, power supply.
  - **Network:** IP QR, Wi-Fi QR, reset Wi-Fi.
  - **Power:** display off, reboot, power off. Risky actions start on *Cancel*.
- **Joystick:**
  - up and down to move (hold to scroll);
  - right or press to select;
  - left to go back, hold left to close;
  - the menu closes after 15 s.
- **Display sleep** after 10 idle minutes (Settings → Display); the first press only wakes it.
- **Boot:** your logo, the IP QR code once, then the home screen.

## Android app

**Download:** [BackupBox.apk](https://github.com/keeratsawhney/backupbox/releases/download/android/BackupBox.apk)
(built by GitHub on every change, see [android/](android/)).

<p align="center"><img src="docs/screenshots/app-connect.png" alt="Backup Box app: the paired box over Bluetooth, box search" width="300"></p>

- **Pair a nearby box** through Android's own device popup, like earbuds. Type the 6-digit code shown on the OLED.
- **Status card over Bluetooth**, with no Wi-Fi needed:
  - Ready or backup running, with what the OLED shows;
  - drive fill and size;
  - **Start backup** (copy only), **Stop**, **Power off**.
- **Open box:** the touch UI over Wi-Fi.
  - The app finds the box on your current network, or joins the box's hotspot by itself (Android asks once).
  - Your phone keeps mobile data for everything else.
  - Previews and downloads always go over Wi-Fi, which is fast.
- **Wi-Fi off:** the app says so instead of "no box found" and opens Android's Wi-Fi panel (one tap; Android does not let an app switch Wi-Fi on by itself). It finds the box as soon as the phone is connected.
- **Finds boxes** on the Wi-Fi or at the hotspot address (`10.41.0.1`), or by address.
- **Security:**
  - HTTPS with the box's own certificate, trusted the first time and pinned;
  - a changed certificate is reported;
  - the box's password is remembered.
- **Downloads** go to *Pictures / Movies › Backup Box*.
- **Links:** the box's address or its QR code opens the app if it is installed, otherwise the browser.

Signing: the repository is public, so the app's signing key is **never committed**. GitHub reads it from
repository secrets (`ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`,
`ANDROID_KEY_PASSWORD`). Without them, builds are signed with a temporary debug key.

## Boot screen (box with a DSI / HDMI screen)

`install-boot-splash.sh` (run by the installer and by `install-touch-ui.sh`; it does nothing on a box without the graphical environment) makes the box start like a device:
- your **logo from the first moment** of the boot (Plymouth), without boot messages, cursor, penguin or rainbow screen;
- **straight into the kiosk:** the desktop of the Pi is never shown. The kiosk session shows the same logo, in the same place, until the browser covers it, and the browser window is dark from the start (no white flash);
- the logo is sized to the screen (55 % of its shorter side).

The first seconds after power on (the firmware and the kernel loading) can't show anything, and there can be a blink of a second or two where the boot screen hands over to the kiosk session. To go back: the `.lbb-backup` copies next to `cmdline.txt`, `config.txt` and the kiosk start script, and `sudo plymouth-set-default-theme -R pix`.

## The kiosk screen (DSI / HDMI)

On a box with a screen and the desktop's kiosk browser (`install-kiosk-tweaks.sh`, run by the installers):
- **Text and buttons as big as in the app:** the page is scaled to the screen (its shorter side is about 320 px: an 800×480 screen shows the page at 1.5×). Change it with `LBB_KIOSK_SCALE=1.8 ./install-kiosk-tweaks.sh` or the `layout.css.devPixelsPerPx` line of `/home/lbb-desktop/.mozilla/firefox-esr/kiosk.default/user.js`.
- **No mouse pointer** (a transparent pointer theme) **and no red scroll bar:** lists scroll by touch, and a screen that acts like a mouse scrolls them by dragging. Scrolling by dragging works in every page of the box's screen, also the full web interface: a small add-on of the kiosk browser (`lbb-touch-scroll`, installed through the browser policy) runs the same script as the touch UI. The scroll bar is only hidden when that is installed (run the full `./install-touch-ui.sh`, which does all of it).
- **No Pi desktop:** the automatic login uses a plain `labwc` session, which runs only the kiosk start script (the Pi desktop session adds its wallpaper and panel). The kiosk session shows the same logo from its first second.
- **The theme is kept on the box:** a theme picked on the box's own screen is saved as the configured theme (the kiosk browser forgets everything at each start); other devices keep their choice in their own browser.

## Networking in the field

- **Hotspot without a sign-in trap:** phones see "no internet" and stay connected; `http://10.41.0.1` opens the box.
- **Wi-Fi setup:** in the app (System › Wi-Fi), or comitup's page at `/comitup/`.
- **Bluetooth Low Energy** carries only state and commands; files always go over Wi-Fi.

## Copy files to a computer (Ethernet)

Plug the box into the studio network with a cable, or straight into the computer (no router needed: after 30 s
the box is `10.42.0.1` and the computer gets an address by itself):
- **The Wi-Fi switches off** while the cable is in, so everything goes over the cable. Unplug it and the Wi-Fi comes back.
- **The OLED shows *File transfer*** with the box's address, the link speed (`LAN 1G`) and the share login.
- **The Wi-Fi box** of the app view (System page) shows "Wi-Fi is off while the network cable is connected" with a *Turn on Wi-Fi* button; the radio then stays on for 30 minutes.
- **Open the network share** on the computer:
  - Windows: `\\<box address>\media`
  - Mac: `smb://<box address>/media`
- **Log in as `lbb`** with the password shown on the OLED and in the app (*System › Share login*), or the box's own password if you set one. Recent Windows versions refuse guest access, so the login is needed.
- **The backup drive is in the `nvme_target` folder** (`usb_target` for a USB drive). The box keeps it mounted while it is idle.
- **Speed:** the Raspberry Pi 5's port is gigabit, so about 110 MB/s with a gigabit switch or PC. A Cat 6 or Cat 7 cable does not raise that.
  The computer needs a cable too (a USB-C Ethernet adapter on a MacBook): over its Wi-Fi the copy is only as fast and as steady as that Wi-Fi.

## Safety

- **Every card has its own folder** on the backup drive, named by the date and time of its first backup and the card's name. Backing up the same card again (shot further, not formatted) copies only the new files into that folder.
- **Every backup is checked, file by file:** after copying, the box looks up every file of the card on the backup drive (name, size and date), independent of what the copy itself reports. The display shows *1234 files verified*, or *N of M not copied!*; the app's System page keeps the result (*Last backup check*), and the full list is in `tmp/verify-last.json`. By hand, with the card plugged in: `sudo python3 /var/www/little-backup-box/lib_verify.py`.
- **A new photo is never skipped because of its name:** a file counts as the same only if name, size and date match (uncompressed raw files all have the same size). Only trash folders (by their exact names), the box's own ID files and empty files are left out, and the check lists the empty ones.
- **Nothing on the backup drive is overwritten:** if a card has a different file with the same name (photo numbers used again), the older copy moves to `_replaced/<date>` in the card's folder.

- Backups started from the **OLED menu or the Android app's Bluetooth card always copy**: nothing is deleted from
  the card. Moving files has to be chosen on purpose: in the web interfaces' backup options, or for the default
  backup at boot in Settings (off unless you switch it on).
- Formatting a drive asks twice. Risky menu actions start on *Cancel*.
- The Wi-Fi password and the box's commands over Bluetooth need pairing with the code on the box's display.
- The installer no longer prints the box's TLS private key.

## Clock

The Pi has no clock of its own without a network: after a power loss it starts with the time it was switched off. The date of an event folder comes from it, so **System › Settings › Clock** shows whether the clock is synchronized with the internet and sets it (on the box's screen, or *Use this device's time* from a phone or the app).

A **Raspberry Pi 5** can keep the time with a **clock battery** (the RTC battery connector next to the power button). Use a **rechargeable** cell made for it (the official Raspberry Pi RTC battery, ML2032) and add `dtparam=rtc_bbat_vchg=3000000` to `/boot/firmware/config.txt` to charge it: the box then keeps the right time without a network. Do not charge a normal (non-rechargeable) CR2032.

## Battery monitor (INA231)

An **INA231** current / power module (I2C; an INA226, INA230 or INA219 works as well, the chip is recognised by itself) shows the charge of a battery pack: a pill in the top bar of the touch UI, the System tab and the title bar of the OLED. `./install-touch-ui.sh` sets it up (I2C on, a restart once); without a module nothing shows.

**Wiring** (Raspberry Pi 5 / 4, I2C bus 1):

| Module | Connects to |
|---|---|
| VS / VCC | Pi **3.3 V** (pin 1) |
| GND | Pi GND (pin 6) |
| SDA | Pi **GPIO 2 / SDA** (pin 3) |
| SCL | Pi **GPIO 3 / SCL** (pin 5) |
| IN+ / VIN+ | **battery +** |
| IN− / VIN− | the **+ input of the converter / load** that powers the Pi |
| A0, A1 | GND (address 0x40); other combinations give 0x41 … 0x4F |
| VBUS / VBS (if the board has a pin) | VIN− (the load side), unless the board already joins them |
| ALERT | not used |

The battery −, the converter − and the Pi GND must be **one common ground**. The module sits in the battery's plus line, so all the current of the Pi passes through it. An OLED on the same two pins (address 0x3C) can share the bus.

Check: `sudo i2cdetect -y 1` shows `40` (or your address), and `python3 /var/www/little-backup-box/lib_battery.py --once` prints a reading with the chip it found.

**With a power bank module** (battery pack → module → USB-C → Pi): put the INA231 in the battery's plus line, **between the battery pack and the battery input of the power bank module**, not on the USB-C cable. There it measures the voltage of the battery (the charge) and the current in both directions: out of the battery while it powers the Pi, into the battery while the module charges it.

```
battery pack (+) ──► IN+ [INA231] IN− ──► B+ of the power bank module ──► USB-C ──► Pi
battery pack (−) ─────────────────────► B− of the module ───── GND ──► GND of the INA231 and of the Pi (pin 6)
```

If the pack has a protection board (BMS), the INA231 goes between its pack output (P+) and the module. On the USB-C side the module only gives 5 V (or the PD voltage): nothing there tells the charge of the battery. The module should be able to **charge and power the Pi at the same time** (UPS function); simple power bank boards can drop out when the charger is plugged in. A Pi 5 wants a 5 A supply: if the module only offers 3 A at 5 V, the Pi limits the current of its USB ports (it says so at start); the touch UI shows the under-voltage pill if the supply sags.

**Set the shunt resistor** (`"shunt_ohm"`, below) to what is printed on the module: **R010 = 0.01 Ω, R002 = 0.002 Ω, R100 = 0.1 Ω**. The default is 0.01 Ω for an INA231 / INA226 and 0.1 Ω for an INA219. The largest current it can read is 81.92 mV / shunt for an INA231 (8.2 A at 0.01 Ω; a Pi 5 with a drive and a screen needs about 3 A from a 2S battery), 320 mV / shunt for an INA219 (3.2 A at 0.1 Ω). The voltage is limited to 28 V (INA219: 26 V).

Settings, all optional, in `/var/www/little-backup-box/data/battery.json`, for example `{"cells": 2, "capacity_mah": 6000, "shunt_ohm": 0.01}`: `cells` (1–4, default: from the voltage; a 3S and a 4S pack are not told apart around 12 V), `shunt_ohm`, `capacity_mah` (adds the time left), `invert_current` (default `true`: battery on IN+; `false` if it is on IN−), `internal_mohm`, `shutdown_percent` (switches the box off below this charge, default off).

## Power and heat


### Less power

`./install-touch-ui.sh` runs `./install-power-save.sh`: it switches off the programs of the desktop image that this box never uses (printing, modems, background updates, audio, remote desktop, ...), in the firmware the audio output and camera detection, and makes the browser of the screen quiet. Nothing is deleted: `./install-power-save.sh --undo` puts it all back. The biggest part of the power goes to the screen (use the brightness setting and *Screen off after*) and the drive, not to the image: a full and a Lite install that run the same programs use the same power.

- **The display loop no longer starts processes every couple of seconds.** It caches the Wi-Fi state and skips redrawing unchanged frames.
- **The IP job runs much lighter:** no QR code every minute, mail checks only when IP mails are set up.
- **The display sleeps** after idle minutes (configurable).
- **Browser pages poll less:** every 5 s instead of 2 s when idle, and not at all in background tabs.
- **Fewer thumbnail workers** when the power supply is weak (under-voltage) or memory is low.

## Hardware

Developed and tested on:
- Raspberry Pi 5;
- Waveshare 1.3" OLED HAT (SH1106, joystick);
- a USB SSD (exFAT) as backup drive;
- a USB-C PD power supply.

Other Little Backup Box hardware (other displays, Raspberry Pi models, touchscreens) keeps working.

## Install

1. Flash **Raspberry Pi OS (Trixie)**, Lite is fine, with Raspberry Pi Imager. Enable SSH and set a user and password.
2. Connect the Pi to the internet and log in over SSH.
3. Run:
   ```bash
   branch='main'; curl -sSL https://raw.githubusercontent.com/keeratsawhney/backupbox/${branch}/install-little-backup-box.sh | bash -s -- ${branch} 2> install-error.log
   ```
   The installer asks for the default backup (started after boot) and whether to install comitup (the box's own Wi-Fi hotspot).

### Update

Needs **Raspberry Pi OS Trixie** (Python 3.12 or newer). A box on Bookworm can't be updated: install it fresh.

Use the **Update** button (app view › System, or the full web interface), or run this on the box:
```bash
cd ~ && rm -rf backupbox && git clone --depth 1 --branch main https://github.com/keeratsawhney/backupbox.git && cd backupbox && ./install-touch-ui.sh
sudo reboot
```

### Checks

```bash
./touch-selftest.sh                          # web UI, display, drives
systemctl status lbb-ble --no-pager          # Bluetooth for the app
journalctl -u lbb-ble --no-pager | tail -30
```

## Changelog

Every change went in through a pull request with its own description. See **[CHANGELOG.md](CHANGELOG.md)**.

## Credits and license

Based on [Little Backup Box](https://github.com/outdoorbits/little-backup-box) by Stefan Saam and its
contributors; their wiki covers the backup engine, cloud services and hardware in depth. Hotspot and Wi-Fi setup
by [comitup](https://davesteele.github.io/comitup/).

Licensed under the **GNU General Public License v3.0**, see [LICENSE](LICENSE).
