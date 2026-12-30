#!/bin/sh
# Build the SD card image. Usage: os/build.sh [buildroot target...]
#   VERSION   version of the image (default: from git)
#   WORK_DIR  where Buildroot is downloaded and built (default: os/output)
set -eu

BUILDROOT_VERSION=2026.11
BUILDROOT_URL=https://github.com/buildroot/buildroot

os=$(cd "$(dirname "$0")" && pwd)
work=${WORK_DIR:-$os/output}
mkdir -p "$work"
buildroot=$work/buildroot-$BUILDROOT_VERSION

[ -d "$buildroot" ] || {
    rm -rf "$buildroot.tmp"
    git clone -c advice.detachedHead=false --depth 1 -b "$BUILDROOT_VERSION" "$BUILDROOT_URL" "$buildroot.tmp"
    mv "$buildroot.tmp" "$buildroot"
}

export INTERCOM_BIN="$work/smart-analog-intercom"
(cd "$os/.." && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
    go build -trimpath -ldflags '-s -w' -o "$INTERCOM_BIN" .)

INTERCOM_VERSION=${VERSION:-$(git -C "$os" describe --tags --always --dirty)}
export INTERCOM_VERSION

export BR2_DL_DIR="${BR2_DL_DIR:-$work/dl}"
make -C "$buildroot" O="$work/build" BR2_EXTERNAL="$os" intercom_defconfig
make -C "$work/build" "$@"

[ $# -gt 0 ] || {
    cp "$work/build/images/sdcard.img" "$work/intercom.img"
    cp "$work/build/images/intercom.update" "$work/intercom-$INTERCOM_VERSION.update"
    echo "Image ready: $work/intercom.img"
    echo "Update ready: $work/intercom-$INTERCOM_VERSION.update"
}
