#!/bin/sh
# Makes fixture folders that stand in for the drives: backup/, mirror/ and cards/EOS_DIGITAL with 6 JPEGs.
# usage: make-fixture.sh DIR
set -eu
D="${1:?usage: make-fixture.sh DIR}"
mkdir -p "$D/backup" "$D/mirror" "$D/data" "$D/cards/EOS_DIGITAL/DCIM/100CANON"
echo "backup-id" > "$D/backup/.bbx-uuid"
echo "mirror-id" > "$D/mirror/.bbx-uuid"
echo "eos-id" > "$D/cards/EOS_DIGITAL/.bbx-uuid"
python3 - "$D/cards/EOS_DIGITAL/DCIM/100CANON" <<'PY'
import sys
from PIL import Image
for i in range(6):
    Image.new("RGB", (900, 600), (40 + i * 30, 90, 160 - i * 20)).save(f"{sys.argv[1]}/IMG_{i:04d}.JPG", "JPEG")
PY
