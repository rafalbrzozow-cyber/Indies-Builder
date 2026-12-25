# Changelog

All notable changes to Indies Builder, newest first.

## 1.5.10 — December 2026

- **A pack whose notes gradually slide away from the music is now put back on the beat while it converts.**
  Some packs were written for one tempo while the recording slowly sags or climbs, so the first bars feel
  right and by the end every note is seconds away from the music. The program now follows the recording's
  own beat and re-times the chart onto it, then checks the result before saving: the line in the build log
  says the notes were re-timed and that they fall on the music. A song whose timing was already right is
  left exactly as it was, and anything that does not hold up to that check is kept as before.

## 1.5.9 — December 2026

- **The program checks every song's beat map against the pack's own notes and repairs it on its own.**
  Right after the song's timing is worked out, it is held against the clock inside the pack — for a
  pack with a notes file (MIDI) — and whenever the two disagree, the timing is taken straight from
  that file. Songs whose notes used to land half a second beside the music now arrive on the beat
  without anyone noticing anything was ever wrong; this also covers a pack whose tempo sits outside
  the file's first track.
- **Songs from a pack that opens with a very fast count-in start on the beat.** Those opening beats
  were stretched out to most of a second, so every note in the song landed about half a second late.
- **A pack that asks for its notes to come earlier than the sound no longer loses the song's
  opening.** The program used to cut the first moments of the music; now it lays a moment of silence
  in front of it instead, so nothing is clipped and the notes still line up.
- **"Show more" lays the next results under the ones already on screen.** Clicking it used to mix the
  fresh rows into the first list and sort everything again, so the list had to be read from the top
  a second time. Now the new page lands at the bottom as its own sorted batch and the rows already
  being read stay exactly where they were. Picking another order in the sort box, or Clear filters,
  still tidies the whole loaded list.

## 1.5.8 — December 2026

- **Filters over the song search.** Below the search box sits a row of boxes: genre (built from what
  actually came back), decade, length (the same shelves RhythmVerse uses), and which site the chart
  came from — and every one of them works on Chorus Encore rows exactly as on RhythmVerse ones.
  "Only rows I can download here" hides charts whose file has to be fetched by hand, and Clear
  filters puts everything back.
- **More ways to order the results.** Title A–Z (as before) or Z–A, artist A–Z or Z–A, newest or
  oldest, shortest or longest. Charts the site did not date or time stay at the end of those lists
  instead of crowding the top.
- Each search row now shows the song's genre and the charter's name, so the sorting has something to
  work with.

## 1.5.7 — December 2026

- **The library has a search box.** Type a few letters of a song or artist and the grid narrows as you
  type; a "Clear search" button brings everything back. Ticking songs keeps working across searches.
- **Three ways to look at the library.** Tiles (as before), Small — a tighter grid with shorter
  covers — and List, one line per song with its cover, size and date. The program remembers the
  choice for the next start.
- **Deleting built songs.** Tick the songs and press Delete: the .indies files go from the output
  folder, the queue stops calling those packs finished, and the waiting list on the Headset tab
  updates. Files already copied to the goggles stay on the goggles — the confirmation says so.

## 1.5.6 — December 2026

- **The build count moves again.** While a batch was building, the line above the progress bar
  stayed at "Building 1 of 40" from the first song to the last — it counted the songs converting at
  that moment, and there is only ever one. It now counts the songs finished in this build, so it
  climbs "Building 2 of 40", "Building 3 of 40"…, and the bar follows that same build from 0 to
  100 % instead of jumping straight to 90 % because of songs built earlier.

## 1.5.5 — December 2026

- **Packs that ask for a timing shift now play in step.** Some packs carry a line in their own
  description saying their notes sit a little away from the music — Avatar — Don't Go In The Forest
  asked for two seconds. The converter ignored that line, so the drums and the song ran beside each
  other for the whole track. The notes now move exactly as far as the pack asks, and a pack that
  asks for no shift is converted exactly as before.
