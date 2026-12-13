#!/bin/sh
# Instantiate the INA231 through the kernel's ina2xx driver.
# Address and shunt are hardware-specific; override in /data/config/ina231.conf:
#   ADDR=0x40
#   SHUNT_UOHM=10000
ADDR=0x40
SHUNT_UOHM=10000
# shellcheck source=/dev/null
[ -r /data/config/ina231.conf ] && . /data/config/ina231.conf
bus=/sys/class/i2c-adapter/i2c-1
[ -e "$bus/1-00$(printf '%02x' "$ADDR")" ] || echo "ina231 $ADDR" > "$bus/new_device" || exit 0
for d in /sys/class/hwmon/hwmon*; do
	if [ "$(cat "$d/name" 2>/dev/null)" = ina231 ] && [ -w "$d/shunt_resistor" ]; then
		echo "$SHUNT_UOHM" > "$d/shunt_resistor"
	fi
done
exit 0
