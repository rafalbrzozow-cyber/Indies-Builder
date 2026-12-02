# Buduje program od zera: biblioteki dzwiekowe + IndiesBuilder.exe
# Uruchom: powershell -ExecutionPolicy Bypass -File build_win.ps1

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $root

$libs = Join-Path $root "_libs"
New-Item -ItemType Directory -Force -Path $libs | Out-Null

function Get-File($url, $dest) {
    if (Test-Path $dest) { return }
    Write-Host "Pobieram $url"
    Invoke-WebRequest -Uri $url -OutFile $dest
}

function Unpack($tar, $name) {
    $dir = Join-Path $libs $name
    if (Test-Path $dir) { return $dir }
    Write-Host "Rozpakowuje $name"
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
    Write-Host "Buduje libogg..."
    cmake -S $oggSrc -B $oggBuild -G Ninja -DCMAKE_BUILD_TYPE=Release
    cmake --build $oggBuild
}

$vorBuild = Join-Path $libs "build-vorbis"
if (-not (Test-Path (Join-Path $vorBuild "lib\libvorbis.a"))) {
    Write-Host "Buduje libvorbis..."
    cmake -S $vorSrc -B $vorBuild -G Ninja -DCMAKE_BUILD_TYPE=Release -DOGG_ROOT=$oggBuild
    cmake --build $vorBuild
    if (-not (Test-Path (Join-Path $vorBuild "lib"))) {
        New-Item -ItemType Directory -Force -Path (Join-Path $vorBuild "lib") | Out-Null
    }
    cmake --install $vorBuild --prefix $vorBuild
}

Write-Host "Buduje program..."
$env:CGO_ENABLED = "1"
$env:CC = "gcc"
go build -trimpath -ldflags "-s -w" -o IndiesBuilder.exe .

Write-Host ""
Write-Host "Gotowe: IndiesBuilder.exe"
