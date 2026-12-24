#!/bin/sh
# Runs on the target tree before the image is made. $1 = TARGET_DIR, $2 = board dir (BR2_ROOTFS_POST_SCRIPT_ARGS).
set -eu
T="$1"
B="${2:-$(dirname "$0")}"
BBX_VERSION="${BBX_VERSION:-$(sed -n 's/^BR2_PACKAGE_BBXD_VERSION_STRING="\(.*\)"/\1/p' "${BR2_CONFIG:-/dev/null}")}"

# Nothing but the daemon starts services. Samba, dnsmasq and hostapd are started by bbxd only when
# they are needed (file transfer mode, hotspot): never at boot, never reachable by default.
# S40network (ifupdown) and crond have nothing to do here.
for s in S91smb S80dnsmasq S50avahi-daemon S40network S50crond; do rm -f "$T/etc/init.d/$s"; done

# No login at all: the serial console and tty1 have no getty, root has a locked password, and there is
# no SSH server in the image.
if [ -f "$T/etc/inittab" ]; then
	sed -i '/getty/d;/GENERIC_SERIAL/d;/^# Put a getty/d;/^# Backup Box: the daemon/,$d' "$T/etc/inittab"
	cat >> "$T/etc/inittab" <<'EOF'

# Backup Box: the daemon and the kiosk screen. If either dies it is started again.
::respawn:/usr/libexec/bbx-run-bbxd
# an update that does not prove itself is undone without anybody touching the box
::once:/usr/libexec/bbx-trial
tty1::respawn:/usr/libexec/bbx-kiosk
EOF
fi
[ -f "$T/etc/shadow" ] && sed -i 's/^root:[^:]*:/root:*:/' "$T/etc/shadow"

# read-only root: the places that need writes are in RAM or on /data
# what has to survive a restart lives on /data: Bluetooth pairings, the random seed (and the clock's
# drift, see chrony.conf)
for d in bluetooth seedrng; do
	rm -rf "${T:?}/var/lib/$d"
	ln -s "/data/$d" "$T/var/lib/$d"
done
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

# Wi-Fi, the screen and the fan are modules: stop when the loader cannot unpack them
if [ -n "$(find "$T/lib/modules" -name '*.ko.xz' | head -n 1)" ] && ! grep -q liblzma "$T"/usr/lib/libkmod.so.2.*; then
	echo "post-build: libkmod cannot read .ko.xz modules" >&2
	exit 1
fi

# what version is this
echo "${BBX_VERSION:-dev}" > "$T/etc/bbx-version"
