#!/bin/sh
# Grow the last partition ("data") to the end of the disk and resize its ext4.
# Runs before /data is mounted. Does nothing (and costs ~nothing) when the
# partition already reaches the end of the disk.
set -eu
LABEL=data

# wait for udev to publish the partlabel symlink (BBX_DATA_DEV overrides, for tests)
i=0
while [ -z "${BBX_DATA_DEV:-}" ] && [ ! -e "/dev/disk/by-partlabel/$LABEL" ] && [ "$i" -lt 100 ]; do
	sleep 0.1
	i=$((i + 1))
done
dev=$(readlink -f "${BBX_DATA_DEV:-/dev/disk/by-partlabel/$LABEL}" 2>/dev/null || true)
[ -b "$dev" ] || { echo "bbx-grow-data: no '$LABEL' partition, skipping"; exit 0; }

part=${dev##*/}
sys=$(readlink -f "/sys/class/block/$part")
disk=$(basename "$(dirname "$sys")")
num=$(cat "/sys/class/block/$part/partition")

p_end=$(( $(cat "/sys/class/block/$part/start") + $(cat "/sys/class/block/$part/size") ))
d_size=$(cat "/sys/class/block/$disk/size")
# 33 sectors are reserved at the end for the backup GPT; allow 1 MiB slack
if [ $((d_size - p_end)) -lt 4096 ]; then
	exit 0
fi

echo "bbx-grow-data: growing /dev/$part to the end of /dev/$disk"
# Writing the table moves the backup GPT header to the new end of the disk.
printf ',+\n' | sfdisk --quiet --no-reread --force -N "$num" "/dev/$disk"
partx -u "/dev/$disk" 2>/dev/null || true
udevadm settle || true
e2fsck -p -f "$dev" || [ $? -le 1 ]
resize2fs "$dev"
