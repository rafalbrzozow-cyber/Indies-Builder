package main

// Copying songs to the headset, and bringing a copy of what is there back to
// this PC so the owner can look at it in the ordinary Windows folder window.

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
	CopyDir string        `json:"copyDir"`
}

// headsetCopyDir is the folder on this PC where a copy of the headset songs
// lands. It is a real folder, so the owner can open it in Windows.
func headsetCopyDir() string {
	base := logDir()
	if base == "" {
		return ""
	}
	return filepath.Join(base, "songs-from-headset", "Indies")
}

// headsetList reads the cable and both song lists in one go.
func (a *App) headsetList() HeadsetList {
	state := a.goggles()
	out := HeadsetList{State: state, Songs: []HeadsetSong{}, Missing: []HeadsetSong{}, CopyDir: headsetCopyDir()}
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
		out.Problem = "The headset did not answer — unplug and plug the cable back in, then try again."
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
		return fmt.Errorf("the headset refused the file — check the cable and try again")
	}
	forgetGoggles()
	a.addLog("Sent to the headset: " + name)
	return nil
}

// saveHeadsetCopy pulls everything from the headset into a folder on this PC
// and answers its path, so the window can open it in Windows.
func (a *App) saveHeadsetCopy() (string, error) {
	state := a.goggles()
	if !state.Ready {
		return "", fmt.Errorf("%s", state.Title)
	}
	dir := headsetCopyDir()
	if dir == "" {
		return "", fmt.Errorf("no place on this PC to keep the copy")
	}
	holding := filepath.Dir(dir)
	os.RemoveAll(holding)
	if err := os.MkdirAll(holding, 0o755); err != nil {
		return "", fmt.Errorf("the copy folder could not be made")
	}
	// The helper copies the folder itself, so its name must be the one expected.
	if _, err := runAdb(findAdb(), "-s", state.Serial, "pull", smashFolder, holding); err != nil {
		return "", fmt.Errorf("the headset refused to send the songs — check the cable")
	}
	if _, err := os.Stat(dir); err != nil {
		return "", fmt.Errorf("the songs did not arrive on this PC")
	}
	a.addLog("Saved a copy of the headset songs in " + dir)
	return dir, nil
}
