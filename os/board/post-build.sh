#!/bin/sh
# Runs before the root file system image is made. $1 is the target directory.
set -eu
: "${INTERCOM_BIN:?use os/build.sh to build the image}"
rm -f "$1/config/.gitkeep" "$1/data/.gitkeep"
install -D -m 0755 "$INTERCOM_BIN" "$1/usr/bin/smart-analog-intercom"
echo "$INTERCOM_VERSION" > "$1/etc/intercom-version"
# Replaced by the units of rootfs-overlay
rm -f "$1/usr/lib/systemd/system/dropbear.service" "$1/usr/lib/systemd/system/rsyslog.service"
