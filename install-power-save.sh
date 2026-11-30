#!/usr/bin/env bash

# Less power: the programs of the desktop image that this box never uses are switched off, so that the full image runs
# like Raspberry Pi OS Lite plus the touch screen. Nothing is removed: every change is written to
# /var/lib/little-backup-box/power-save.list and ./install-power-save.sh --undo puts everything back.
# Safe to run again.
#
#  - services of the system nobody needs here: printing (cups), modems (ModemManager), triggerhappy, PackageKit, the daily
#    background update timers (apt-daily; the box is updated with its Update button), remote desktops, NFS helpers
#  - audio and the file-manager helpers of the screen session (PipeWire, gvfs): the volume monitors of cameras and phones
#    (gvfs-gphoto2, gvfs-mtp) also grab a camera that the backup wants to read
#  - audio output and camera detection of the firmware (config.txt: dtparam=audio=off, camera_auto_detect=0)
#
# What stays: ssh, Bluetooth (the app), Wi-Fi, avahi (lbb.local), udisks2, the web server, Samba, the screen session.
#
# Test: LBB_ROOT=<folder> FORCE=1 ./install-power-save.sh   (with a systemctl of your own in the PATH)

set -euo pipefail

ROOT="${LBB_ROOT:-}"
LIST="${ROOT}/var/lib/little-backup-box/power-save.list"
CONFIG="${ROOT}/boot/firmware/config.txt"
SUDO=""
[[ -z "${ROOT}" ]] && SUDO="sudo"

if [[ -z "${FORCE:-}" ]]; then
	# only on a Raspberry Pi with the box installed
	[[ -d /var/www/little-backup-box ]] || exit 0
	command -v systemctl >/dev/null 2>&1 || exit 0
fi

SYSTEM_UNITS=(
	cups.service cups.socket cups.path cups-browsed.service
	ModemManager.service
	triggerhappy.service triggerhappy.socket
	packagekit.service
	apt-daily.timer apt-daily-upgrade.timer man-db.timer
	wayvnc.service vncserver-x11-serviced.service
	rpcbind.service rpcbind.socket nfs-client.target
)
# started for every user of the screen session: audio and the volume monitors of the file manager
GLOBAL_DISABLE=(pipewire.socket pipewire-pulse.socket pipewire.service pipewire-pulse.service wireplumber.service)
GLOBAL_MASK=(
	gvfs-gphoto2-volume-monitor.service gvfs-mtp-volume-monitor.service gvfs-afc-volume-monitor.service
	gvfs-goa-volume-monitor.service gvfs-goa-miner.service
)

unit_exists() {
	# the unit file is there (a unit that is not installed is skipped)
	${SUDO} systemctl "$@" cat "${UNIT}" >/dev/null 2>&1
}

remember() {
	${SUDO} mkdir -p "$(dirname "${LIST}")"
	grep -qxF "$1" "${LIST}" 2>/dev/null || echo "$1" | ${SUDO} tee -a "${LIST}" >/dev/null
}

if [[ "${1:-}" == "--undo" ]]; then
	[[ -f "${LIST}" ]] || { echo "Nothing to undo."; exit 0; }
	while read -r SCOPE ACTION UNIT; do
		case "${SCOPE} ${ACTION}" in
			"system disable")	${SUDO} systemctl enable "${UNIT}" >/dev/null 2>&1 || true ;;
			"global disable")	${SUDO} systemctl --global enable "${UNIT}" >/dev/null 2>&1 || true ;;
			"global mask")		${SUDO} systemctl --global unmask "${UNIT}" >/dev/null 2>&1 || true ;;
			"config audio")		${SUDO} sed -i '/^# Backup Box power save$/d;/^dtparam=audio=off$/d;/^camera_auto_detect=0$/d' "${CONFIG}" ;;
		esac
	done < "${LIST}"
	${SUDO} rm -f "${LIST}"
	echo "Power save undone. Restart the box."
	exit 0
fi

echo "Switching off what this box does not use ..."
COUNT=0

for UNIT in "${SYSTEM_UNITS[@]}"; do
	if unit_exists && ${SUDO} systemctl is-enabled "${UNIT}" 2>/dev/null | grep -qE '^(enabled|static|indirect)$'; then
		# stopped now and not started again (nothing is deleted)
		${SUDO} systemctl disable --now "${UNIT}" >/dev/null 2>&1 && { remember "system disable ${UNIT}"; COUNT=$((COUNT + 1)); }
	fi
done

for UNIT in "${GLOBAL_DISABLE[@]}"; do
	if unit_exists --global && ! ${SUDO} systemctl --global is-enabled "${UNIT}" 2>/dev/null | grep -qE '^(disabled|masked)$'; then
		${SUDO} systemctl --global disable "${UNIT}" >/dev/null 2>&1 && { remember "global disable ${UNIT}"; COUNT=$((COUNT + 1)); }
	fi
done

for UNIT in "${GLOBAL_MASK[@]}"; do
	if unit_exists --global && ! ${SUDO} systemctl --global is-enabled "${UNIT}" 2>/dev/null | grep -q '^masked'; then
		${SUDO} systemctl --global mask "${UNIT}" >/dev/null 2>&1 && { remember "global mask ${UNIT}"; COUNT=$((COUNT + 1)); }
	fi
done

# the firmware: no audio output, no camera detection
if [[ -f "${CONFIG}" ]] && ! grep -q "^# Backup Box power save$" "${CONFIG}"; then
	[[ -e "${CONFIG}.lbb-backup" ]] || ${SUDO} cp "${CONFIG}" "${CONFIG}.lbb-backup"
	printf '\n# Backup Box power save\ndtparam=audio=off\ncamera_auto_detect=0\n' | ${SUDO} tee -a "${CONFIG}" >/dev/null
	remember "config audio -"
	COUNT=$((COUNT + 1))
fi

echo "Power save: ${COUNT} things switched off (list: ${LIST}). Undo: ./install-power-save.sh --undo. Applies at the next start."
