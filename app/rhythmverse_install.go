package main

// "Download and install": one click in the search list fetches a pack, converts
// it, and copies its songs onto the goggles. Converting always finishes — when
// the headset cannot take the songs, they stay in the output folder and the row
// says why, so nothing is lost and nothing is half-done.

import (
	"fmt"
	"path/filepath"
)

// installDownloaded converts the pack that just arrived and puts every song it
// holds on the goggles. The Downloads row keeps running until it has an answer.
func (a *App) installDownloaded(hit ChartHit, packPath string) {
	a.convMu.Lock()
	opt := ConvertOptions{FetchCovers: a.settings.FetchCovers, KeepPreview: a.settings.KeepPreview, Quality: a.settings.Quality}
	results, err := convertPackAll(packPath, a.settings.OutputDir, opt, func(line string) {
		a.addLog(filepath.Base(packPath) + ": " + line)
		a.setPack(packPath, "working", line)
	})
	a.convMu.Unlock()
	if err != nil {
		a.notePackFailed(packPath, err)
		a.setDownload(hit.FileID, "error", "Saved in the packs folder, but it cannot be converted — "+err.Error()+".", false)
		return
	}
	a.notePackDone(packPath, results)
	a.addLog("Converted " + filepath.Base(packPath) + " for the goggles")

	// Look at the cable now: a reading from before the conversion would lie.
	forgetGoggles()
	state := a.goggles()
	var sendErr error
	if state.Ready {
		for _, r := range results {
			if sendErr = a.sendSong(filepath.Base(r.OutPath)); sendErr != nil {
				break
			}
		}
	}
	note, sent := installNote(results, state, sendErr)
	a.addLog("Download and install: " + note)
	a.setDownload(hit.FileID, "done", note, sent)
}

// installNote is the sentence the Downloads row ends with: what happened after
// converting, and — when nothing went across — the reason the headset page
// already states, so the owner reads the same words in both places.
func installNote(results []*ConvertResult, state GogglesState, sendErr error) (string, bool) {
	if sendErr != nil {
		return "Converted and saved in the output folder — nothing sent. " + sendErr.Error() + ".", false
	}
	if state.Ready {
		if len(results) == 1 {
			return "Converted and sent to the goggles — " + filepath.Base(results[0].OutPath) + " is ready in Smash Drums.", true
		}
		return fmt.Sprintf("%d songs converted and sent to the goggles — they are ready in Smash Drums.", len(results)), true
	}
	why := state.Detail
	if why == "" {
		why = "the goggles are not ready."
	}
	return "Converted and saved in the output folder — nothing sent. " + why, false
}
