#!/bin/sh
# Builds sdcard.img (and, when a signing key is given, the update bundle).
# $1 = BINARIES_DIR (Buildroot exports BINARIES_DIR / BUILD_DIR / HOST_DIR too); $2 = board dir.
set -eu
B="${2:-$(dirname "$0")}"
BIN="${BINARIES_DIR:-$1}"
# the version of the daemon is the version of the image and of the bundle
BBX_VERSION="${BBX_VERSION:-$(sed -n 's/^BR2_PACKAGE_BBXD_VERSION_STRING="\(.*\)"/\1/p' "${BR2_CONFIG:-/dev/null}")}"
TMP="${BUILD_DIR:-/tmp}/genimage.tmp"

# The kernel configuration drops an option without a word when something it needs is off (that once cost the
# picture). Stop here instead of making an image without a screen, Wi-Fi, network, drives or updates.
for k in DRM_VC4 DRM_V3D DRM_RP1_DSI SND_SOC TOUCHSCREEN_EDT_FT5X06 BRCMFMAC BT_HCIUART MACB MFD_RP1 BLK_DEV_NVME \
	USB_STORAGE USB_UAS EXFAT_FS NTFS3_FS SENSORS_PWM_FAN I2C_CHARDEV BCM2835_WDT DM_VERITY SQUASHFS BLK_DEV_LOOP; do
	grep -q "^CONFIG_$k=[ym]" "$BUILD_DIR/linux-custom/.config" || { echo "post-image: the kernel lacks CONFIG_$k" >&2; exit 1; }
done

# Buildroot copies these two only when it builds the firmware package, never again: later changes (fan, Bluetooth, USB
# power) once missed three releases that way. So take them fresh every time.
cp "$B/config.txt" "$B/cmdline.txt" "$BIN/rpi-firmware/"

# one cmdline per slot: only the root device differs
sed 's#root=/dev/mmcblk0p[0-9]*#root=/dev/mmcblk0p5#' "$BIN/rpi-firmware/cmdline.txt" > "$BIN/cmdline-a.txt"
sed 's#root=/dev/mmcblk0p[0-9]*#root=/dev/mmcblk0p6#' "$BIN/rpi-firmware/cmdline.txt" > "$BIN/cmdline-b.txt"

# The Pi 5 bootloader reads autoboot.txt from partition 1: start slot A. tryboot_a_b lets an update
# try slot B once; if it does not come up, the next reboot falls back to A by itself.
cat > "$BIN/autoboot.txt" <<'EOF'
[all]
tryboot_a_b=1
boot_partition=2
[tryboot]
boot_partition=3
EOF

LIST="$(mktemp)"
for f in "$BIN"/*.dtb "$BIN"/rpi-firmware/* "$BIN/Image"; do
	n="${f#"$BIN"/}"
	[ "$n" = "rpi-firmware/cmdline.txt" ] && continue
	printf '\t\t\t"%s",\n' "$n" >> "$LIST"
done
awk -v list="$LIST" '/#BOOT_FILES#/ { while ((getline l < list) > 0) print l; next } { print }' "$B/genimage.cfg" > "$BIN/genimage.cfg"
rm -f "$LIST"

rm -rf "$TMP"
ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
genimage --rootpath "$ROOT" --tmppath "$TMP" --inputpath "$BIN" --outputpath "$BIN" --config "$BIN/genimage.cfg"

# what is in the image must be what is in the repository
for f in config.txt cmdline.txt; do
	MTOOLS_SKIP_CHECK=1 mtype -i "$BIN/boot-a.vfat" "::$f" | cmp - "$B/$f" || { echo "post-image: the image has another $f" >&2; exit 1; }
done

# the update bundle: both slots of the new version (needs the signing key, never stored in the repo)
if [ -n "${BBX_RAUC_KEY:-}" ] && [ -n "${BBX_RAUC_CERT:-}" ] && command -v rauc >/dev/null 2>&1; then
	BUN="$(mktemp -d)"
	cp "$BIN/rootfs.ext4" "$BUN/rootfs.img"
	cp "$BIN/boot-a.vfat" "$BUN/boot.img"
	install -m 0755 "$B/rauc/hook.sh" "$BUN/hook.sh"
	cat > "$BUN/manifest.raucm" <<EOF
[update]
compatible=backupbox-rpi5
version=${BBX_VERSION:-dev}
[bundle]
format=verity
[hooks]
filename=hook.sh
[image.rootfs]
filename=rootfs.img
[image.boot]
filename=boot.img
hooks=post-install
EOF
	rm -f "$BIN/backupbox-${BBX_VERSION:-dev}.raucb"
	rauc bundle --cert "$BBX_RAUC_CERT" --key "$BBX_RAUC_KEY" "$BUN" "$BIN/backupbox-${BBX_VERSION:-dev}.raucb"
	rm -rf "$BUN"
else
	echo "post-image: no signing key: no update bundle made" >&2
fi
