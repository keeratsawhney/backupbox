#!/bin/sh
# RAUC install hook: both boot slots get the same boot files, but each must start its own root partition.
case "$1" in
slot-post-install)
	if [ "${RAUC_SLOT_CLASS:-}" = boot ]; then
		n=5
		[ "${RAUC_SLOT_NAME:-}" = boot.1 ] && n=6
		sed -i "s#root=/dev/mmcblk0p[0-9]*#root=/dev/mmcblk0p$n#" "$RAUC_SLOT_MOUNT_POINT/cmdline.txt"
	fi
	;;
esac
exit 0
