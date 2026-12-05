# Indies Builder

**Turn custom song packs into `.indies` files that Smash Drums plays as they are.**

Indies Builder is a small Windows app for one job: you download a song pack, drop it on the
program, and get a finished song file for the game. No command lines, no audio editing, no
manual conversion steps. Music, drum notes, difficulties, artwork and the song preview are
all packed in for you — one song in, one `.indies` file out.

![The Build tab](docs/img/window-build.png)

## What it does

- **Reads the packs you already have** — folders, ZIP, RAR, 7z, `.sng`, and console packs
  (`.con`, `.rb3con`), including ones with locked audio.
- **Mixes the song for you** — instrument tracks are blended into one stereo track, with
  headroom so nothing clips.
- **Builds all four difficulties** — Easy, Normal, Hard and Extreme, generated from the
  notes in the pack. A pack with only one chart still gets all four.
- **Splits the song into sections** — intro, verse, chorus and so on, so the game's stage
  lights have something to follow.
- **Adds artwork** — from the pack first, then from the internet, then drawn by the app.
- **Adds a short preview** — the clip the game plays on the song list (can be turned off).
- **Finds new songs for you** — the Sources tab searches RhythmVerse and Chorus Encore at
  the same time, says which library every result comes from, and brings a pack into `PACKS`
  with one click — Google Drive folders and single `.sng` files included.
- **Plays any song in Spotify** — one button opens the track in the Spotify program, so you
  can hear the whole thing before you build it.
- **Works offline** — packs and building never touch the network; it is used only for
  searching, downloading, missing cover art and updates.
- **Remembers its work** — already-built songs are skipped, also after a restart, so a second
  run is instant.
- **Updates itself** — when a newer version is published, a bar at the top offers one click
  that installs it and reopens the app. No installer, no administrator rights.

## Quick start

1. Download `IndiesBuilder.exe` from the [Releases page](https://github.com/rafalbrzozow-cyber/Indies-Builder/releases) (or build it yourself — see below).
2. Run it. It creates a `PACKS` folder and an `OUTPUT` folder next to the program.
3. Put your packs in `PACKS` — or just drag a pack or a whole folder onto the window.
4. Press **BUILD ALL**. One song usually takes 2–4 seconds.
5. Copy the finished files from `OUTPUT` to the folder your game reads custom songs from.

Want packs and finished files somewhere else? Click the **Source** or **Output** card at the
top of the window, or use **Settings → Change**. The app remembers your choice.

Already have an older copy? It checks for a new version shortly after start and offers it in a
bar at the top of the window — one click replaces the program and reopens it. Folders and
settings are left exactly as they were.

Full instructions, screenshots and troubleshooting: **[docs/DOCUMENTATION.md](docs/DOCUMENTATION.md)**.

## Where the files land

| Folder | What is in it |
| --- | --- |
| `PACKS` (Source) | the packs you drop in; it is only read, never changed |
| `OUTPUT` (Output) | the finished `.indies` files, ready to copy to your headset |

Both folders can be pointed anywhere on your disk. Nothing is ever moved or deleted from
your packs folder.

## Supported packs

| Pack type | Example |
| --- | --- |
| A plain song folder | `Sonne\` |
| ZIP archive | `Sonne.zip` |
| RAR archive | `Sonne.rar` |
| 7z archive | `Sonne.7z` |
| `.sng` file (Clone Hero, YARG, Rock Band 3) | `Sonne.sng` |
| Console pack | `song.con`, `song.rb3con` |

Audio can be OGG, OPUS, MP3 or FLAC; notes can be MIDI or `.chart`. Packs from Clone Hero,
YARG, Phase Shift, Guitar Hero III / World Tour, Rock Band 1–3 and The Beatles: Rock Band
are recognised. A pack that holds a whole album produces one file per song.

## Finding new songs

The **Sources** tab is a search window over two public libraries at once — RhythmVerse and
Chorus Encore. Every result card carries a tag saying which library it comes from, so you
always know where it is fetched from; if one library stays silent, the line above the cards
says so and the other one's results are still shown. Each card has two buttons: **Play a
sample** — a short excerpt, with a link that opens the full song in the Spotify program —
and **Download**, which puts the pack into `PACKS` and into the queue. Google Drive files and
folders, MediaFire links and single `.sng` files are all handled for you, and finished or
failed downloads clear themselves when you start a new search.

## Screenshots

| Build | Library |
| --- | --- |
| ![Build tab](docs/img/window-build.png) | ![Library tab](docs/img/window-library.png) |
| ![Sources tab](docs/img/window-sources.png) | ![Settings tab](docs/img/window-settings.png) |

When a newer version is out, a bar appears above the queue:

![The update bar](docs/img/window-update.png)

## Two versions

| File | What it is for |
| --- | --- |
| `IndiesBuilder.exe` | the normal window version |
| `IndiesBuilder-cli.exe` | the same tool in a command window, for scripts and batch jobs |

## Building from source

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

Releases are built by GitHub Actions: pushing a tag like `v1.5.0` runs the same script with
`-LdFlags "-X main.AppVersion=1.5.0"`, attaches both programs to the release, and uses the
matching entry in `CHANGELOG.md` as the release description — which is what the built-in
updater downloads.

## Credits

Made by **Rafał Brzozowski**.

- GitHub: <https://github.com/rafalbrzozow-cyber>
- Email: <mailto:rafalbrzozow@gmail.com>
- Smash Drums community Discord: <http://discord.smashdrums.com/>

Bug reports, broken packs and ideas are always welcome. The Sources tab in the app lists
places to find custom packs.

## Trademarks

This is an **unofficial** project. It is **not affiliated with Harmonix** or with the makers
of Smash Drums. Game names, logos and artwork belong to their owners and are used only so the
app looks at home next to the game it was made for. The code is licensed under the terms in
[LICENSE](LICENSE).
