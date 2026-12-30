#!/bin/sh
# Assembles sdcard.img and intercom.update. genimage uses its rootpath as the
# content of the CONFIG partition.
set -eu
board=$(dirname "$0")
: "${INTERCOM_VERSION:?use os/build.sh to build the image}"

# In sectors, to keep in sync with genimage.cfg and update-card.sh
layout="8192+524288 532480+2113536 2646016+131072 2777088+131072"
slot_size=1048576      # 512 MiB
extended_size=2113536  # two slots, each after 4 MiB for its table
slot_a=8192            # from the start of the extended partition
slot_b=1064960

rootfs=$BINARIES_DIR/rootfs.squashfs
if [ "$(stat -c %s "$rootfs")" -gt $((slot_size * 512)) ]; then
	echo "the system does not fit in its slot" >&2
	exit 1
fi

# --- update: what goes in one slot, whichever it is
update=$BINARIES_DIR/update
rm -rf "$update"
mkdir -p "$update/boot"
cp -r "$BINARIES_DIR/Image" "$BINARIES_DIR/bcm2710-rpi-zero-2-w.dtb" \
	"$BINARIES_DIR/rpi-firmware/overlays" "$update/boot/"
echo "$INTERCOM_VERSION" > "$update/boot/version"
# Both slots and the firmware must fit in the 256 MiB of BOOT
if [ "$(du -sk --apparent-size "$update/boot" | cut -f1)" -gt $((120 * 1024)) ]; then
	echo "the kernel does not fit twice in the BOOT partition" >&2
	exit 1
fi
cp "$board/config.txt" "$board/cmdline.txt" "$update/"
echo "$INTERCOM_VERSION" > "$update/version"
# To change if an older intercom-update cannot install this
echo "raspberrypi-zero-2-w 1" > "$update/compatible"
ln "$rootfs" "$update/rootfs.squashfs"
(cd "$update" && find version compatible config.txt cmdline.txt boot rootfs.squashfs -type f |
	LC_ALL=C sort | xargs sha256sum) > "$update/SHA256SUMS"
tar -C "$update" --owner=0 --group=0 --numeric-owner -czf "$BINARIES_DIR/intercom.update" \
	version compatible SHA256SUMS config.txt cmdline.txt boot rootfs.squashfs

# --- card: slot A is filled, slot B is empty until the first update
boot=$BINARIES_DIR/boot
rm -rf "$boot"
mkdir -p "$boot"
cp -r "$update/boot" "$boot/a"
sed 's|@ROOT@|/dev/mmcblk0p5|' "$board/cmdline.txt" > "$boot/a/cmdline.txt"
sed 's|@SLOT@|a|' "$board/config.txt" > "$boot/a/config.txt"
cp "$boot/a/config.txt" "$boot/config.txt"

# le32 <number>: little endian, as octal escapes
le32() {
	printf '\\%03o\\%03o\\%03o\\%03o' $(($1 & 255)) $(($1 >> 8 & 255)) \
		$(($1 >> 16 & 255)) $(($1 >> 24 & 255))
}
# entry <type> <start> <size>: partition table entry, CHS address unused
entry() {
	printf '\\000\\376\\377\\377\\%03o\\376\\377\\377%s%s' "$1" "$(le32 "$2")" "$(le32 "$3")"
}
# write <image> <sector> <byte in the sector> <escapes>
write() {
	# shellcheck disable=SC2059 # the escapes are to be interpreted
	printf "$4" | dd of="$1" bs=1 seek=$(($2 * 512 + $3)) conv=notrunc status=none
}
slots=$BINARIES_DIR/slots.img
rm -f "$slots"
truncate -s $((extended_size * 512)) "$slots"
# Each logical partition is described by a table placed before it. The first
# one also tells where the second one is, from the start of the extended partition.
table_b=$((slot_b - slot_a))
write "$slots" 0 446 "$(entry 131 $slot_a $slot_size)$(entry 5 $table_b $((slot_a + slot_size)))"
write "$slots" 0 510 '\125\252'
write "$slots" $table_b 446 "$(entry 131 $slot_a $slot_size)"
write "$slots" $table_b 510 '\125\252'
dd if="$rootfs" of="$slots" bs=512 seek=$slot_a conv=notrunc status=none

tmp=$BUILD_DIR/genimage.tmp
rm -rf "$tmp"
genimage \
	--rootpath "$board/config-template" \
	--tmppath "$tmp" \
	--inputpath "$BINARIES_DIR" \
	--outputpath "$BINARIES_DIR" \
	--config "$board/genimage.cfg"

actual=$(for n in 0 1 2 3; do
	od -An -tu4 -j $((446 + n * 16 + 8)) -N 8 "$BINARIES_DIR/sdcard.img" | awk '{ print $1 "+" $2 }'
done | xargs)
if [ "$actual" != "$layout" ]; then
	echo "unexpected partition layout: $actual" >&2
	exit 1
fi
