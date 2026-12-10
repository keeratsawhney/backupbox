#!/bin/sh
# Checks that every symbol of the defconfig is accepted by Buildroot's own Kconfig (a symbol that does not
# exist, or whose dependencies are not met, silently disappears from a defconfig: this makes that loud).
# usage: check-defconfig.sh BUILDROOT_SRC_DIR   (a Buildroot checkout or release tarball)
set -eu
BR="${1:?usage: check-defconfig.sh BUILDROOT_DIR}"
HERE="$(cd "$(dirname "$0")/.." && pwd)"
EXT="$HERE/buildroot"
OUT="$(mktemp -d)"
trap 'rm -rf "$OUT"' EXIT
make -C "$BR" O="$OUT" BR2_EXTERNAL="$EXT" bbx_rpi5_defconfig >/dev/null
bad=0
grep -E '^BR2_[A-Za-z0-9_]+=' "$EXT/configs/bbx_rpi5_defconfig" | while IFS= read -r line; do
	if ! grep -qxF "$line" "$OUT/.config"; then
		echo "NOT ACCEPTED: $line"
		exit 1
	fi
done || bad=1
make -C "$BR" O="$OUT" BR2_EXTERNAL="$EXT" bbxd-show-info >/dev/null
[ "$bad" = 0 ] && echo "defconfig ok"
exit "$bad"