- **Every song is now checked against its own sound.** After converting, the program measures where
  the drum notes fall against the music and says so in the log: "notes fall on the music", or a
  warning naming how far off they look. A pack that declares a shift is corrected; a pack that does
  not is only flagged, never moved on the program's own judgement — a song's repeating pattern can
  look like an offset (an official track and a well-known rip both measure about a second "off"
  while playing correctly), and moving a good song would be worse than a warning.

## 1.5.4 — December 2026

- **The headset counter is readable now.** The menu row "Headset" showed how many songs still wait
  for the goggles, but the number was squeezed into the thin orange bar and came out cut in half.
  It now sits in its own small rounded chip, clearly apart from the row's edge and the orange bar,
  and it disappears when nothing is waiting.
- **Everything from 1.5.3 is inside** (song titles lose their colour codes).

## 1.5.3 — December 2026

- **Song titles lose their colour codes.** A pack can colour its title the way the old console
  did, and the code used to ride into the file name and into the game — a song showed up as
  "Aespa — color=#FF00A2Dramacolor". Titles now read as plain words ("Aespa — Drama") in the
  output folder and on the goggles.
- **Everything from 1.5.2 is inside**, so a program updating straight from 1.5.1 gets the
  full-length notes and the one-click download and install in the same download.

## 1.5.2 — December 2026

- **Download and install, in one click.** A second button next to **Download** fetches the pack,
  converts it and copies the songs onto the plugged-in goggles without another click. With no
  headset on the cable — or no Smash Drums on it — the downloads row says plainly that nothing was
  sent and why, and the songs stay converted in the output folder.
- **Songs no longer stop after the first minute or so.** Some packs hide a marker at the very
  start of their notes file; the program skipped the line that says how finely the file counts
  time, fell back to its own count, and squeezed every note into 40% of the song. Those packs
  now keep their full length — the last note of *Architects — A Match Made in Heaven* lands at
  3:47 of a 3:50 track instead of 1:28.
- **Notes rebuilt from a MIDI file keep the file's own clock**, so packs that count 192 steps
  per beat (instead of 480) are no longer compressed either.
- **A song without a sample says so in a toast.** The sentence used to sit at the very bottom of
  the results, below the last row, where a long list hid it; now it pops up over the window the
  moment the sample cannot be found.
- **Songs and Memory card open real folders.** Both buttons used to open the shortcut the
  headset keeps for its own storage, which lists as one line and reads as an empty folder; they
  now open the songs folder and the memory card itself, and the trail starts at **Memory card**
  rather than at the system's own corners.
- **The room-left line tells the truth.** It read the top of the headset, a small system area
  that says "0 free" even on a healthy device, and now reads the memory card — 277G free of
  449G on a Quest 3.
- **The folder list is three times taller**, so a folder with a few dozen songs is readable
  without scrolling in a slot.

## 1.5.1 — December 2026

- **A Headset tab, with the songs on the goggles in it.** Plug the goggles in and the tab shows
  what the headset already holds and what is still waiting in the output folder, and a single
  button copies the waiting songs across — one row per song, with the count going up as it
  goes. The sidebar card opens the tab.
- **The goggles say what they are.** The model is read over the USB cable — Quest 3, Quest 3S,
  Quest 2, Quest Pro, Pico 4 — and its picture is shown next to the connection status, in the
  sidebar and in the Headset tab. Unknown goggles get no picture rather than a wrong one.
- **The whole memory of the goggles, folder by folder.** **Files on the headset** opens the
  songs folder, the memory card or everything, walks into folders with a breadcrumb, and
  deletes what is no longer needed — from the app, without Explorer.
- **Send the songs you pick.** In the **.indies Library** tab, tick the songs you want (or all
  of them with the box at the top) and press **Send to headset** — only the ticked ones are
  copied, and the button counts them.
