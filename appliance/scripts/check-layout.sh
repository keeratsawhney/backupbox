#!/usr/bin/env bash
# Run the real post-image script (genimage) on dummy boot/root files and check
# the resulting GPT: names, order, alignment, A/B slots, data partition.
set -euo pipefail
genimage_bin="${1:?path to host genimage}"
board="${2:?board dir}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
bin="$tmp/bin"
mkdir -p "$bin/rpi-firmware" "$tmp/build"
head -c 1000000 /dev/zero >"$bin/Image"
: >"$bin/bcm2712-rpi-5-b.dtb"
cp "$board/config.txt" "$board/cmdline.txt" "$bin/rpi-firmware/"
echo fw >"$bin/rpi-firmware/start4.elf"
head -c 4000000 /dev/zero >"$bin/rootfs.squashfs"

PATH="$(dirname "$genimage_bin"):$PATH" BINARIES_DIR="$bin" BUILD_DIR="$tmp/build" \
	bash "$board/post-image.sh" >"$tmp/genimage.log" 2>&1 || { cat "$tmp/genimage.log"; exit 1; }

python3 - "$bin/sdcard.img" <<'PY'
import struct, sys
f = open(sys.argv[1], 'rb')
f.seek(512)
h = f.read(92)
assert h[:8] == b'EFI PART', 'not a GPT image'
n = struct.unpack('<I', h[80:84])[0]
f.seek(1024)
parts = []
for _ in range(n):
    e = f.read(128)
    if e[:16] == b'\0' * 16:
        continue
    a, b = struct.unpack('<QQ', e[32:48])
    parts.append((e[56:128].decode('utf-16le').rstrip('\0'), a, b - a + 1))
names = [p[0] for p in parts]
assert names == ['boot-a', 'boot-b', 'root-a', 'root-b', 'data'], names
for name, start, size in parts:
    assert start % 2048 == 0, f'{name} not 1 MiB aligned'
print('layout OK:', ', '.join(f'{n}={s*512>>20}MiB' for n, _, s in parts))
PY
test -s "$bin/backupbox-rpi5.img.xz" && (cd "$bin" && sha256sum -c backupbox-rpi5.img.xz.sha256)
