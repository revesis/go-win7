#!/bin/bash
# Assemble the distributable Windows 7 Go tree and the release archives.
#
#   SRC=/path/to/patched/go-src build/package.sh
#
# The layout mirrors an official Go distribution; the extra patches/ and docs/
# directories carry the provenance of the Windows 7 port.
set -euo pipefail

REPO=$(cd "$(dirname "$0")/.." && pwd)
SRC=${SRC:-$REPO/work/go-src}
OUT=${OUT:-$REPO/out}
NAME=go1.27.4-win7-windows-amd64
DIST=$OUT/go1.27.4-win7

[ -x "$SRC/bin/windows_amd64/go.exe" ] || {
	echo "no windows toolchain in $SRC — run build/build.sh first" >&2
	exit 1
}

rm -rf "$DIST"
mkdir -p "$DIST"/bin "$DIST"/pkg/tool/windows_amd64 "$DIST"/pkg/include "$DIST"/src

cp "$SRC"/bin/windows_amd64/go.exe "$SRC"/bin/windows_amd64/gofmt.exe "$DIST"/bin/
cp "$SRC"/pkg/tool/windows_amd64/*.exe "$DIST"/pkg/tool/windows_amd64/
# Assembler headers: without pkg/include every `go build` fails on .s files.
cp "$SRC"/pkg/include/* "$DIST"/pkg/include/
cp "$SRC"/VERSION "$SRC"/LICENSE "$SRC"/PATENTS "$SRC"/go.env "$DIST"/

# Standard library sources (needed by the go command, and for `go test std`).
rsync -a --exclude '.git' "$SRC"/src/ "$DIST"/src/

# Provenance.
cp -r "$REPO"/patches "$REPO"/docs "$REPO"/test "$DIST"/
cp "$REPO"/README.md "$DIST"/README.md

cd "$OUT"
rm -f "$NAME".zip "$NAME".tar.gz
( cd "$DIST" && zip -qr9 "../$NAME.zip" . )
tar czf "$NAME.tar.gz" -C "$DIST" .
sha256sum "$NAME.zip" "$NAME.tar.gz" | tee "$NAME.sha256"
ls -la "$OUT"/"$NAME".*
