# Backup Box OS changelog

Format: `## <version> (<date>)`, then one line per change: `- **Title**: what it does`.

## 2026.12.18 (2026-12-26)
- **Start and end**: calmer pictures, so that the screen no longer flickers: the light moves only while the box starts, the logo itself stands still when Home opens and when the box is switched off

## 2026.12.17 (2026-12-26)
- **Start and end**: no flickering box around the logo any more, and Home fades in behind the logo instead of after a black screen

## 2026.12.16 (2026-12-26)
- **Start and end**: the logo comes alive while the box starts and opens into Home; when it is switched off, everything fades into the logo and then to black
- **NEW badge**: every new folder has it until you open it: client, event, crew and card, camera photos, USB copies, the second copy and folders made by hand

## 2026.12.15 (2026-12-26)
- **Copying**: the list of files shows whole lines only, and long names keep their end with the number
- **Continue backup**: a card whose backup was stopped or cut short offers to go on when it is put in again, also after the box was switched off
- **Home**: "Backup stopped" goes away when the card is ejected or taken out
- **Switching off**: a busy drive no longer keeps the other drives from being ejected
- **Clock**: the box sets its time by itself as soon as there is a network. Without one it goes on from the last time it was used

## 2026.12.14 (2026-12-26)
- **Backup page**: all ways to back up in one place: memory card, any USB, camera over Wi-Fi (FTP) and cloud
- **Any USB**: copies a whole stick, hard drive or card to the SSD or another drive and checks every file. The same drive again copies only what is new, a copy that was cut short goes on where it was

## 2026.12.13 (2026-12-26)
- **Start**: the logo comes sooner, because the kernel starts the touch screen itself. Tap OK after this update, otherwise the previous version comes back
- **Safer updates**: a new version whose screen does not work no longer stays, also after a restart by hand
- **Clock**: the box also uses the clock of a battery board, so the time is right at once after switching on; Check clock no longer shows while the box is still asking the internet
- **Log** says what the start time counts, and which clock kept the time

## 2026.12.12 (2026-12-26)
- **Cloud**: finished backups and photos from cameras go to OneDrive, Google Drive or Dropbox by themselves when the box is online; also by hand with Copy to in Files
- **Camera**: Sony, Nikon and Canon cameras with FTP send their photos to the box over Wi-Fi, each one into its own folder if you like

## 2026.12.11 (2026-12-26)
- **Files: New folder** button, also in the window of Copy to
- **Top bar**: the clock, Wi-Fi and Bluetooth keep their place; with many messages at once the pills become shorter instead

## 2026.12.10 (2026-12-25)
- **New kernel** that saves power: idle processor cores sleep longer, and parts only developers need are gone
- **Failsafe**: a frozen or crashed system restarts by itself, also while it is starting; a new version that does not get going leads back to the one that worked
- **Processor speed**: 1.8 GHz on battery while nothing is copied, slower when the box is hot, always full speed for backups and copies
- **Log** says when the box was not switched off properly the last time, and every half hour how warm the processor and the SSD are and what keeps the processor busy

## 2026.12.9 (2026-12-25)
- **An update stays**, however the box is switched off: OK on the "Updated" message or switching off keeps the new version at once, and an installed update that was not started yet, or lost its power while starting, starts by itself the next time the box is turned on
- **Wi-Fi sign** in the top bar: its arcs fill with the signal strength, without separate bars
- **Files: View** as large pictures, normal, small or as a list with type, size and date; sort by type too. The box remembers it
- **Power use** on battery is written to the log for screen on, copying and asleep

## 2026.12.8 (2026-12-24)
- **Wi-Fi connects at once** and says how it went: connected, wrong password, no answer. A saved network no longer loses its password, and the other saved networks stay usable
- **Wi-Fi comes back** as soon as the cable is pulled out, and joins the saved network. It can also be switched on beside the cable
- **Control center**: pull down from the top on every page for Wi-Fi, brightness, dark or light, eject, sleep, restart and power off
- **Top bar** shows Wi-Fi with its signal strength, and Bluetooth
- **Scroll bar** on every page and window that is longer than the screen; the buttons in Files and the tabs in System stay in place
- **After an update** the box says which version it runs now and what is new, or that the new version did not stay
- **Clock**: no more warning when the box kept the right time through a restart
- Fixed: the screen stopped updating when a drive was almost full