- **A way to see the songs without the app.** The songs sit in a normal folder on the headset
  that Windows does not open over the USB cable, so the Headset tab is the place to look at
  them — and **Files on the headset** walks the whole memory.
- **Every tab slides in.** Switching tabs fades and lifts the content into place, in the
  sidebar's four other tabs as well as Build and Library, and it replays on every switch.
- **A song that cannot be heard says so in the player.** The answer appears where the music
  would have been — same bar, same cover, same close button — instead of a notice in the far
  corner, and it stays until another song is asked for. Starting another song clears it at once.
- **The sample says what it is.** The bar marks the thirty seconds as a sample and shows how
  long the whole song is, so nobody is left wondering why the music stops.
- **Results come back sorted by song title**, A to Z, so the same song from both libraries
  sits side by side and the list can be read straight down.
- **The tab is now called Search & download**, with the search at the top — it is the part of
  the program that earns its keep. The built-file list is called **.indies Library**.
- **The README talks about the program, not the build.** It now explains the Headset tab,
  what each tab is for and how to work the app, and carries a coffee button at the top.

## 1.5.0 — December 2026

- **Two libraries in one search.** The Sources tab now asks RhythmVerse and Chorus Encore at
  the same time: artist, album, year, length, size, cover art and how many people downloaded
  it, one card per song, with pages to leaf through. A coloured tag on every card names the
  library it comes from, the line above the list counts both, and a library that stays silent
  is reported there instead of emptying the list.
- **Listen before you build.** Every result plays a short sample, and the player opens the
  full song in the Spotify program on the computer — already searching for that artist and
  title — falling back to the Spotify website only when the program is missing.
- **One click into the packs folder.** **Download** brings the pack straight in, ready for the
  Build tab — including files kept on Google Drive (single files and **whole folders**, which
  land as a ready pack folder), MediaFire, shortened links and Chorus Encore's own `.sng`
  packs. Results kept somewhere the app cannot reach say why and offer **Open page** instead.
  A downloads list shows live progress, a name that already exists gets a number, and nothing
  already in the packs folder is touched.
- **The downloads list empties itself.** Finished and failed entries clear when a new search
  starts, and **Clear finished** wipes them at any moment — the list only shows what is being
  fetched now.
- **Songs keep their real length.** Some source files store the sound in several pieces per
  record and only the first piece was read, so the music came out short and the game played it
  fast while the notes stayed put. Every piece is read now, and a check in the build refuses a
  song whose sound does not match the length the source declares.
- **A restart no longer starts over.** The program remembers which packs already have a
  finished song in the output folder, so opening the window again shows that work as done
  instead of offering to convert it a second time.
- **Tidier under the hood.** The program's code now lives in the `app/` folder, one small file
  per job, while the repository root keeps the documentation — the same behaviour, easier to
  follow and to extend.

## 1.4.3 — December 2026

- **The install button also lives in Settings.** That panel could announce a new version and
  offer only *Check for Updates*; the same **Update & Restart** button the bar at the top
  carries now appears next to the message and vanishes when there is nothing to install.

## 1.4.2 — December 2026

- **The app updates itself.** Shortly after start it asks GitHub for the newest release; when
  there is one, a bar at the top says "Version X is ready" and **UPDATE & RESTART** installs it
  and reopens the program. Settings, folders and finished songs are untouched, and an
  interrupted download leaves the old program in place and working.
- **Version panel in Settings** — the copy you are running, plus a **Check for Updates** button
  for people who would rather press one.
- **Songs keep the whole band.** Packs that keep the finished mix in one file next to the
  separate instruments used to come out with a single guitar and nothing else; the app now
  hears the difference between a finished mix and one instrument, and mixes the instruments
  when that is what the pack has (for example *A Like Supreme*).
- **Easy difficulty is never empty.** Packs that shipped one chart got an empty Easy level,
  which stopped the game on load — for example *Don't Go In The Forest*. Easy is now built
  from the notes the pack carries, the way Normal and Hard already were.
