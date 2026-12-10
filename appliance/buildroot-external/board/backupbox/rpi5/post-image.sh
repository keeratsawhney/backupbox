#!/bin/bash
# Assemble the disk image with genimage and compress it. Follows Buildroot's
# raspberrypi post-image: list firmware/dtb/kernel files, then genimage.
set -euo pipefail

BOARD_DIR="$(dirname "$0")"
GENIMAGE_CFG="${BINARIES_DIR}/genimage.cfg"
GENIMAGE_TMP="${BUILD_DIR}/genimage.tmp"

FILES=()
for i in "${BINARIES_DIR}"/*.dtb "${BINARIES_DIR}"/rpi-firmware/*; do
	[ -e "$i" ] && FILES+=("${i#"${BINARIES_DIR}"/}")
done
KERNEL=$(sed -n 's/^kernel=//p' "${BINARIES_DIR}/rpi-firmware/config.txt")
FILES+=("${KERNEL}")

# slot B starts empty; genimage cannot make a FAT image without at least one file
echo "Slot B: empty in a fresh image; written by the updater." > "${BINARIES_DIR}/slot-b.txt"

# autoboot.txt (A/B selector) is read from partition 1
cp "${BOARD_DIR}/autoboot.txt" "${BINARIES_DIR}/autoboot.txt"
FILES+=("autoboot.txt")

BOOT_FILES=$(printf '\\t\\t\\t"%s",\\n' "${FILES[@]}")
sed "s|#BOOT_FILES#|${BOOT_FILES}|" "${BOARD_DIR}/genimage.cfg" > "${GENIMAGE_CFG}"

ROOTPATH_TMP="$(mktemp -d)"
trap 'rm -rf "${ROOTPATH_TMP}"' EXIT
rm -rf "${GENIMAGE_TMP}"

genimage \
	--rootpath "${ROOTPATH_TMP}" \
	--tmppath "${GENIMAGE_TMP}" \
	--inputpath "${BINARIES_DIR}" \
	--outputpath "${BINARIES_DIR}" \
	--config "${GENIMAGE_CFG}"

# Deliverable: a compressed image + checksum
cd "${BINARIES_DIR}"
rm -f backupbox-rpi5.img.xz backupbox-rpi5.img.xz.sha256
cp sdcard.img backupbox-rpi5.img
xz -T0 -6 -f backupbox-rpi5.img
sha256sum backupbox-rpi5.img.xz > backupbox-rpi5.img.xz.sha256
