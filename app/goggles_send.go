package main

// Copying finished songs from the output folder to the headset.

import (
	"fmt"
	"os"
	"path/filepath"
)

// HeadsetList is what the headset view draws: the state of the cable, the songs
// already on the goggles, and the ones from the output folder still waiting.
type HeadsetList struct {
	State   GogglesState  `json:"state"`
	Songs   []HeadsetSong `json:"songs"`
	Missing []HeadsetSong `json:"missing"`
	Problem string        `json:"problem"`
}

// headsetList reads the cable and both song lists in one go.
func (a *App) headsetList() HeadsetList {
	state := a.goggles()
	out := HeadsetList{State: state, Songs: []HeadsetSong{}, Missing: []HeadsetSong{}}
	local := outputSongs(a.settings.OutputDir)
	if !state.Ready {
		// Even unplugged, the window can show what would be sent.
		out.Missing = local
		out.Problem = state.Detail
		return out
	}
	songs, err := songsFromHelper(findAdb(), state.Serial)
	if err != nil {
		out.Missing = local
		out.Problem = "The headset did not answer — check the cable or the Wi-Fi link, then try again."
		return out
	}
	out.Songs = songs
	out.Missing = missingSongs(local, songs)
	return out
}

// sendSong copies one finished song from the output folder to the headset.
// The window calls it once per song, so it can show how far it has got.
func (a *App) sendSong(name string) error {
	if !safeSongName(name) {
		return fmt.Errorf("that file name cannot be sent")
	}
	state := a.goggles()
	if !state.Ready {
		return fmt.Errorf("%s", state.Title)
	}
	local := filepath.Join(a.settings.OutputDir, name)
	if _, err := os.Stat(local); err != nil {
		return fmt.Errorf("the song is no longer in the output folder")
	}
	if _, err := runAdb(findAdb(), "-s", state.Serial, "push", local, smashFolder+"/"); err != nil {
		return fmt.Errorf("the headset refused the file — check the connection and try again")
	}
	forgetGoggles()
	a.addLog("Sent to the headset: " + name)
	return nil
}
