# Builds the program from scratch: audio libraries + IndiesBuilder.exe
# Run: powershell -ExecutionPolicy Bypass -File build_win.ps1

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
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
    tar -xzf $tar -C $libs
    return $dir
}

$oggTar = Join-Path $libs "libogg.tar.gz"
$vorTar = Join-Path $libs "libvorbis.tar.gz"
Get-File "https://downloads.xiph.org/releases/ogg/libogg-1.3.5.tar.gz" $oggTar
Get-File "https://downloads.xiph.org/releases/vorbis/libvorbis-1.3.7.tar.gz" $vorTar

$oggSrc = Unpack $oggTar "libogg-1.3.5"
$vorSrc = Unpack $vorTar "libvorbis-1.3.7"

$oggBuild = Join-Path $libs "build-ogg"
if (-not (Test-Path (Join-Path $oggBuild "libogg.a"))) {
    Write-Host "Building libogg..."
    cmake -S $oggSrc -B $oggBuild -G Ninja -DCMAKE_BUILD_TYPE=Release
    cmake --build $oggBuild
}

$vorBuild = Join-Path $libs "build-vorbis"
if (-not (Test-Path (Join-Path $vorBuild "lib\libvorbis.a"))) {
    Write-Host "Building libvorbis..."
    cmake -S $vorSrc -B $vorBuild -G Ninja -DCMAKE_BUILD_TYPE=Release -DOGG_ROOT=$oggBuild
    cmake --build $vorBuild
    if (-not (Test-Path (Join-Path $vorBuild "lib"))) {
        New-Item -ItemType Directory -Force -Path (Join-Path $vorBuild "lib") | Out-Null
    }
    cmake --install $vorBuild --prefix $vorBuild
}

# Program icon: the resource file Windows needs is made from the app image.
$ico = Join-Path $root "ui\assets\app.ico"
$syso = Join-Path $root "rsrc_windows_amd64.syso"
if ((Test-Path $ico) -and -not (Test-Path $syso)) {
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
go build -trimpath -ldflags "-s -w -H windowsgui" -o IndiesBuilder.exe .
# Script version: prints progress in the command window.
go build -trimpath -ldflags "-s -w" -o IndiesBuilder-cli.exe .

Write-Host ""
Write-Host "Done: IndiesBuilder.exe (window) and IndiesBuilder-cli.exe (scripts)"
