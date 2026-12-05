# Indies Builder — user guide

Indies Builder turns downloaded song packs into `.indies` files that Smash Drums reads
directly. Everything happens on your own computer: the audio is processed locally, and the
app only goes online to look for cover art (and only when that option is on).

![The Build tab](img/window-build.png)

---

## 1. Before you start

- Windows 10 or 11, 64-bit.
- There is no installer. The app is a single file, `IndiesBuilder.exe`, which you can keep in
  any folder you like (the Desktop, a music drive, a USB stick).
- The internet is only needed for cover art. Without it everything still works — the cover
  then comes from the pack, or the app draws one.

## 2. First run

1. Put the app in its own folder and double-click it.
2. On first start it creates two folders next to itself:
   - `PACKS` — drop your downloaded packs here,
   - `OUTPUT` — finished songs appear here.
3. Press **BUILD ALL**. One song usually takes 2–4 seconds.

If the packs folder is empty, the queue is empty too — drop some packs in and press
**Rescan**.

You can also drag a pack, a folder, or several files at once onto the app window. They join
the same queue, even while the window is open, and finished files go to the folder set in
Settings.

The app always runs as a single window: clicking the icon again brings the open window to the
front instead of starting a second copy.

## 3. What counts as a pack

A pack is any of these:

| Pack type | Example |
| --- | --- |
| A plain folder with the song files | `Sonne\` |
| ZIP archive | `Sonne.zip` |
| RAR archive | `Sonne.rar` |
| 7z archive | `Sonne.7z` |
| A `.sng` file from a game | `Sonne.sng` |
| A console pack | `song.con`, `song.rb3con` |

You can mix all of them in `PACKS` — the app works out what each one is and ignores files it
does not recognise. An archive can also hold a whole album (several songs in subfolders, or
several `.sng` files); each song then becomes its own finished file.

The app understands packs from Clone Hero, YARG (including `song.yml` descriptions), Phase
Shift, Guitar Hero III / World Tour, Rock Band 1–3 and The Beatles: Rock Band. Console packs
work even when their audio is encrypted — the app unlocks it. The exception is PlayStation 3
packs (`.edat` files): for those, the app asks you for the `.con` version from Xbox 360 or a
`.sng` file instead.

Audio inside a pack can be OGG, OPUS, MP3 or FLAC; notes can be MIDI or `.chart`. Audio
decoding is built into the app, so nothing extra needs to be installed.

## 4. What gets built

Each pack becomes one `.indies` file in the output folder. Inside it:

- **music** — the instrument tracks mixed into a single stereo song, with headroom so the
  sound never clips,
- **four difficulties** — Easy, Normal, Hard and Extreme, built from the notes in the pack.
  If the pack only has one chart, the other three are generated from it, so all four are
  always filled,
- **song sections** — intro, verse, chorus and so on, which the game uses for its stage
  lighting,
- **cover art** — from the pack first, then from the internet, and finally drawn by the app;
  always a square 500×500 PNG so the game loads it reliably,
- **a short preview** — a 12-second clip the game plays on the song list (this can be turned
  off in Settings).

The `.indies` file is complete on its own: copy it to your headset, into the folder the game
reads custom songs from, and it appears in the game. No extra settings are needed.

## 5. Search & download tab

![The Search & download tab — places that share packs](img/window-sources.png)

This tab finds packs for you. Type a song, artist or game into **Search packs** and press
**Search**: the app asks two libraries at once — **RhythmVerse** and **Chorus Encore** — and
every result is shown as a card with cover art, artist, album, year, length, size and how many
other people downloaded it. A coloured tag at the top of each card says which library that
song comes from, so you always know where it is being fetched from. The line above the cards
counts them; if one library stays silent, that line says so and the results from the other
one are still shown.

Every card has two buttons:

- **Play a sample** — a short excerpt of the song so you can check that this is the one you
  mean. The player also carries a link to the full song on Spotify: it opens the Spotify
  program installed on your computer, already searching for that artist and title, and only
  when Spotify is missing does the same search open in your browser.
- **Download** (or **Open page** when the site only offers a page) — fetch the pack straight
  into your packs folder, ready for the Build tab. Files kept on Google Drive (single files
  and whole folders), MediaFire and shortened links are all pulled in for you; a result kept
  somewhere the app cannot reach offers **Open page** instead, and a line under the title says
  why. Packs from Chorus Encore arrive already unpacked as a `.sng` file, which the Build tab
  reads as-is.

Fetched songs are listed in **Downloads** with a progress bar; nothing in your packs folder is
replaced, a name that already exists gets a number added. That list is a record of what is
happening right now, not a diary: finished and failed entries disappear as soon as you start
a new search, and **Clear finished** wipes them at any moment.

The lower part of the tab remains a short list of places that share packs, with a one-line
description of each; clicking one of those cards opens the site in your browser.

## 6. Headset tab

![The Headset tab — the songs on the goggles and their memory](img/window-headset.png)

Plug the goggles in with the USB cable and open this tab. The picture and name of the headset
appear next to the connection status, so you can be sure the right one is plugged in — Quest 3,
Quest 3S, Quest 2, Quest Pro and Pico 4 are recognised; if the model cannot be read, the status
is shown without a picture rather than with a wrong one.

- **On the headset** lists the songs already on the goggles, with their size.
- **Waiting in the output folder** lists the songs built on this PC that are not on the goggles
  yet. **COPY TO HEADSET** copies them across, with a count as it goes.
- **Files on the headset** is the whole memory of the goggles: **Songs** jumps to the game's
  folder, **Memory card** to the card, **Everything** to the top. Click a folder to look inside,
  use the breadcrumb to go back up, and the bin next to a file deletes it — from the app,
  without Explorer.

Two other ways to move songs:

- In the **.indies Library** tab, tick the songs you want (the box at the top ticks all of
  them) and press **Send to headset**. Only the ticked songs are copied, and the button shows
  how many are waiting.
- **Show a copy in Explorer** copies the songs from the goggles into a normal folder on this PC
  and opens it in Windows, because Windows itself does not show the game's folder over the
  cable. The copy is for looking — deleting from it leaves the songs on the goggles.

If the goggles are unplugged while the tab is open, the status says so and the lists empty
themselves; plugging the cable back in brings everything back on its own.

## 7. Build tab

![The Build tab — queue, progress and activity log](img/window-build.png)

At the top you can see both folders (**Source** and **Output**). Clicking either card opens
that folder; the small link button beside it does the same.

When a newer version of the app has been published, a bar sits between the top of the window
and the queue: **"Version X is ready"** with an **UPDATE & RESTART** button. See
[section 9](#9-keeping-the-app-up-to-date).

Four tabs above the list sort the queue: **All**, **To build**, **Built** and **Skipped**,
each with a live count. **BUILD ALL** (or `Ctrl+B`) starts the work, **Rescan** re-reads the
packs folder, and **Stop** appears while a build is running. A progress bar and a counter
such as "Building 3 of 10" show how far along it is.

Every pack is a card in the queue, with its name, type (folder, archive, console pack) and
status. A finished song has a **Show file** button that opens the folder with the file
selected.

At the bottom is the **Activity log** — a running, plain-language account of what the app is
doing. Click it to expand the full record; it is the first thing to check if something goes
wrong. Only packs that are not built yet are converted; nothing in your packs folder is moved
or deleted.

## 8. Library tab

![The Library tab — built songs and the preview player](img/window-library.png)

The Library lists everything in the output folder: cover, artist, title, date and size. Click
a song to play the whole track from the player at the bottom of the window; the bar under
the artwork, and the one in the player, scrubs anywhere in the song. **Open folder** opens
the output folder in File Explorer, and **Refresh** re-reads it — handy when you add files
from somewhere else.

## 9. Settings tab

![The Settings tab — folders, build options and credits](img/window-settings.png)

| Option | What it changes |
| --- | --- |
| Packs folder | where the app looks for packs (this folder and its subfolders) |
| Finished files | where finished `.indies` files are written |
| Fetch missing artwork | lets the app look for covers online; off means only the pack's own cover or a drawn one |
| Embed song preview | adds or skips the short clip the game plays in its menus |
| Audio quality | 40–90% in the window (10–100 from the command line); higher means more detail and bigger files. The default is 60% |
| Version | shows the copy you are running, with a **Check for Updates** button |

Settings save themselves — there is no Save button. They live in `%APPDATA%\IndiesBuilder`
(`config.json`, plus `skipped.json` for packs the app could not read). Deleting those files
only restores the defaults and forgets which songs were already built.

## 10. Keeping the app up to date

![The update bar](img/window-update.png)

You never have to look for a new version yourself. Shortly after the window opens, the app asks
GitHub (the site the program is published on) whether something newer exists.

- **A bar appears at the top of the window** — "Version 1.5.0 is ready". One click on
  **UPDATE & RESTART** downloads the new program, swaps it in and reopens the app. Folders,
  settings and finished songs stay exactly where they are.
- **Nothing happens** when there is no newer version or no internet — the app just works as
  before.
- **Not now** (the small ✕ on the bar) hides it until the next start.
- **Settings → Check for a newer version** shows the copy you are running, a **Check for
  Updates** button for people who would rather press one, and — once a release is found — the
  same **Update & Restart** button, so nothing has to be found elsewhere.
- The version is also printed at the bottom of the sidebar.

The previous program is kept briefly as `IndiesBuilder.exe.old` and removed on the next start.
If a download is interrupted, the old program is left untouched and still works. The app must
live in a folder your account can write to — an update cannot replace a program inside
`C:\Program Files`, so keep the app in your own folder (Desktop, Documents, USB stick).

## 11. Reading the statuses

| Status | Meaning | What to do |
| --- | --- | --- |
| **Waiting** | the pack is in the queue | nothing — press **BUILD ALL** |
| **Built** | the song is finished | copy the file to your headset |
| **Skipped** | the pack's audio is locked or the pack has no usable chart/audio | get an unlocked version of the pack and press **Rescan**; the app remembers the verdict only while the pack file stays unchanged |
| **Building** | the pack is being converted right now | wait; **Stop** cancels the run |

Keyboard shortcuts: `Ctrl+B` starts a build, `Esc` closes the folder picker.

## 12. When something does not work

| Symptom | Cause and fix |
| --- | --- |
| The queue is empty | there are no packs in the chosen folder — pick another one with the **Source** card or in Settings |
| A pack shows **Skipped** | its audio is encrypted or the pack is incomplete; you need a different, unlocked version |
| A pack is skipped because its sound is cut short | the audio file inside lasts much less than the pack says the song runs, so the song would play too fast; download a complete copy of that pack |
| The app does not start | the "WebView2" Windows component is missing (it is part of Windows 11 and up-to-date Windows 10). Install "Microsoft Edge WebView2 Runtime" from Microsoft's website |
| Covers are not downloading | no internet, or **Fetch missing artwork** is off; songs are still built with a placeholder cover |
| A build takes a long time | large packs or high audio quality; lower **Audio quality** |
| The app cannot save a file | choose a folder your account can write to (Documents, another drive), not `C:\Program Files` |
| The song is not in the game | the file must be in the folder the game reads custom songs from; check that copying finished |
| The song plays too fast and the chart ends halfway | packs built before version 1.5 were taken from files whose sound is stored in several pieces per record; only the first piece was read, so the music was short and the game stretched it. Build the pack again with the current version — the notes were always right, only the sound was cut |
| The update bar does not appear | there is no newer version, or the app could not reach GitHub (offline, firewall). **Settings → Check for Updates** says which |
| The update fails or the version does not change | the app sits in a folder your account cannot write to, typically `C:\Program Files`; move the app to your own folder and run it from there |

## 13. Command line version

Next to the window version sits `IndiesBuilder-cli.exe` — the same tool, started from a
command prompt. It prints progress as it goes, which makes it useful for scripts and for
unattended overnight runs over a large folder.

```
IndiesBuilder-cli.exe                      build everything from the packs folder in Settings
IndiesBuilder-cli.exe -out D:\Finished     write to a chosen folder
IndiesBuilder-cli.exe -q 80                higher audio quality (10–100)
IndiesBuilder-cli.exe -no-covers           do not download covers from the internet
IndiesBuilder-cli.exe -no-preview          skip the song preview
IndiesBuilder-cli.exe -v                   show the program version
```

You can also pass packs directly:

```
IndiesBuilder-cli.exe "D:\Downloads\Sonne.zip" "D:\Downloads\Rammstein"
```

At the end it prints a summary: how many songs were built, how many were skipped, and how
long it took.

## 14. Privacy

The app never uploads your files and collects no data. The only things it sends online are
the question "do you know the cover for this song?" and the download of that image, and only
when **Fetch missing artwork** is enabled.

## 15. For the technical: building from source

Requirements: Go 1.21+, a C compiler (MinGW-w64), CMake and Ninja (to build the Vorbis/Opus
libraries kept in `_libs`).

```
powershell -ExecutionPolicy Bypass -File scripts/build_win.ps1 -RunTests
```

The script prepares the audio libraries and the Windows icon (from `icon.ico`), runs the tests
and then builds two versions: `IndiesBuilder.exe` (windowed, no console) and
`IndiesBuilder-cli.exe` (for scripts). The tests compile the audio part of the program, so they
can only run after the libraries exist — hence `-RunTests` inside the script rather than a bare
`go test` beforehand. `-LibsOnly` prepares the libraries and stops; `-LdFlags` passes extra
build flags (the release workflow stamps the version this way).

A short map of what sits where. The program's own code lives in `app/`, one small file per job;
the repository root keeps the documentation (`README.md`, `CHANGELOG.md`, `LICENSE`, `docs/`)
and the build scripts:

| Where | Role |
| --- | --- |
| `app/main.go` | program start, command line handling |
| `app/gui_*.go` | the window and the bridge between the page and the program |
| `app/pack_*.go` | recognising and unpacking packs |
| `app/convert*.go`, `app/midi_*.go`, `app/media*.go` | assembling a song: audio, notes, difficulties |
| `app/cover.go` | covers: from the pack, from the internet, drawn |
| `app/indies_*.go` | writing the `.indies` file |
| `app/settings.go` | settings and folders |
| `app/encore_search.go`, `app/rhythmverse_*.go` | looking songs up in the libraries and bringing them in |
| `app/spotify_open.go` | the Spotify button |
| `app/ui/` | the window itself (HTML page, styles, scripts) |
| `audio/` | decoding and re-encoding sound — a separate part with its own tests |

Everything the program needs at build time sits in `app/`: the icon, the window resources and
the test fixtures.

Tests: part of the build script (`-RunTests`), or `go test ./...` once the libraries in `_libs` are built.

## 16. Credits and trademarks

Made by **Rafał Brzozowski** — <https://github.com/rafalbrzozow-cyber> ·
<mailto:rafalbrzozow@gmail.com>. Pack sharing and help: the Smash Drums community on Discord,
<http://discord.smashdrums.com/>.

This tool is unofficial and is not affiliated with Harmonix or with the makers of Smash
Drums. The game's name, logo and artwork belong to their owners and are used only so the app
looks at home next to the game it was made for.
