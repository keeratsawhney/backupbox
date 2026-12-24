#!/bin/sh
# Puts a signed bundle and its manifest into dist/updates/, for hosting on the development branch
# (commit and push afterwards). Bundles are cut into parts because GitHub takes no file over 100 MB.
#   tools/publish-branch.sh beta path/to/backupbox-2026.12.3.raucb 2026.12.3
set -eu
CH="${1:?stable|beta}" BUNDLE="${2:?bundle.raucb}" VER="${3:?version}"
case "$CH" in stable | beta) ;; *) echo "channel must be stable or beta" >&2; exit 2 ;; esac
case "$VER" in *[!0-9.]*) echo "a version is numbers and dots only" >&2; exit 2 ;; esac
BASE="https://raw.githubusercontent.com/keeratsawhney/backupbox/claude/dazzling-cannon-z5ptob/appliance/dist/updates"
OUT="$(cd "$(dirname "$0")/.." && pwd)/dist/updates"
mkdir -p "$OUT/$VER"
split -b 80000000 -a 1 -d "$BUNDLE" "$OUT/$VER/part"
parts=""
for f in "$OUT/$VER"/part*; do
	parts="$parts${parts:+,}{\"url\":\"$BASE/$VER/$(basename "$f")\",\"size\":$(wc -c < "$f" | tr -d ' ')}"
done
cp "$(dirname "$0")/../daemon/changelog/CHANGELOG.md" "$OUT/$CH-changelog.md"
sha=$( (sha256sum "$BUNDLE" 2>/dev/null || shasum -a 256 "$BUNDLE") | cut -d' ' -f1)
printf '{"version":"%s","sha256":"%s","size":%s,"changelog_url":"%s/%s-changelog.md","parts":[%s]}\n' \
	"$VER" "$sha" "$(wc -c < "$BUNDLE" | tr -d ' ')" "$BASE" "$CH" "$parts" > "$OUT/$CH.json"
echo "$CH is now $VER: commit and push dist/updates"
