#!/bin/sh
# Runs after the target filesystem is assembled, before the squashfs is made.
set -eu
TARGET_DIR="$1"

wants() { # wants <target> <unit>
	d="$TARGET_DIR/etc/systemd/system/$1.wants"
	mkdir -p "$d"
	ln -sf "/usr/lib/systemd/system/$2" "$d/$2"
}

# Services of the appliance. NOT enabled: bbx-ssh.service (SSH is off by default).
wants sysinit.target bbx-identity.service
wants sysinit.target bbx-grow-data.service
wants multi-user.target backupboxd.service
wants multi-user.target bbx-kiosk.service
wants multi-user.target bbx-ina231.service
wants multi-user.target iwd.service
wants multi-user.target seatd.service

# Persistent state lives on /data; nothing else is writable.
mkdir -p "$TARGET_DIR/data"

# Defence in depth: no shell login anywhere, no default credentials.
if [ -f "$TARGET_DIR/etc/shadow" ]; then
	sed -i 's/^root:[^:]*:/root:*:/' "$TARGET_DIR/etc/shadow"
fi
rm -f "$TARGET_DIR/etc/ssh/ssh_host_"* "$TARGET_DIR/etc/dropbear/"* 2>/dev/null || true

# Keep the image small and boot quiet.
rm -rf "$TARGET_DIR/usr/share/man" "$TARGET_DIR/usr/share/doc" "$TARGET_DIR/usr/share/info"