- **Fresh documentation and screenshots** — README, user guide, all four tabs and the update
  bar; the build instructions now say how the tests fit in.

## 1.4 — December 2026

- **New desktop interface.** A single window with four tabs — Build, Library, Sources and
  Settings — a queue of track cards, a live activity log and a preview player.
- **Dark theme.** A new look built around Smash Drums colours: dark background, gold accents
  and artwork on every card.
- **Inline audio decoding.** Vorbis and Opus decoding is now part of the app, so separate
  Vorbis/Opus tools no longer have to be installed alongside it.
- **Batch builds.** Drop a pack, a folder or a whole archive and build everything at once,
  with a progress bar, a counter and a **Stop** button.
- **English interface.** All buttons, statuses and messages are in English.
- **Real app icon.** The window's own icon — title bar, taskbar and the small logo in
  the sidebar — now shows the Smash Drums badge instead of the blank system placeholder.
- **Cleaner type.** One text face everywhere, so numbers, labels and counters no longer
  look like terminal output; the log drawer keeps its fixed-width font.
- **Square album covers.** Library artwork is no longer cropped top and bottom.

## 1.3 — December 2026

- Fixed songs that froze the game or refused to load — among them "Don't Go In The Forest"
  and "The Dirt I'm Buried In". The app now fills in everything the game expects, even when
  a pack had only one difficulty:
  - all four difficulties are always filled (Easy, Normal, Hard, Extreme),
  - the tempo map ends several beats after the last note, on whole beats — it used to stop
    mid-fraction, which made the game lose the beat or stall,
  - every song gets phases (intro, chorus, ending); without them the game has nothing to show
    in its lighting and can lock up,
  - the audio is always named in the song description, so the game never has to guess,
  - the cover is always a square 500×500 PNG — a JPEG from the pack used to stall loading,
  - the song preview is exactly 12 seconds, mono, at standard quality.
- Notes are aligned to a sixteenth-note grid, without duplicates, at most two at a time and
  without a flood of hi-hats — in other words, playable on drums.
- Harder and easier difficulties are generated automatically from the most detailed chart
  when a pack only had one.
- Fixed easy charts in packs that did not have one.

## 1.2 — December 2026

- Support for `.sng` files (the newer pack format from Clone Hero, YARG and Rock Band 3),
  including `.sng` files inside a ZIP.
- Song details are also read from `song.yml` (YARG packs) when there is no `song.ini`.
- An archive holding a whole album (several songs in subfolders, or several `.sng` files) now
  produces one file per song instead of one random file.
- Two songs with the same name no longer overwrite each other.
- Mac system junk (`__MACOSX`, dot-files) no longer breaks song detection.
- Rock Band 3 packs — including those with encrypted audio — are now read and converted;
  previously they were skipped.
- PlayStation 3 packs (`.edat` files) now come with clear advice on where to get a version
  that works.

## 1.1 — December 2026

- New look in Smash Drums colours: dark background, gold accents, coloured badges and a
  poster in the queue card.
- Full Polish names for buttons, statuses and messages. *(Since replaced by the English
  interface.)*
- A progress bar with a "3 of 10 songs" counter and a clear **Stop** button.
- A fourth stat on the queue card: how many packs are waiting.
- **Library** tab: tiles with cover art, search and a preview player.
- **Settings** tab: folders, covers from the internet, song preview, audio quality.
- Packs with locked audio are skipped with a readable explanation instead of an error.
- The app remembers finished songs, so a second run does not redo them.
- It also remembers packs with locked audio and shows them as skipped straight away.
- One window only: clicking the icon again brings the open window forward, and dropped files
  land in the same list.

## 1.0 — November 2026

- First version: turns packs (folder, ZIP, RAR, 7z, console packs) into `.indies` files.
- Four difficulties, song sections, cover art and a song preview.
- A window version and a version for scripts (`IndiesBuilder-cli.exe`).
