#!/usr/bin/env bash

# Where does the speed of the network share go? Run on the box while a computer copies from it (or without):
#
#   sudo bash /var/www/little-backup-box/lbb-speedtest.sh [file on a backup drive]
#
# It reads one big file straight from the drive (without the network) and prints the cable, the processor and the share state.
# If the drive reads fast here but the computer gets a third of it, the limit is the network, the share or the computer.

FILE="${1:-}"

echo "== Cable =="
for IFACE in /sys/class/net/eth*; do
	[[ -e "${IFACE}" ]] || continue
	NAME="$(basename "${IFACE}")"
	echo "${NAME}: $(cat "${IFACE}/speed" 2>/dev/null) Mb/s, duplex $(cat "${IFACE}/duplex" 2>/dev/null), carrier $(cat "${IFACE}/carrier" 2>/dev/null)"
	if command -v ethtool >/dev/null 2>&1; then
		ethtool -S "${NAME}" 2>/dev/null | grep -Ei 'err|drop|crc|pause' | grep -Ev ': 0$' | head -8
	fi
	grep -E "^\s*${NAME}:" /proc/net/dev | awk '{print "  received " int($2/1048576) " MB, errors " $4 ", dropped " $5 "; sent " int($10/1048576) " MB, errors " $12 ", dropped " $13}'
done

echo; echo "== Processor =="
echo "cores online: $(cat /sys/devices/system/cpu/online)"
echo "governor: $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor 2>/dev/null), now $(( $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq 2>/dev/null || echo 0) / 1000 )) MHz"
[[ -f /var/lib/little-backup-box/sleep-mode.state ]] && echo "!! light sleep is ON (cores off, lowest speed)"
command -v vcgencmd >/dev/null 2>&1 && { vcgencmd measure_temp; vcgencmd get_throttled; }

echo; echo "== Drives =="
lsblk -o NAME,SIZE,FSTYPE,MOUNTPOINT,ROTA,TRAN 2>/dev/null | grep -Ev '^loop|^zram'
for DEV in /sys/block/sd? /sys/block/nvme?n?; do
	[[ -e "${DEV}" ]] && echo "$(basename "${DEV}") read-ahead: $(cat "${DEV}/queue/read_ahead_kb") kB"
done
command -v nvme >/dev/null 2>&1 && nvme smart-log /dev/nvme0 2>/dev/null | grep -Ei 'temperature|warning'

echo; echo "== Share (connections, protocol, signing, encryption) =="
command -v smbstatus >/dev/null 2>&1 && smbstatus -b 2>/dev/null | tail -n +4

echo; echo "== Read speed of the drive without the network =="
if [[ -z "${FILE}" ]]; then
	FILE="$(find /media -maxdepth 6 -type f -size +500M -not -path '*/tims/*' -printf '%s %p\n' 2>/dev/null | sort -rn | head -1 | cut -d' ' -f2-)"
fi
if [[ -n "${FILE}" && -r "${FILE}" ]]; then
	echo "file: ${FILE}"
	sync; echo 3 > /proc/sys/vm/drop_caches 2>/dev/null
	dd if="${FILE}" of=/dev/null bs=4M count=1024 2>&1 | tail -1
else
	echo "no file over 500 MB found on /media: give one as an argument"
fi
