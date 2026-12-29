#!/bin/sh
# Assembles sdcard.img. genimage uses its rootpath as the content of the CONFIG
# partition.
set -eu
board=$(dirname "$0")
tmp=$BUILD_DIR/genimage.tmp
rm -rf "$tmp"
# Buildroot copies these only when it builds rpi-firmware for the first time
cp "$board/config.txt" "$board/cmdline.txt" "$BINARIES_DIR/rpi-firmware/"
genimage \
	--rootpath "$board/config-template" \
	--tmppath "$tmp" \
	--inputpath "$BINARIES_DIR" \
	--outputpath "$BINARIES_DIR" \
	--config "$board/genimage.cfg"
