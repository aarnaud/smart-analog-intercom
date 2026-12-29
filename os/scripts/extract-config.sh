#!/bin/sh
# Collect the settings of the previous Raspberry Pi OS installation from an
# image of its SD card, ready to be copied to the CONFIG partition.
# The image is only read. Needs debugfs (e2fsprogs).
set -eu
umask 077
PATH=$PATH:/sbin:/usr/sbin

[ $# -eq 2 ] || { echo "usage: $0 <old-sdcard.img> <output directory>" >&2; exit 2; }
image=$1 out=$2
[ -r "$image" ] || { echo "cannot read $image" >&2; exit 1; }
[ ! -e "$out" ] || { echo "$out already exists" >&2; exit 1; }
mkdir -p "$out/sounds"

# start of the second partition, from the MBR
start=$(od -An -tu4 -j 470 -N 4 "$image" | tr -d ' ')
fs="$image?offset=$((start * 512))"

# fetch <path in the image> <output file>
fetch() {
    if debugfs -c -R "dump $1 $out/$2" "$fs" 2>&1 | grep -v '^debugfs ' >&2 || [ ! -s "$out/$2" ]; then
        echo "FAILED   $1" >&2
        rm -f "${out:?}/$2"
    # a block that could not be rescued reads as zeros
    elif [ "$(tr -d '\0' < "$out/$2" | wc -c)" -ne "$(wc -c < "$out/$2")" ] && [ "${2%.wav}" = "$2" ]; then
        echo "DAMAGED  $1 (kept, check it)" >&2
    else
        echo "ok       $2"
    fi
}

fetch /home/intercom/intercom.yaml intercom.yaml
fetch /home/baresip/.baresip/accounts accounts
fetch /home/baresip/.baresip/contacts contacts
fetch /etc/wpa_supplicant/wpa_supplicant.conf wpa_supplicant.conf
fetch /home/pi/.ssh/authorized_keys authorized_keys
fetch /var/lib/alsa/asound.state asound.state
for sound in unlockdoor alarm private-entry; do
    fetch "/usr/share/baresip/$sound.wav" "sounds/$sound.wav"
done
fetch /etc/timezone timezone
{
    echo "TIMEZONE=$(cat "$out/timezone" 2> /dev/null || echo UTC)"
    printf '%s\n' SYSLOG_HOST= SYSLOG_PORT=514 SYSLOG_PROTOCOL=tcp DEBUG_LOG=yes
} > "$out/system.conf"
rm -f "$out/timezone"
echo "Settings written to $out. They contain passwords."
