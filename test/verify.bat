@echo off
rem Verification suite for the Windows 7 Go toolchain.
rem Run this on the Windows 7 machine, from a directory containing test\probe.
rem Expected: go1.27.4, exit code 0 for every step, every probe line "ok".

setlocal
if "%GOROOT%"=="" set "GOROOT=C:\goroot-win7"
set "PATH=%GOROOT%\bin;%PATH%"

echo == go version
go version || goto :fail

echo == go env
go env GOROOT GOVERSION GOOS GOARCH || goto :fail

echo == building the standard library
pushd "%GOROOT%\src"
go build std || goto :fail
popd

echo == standard library tests
pushd "%GOROOT%\src"
go test -short -count=1 sync sync/atomic os/exec path/filepath io bufio ^
	crypto/rand crypto/tls crypto/x509 encoding/json net/http net/url ^
	strings bytes regexp archive/zip compress/flate fmt sort math || goto :fail
popd

echo == compatibility probe
pushd "%~dp0probe"
go build -o probe.exe . || goto :fail
probe.exe || goto :fail
popd

echo == ALL CHECKS PASSED
exit /b 0

:fail
echo == FAILED (exit code %ERRORLEVEL%)
exit /b 1
