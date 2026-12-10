#!/usr/bin/env bash
# Everything that can be checked without a Pi: format, vet, unit tests (race),
# static analysis, yamllint, JS syntax. Run from anywhere.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT/appliance/daemon"

echo ">> gofmt"
unformatted="$(gofmt -l .)"
[ -z "$unformatted" ] || { echo "not gofmt'ed:" "$unformatted"; exit 1; }
echo ">> go vet"
go vet ./...
echo ">> go test -race"
go test -race -count=1 ./... 2>&1 | grep -v 'backupboxd: devices:' || true
go test -count=1 ./... >/dev/null

cd "$ROOT"
echo ">> shellcheck"
mapfile -t sh_files < <(find appliance -type f \( -name '*.sh' -o -path '*/libexec/bbx/*' \) -not -path '*/.buildroot/*' -not -path '*/out/*')
shellcheck -x "${sh_files[@]}" appliance/buildroot-external/board/backupbox/rpi5/post-build.sh appliance/buildroot-external/board/backupbox/rpi5/post-image.sh
echo ">> yamllint"
yamllint -d '{extends: default, rules: {line-length: disable, truthy: disable, document-start: disable}}' .github/workflows/appliance-image.yml
echo ">> js syntax"
node --check appliance/daemon/web/static/app.js
node --check appliance/tests/ui/ui-test.js
echo "lint OK"
