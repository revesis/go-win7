# Windows 7 compatibility notes

## Why Go 1.27.4 does not run on Windows 7 out of the box

Upstream's release notes say "Windows 10 or later"; in practice that surfaces as two
hard failures, both observable on a stock Windows 7 SP1 x64 machine.

### 1. The PE header says "Windows 10"

`src/cmd/link/internal/ld/pe.go` contains

    PeMinimumTargetMajorVersion = 10
    PeMinimumTargetMinorVersion = 0

and the linker copies those values into both `MajorOperatingSystemVersion` and
`MajorSubsystemVersion` of the PE optional header. The Windows 7 loader refuses any image
whose subsystem version is higher than the running OS:

    C:\> go.exe version
    'go.exe' is not recognized as an internal or external command ...
    PS> Start-Process .\go.exe version
    ERR: This command cannot be run due to the error: %1 is not a valid Win32 application.

CreateProcess returns `ERROR_BAD_EXE_FORMAT` (193). Setting the pair to `6 / 1` makes the
headers read `OSver=6.1 SubsysVer=6.1`, which Windows 7 accepts, and Windows 10/11 accept
6.1 images as well — the value is a minimum, not a requirement.

### 2. The runtime's entropy source does not exist

`loadOptionalSyscalls()` in `src/runtime/os_windows.go` does

    bcryptPrimitives := windowsLoadSystemLib(bcryptprimitivesdll)
    _ProcessPrng = windowsFindfunc(bcryptPrimitives, []byte("ProcessPrng\000"))

`ProcessPrng` was added in Windows 10 version 1803. Windows 7 *does* have
`C:\Windows\System32\bcryptprimitives.dll` (297,984 bytes on SP1), but the export is
missing, so `windowsFindfunc` returns nil and `readRandom`, called from `randinit` during
runtime startup, calls address 0. Every Go program dies before `main`.

Check it on the machine:

    C:\> findstr /i /c:"ProcessPrng" %windir%\System32\bcryptprimitives.dll
    (no match)

The fallback is `bcrypt!BCryptGenRandom` with `BCRYPT_USE_SYSTEM_PREFERRED_RNG` (0x2),
available since Windows Vista. Note the different return convention: `ProcessPrng`
returns BOOL (non-zero = success), `BCryptGenRandom` returns `NTSTATUS` (0 = success).

`crypto/rand` takes a separate path (`internal/syscall/windows.ProcessPrng`, a `LazyProc`
that panics on a missing export), hence patch 0003. Its availability check must be cached
in a package-level variable: calling `LazyProc.Find()` per read allocates an error value
and fails `crypto/rand`'s `TestAllocations` (`allocs = 4, want 0`).

### 3. Nothing else needs patching

* the runtime's static import table only lists Vista/7-safe kernel32 entry points
  (`GetQueuedCompletionStatusEx`, `CreateWaitableTimerExW`, `RaiseFailFastException`, …);
* `NtCreateWaitCompletionPacket` (Windows 10) is already treated as optional;
* `os.Root` / `os.Remove` / `os.Symlink` already carry downlevel fallbacks for
  `OBJ_DONT_REPARSE`, `FILE_DISPOSITION_*_EX` and the `SYMBOLIC_LINK_FLAG_ALLOW_UNPRIVILEGED_CREATE`
  behaviour;
* `GetTempPath2W` (Windows 11) and `GetSystemTimePreciseAsFileTime` (Windows 8) are only
  used through lazy lookups with fallbacks.

## Standard-library test failures on Windows 7 (pre-existing)

These are *test* failures, not toolchain failures. They reproduce identically with an
unmodified official Go 1.25.7 installed on the same machine, so they come from Go's
Windows 7 support gap rather than from this port.

| Package | Test | Cause |
| --- | --- | --- |
| `net` | `TestFileError`, `TestFileConn`, `TestFileListener`, `TestFilePacketConn` | error unwrapping sees a `windows.NTStatus` layer; associating a socket/file handle with an external IOCP is a Windows 8+ behaviour (`The parameter is incorrect`). Consequence: `net.FileConn` / `net.FileListener` do not work on Windows 7. |
| `net` | `TestUDPZeroByteBuffer` | a zero-length UDP datagram read never completes on Windows 7; the test hangs. |
| `os` | `TestStatConsole` | the SSH session used for testing has no console (`CONIN$` cannot be opened). Not platform specific. |
| `os` | `TestRoot*` symlink cases | creating symlinks needs `SeCreateSymbolicLinkPrivilege` (administrator) on Windows 7. |
| `os` | `TestReadDirNoFileID` | `GetFileInformationByHandleEx(FileIdBothDirectoryInfo)` reports `ERROR_INVALID_PARAMETER` in the simulated no-file-ID case. |
| `os` | `TestFileWriteFdRace`, `TestFileAssociatedWithExternalIOCP` | synchronous file handles may only be associated with an IOCP from Windows 8 onwards. |
| `time` | tz-data-dependent tests | needs zoneinfo: build with `-tags=timetzdata` or set `ZONEINFO`. |

Everything else in the standard library that was exercised — `sync`, `sync/atomic`,
`crypto/rand`, `crypto/tls`, `crypto/x509`, `encoding/json`, `net/http`, `net/url`,
`os/exec`, `path/filepath`, `io`, `bufio`, `strings`, `bytes`, `regexp`, `archive/zip`,
`compress/flate`, `fmt`, `sort`, `math`, `math/bits`, `text/template`, `unicode/utf8`,
`context`, `errors` — passes.

## Testing gotcha: ephemeral-port exhaustion looks like a network bug

Windows 7 has ~16k ephemeral ports and closed loopback connections stay in `TIME_WAIT`
for two minutes. A stress loop that opens thousands of connections in a few seconds
exhausts them, and *every* subsequent dial — including from later runs — fails with

    dial tcp 127.0.0.1:PORT: connectex: Only one usage of each socket address
    (protocol/network address/port) is normally permitted.

Check `netstat -an | findstr TIME_WAIT` before blaming the toolchain; 16k entries means
wait ~2 minutes.
