package main

// Looking around inside the headset: the same kind of file list Windows shows,
// but read over the cable. The owner can walk through the whole memory of the
// goggles and remove anything that sits in its shared storage.

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// HeadsetEntry is one line in that list: a file or a folder.
type HeadsetEntry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
	When string `json:"when"`
}

// HeadsetFolder is one folder of the headset, ready for the window to draw.
type HeadsetFolder struct {
	Path      string         `json:"path"`
	Parent    string         `json:"parent"`
	Entries   []HeadsetEntry `json:"entries"`
	Free      string         `json:"free"`
	Problem   string         `json:"problem"`
	CanDelete bool           `json:"canDelete"`
}

// headsetFiles lists one folder of the headset. An empty name means the shared
// memory, which is where the songs and the game's own files live.
func (a *App) headsetFiles(where string) HeadsetFolder {
	state := a.goggles()
	clean, err := cleanHeadsetPath(where)
	if err != nil {
		return HeadsetFolder{Problem: err.Error()}
	}
	if !state.Ready {
		return HeadsetFolder{Path: clean, Problem: state.Title, CanDelete: false}
	}
	adb, serial := findAdb(), state.Serial
	out, err := runAdb(adb, "-s", serial, "shell", "ls -la -- "+shellQuote(clean))
	if err != nil && strings.TrimSpace(out) == "" {
		return HeadsetFolder{Path: clean, Parent: parentHeadsetPath(clean), Problem: "The headset did not answer — check the cable.", CanDelete: deletablePath(clean)}
	}
	folder := HeadsetFolder{
		Path:      clean,
		Parent:    parentHeadsetPath(clean),
		Entries:   parseFileTable(out),
		Free:      headsetFreeSpace(adb, serial, clean),
		CanDelete: deletablePath(clean),
	}
	if folder.Entries == nil {
		folder.Entries = []HeadsetEntry{}
	}
	if strings.Contains(out, "No such file") || strings.Contains(out, "Permission denied") {
		folder.Problem = "That place cannot be opened."
		folder.Entries = []HeadsetEntry{}
	}
	return folder
}

// headsetDelete removes one file or one whole folder from the goggles.
func (a *App) headsetDelete(where string) error {
	state := a.goggles()
	clean, err := cleanHeadsetPath(where)
	if err != nil {
		return err
	}
	if !state.Ready {
		return fmt.Errorf("%s", state.Title)
	}
	if !deletablePath(clean) {
		return fmt.Errorf("Only the headset's own memory can be changed.")
	}
	if _, err := runAdb(findAdb(), "-s", state.Serial, "shell", "rm -rf -- "+shellQuote(clean)); err != nil {
		return fmt.Errorf("The headset refused to delete it — try again.")
	}
	a.addLog("Deleted on the headset: " + clean)
	forgetGoggles()
	return nil
}

// cleanHeadsetPath keeps every request inside a real place on the goggles: an
// absolute path, no line breaks, no way to climb out with dot-dot.
func cleanHeadsetPath(where string) (string, error) {
	where = strings.TrimSpace(where)
	if where == "" {
		// "Songs" means the folder the game itself reads: that is the one place
		// people actually want, and asking the headset for "/sdcard" instead
		// only ever shows a shortcut, not a folder with anything in it.
		return smashFolder, nil
	}
	if !strings.HasPrefix(where, "/") || strings.ContainsAny(where, "\x00\r\n") {
		return "", fmt.Errorf("That place cannot be opened.")
	}
	return path.Clean(where), nil
}

// deletablePath says where deleting is allowed: the shared storage of the
// headset, and never the storage root itself.
func deletablePath(where string) bool {
	if where == "/sdcard" || where == "/storage" || where == "/storage/emulated" || where == "/storage/emulated/0" {
		return false
	}
	return strings.HasPrefix(where, "/sdcard/") || strings.HasPrefix(where, "/storage/")
}

// parentHeadsetPath is the folder one step up, or empty at the very top.
func parentHeadsetPath(where string) string {
	if where == "/" || where == "" {
		return ""
	}
	return path.Dir(where)
}

// shellQuote wraps a path so the headset's shell reads it as one plain word,
// even when the name has spaces or an apostrophe in it.
func shellQuote(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// parseFileTable reads the detailed listing of any folder. A line looks like:
//
//	drwxrwx--- 2 root sdcard_rw 4096 2026-12-02 19:59 Indies
//	-rw-r--r-- 1 shell ext_data_rw 13605633 2026-12-02 19:59 Song.indies
func parseFileTable(out string) []HeadsetEntry {
	var entries []HeadsetEntry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "total ") {
			continue
		}
		words := strings.Fields(line)
		if len(words) < 7 || len(words[0]) < 2 {
			continue
		}
		kind := words[0][0]
		// Links only repeat a folder that is already one click away (/sdcard is
		// a link to the memory card itself), so they are left out of the list.
		if kind == 'l' {
			continue
		}
		if kind != 'd' && kind != '-' {
			continue
		}
		var when, name string
		switch {
		case isYearDate(words[5]) && len(words) >= 8:
			when = words[5] + " " + words[6]
			name = strings.Join(words[7:], " ")
		case isMonthWord(words[5]) && len(words) >= 9:
			when = words[5] + " " + words[6] + " " + words[7]
			name = strings.Join(words[8:], " ")
		default:
			continue
		}
		// A link prints its target after an arrow; the link's own name is enough.
		if cut := strings.Index(name, " -> "); cut > 0 {
			name = name[:cut]
		}
		if name == "" || name == "." || name == ".." {
			continue
		}
		entries = append(entries, HeadsetEntry{
			Name: name,
			Dir:  kind == 'd',
			Size: parseByteCount(words[4]),
			When: when,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries
}

func isYearDate(word string) bool {
	if len(word) != 10 || word[4] != '-' || word[7] != '-' {
		return false
	}
	for _, i := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if word[i] < '0' || word[i] > '9' {
			return false
		}
	}
	return true
}

func isMonthWord(word string) bool {
	months := map[string]bool{"jan": true, "feb": true, "mar": true, "apr": true, "may": true, "jun": true, "jul": true, "aug": true, "sep": true, "oct": true, "nov": true, "dec": true}
	return months[strings.ToLower(word)]
}

// parseByteCount reads a plain number, and answers zero for anything else.
func parseByteCount(word string) int64 {
	var size int64
	for _, ch := range word {
		if ch < '0' || ch > '9' {
			return 0
		}
		size = size*10 + int64(ch-'0')
	}
	return size
}

// headsetFreeSpace asks how much room is left where the songs go. A failure
// only means the line is left out of the window.
func headsetFreeSpace(adb, serial, where string) string {
	ask := where
	if !strings.HasPrefix(ask, "/sdcard") && !strings.HasPrefix(ask, "/storage/") {
		// The very top of the headset is a small system area that reports
		// "0 free" even on a healthy device. The room that matters for songs is
		// the shared storage, so that is the number to show.
		ask = "/storage/emulated/0"
	}
	out, err := runAdb(adb, "-s", serial, "shell", "df -h "+shellQuote(ask))
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r", ""), "\n")
	for _, line := range lines[1:] {
		words := strings.Fields(line)
		if len(words) < 4 {
			continue
		}
		total, free := words[1], words[3]
		if !strings.ContainsAny(total, "0123456789") || !strings.ContainsAny(free, "0123456789") {
			continue
		}
		return free + " free of " + total
	}
	return ""
}
