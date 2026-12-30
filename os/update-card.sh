#!/bin/sh
# Update a card in a card reader without losing its settings and recordings.
# Usage: sudo os/update-card.sh intercom.img /dev/sdX
#
# If the card has the same partitions as the image, only BOOT and the first
# system slot are written. A card of version 2.0.1 or older has another layout:
# its settings and recordings are copied to the current directory, the whole
# image is written, then they are copied back.
set -eu
umask 077
export LC_ALL=C
die() {
    echo "$0: $*" >&2
    exit 1
}
[ $# -eq 2 ] || die "usage: $0 intercom.img /dev/sdX"
image=$1 card=$2
[ -f "$image" ] || die "$image not found"
[ -b "$card" ] || [ -f "$card" ] || die "$card is not a disk"
[ -w "$card" ] || die "cannot write to $card, use sudo"

# Start and size in sectors: BOOT, system, CONFIG, then the start of DATA
layout_2_0="1+131072 131073+524288 655361+131072 786433"
layout_ab="8192+524288 532480+2113536 2646016+131072 2777088"
config_size=131072
data_start=2777088
# From BOOT to the end of the slot A
system_start=8192
system_size=1581056

# number <file> <partition> <byte in its table entry>
number() { od -An -tu4 -j $((446 + ($2 - 1) * 16 + $3)) -N 4 "$1" | tr -d ' '; }
layout() {
    echo "$(for n in 1 2 3; do printf '%s+%s ' "$(number "$1" $n 8)" "$(number "$1" $n 12)"; done)$(number "$1" 4 8)"
}
[ "$(layout "$image")" = "$layout_ab" ] || die "$image is not an intercom image with two system slots"
case $(layout "$card") in
    "$layout_ab") migrate=no ;;
    "$layout_2_0") migrate=yes ;;
    *) die "$card is not an intercom card. For a new card, write the whole image instead." ;;
esac
if grep -q "^$card" /proc/mounts; then die "$card is mounted, first run: umount $card?*"; fi

if [ -b "$card" ]; then
    lsblk -o NAME,SIZE,MODEL,LABEL "$card"
    printf 'Replace the system on %s? The settings and recordings are kept. [y/N] ' "$card"
    read -r answer
    [ "$answer" = y ] || die "cancelled"
    card_size=$(blockdev --getsz "$card")
else
    card_size=$(($(stat -c %s "$card") / 512))
fi

# sectors <number>: arguments for dd, with skip and seek in bytes
sectors() { echo "iflag=skip_bytes,count_bytes oflag=seek_bytes bs=4M count=$(($1 * 512))"; }
flush() { if [ -b "$card" ]; then blockdev --flushbufs "$card"; fi; }

if [ $migrate = no ]; then
    # shellcheck disable=SC2046 # several arguments
    dd if="$image" of="$card" $(sectors $system_size) conv=notrunc,fsync \
        skip=$((system_start * 512)) seek=$((system_start * 512)) status=progress
    flush
    cmp -i $((system_start * 512)) -n $((system_size * 512)) "$image" "$card" ||
        die "the card was not written correctly"
    echo "Done, the card can be removed."
    exit 0
fi

[ "$(id -u)" = 0 ] || die "this card must be converted, use sudo"
for tool in losetup e2fsck resize2fs; do
    command -v $tool > /dev/null || die "$tool is needed"
done
backup=$PWD/intercom-card-backup
[ ! -e "$backup" ] || die "$backup already exists, from a previous run. Move it first."
loop=
finish() {
    if mountpoint -q "$backup/mnt"; then umount "$backup/mnt"; fi
    if [ -n "$loop" ]; then losetup -d "$loop"; fi
    loop=
}
trap finish EXIT
# open_data <start> <size>: the DATA file system, wherever it is
open_data() {
    loop=$(losetup -f --show -o $(($1 * 512)) --sizelimit $(($2 * 512)) "$card")
    # 1: errors were corrected
    e2fsck -f -p "$loop" > /dev/null || [ $? -eq 1 ] || die "the DATA partition is damaged"
}

echo "1/4 saving the settings and recordings to $backup"
mkdir -p "$backup/mnt" "$backup/data"
# shellcheck disable=SC2046
dd if="$card" of="$backup/config.img" $(sectors $config_size) skip=$((655361 * 512)) status=none
open_data 786433 "$(number "$card" 4 12)"
mount -o ro "$loop" "$backup/mnt"
cp -a "$backup/mnt/." "$backup/data/"
diff -r "$backup/mnt" "$backup/data" || die "the copy is not complete, the card was not changed"
finish
sync

failed() {
    finish
    echo "FAILED. The settings (config.img) and recordings (data) are safe in $backup" >&2
}
trap failed EXIT

echo "2/4 writing the image"
dd if="$image" of="$card" bs=4M conv=notrunc,fsync status=progress
flush
cmp -n "$(stat -c %s "$image")" "$image" "$card"

echo "3/4 extending the DATA partition"
data_size=$((card_size - data_start))
# Its size in the partition table, little endian
# shellcheck disable=SC2059 # octal escapes
printf "$(printf '\\%03o\\%03o\\%03o\\%03o' $((data_size & 255)) $((data_size >> 8 & 255)) \
    $((data_size >> 16 & 255)) $((data_size >> 24 & 255)))" |
    dd of="$card" bs=1 seek=$((446 + 3 * 16 + 12)) conv=notrunc,fsync status=none
open_data $data_start $data_size
resize2fs "$loop" > /dev/null 2>&1

echo "4/4 restoring the settings and recordings"
# shellcheck disable=SC2046
dd if="$backup/config.img" of="$card" $(sectors $config_size) seek=$((2646016 * 512)) \
    conv=notrunc,fsync status=none
mount "$loop" "$backup/mnt"
cp -a "$backup/data/." "$backup/mnt/"
sync
umount "$backup/mnt"
mount -o ro "$loop" "$backup/mnt"
diff -r "$backup/data" "$backup/mnt"
finish
flush
trap - EXIT
rmdir "$backup/mnt"
if [ -b "$card" ]; then blockdev --rereadpt "$card" 2> /dev/null || true; fi
echo "Done, the card can be removed."
echo "Once the intercom works, delete $backup: it contains the passwords and the recordings."
