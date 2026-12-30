#!/bin/sh
# Update a running intercom over SSH. Usage: os/update.sh HOST FILE.update
set -eu
if [ $# -ne 2 ] || [ ! -f "$2" ]; then
    echo "usage: $0 HOST FILE.update" >&2
    echo "for example: $0 root@intercom.local intercom-2.1.0.update" >&2
    exit 2
fi
host=$1
version=$(tar -xzOf "$2" version)

remote() { ssh -o ConnectTimeout=10 -o ServerAliveInterval=5 -o ServerAliveCountMax=6 "$host" "$@"; }

echo "sending $version to $host"
remote intercom-update install < "$2"

echo "waiting for the result, about 3 minutes"
i=0
while [ $i -lt 60 ]; do
    i=$((i + 1))
    sleep 10
    status=$(remote intercom-update status 2> /dev/null < /dev/null) || continue
    case $status in
        *"update:  ok: "*)
            echo "$status"
            exit 0
            ;;
        *"update:  failed: "*)
            echo "$status"
            echo "If that version started, its log is in /data/update/failed.log" >&2
            exit 1
            ;;
    esac
done
echo "no result after 10 minutes, check with: ssh $host intercom-update status" >&2
exit 1
