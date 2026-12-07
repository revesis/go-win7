#!/bin/bash
# Rebuild just the Windows tool binaries from an already-built patched tree.
#
# Iterating with build/build.sh costs ~1h because cmd/dist runs `bootstrap -a`.
# This script reuses the in-tree host go (bin/go) and cmd/dist's exact flags, so
# a patch iteration is a few minutes once the build cache is warm.
set -euo pipefail

REPO=$(cd "$(dirname "$0")/.." && pwd)
SRC=${SRC:-$REPO/work/go-src}
CACHE=${GOCACHE:-$REPO/.gocache}

cd "$SRC/src"
export GOROOT="$SRC"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GO111MODULE=off GOENV=off
export GOFLAGS="-trimpath -ldflags=-w -gcflags=cmd/...=-dwarf=false"
export GOCACHE
mkdir -p "$GOCACHE"

for t in asm cgo compile cover fix link preprofile vet; do
	echo "== cmd/$t"
	"$SRC/bin/go" build -o "$SRC/pkg/tool/windows_amd64/$t.exe" "cmd/$t"
done
echo "== cmd/gofmt, cmd/go"
"$SRC/bin/go" build -o "$SRC/bin/windows_amd64/gofmt.exe" cmd/gofmt
"$SRC/bin/go" build -o "$SRC/bin/windows_amd64/go.exe" cmd/go
echo "== done — run build/package.sh to package"
