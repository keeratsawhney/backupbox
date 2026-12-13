#!/usr/bin/env bash
# Build the Backup Box appliance image (Raspberry Pi 5) with Buildroot.
#
#   scripts/build-image.sh check   validate defconfig + disk layout (fast, ~minutes, no target build)
#   scripts/build-image.sh build   full build -> out/images/backupbox-rpi5.img.xz (+ .sha256)
#   scripts/build-image.sh menuconfig
#
# A full build compiles WPE WebKit and Mesa and takes hours on a 4-core machine
# (ccache makes later builds much faster). It needs ~40 GB free disk.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BR_VERSION="${BR_VERSION:-2026.02.3}"
# Published SHA256 of the tarball (buildroot.org/downloads/buildroot-<ver>.tar.gz.sign)
BR_SHA256="${BR_SHA256:-65528a544f1e07c2f5ec487beca483bd380a6af8351a45f3649a19a0e8b63de2}"
BR_DIR="${BR_DIR:-$ROOT/.buildroot}"
OUT="${OUT:-$ROOT/out}"
EXT="$ROOT/buildroot-external"
DEFCONFIG=backupbox_rpi5_defconfig
RELEASE="${RELEASE:-dev}"
JOBS="${JOBS:-$(nproc)}"

die() { echo "error: $*" >&2; exit 1; }

fetch_buildroot() {
	local src="$BR_DIR/buildroot-$BR_VERSION"
	[ -d "$src" ] && return 0
	mkdir -p "$BR_DIR"
	local tgz="$BR_DIR/buildroot-$BR_VERSION.tar.gz"
	if [ ! -f "$tgz" ]; then
		echo ">> downloading Buildroot $BR_VERSION"
		curl -fsSL -o "$tgz" "https://buildroot.org/downloads/buildroot-$BR_VERSION.tar.gz"
	fi
	echo "$BR_SHA256  $tgz" | sha256sum -c - || die "Buildroot tarball checksum mismatch"
	tar -C "$BR_DIR" -xzf "$tgz" 2>/dev/null || tar -C "$BR_DIR" -xzf "$tgz"
}

br() { make -C "$BR_DIR/buildroot-$BR_VERSION" O="$OUT" BR2_EXTERNAL="$EXT" "$@"; }

configure() {
	br "$DEFCONFIG" >/dev/null
	# every setting of our defconfig must survive Buildroot's dependency resolution
	"$ROOT/scripts/check-config.sh" "$EXT/configs/$DEFCONFIG" "$OUT/.config"
}

cmd="${1:-}"
case "$cmd" in
check)
	fetch_buildroot
	configure
	echo ">> building host genimage and validating the disk layout"
	br host-genimage >/dev/null
	"$ROOT/scripts/check-layout.sh" "$OUT/host/bin/genimage" "$EXT/board/backupbox/rpi5"
	echo "check OK"
	;;
build)
	fetch_buildroot
	configure
	br BACKUPBOXD_RELEASE="$RELEASE" -j"$JOBS"
	ls -la "$OUT/images/backupbox-rpi5.img.xz" "$OUT/images/backupbox-rpi5.img.xz.sha256"
	;;
menuconfig)
	fetch_buildroot
	configure
	br menuconfig
	;;
*)
	sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
	exit 2
	;;
esac
