package main

// What the buttons do: open a folder, build packs, stop a build.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) openPath(path string) {
	if path == "" {
		return
	}
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		path = filepath.Dir(path)
	}
	openFolder(path)
}

// openLink opens an external link in the default browser or mail app.
func (a *App) openLink(url string) {
	openExternal(url)
}

// openSpotify opens the song in the Spotify program when the computer has one,
// already searching for it, and in the browser when it does not.
func (a *App) openSpotify(query string) {
	target := spotifyTarget(query, spotifyInstalled())
	if target == "" {
		return
	}
	if !strings.HasPrefix(target, "spotify:") {
		a.openLink(target)
		return
	}
	if err := startSpotify(target); err != nil {
		// Spotify would not take the link; the website plays the same song.
		a.openLink(spotifyTarget(query, false))
	}
}

func (a *App) convertAll() {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return
	}
	var queue []string
	for _, p := range a.packs {
		if p.State != "done" {
			queue = append(queue, p.Path)
		}
	}
	a.busy = true
	a.stopAsk = false
	a.mu.Unlock()
	a.push()
	go a.run(queue)
}

func (a *App) convertOne(path string) {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return
	}
	a.busy = true
	a.stopAsk = false
	a.mu.Unlock()
	a.push()
	go a.run([]string{path})
}

func (a *App) stop() {
	a.mu.Lock()
	a.stopAsk = true
	a.mu.Unlock()
	a.addLog("Stopping after the current song…")
}

// run converts a queue of packs, one after another, and says how it went.
// It waits for any other conversion to finish first: "Download and install"
// converts in the background and the output folder must not be hit twice.
func (a *App) run(queue []string) {
	a.convMu.Lock()
	defer a.convMu.Unlock()
	opt := ConvertOptions{FetchCovers: a.settings.FetchCovers, KeepPreview: a.settings.KeepPreview, Quality: a.settings.Quality}
	if err := os.MkdirAll(a.settings.OutputDir, 0o755); err != nil {
		a.addLog(fmt.Sprintf("Cannot create the output folder: %v", err))
	}
	done, skipped := 0, 0
	total := len(queue)
	a.mu.Lock()
	a.runTotal = total
	a.runDone = 0
	a.mu.Unlock()
	a.push()
	for _, path := range queue {
		a.mu.Lock()
		stop := a.stopAsk
		a.mu.Unlock()
		if stop {
			break
		}
		name := filepath.Base(path)
		a.setPack(path, "working", "converting…")
		a.addLog("Converting " + name)
		results, err := convertPackAll(path, a.settings.OutputDir, opt, func(line string) {
			a.addLog(name + ": " + line)
			a.setPack(path, "working", line)
		})
		// One more song of this build is behind us, whether it worked or not.
		a.mu.Lock()
		a.runDone++
		a.mu.Unlock()
		if err != nil {
			skipped++
			a.notePackFailed(path, err)
			continue
		}
		done += len(results)
		a.notePackDone(path, results)
	}
	if a.skips != nil {
		saveSkipStore(a.skips)
	}
	a.mu.Lock()
	a.busy = false
	a.mu.Unlock()
	switch {
	case total == 0:
		a.addLog("Nothing to do — every song in the list is already done")
	case done == 0 && skipped > 0:
		a.addLog(fmt.Sprintf("Nothing was saved. Skipped: %s", odmiana(skipped, "song", "songs", "songs")))
	default:
		a.addLog(fmt.Sprintf("Done: %s, skipped: %s", odmiana(done, "song", "songs", "songs"), odmiana(skipped, "song", "songs", "songs")))
	}
	a.push()
}
