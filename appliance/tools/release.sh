#!/bin/sh
# Publishes a signed update bundle to a channel. Run on YOUR machine (needs the gh CLI, logged in).
#   tools/release.sh beta   path/to/backupbox-2027.1.0.raucb 2027.1.0
#   tools/release.sh stable path/to/backupbox-2027.1.0.raucb 2027.1.0
# Bundles go to a release "v<version>" (beta ones are marked pre-release). The channel manifest
# (stable.json or beta.json) is replaced on the fixed release "updates", which boxes read.
# A beta publish never touches stable.json, and the other way round.
set -eu
CH="${1:?stable|beta}" BUNDLE="${2:?bundle.raucb}" VER="${3:?version}"
REPO="keeratsawhney/backupbox"
case "$CH" in stable | beta) ;; *) echo "channel must be stable or beta" >&2; exit 2 ;; esac
[ -f "$BUNDLE" ] || { echo "no such file: $BUNDLE" >&2; exit 2; }

SHA=$(shasum -a 256 "$BUNDLE" | cut -d' ' -f1)
SIZE=$(wc -c < "$BUNDLE" | tr -d ' ')
TAG="v$VER"
[ "$CH" = beta ] && TAG="v$VER-beta" && PRE="--prerelease" || PRE=""

# shellcheck disable=SC2086
gh release view "$TAG" --repo "$REPO" >/dev/null 2>&1 || gh release create "$TAG" --repo "$REPO" --title "Backup Box $VER ($CH)" --notes "Update bundle for the $CH channel." $PRE
gh release upload "$TAG" "$BUNDLE" --repo "$REPO" --clobber

TMP=$(mktemp -d)
cat > "$TMP/$CH.json" <<EOF
{"version":"$VER","bundle_url":"https://github.com/$REPO/releases/download/$TAG/$(basename "$BUNDLE")","sha256":"$SHA","size":$SIZE,"changelog_url":"https://github.com/$REPO/releases/download/updates/$CH-changelog.md"}
EOF
gh release view updates --repo "$REPO" >/dev/null 2>&1 || gh release create updates --repo "$REPO" --title "Update channels" --notes "Manifests read by the boxes. Do not delete." --latest=false
cp "$(dirname "$0")/../daemon/changelog/CHANGELOG.md" "$TMP/$CH-changelog.md"
gh release upload updates "$TMP/$CH-changelog.md" "$TMP/$CH.json" --repo "$REPO" --clobber
echo "published $VER to $CH: https://github.com/$REPO/releases/download/updates/$CH.json"
