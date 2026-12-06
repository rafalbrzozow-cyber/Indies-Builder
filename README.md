<p align="center">
  <a href="https://www.buymeacoffee.com/rafbrzoz">
    <img src="https://img.shields.io/badge/Buy%20Me%20a%20Coffee-rafbrzoz-FFDD00?style=for-the-badge&logo=buymeacoffee&logoColor=black" alt="Buy Me a Coffee">
  </a>
</p>

<p align="center">
  Indies Builder is free and stays free. If it saves you time, you can buy me a coffee —<br>
  every cup goes into new song sources, more pack formats and updates.
</p>

---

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
- **Finds new songs for you** — the Search & download tab asks RhythmVerse and Chorus Encore
  at the same time, says which library every result comes from, and brings a pack into `PACKS`
  with one click — Google Drive folders and single `.sng` files included.
- **Puts the songs on the goggles** — the Headset tab shows what the headset already holds,
  copies the waiting songs across the USB cable, and lets you look through — and clean up —
  the whole memory of the goggles without leaving the app.
- **Knows which goggles are plugged in** — the model is read over the cable and its picture
  is shown next to the connection status, in the sidebar and in the Headset tab.
- **Plays any song in Spotify** — one button opens the track in the Spotify program, so you
  can hear the whole thing before you build it.
- **Works offline** — packs and building never touch the network; it is used only for
  searching, downloading, missing cover art and updates.
- **Remembers its work** — already-built songs are skipped, also after a restart, so a second
  run is instant.
- **Updates itself** — when a newer version is published, a bar at the top offers one click
  that installs it and reopens the app. No installer, no administrator rights.

Every tab slides in when you switch to it, so you always see which part of the app you are in.

## Quick start

1. Download `IndiesBuilder.exe` from the [Releases page](https://github.com/rafalbrzozow-cyber/Indies-Builder/releases).
2. Run it. It creates a `PACKS` folder and an `OUTPUT` folder next to the program.
3. Put your packs in `PACKS` — or just drag a pack or a whole folder onto the window.
4. Press **BUILD ALL**. One song usually takes 2–4 seconds.
5. Plug the goggles in with the USB cable, open the **Headset** tab and press
   **COPY TO HEADSET** — the finished songs go straight to the game on the headset. You can
   also copy the files from `OUTPUT` yourself, as before.

Want packs and finished files somewhere else? Click the **Source** or **Output** card at the
top of the window, or use **Settings → Change**. The app remembers your choice.

Already have an older copy? It checks for a new version shortly after start and offers it in a
bar at the top of the window — one click replaces the program and reopens it. Folders and
settings are left exactly as they were.

Full instructions, screenshots and troubleshooting: **[docs/DOCUMENTATION.md](docs/DOCUMENTATION.md)**.

## The Headset tab

Plug the goggles in with the USB cable and the tab does the rest:

| What you see | What it is for |
| --- | --- |
| The picture and name of the goggles | shows which headset is connected, so you always copy to the right one |
| **On the headset** | every song already on the goggles, with its size |
| **Waiting in the output folder** | the songs built on this PC that are not on the goggles yet |
| **COPY TO HEADSET** | copies the waiting songs across, with a running count |
| **Files on the headset** | the memory of the goggles, folder by folder — open one to look inside, and delete files you no longer need |

One more way to move songs:

- In the **Library** tab, tick the songs you want (or all of them with the box at the top) and
  press **Send to headset** — only the ticked ones are copied.

If the program cannot tell which headset is plugged in, it shows the status without a picture
rather than the wrong one.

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

The **Search & download** tab is a search window over two public libraries at once — RhythmVerse and
Chorus Encore. Every result card carries a tag saying which library it comes from, so you
always know where it is fetched from; if one library stays silent, the line above the cards
says so and the other one's results are still shown. Each card has three buttons: **Play a
sample** — a short excerpt, with a link that opens the full song in the Spotify program —
**Download**, which puts the pack into `PACKS` and into the queue, and **Download and
install**, which does the same and then copies the finished songs onto the plugged-in goggles in
one go; with no headset on the cable the downloads row says plainly that nothing was sent and
why. Google Drive files and
folders, MediaFire links and single `.sng` files are all handled for you, and finished or
failed downloads clear themselves when you start a new search.

## Screenshots

| Build | Library |
| --- | --- |
| ![Build tab](docs/img/window-build.png) | ![Library tab](docs/img/window-library.png) |

| Headset | Search & download |
| --- | --- |
| ![Headset tab](docs/img/window-headset.png) | ![Search tab](docs/img/window-sources.png) |

![Settings tab](docs/img/window-settings.png)

When a newer version is out, a bar appears above the queue and offers to fetch it.

## Two versions

| File | What it is for |
| --- | --- |
| `IndiesBuilder.exe` | the normal window version |
| `IndiesBuilder-cli.exe` | the same tool in a command window, for scripts and batch jobs |

## Credits

Made by **Rafał Brzozowski**.

- GitHub: <https://github.com/rafalbrzozow-cyber>
- Email: <mailto:rafalbrzozow@gmail.com>
- Smash Drums community Discord: <http://discord.smashdrums.com/>
- Buy me a coffee: <https://www.buymeacoffee.com/rafbrzoz>

Bug reports, broken packs and ideas are always welcome. The Search & download tab in the app
lists places to find custom packs. If the program saves you time, the button at the very top
of this page is the easiest way to say thanks.

## Trademarks

This is an **unofficial** project. It is **not affiliated with Harmonix** or with the makers
of Smash Drums. Game names, logos and artwork belong to their owners and are used only so the
app looks at home next to the game it was made for. The code is licensed under the terms in
[LICENSE](LICENSE).
