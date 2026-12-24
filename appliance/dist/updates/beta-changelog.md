# Backup Box OS changelog

Format: `## <version> (<date>)`, then one line per change: `- **Title**: what it does`.

## 2026.12.3 (2026-12-24)
- **Touch**: scrolling follows the finger and glides on; taps are no longer lost; buttons and keys show that they are pressed
- **Keyboard**: a line above the keys shows what you type, the letter jumps out above the finger, hold the delete key to go on
- **Customise**: box name and logo (System > Settings > Customise); the YWS logo shows while the box starts
- **No mouse arrow** on the box's screen
- **Bluetooth**: the driver of the Bluetooth chip starts, which the Android app needs
- **Backup status** as a pill on top: percent while copying, then done, failed or stopped
- **Warnings** (low power, too hot, drive almost full, clock) share one pill on top; tap it to see what to do
- **Clock**: time and time zone come from the internet within seconds of joining Wi-Fi (before, it could take an hour, and updates failed until then)
- **USB** gets full power (needs a 5 V / 5 A supply)

## 2026.12.2 (2026-12-24)
- **Updates without touching the box**: it can install a new version and restart into it when nothing runs and no card is in
- **Safe updates**: a version that does not start, hangs or cannot get online is replaced by the old one, without help
- **Beta channel**: test boxes get new versions first
- **New look**: clearer words, bigger buttons, one highlighted next step, and Home on one page without scrolling
- **Light theme**: System > Settings > Appearance
- **Less power**: the page is only drawn again when something changes, and not at all while the screen is off
- **Fan**: the same curve as the old box, full speed from 60 C
- **Clock**: set from the internet

## 2026.12.1 (2026-12-10)
- **First development build**: new appliance OS (Go daemon, read-only root, own UI). Not released; not flashed on hardware yet.
