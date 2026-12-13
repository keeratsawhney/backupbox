#!/usr/bin/env bash
# Verify that every setting in a Buildroot defconfig is present with the same
# value in the resolved .config (a dropped setting means an unknown symbol or
# an unmet dependency).
set -euo pipefail
defconfig="${1:?defconfig}"
dotconfig="${2:?.config}"
bad=0
while IFS= read -r line; do
	case "$line" in
	BR2_*=*)
		if ! grep -qxF -- "$line" "$dotconfig"; then
			key="${line%%=*}"
			got="$(grep -E "^(# )?${key}[= ]" "$dotconfig" || echo 'not present')"
			echo "DROPPED: $line  ->  $got" >&2
			bad=1
		fi
		;;
	"# BR2_"*" is not set")
		key="${line#\# }"
		key="${key% is not set}"
		if grep -qE "^${key}=" "$dotconfig"; then
			echo "ENABLED BY A DEPENDENCY: $key (defconfig says not set)" >&2
			bad=1
		fi
		;;
	esac
done <"$defconfig"
[ "$bad" = 0 ] && echo "defconfig OK: all settings resolved unchanged"
exit "$bad"
