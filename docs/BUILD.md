# Building the Windows 7 Go toolchain

Everything is cross-built on Linux (or any host with a Go >= 1.25 bootstrap toolchain);
the resulting `go.exe`, `compile.exe`, `link.exe` … are Windows executables.

## 1. Fetch and patch

    git clone --depth 1 --branch go1.27.4 https://go.googlesource.com/go
    cd go
    for p in ../patches/*.patch; do patch -p1 < "$p"; done

`go.googlesource.com` serves git directly; `dl.google.com` and the `+archive/*.tar.gz`
endpoint redirect to `www.google.com` and are usually unreachable from build hosts.

## 2. Full build (authoritative)

    cd src
    GOOS=windows GOARCH=amd64 GOROOT_BOOTSTRAP=/usr/lib/go ./make.bash

Takes ~55 minutes on 4 vCPU. `cmd/dist` runs `bootstrap -a`, i.e. it rebuilds the world
every time (its build cache is discarded), so this is the slow path. Output:

    bin/windows_amd64/go.exe, bin/windows_amd64/gofmt.exe
    pkg/tool/windows_amd64/{asm,cgo,compile,cover,fix,link,preprofile,vet}.exe
    pkg/include/*.h            (assembler headers)
    bin/go                     (host binary — normal for a cross build)

## 3. Fast incremental rebuild (for patch iterations)

`make.bash` is too slow to iterate on. Use the in-tree host `bin/go` with the exact flags
`cmd/dist` uses (`GOFLAGS=-trimpath -ldflags=-w -gcflags=cmd/...=-dwarf=false`):

    cd go/src
    export GOROOT=$PWD/.. GOOS=windows GOARCH=amd64 CGO_ENABLED=0 GO111MODULE=off
    export GOFLAGS="-trimpath -ldflags=-w -gcflags=cmd/...=-dwarf=false"
    for t in asm cgo compile cover fix link preprofile vet; do
        ../bin/go build -o ../pkg/tool/windows_amd64/$t.exe cmd/$t
    done
    ../bin/go build -o ../bin/windows_amd64/gofmt.exe cmd/gofmt
    ../bin/go build -o ../bin/windows_amd64/go.exe cmd/go

`build/build.sh` and `build/incremental-build.sh` wrap the two paths.

Note: do not try to compile-check a pristine tree with a distro-packaged Go of the same
version but different build flags — the tool IDs differ and every package fails with
`compile: version "go1.27.4" does not match go tool version "go1.27.4-X:…"`. Use the
tree's own `bin/go`.

## 4. Package

    build/package.sh          # -> out/go1.27.4-win7-windows-amd64.zip and .tar.gz

Layout of the archive (this is exactly what the release ships):

    bin/go.exe  bin/gofmt.exe
    pkg/tool/windows_amd64/*.exe
    pkg/include/*.h
    src/            (standard library + runtime sources, patched)
    VERSION  go.env  LICENSE  PATENTS
    patches/, docs/ (provenance)

**`pkg/include` must be present.** Without `textflag.h`, every `go build` fails with
`#include: open <GOROOT>\pkg\include\textflag.h: The system cannot find the path
specified`, because packages with `.s` files need the assembler headers.

## 5. Deploy to Windows 7

    scp out/go1.27.4-win7-windows-amd64.tar.gz user@win7:go.tar.gz
    ssh user@win7 'C:\cygwin64\bin\gzip.exe -df C:\Users\user\go.tar.gz'
    ssh user@win7 'C:\cygwin64\bin\tar.exe --force-local -xf C:\Users\user\go.tar -C C:/goroot-win7'

Cygwin's `tar` needs `--force-local` (otherwise `C:` is parsed as an rsh host) and cannot
exec `gzip` through its `-z` wrapper on this machine — decompress with `gzip.exe` first.
Alternatively unzip it with PowerShell's `Expand-Archive`.

## 6. Verify

Copy `test/probe` to the Windows 7 machine and run `test/verify.bat`:

    go version                 -> go1.27.4 windows/amd64
    go build std               -> exit 0
    go test -short …           -> all ok
    test/probe/probe.exe       -> every line "ok", no "FAIL"
