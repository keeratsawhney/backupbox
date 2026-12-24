#!/bin/sh
# Runs on the target tree before the image is made. $1 = TARGET_DIR, $2 = board dir (BR2_ROOTFS_POST_SCRIPT_ARGS).
set -eu
T="$1"
B="${2:-$(dirname "$0")}"
BBX_VERSION="${BBX_VERSION:-$(sed -n 's/^BR2_PACKAGE_BBXD_VERSION_STRING="\(.*\)"/\1/p' "${BR2_CONFIG:-/dev/null}")}"

# Nothing but the daemon starts services. Samba, dnsmasq and hostapd are started by bbxd only when
# they are needed (file transfer mode, hotspot): never at boot, never reachable by default.
for s in S91smb S80dnsmasq S50avahi-daemon; do rm -f "$T/etc/init.d/$s"; done

# No login at all: the serial console and tty1 have no getty, root has a locked password, and there is
# no SSH server in the image.
if [ -f "$T/etc/inittab" ]; then
	sed -i '/getty/d;/GENERIC_SERIAL/d;/^# Put a getty/d' "$T/etc/inittab"
	grep -q bbx-run-bbxd "$T/etc/inittab" || cat >> "$T/etc/inittab" <<'EOF'

# Backup Box: the daemon and the kiosk screen. If either dies it is started again.
::respawn:/usr/libexec/bbx-run-bbxd
# resets the box when the system hangs
::respawn:/sbin/watchdog -F -t 5 -T 15 /dev/watchdog
# an update that does not prove itself is undone without anybody touching the box
::once:/usr/libexec/bbx-trial
tty1::respawn:/usr/libexec/bbx-kiosk
EOF
fi
[ -f "$T/etc/shadow" ] && sed -i 's/^root:[^:]*:/root:*:/' "$T/etc/shadow"

# read-only root: the places that need writes are in RAM or on /data
mkdir -p "$T/data" "$T/run/media" "$T/boot/sel"

# update signing: the public certificate the box trusts for updates (the private key never goes in the image)
mkdir -p "$T/etc/rauc"
if [ -n "${BBX_RAUC_CA:-}" ] && [ -f "$BBX_RAUC_CA" ]; then
	cp "$BBX_RAUC_CA" "$T/etc/rauc/ca.cert.pem"
else
	echo "post-build: BBX_RAUC_CA not set: this image cannot install updates" >&2
fi
cp "$B/rauc/system.conf" "$T/etc/rauc/system.conf"
install -m 0755 "$B/rauc/bbx-rauc-bootloader" "$T/usr/libexec/bbx-rauc-bootloader"

# what version is this
echo "${BBX_VERSION:-dev}" > "$T/etc/bbx-version"
