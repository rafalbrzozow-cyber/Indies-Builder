# Builds the program from scratch: audio libraries + IndiesBuilder.exe
# Run from anywhere:  powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1
# Extra build flags (the release workflow passes the version this way):
#   powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1 -LdFlags "-X main.AppVersion=1.3.0"
# Audio libraries only, without building the program (tests need them first):
#   powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1 -LibsOnly
# Run the tests once the audio libraries are in place, before building:
#   powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1 -RunTests

param(
    [string]$LdFlags = "",
    [switch]$LibsOnly,
    [switch]$RunTests
)

$ErrorActionPreference = "Stop"
# The script sits in scripts/; the program itself is one level up, in the repo root.
$root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
Set-Location $root

$libs = Join-Path $root "_libs"
New-Item -ItemType Directory -Force -Path $libs | Out-Null

function Get-File($url, $dest) {
    if (Test-Path $dest) { return }
    Write-Host "Downloading $url"
    Invoke-WebRequest -Uri $url -OutFile $dest
}

function Unpack($tar, $name) {
    $dir = Join-Path $libs $name
    if (Test-Path $dir) { return $dir }
    Write-Host "Unpacking $name"
    # tar and its gzip helper read "C:\..." (or "C:/...") as a host name, so
    # run from the folder and pass bare file names.
    Push-Location $libs
    try {
        tar -xzf (Split-Path -Leaf $tar) -C .
    } finally {
        Pop-Location
    }
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path $dir)) {
        throw "Could not unpack $name."
    }
    return $dir
}

$oggTar = Join-Path $libs "libogg.tar.gz"
$vorTar = Join-Path $libs "libvorbis.tar.gz"
Get-File "https://downloads.xiph.org/releases/ogg/libogg-1.3.5.tar.gz" $oggTar
Get-File "https://downloads.xiph.org/releases/vorbis/libvorbis-1.3.7.tar.gz" $vorTar

$oggSrc = Unpack $oggTar "libogg-1.3.5"
$vorSrc = Unpack $vorTar "libvorbis-1.3.7"

# When gcc is announced from outside (the release build does this), CMake has
# to use the same compiler as Go — otherwise the audio libraries are built for
# a different toolchain and refuse to link.
$pickCC = @()
if ($env:CMAKE_C_COMPILER) { $pickCC += "-DCMAKE_C_COMPILER=$env:CMAKE_C_COMPILER" }
if ($env:CMAKE_CXX_COMPILER) { $pickCC += "-DCMAKE_CXX_COMPILER=$env:CMAKE_CXX_COMPILER" }

# These library sources are old and ask for a very old CMake. Current CMake
# refuses that unless it is told to keep the old behaviour.
$policy = "-DCMAKE_POLICY_VERSION_MINIMUM=3.5"

function Invoke-CMake([string[]]$cmd) {
    & cmake @cmd
    if ($LASTEXITCODE -ne 0) {
        throw "CMake failed: cmake $($cmd -join ' ')"
    }
}

$oggBuild = Join-Path $libs "build-ogg"
if (-not (Test-Path (Join-Path $oggBuild "libogg.a"))) {
    Write-Host "Building libogg..."
    $oggArgs = @("-S", $oggSrc, "-B", $oggBuild, "-G", "Ninja", "-DCMAKE_BUILD_TYPE=Release", $policy) + $pickCC
    Invoke-CMake $oggArgs
    Invoke-CMake @("--build", $oggBuild)
}
# libvorbis looks for ogg's headers and library in installed fashion, so the
# built library has to be laid out that way next to its build folder.
if (-not (Test-Path (Join-Path $oggBuild "include\ogg\ogg.h"))) {
    Invoke-CMake @("--install", $oggBuild, "--prefix", $oggBuild)
}

$vorBuild = Join-Path $libs "build-vorbis"
if (-not (Test-Path (Join-Path $vorBuild "lib\libvorbis.a"))) {
    Write-Host "Building libvorbis..."
    $vorArgs = @("-S", $vorSrc, "-B", $vorBuild, "-G", "Ninja", "-DCMAKE_BUILD_TYPE=Release", "-DOGG_ROOT=$oggBuild", $policy) + $pickCC
    Invoke-CMake $vorArgs
    Invoke-CMake @("--build", $vorBuild)
}

$opusTar = Join-Path $libs "opus.tar.gz"
Get-File "https://downloads.xiph.org/releases/opus/opus-1.4.tar.gz" $opusTar
$opusSrc = Unpack $opusTar "opus-1.4"

$opusBuild = Join-Path $libs "build-opus"
if (-not (Test-Path (Join-Path $opusBuild "libopus.a"))) {
    Write-Host "Building libopus..."
    $opusArgs = @("-S", $opusSrc, "-B", $opusBuild, "-G", "Ninja", "-DCMAKE_BUILD_TYPE=Release", "-DOPUS_BUILD_PROGRAMS=OFF", "-DOPUS_BUILD_TESTING=OFF", "-DBUILD_SHARED_LIBS=OFF", $policy) + $pickCC
    Invoke-CMake $opusArgs
    Invoke-CMake @("--build", $opusBuild)
}

if ($LibsOnly) {
    Write-Host "Audio libraries ready."
    exit 0
}

# The tests compile the same code as the build, including the audio part that
# needs the libraries above, so they only make sense once those are in place.
if ($RunTests) {
    Write-Host "Running tests..."
    go test ./...
    if ($LASTEXITCODE -ne 0) {
        throw "Tests failed."
    }
}

# The program's own files live in app/; the repo root keeps the documentation.
$app = Join-Path $root "app"

# Program icon: the resource file Windows needs is made from app/icon.ico and
# has to sit next to the program's files; it is remade whenever the icon is
# newer than the resource.
$ico = Join-Path $app "icon.ico"
$syso = Join-Path $app "rsrc_windows_amd64.syso"
$needIcon = (Test-Path $ico) -and (-not (Test-Path $syso) -or (Get-Item $ico).LastWriteTime -gt (Get-Item $syso).LastWriteTime)
if ($needIcon) {
    $rsrc = Join-Path (go env GOPATH) "bin\rsrc.exe"
    if (-not (Test-Path $rsrc)) {
        Write-Host "Installing the icon tool..."
        go install github.com/akavel/rsrc@latest
    }
    & $rsrc -ico $ico -o $syso
}

Write-Host "Building the program..."
$env:CGO_ENABLED = "1"
$env:CC = "gcc"

# Window version: no black console window next to the program.
go build -trimpath -ldflags "-s -w -H windowsgui $LdFlags" -o IndiesBuilder.exe ./app
# Script version: prints progress in the command window.
go build -trimpath -ldflags "-s -w $LdFlags" -o IndiesBuilder-cli.exe ./app

Write-Host ""
Write-Host "Done: IndiesBuilder.exe (window) and IndiesBuilder-cli.exe (scripts)"
