#!/usr/bin/env bash

# Light sleep of the box (the screen is off, a touch wakes it at once): fewer processor cores and the lowest speed, a slow
# blink of the green LED so that the sleep can be seen. "wake" puts everything back (also safe to run when not asleep).
#
#   sleep-mode.sh sleep | wake
#
# Test: SYS=<folder with cpu/ and leds/> STATE=<file> ./sleep-mode.sh sleep

SYS="${SYS:-/sys/devices/system}"
LEDS="${LEDS:-/sys/class/leds}"
STATE="${STATE:-/var/lib/little-backup-box/sleep-mode.state}"

cores() { ls -d "${SYS}"/cpu/cpu[1-9]* 2>/dev/null | grep -E 'cpu[0-9]+$'; }

case "${1:-}" in
	sleep)
		[[ -f "${STATE}" ]] && exit 0		# asleep already
		mkdir -p "$(dirname "${STATE}")"
		: > "${STATE}"
		GOV="${SYS}/cpu/cpu0/cpufreq/scaling_governor"
		[[ -w "${GOV}" ]] && { echo "governor $(cat "${GOV}")" >> "${STATE}"; echo powersave > "${GOV}"; }
		for CORE in $(cores); do
			[[ -w "${CORE}/online" ]] && [[ "$(cat "${CORE}/online")" == "1" ]] && { echo "core ${CORE}" >> "${STATE}"; echo 0 > "${CORE}/online"; }
		done
		LED="${LEDS}/ACT"
		if [[ -w "${LED}/trigger" ]]; then
			echo "led $(sed -n 's/.*\[\(.*\)\].*/\1/p' "${LED}/trigger")" >> "${STATE}"
			echo timer > "${LED}/trigger"
			echo 100 > "${LED}/delay_on" 2>/dev/null
			echo 2900 > "${LED}/delay_off" 2>/dev/null
		fi
		;;
	wake)
		[[ -f "${STATE}" ]] || exit 0
		while read -r KIND VALUE; do
			case "${KIND}" in
				core)		echo 1 > "${VALUE}/online" ;;
				governor)	echo "${VALUE}" > "${SYS}/cpu/cpu0/cpufreq/scaling_governor" ;;
				led)		echo "${VALUE:-mmc0}" > "${LEDS}/ACT/trigger" ;;
			esac
		done < "${STATE}"
		rm -f "${STATE}"
		;;
	*)
		echo "usage: $0 sleep|wake" >&2
		exit 2
		;;
esac
