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

func (a *App) run(queue []string) {
	opt := ConvertOptions{FetchCovers: a.settings.FetchCovers, KeepPreview: a.settings.KeepPreview, Quality: a.settings.Quality}
	if err := os.MkdirAll(a.settings.OutputDir, 0o755); err != nil {
		a.addLog(fmt.Sprintf("Cannot create the output folder: %v", err))
	}
	done, skipped := 0, 0
	total := len(queue)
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
		if err != nil {
			skipped++
			msg := err.Error()
			a.setPack(path, "skipped", msg)
			a.addLog(name + ": skipped — " + msg)
			a.setSkip(path, msg)
			continue
		}
		done += len(results)
		res := results[0]
		var size int64
		var notes []string
		for _, r := range results {
			size += r.Size
			notes = append(notes, fmt.Sprintf("%s: %s", filepath.Base(r.OutPath), countsText(r.Notes)))
		}
		message := filepath.Base(res.OutPath)
		if len(results) > 1 {
			message = fmt.Sprintf("%d songs from one pack", len(results))
		}
		a.mu.Lock()
		for i := range a.packs {
			if a.packs[i].Path == path {
				a.packs[i].State = "done"
				a.packs[i].Message = message
				a.packs[i].Out = res.OutPath
				a.packs[i].Size = size
				a.packs[i].Notes = strings.Join(notes, " | ")
				a.packs[i].Seconds = fmt.Sprintf("%.0f s", res.Seconds)
			}
		}
		a.mu.Unlock()
		if a.memory != nil {
			for _, r := range results {
				a.memory.remember(path, filepath.Base(r.OutPath))
			}
		}
		a.clearSkip(path)
		a.push()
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
