# Go 1.27.4 for Windows 7 SP1 (x64)

A source build of the official Go 1.27.4 toolchain that **runs on Windows 7 SP1 x64**
and produces executables that Windows 7 can load. Upstream dropped Windows 7 support in
Go 1.21, and since Go 1.26 the toolchain does not even start on it: every binary is
stamped with a Windows 10 requirement in its PE header, and the runtime's entropy source
does not exist on Windows 7. Both are fixed here with a three-patch series against the
unmodified `go1.27.4` tag. No language or standard-library behaviour is changed, nothing
is downgraded.

Prebuilt packages (`zip` / `tar.gz`, containing the toolchain, the standard library
sources and the patch series) are attached to the releases of this repository.

## Verified on Windows 7 SP1 x64

Test machine: Windows 7 Ultimate SP1 (6.1.7601), 8 vCPU, KB2999226 (UCRT) installed.

| Check | Result |
| --- | --- |
| `go version` | `go version go1.27.4 windows/amd64` |
| `go env GOROOT` | `C:\goroot-win7` |
| PE header of a generated exe | `OSver=6.1 SubsysVer=6.1` |
| `go build std` (whole standard library) | exit 0 |
| `go build` / `go run` / `go mod tidy` / `go vet` / `gofmt` | exit 0 |
| `go test -short` — 25 std packages | all `ok` |
| probe: crypto/rand, RSA, x509, TLS(https), net/http, os.Root, os/user, os/exec, TCP echo, timers, 1 MiB file IO, GC | all `ok` |
| cgo via MinGW-w64 `gcc` | builds, runs, `GetVersionExA` → `6.1 build 7601` |

## Install

    :: unpack the release archive to C:\goroot-win7
    set "GOROOT=C:\goroot-win7"
    set "PATH=C:\goroot-win7\bin;%PATH%"
    go version

`go.exe` locates its `GOROOT` from its own path, so a plain directory is enough — no MSI
and no registry writes. For cgo, put MinGW-w64's `bin` directory on `PATH`.

## What the patches do

| Patch | File | Why |
| --- | --- | --- |
| `0001` | `src/cmd/link/internal/ld/pe.go` | The linker stamps `10.0` into `MajorOperatingSystemVersion` / `MajorSubsystemVersion`. The Windows 7 loader rejects such images with `ERROR_BAD_EXE_FORMAT` ("not a valid Win32 application"). Stamped as `6.1` instead. |
| `0002` | `src/runtime/os_windows.go` | The runtime seeds its global RNG from `bcryptprimitives!ProcessPrng` (Windows 10 1803+). Windows 7 ships `bcryptprimitives.dll` **without** that export, so the pointer stays nil and `readRandom` calls address 0. Falls back to `bcrypt!BCryptGenRandom` (`BCRYPT_USE_SYSTEM_PREFERRED_RNG`, Vista+). |
| `0003` | `src/internal/syscall/windows/rand_prng_windows.go` (new), `src/crypto/internal/sysrand/rand_windows.go` | `crypto/rand` uses the same missing export and panics via `LazyProc.Addr()`. Same fallback; availability is resolved once so `crypto/rand.Read` stays allocation-free. |

The runtime's static import list only references Vista/7-safe kernel32 entry points, and
`os.Root` / `os.Remove` / symlinks already contain documented downlevel fallbacks, so
nothing else needs touching.

## Build from scratch

    git clone --depth 1 --branch go1.27.4 https://go.googlesource.com/go
    cd go && for p in ../patches/*.patch; do patch -p1 < "$p"; done
    cd src && GOOS=windows GOARCH=amd64 GOROOT_BOOTSTRAP=/usr/lib/go ./make.bash

See [docs/BUILD.md](docs/BUILD.md) for the packaging layout, the fast incremental
rebuild used while iterating, and the deployment steps to a Windows 7 machine.

## Known limitations

A handful of standard-library *tests* fail on Windows 7. They are pre-existing Go-on-Win7
gaps, reproducible with an unmodified official Go 1.25.7 on the same machine — see
[docs/WIN7-COMPAT.md](docs/WIN7-COMPAT.md). Normal programs (HTTP/TLS clients and
servers, CLIs, database drivers) are unaffected.

## License

The Go source, the patch series and the build tooling are covered by Go's BSD-3-Clause
license; see [LICENSE](LICENSE).
