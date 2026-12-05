# Building Indies Builder from source

For developers. Users do not need any of this — download `IndiesBuilder.exe` from the
[Releases page](https://github.com/rafalbrzozow-cyber/Indies-Builder/releases).

Requirements: Go 1.21+, MinGW-w64 (gcc), CMake and Ninja.

```
powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1
```

The script fetches and builds the audio libraries (Vorbis/Opus, kept in `_libs`), prepares
the app icon, and produces both programs in the repository root.

The program's own code lives in `app/`, one small file per job; the repository root keeps the
documentation — `README.md`, `CHANGELOG.md`, `LICENSE`, `docs/` — and the build scripts.

The tests only compile once those audio libraries exist, so they are run by the same script
rather than by hand:

```
powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1 -RunTests
powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1 -LibsOnly
```

`-RunTests` runs `go test ./...` right after the libraries are ready and before the programs
are built — the release build does the same. `-LibsOnly` prepares the libraries and stops.

Releases are built by GitHub Actions: pushing a tag like `v1.5.1` runs the same script with
`-LdFlags "-X main.AppVersion=1.5.1"`, attaches both programs to the release, and uses the
matching entry in `CHANGELOG.md` as the release description — which is what the built-in
updater downloads.
