# SD card image

Buildroot external tree producing one `.img` for the **Raspberry Pi Zero 2 W + Codec Zero**.
It does not boot on the original Zero W, which is 32-bit only.

## Install

1. Flash the image, with Raspberry Pi Imager ("Use custom", no customisation) or:
   `sudo dd if=intercom.img of=/dev/sdX bs=4M conv=fsync status=progress`
2. Open the `CONFIG` partition from any computer and follow its `README.txt`.
3. Boot. The data partition grows to fill the card on the first boot.

To reuse the settings of the previous Raspberry Pi OS installation, collect them from an image of
its card, then copy the content of the output directory to the `CONFIG` partition:

    os/scripts/extract-config.sh backup/sdb.img backup/config

To update, flash the new image and copy the settings back. **Flashing erases the recordings**:
first copy what must be kept.

## Partitions

| # | Label  | Content                                         | Mounted    |
|---|--------|-------------------------------------------------|------------|
| 1 | BOOT   | firmware, kernel                                | no         |
| 2 |        | system (squashfs)                               | read-only  |
| 3 | CONFIG | settings, passwords                             | read-only  |
| 4 | DATA   | recordings, SSH host key, last known time       | read-write |

Everything else is in RAM, including the logs.

## Access

    ssh root@intercom.local                # keys from authorized_keys only
    journalctl -u intercom -u baresip -f

If the device does not show up on the network, set `DEBUG_LOG=yes` in `system.conf`, boot, wait
3 minutes, then read `debug.log` on the `CONFIG` partition.

There is no password login on the console. With a screen and a keyboard, add
`systemd.debug_shell=tty9` at the end of the line of `cmdline.txt` on the `BOOT` partition, boot,
and press Ctrl+Alt+F9 to get a root shell. Remove it afterwards.

To tune the sound: `alsamixer`, then `alsactl store -f /run/asound.state`, and copy that file to
the `CONFIG` partition as `asound.state`.

## Call recordings

Each call gives two files in `/data/recordings`: `enc` is the sound of the entrance, `dec` is the
sound of the phone. Every hour, once the time is synchronized:

- recordings older than 30 days are deleted,
- calls without any audio are deleted,
- the oldest are deleted if the total exceeds 1 GiB.

To keep one, move both files to `/data/recordings/keep/`: nothing is deleted there.

    scp -r root@intercom.local:/data/recordings .

Recording visitors can require a notice, depending on where you live.

## Remote logs

Set `SYSLOG_HOST` in `system.conf` to forward the logs with the standard syslog protocol:
RFC 5424 messages over TCP (octet-counted framing) or UDP. Up to 10000 messages are kept in RAM
while the server is unreachable. rsyslog, syslog-ng, Vector, Grafana Alloy (to Loki) and Graylog
can all receive it.

OpenWrt can send its logs to the same server with `log_ip`, `log_port` and `log_proto` in
`/etc/config/system`. It uses the older RFC 3164 format, so give it its own port, or a receiver
that detects the format.

The logs are not encrypted, and contain the phone numbers logged by baresip.

## Build

    os/build.sh

Needs Go, the [Buildroot requirements](https://buildroot.org/downloads/manual/manual.html#requirement),
about 20 GB of disk, and a long time for the first build because the toolchain is compiled too.
The result is `os/output/intercom.img`. Set `WORK_DIR` to build elsewhere.

    os/build.sh menuconfig          # any Buildroot target

GitHub Actions also builds it: for each tag, attached to the release as `intercom.img.xz` (Raspberry
Pi Imager opens it directly), for the pull requests that change `os/`, and on demand from the
Actions tab.

The build downloads from `github.com` and `sources.buildroot.net`.