## 2026.12.7 (2026-12-24)
- **Copying over the cable**: the processor stays at full speed while files move, the drive reads further ahead, the network work is spread over the cores, and the speed no longer starts from the bottom after each pause between files
- **System > Log** says after each transfer how fast it was (average, fastest, slowest) and how busy the drive was, so that it shows what a slow copy was waiting for
- **Mac mode on the cable** (System > Settings, file transfer, off by default): a test for Macs that copy unevenly
- New logins are used after a running copy has ended and no longer interrupt it

## 2026.12.6 (2026-12-24)
- **Start**: the screen's drivers are loaded before everything else, the logo is ready as a picture and stays until the app opens; System > Log says how long the start took, counted from power on
- **Home** laid out like the first Backup Box page: backup drive and card as steps 1 and 2, the last backup and the cable below, big buttons along the bottom, large progress while copying; nothing scrolls
- **File transfer over the cable** works: its user was missing in the system, so no computer could log in; the box now shows up under Network on a Mac, and the Mac keeps its internet over Wi-Fi
- **New event**: pick the date and time with buttons; events and crews show how many cards they have; "Same card again" offers the cards of the crew
- **A card that was stopped or pulled out halfway** is recognised: it asks only for the event and copies the files that are missing
- **Access**: change the app password, the file transfer user and password, and the name and password of the box's own Wi-Fi
- **This box**: a device ID that stays the same after updates and a new installation, with serial number, warranty and subscription
- **Copy to** in Files shows percent, speed, files and time left, can be stopped, and can be minimised to a pill in the top bar that stays visible on every page; Home shows it too, and a message says how it ended
- **New** badge in Files on what was copied last, by a backup or by hand, and on the folders that lead to it
- **Client, event and crew names** are saved as soon as they are typed, and crews found on the drive are offered too
- **Info** in Files: name, location, date, size and number of files of the open folder or of what is selected
- **Power off and restart** eject every drive first: running work is stopped, the drives are unmounted, then the power goes
- **Updates** are taken back by themselves when nothing appears on the box's screen afterwards

## 2026.12.5 (2026-12-24)
- **Sleep**: a tap wakes the box again: it watches the touch panel itself, and the panel and the processor stay ready while it sleeps; the power button and a new card wake it too
- **Fan**: stops at 42 °C (before, only at 40 °C)
- **Cards** can be pulled out without Eject when no backup is running, swapped and put back at any time; a card pulled during a backup stops it at once with a clear message
- **Files**: buttons to the first and the last file, folders with any number of files (before, only the first 400 could be reached), search while typing with next and previous match, a long press selects, the size of what is selected, a button one folder up
- **Check files** after a backup opens the copied folder, and every drive opens in Files from System > Drives
- **Drives** show their health: temperature, wear, and a warning when a drive should be checked
- **Backup**: "Same as last time" jumps straight to the card, "safe to format" is said when everything is verified, about how many cards still fit
- **Status**: the address of the box in the network, and how long the battery lasts
- **Log**: buttons to the start and the end

## 2026.12.4 (2026-12-24)
- **Photos**: JPG, RAW and other pictures open at once on the whole screen, also while the small previews are still being made; WebP, GIF, BMP and text files open too
- **Videos**: play on the box's own screen, with pause and a slider (without sound: the box has no loudspeaker)
- **Backup**: Back is on every step, also above the keyboard; earlier answers are buttons; what was typed is kept
- **Update**: a new window with live progress (download, check, install) and a clear "Restart now" or "Later"; tap the pill on top to open it
- **Update**: says why when it fails, and never runs twice at the same time
- **Keyboard**: a key to hide it; "Done" always closes it and keeps what was typed; it no longer hides the field
- **Keyboard**: accents and the missing signs, capitals lock with a double tap, tap the typed text to move the cursor
- **Clock**: date and time are set with + and -, in the right time zone
- **Wi-Fi**: shows that it is connecting and why it failed; the signal in words
- **Fan**: slow from 45 °C, faster only when it gets hotter, full speed from 60 °C; its speed is on the Status page
- **Bluetooth, USB power**: the settings for Bluetooth and full USB power, missing in the last versions by mistake, are really in now
- **Touch**: a finger stops a gliding page at once; a double tap no longer skips a step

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
