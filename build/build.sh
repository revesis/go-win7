#!/bin/bash
# Build a Windows 7 compatible Go toolchain from the upstream source tree.
#
#   GO_TAG=go1.27.4 GOROOT_BOOTSTRAP=/usr/lib/go build/build.sh
#
# Produces bin/windows_amd64/{go,gofmt}.exe and pkg/tool/windows_amd64/*.exe
# inside $WORK/go-src, ready for build/package.sh.
set -euo pipefail

REPO=$(cd "$(dirname "$0")/.." && pwd)
GO_TAG=${GO_TAG:-go1.27.4}
GOROOT_BOOTSTRAP=${GOROOT_BOOTSTRAP:-/usr/lib/go}
WORK=${WORK:-$REPO/work}
SRC=$WORK/go-src

mkdir -p "$WORK"

if [ ! -d "$SRC" ]; then
	echo "== cloning $GO_TAG into $SRC"
	git clone --depth 1 --branch "$GO_TAG" https://go.googlesource.com/go "$SRC"
fi

echo "== applying patches"
for p in "$REPO"/patches/*.patch; do
	echo "   $(basename "$p")"
	patch -p1 -d "$SRC" --forward --no-backup-if-mismatch < "$p"
done

echo "== building windows/amd64 toolchain (this takes ~1h on 4 vCPU)"
cd "$SRC/src"
GOOS=windows GOARCH=amd64 GOROOT_BOOTSTRAP="$GOROOT_BOOTSTRAP" ./make.bash

echo "== done"
ls -la "$SRC/bin/windows_amd64" "$SRC/pkg/tool/windows_amd64"
