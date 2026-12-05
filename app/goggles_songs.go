package main

// Reading the song list that sits on the headset. The helper prints a detailed
// listing; this file turns those lines into records the window can draw.

import (
	"os"
	"path/filepath"
	"strings"
)

// HeadsetSong is one .indies file already on the goggles.
type HeadsetSong struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	When  string `json:"when"`
	Local string `json:"local"`
}

// parseSongTable reads the helper's detailed listing. A line looks like:
//
//	-rw-r--r-- 1 shell ext_data_rw 13605633 2026-12-02 19:59 10,000 Days (Wings Pt 2).indies
//
// so the size is the fifth word, the date and hour the sixth and seventh, and
// the name is everything after them — names may contain spaces.
func parseSongTable(out string) []HeadsetSong {
	var songs []HeadsetSong
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "total ") {
			continue
		}
		words := strings.Fields(line)
		if len(words) < 8 {
			continue
		}
		name := strings.Join(words[7:], " ")
		if !strings.HasSuffix(strings.ToLower(name), ".indies") {
			continue
		}
		var size int64
		for _, ch := range words[4] {
			if ch < '0' || ch > '9' {
				size = 0
				break
			}
			size = size*10 + int64(ch-'0')
		}
		songs = append(songs, HeadsetSong{
			Name: name,
			Size: size,
			When: words[5] + " " + words[6],
		})
	}
	return songs
}

// songsFromHelper asks the headset for its folder listing.
func songsFromHelper(adb, serial string) ([]HeadsetSong, error) {
	out, err := runAdb(adb, "-s", serial, "shell", "ls", "-l", smashFolder)
	if err != nil {
		return nil, err
	}
	return parseSongTable(out), nil
}

// outputSongs lists the finished songs in the output folder — the ones that can
// be copied to the headset.
func outputSongs(dir string) []HeadsetSong {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var songs []HeadsetSong
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".indies") {
			continue
		}
		item := HeadsetSong{Name: e.Name(), Local: filepath.Join(dir, e.Name())}
		if info, err := e.Info(); err == nil {
			item.Size = info.Size()
			item.When = info.ModTime().Format("2006-01-02 15:04")
		}
		songs = append(songs, item)
	}
	return songs
}

// missingSongs picks what is in the output folder but not yet on the headset.
// A name already there is skipped, whatever its size — the owner can replace
// it by sending again only after it was removed from the goggles.
func missingSongs(local, onHeadset []HeadsetSong) []HeadsetSong {
	have := make(map[string]bool, len(onHeadset))
	for _, s := range onHeadset {
		have[strings.ToLower(s.Name)] = true
	}
	var out []HeadsetSong
	for _, s := range local {
		if !have[strings.ToLower(s.Name)] {
			out = append(out, s)
		}
	}
	return out
}

// safeSongName guards the copy: only a plain file name from the output folder
// may be sent, so a wrong value cannot point somewhere else on the disk.
func safeSongName(name string) bool {
	if name == "" || name != filepath.Base(name) {
		return false
	}
	if strings.ContainsAny(name, "\r\n\x00") {
		return false
	}
	return strings.HasSuffix(strings.ToLower(name), ".indies")
}
