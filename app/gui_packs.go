package main

// Finding packs on disk and remembering which folder the tool watches.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// scanPacks lists every candidate pack inside the input folder.
// cleanLeftovers removes unfinished files left by interrupted writes, so the
// output folder does not collect rubbish.
func cleanLeftovers(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".indies.tmp") {
			p := filepath.Join(dir, e.Name())
			if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > time.Minute {
				_ = os.Remove(p)
			}
		}
	}
}

func (a *App) scanPacks() []PackItem {
	trimLogs()
	cleanLeftovers(a.settings.OutputDir)
	dir := a.settings.InputDir
	entries, err := os.ReadDir(dir)
	if err != nil {
		a.mu.Lock()
		a.packs = nil
		a.mu.Unlock()
		a.addLog(fmt.Sprintf("Cannot open the packs folder: %v", err))
		return nil
	}
	var found []PackItem
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		lower := strings.ToLower(e.Name())
		if strings.HasSuffix(lower, ".indies") || strings.HasSuffix(lower, ".exe") ||
			strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".md") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		kind := "folder"
		if !e.IsDir() {
			kind = "package"
			switch strings.ToLower(filepath.Ext(lower)) {
			case ".zip":
				kind = "zip"
			case ".rar":
				kind = "rar"
			case ".7z":
				kind = "7z"
			case ".sng":
				kind = "sng"
			case ".con", ".rb3con", ".edat":
				kind = "console"
			}
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		item := PackItem{Path: full, Name: name, Kind: kind, State: "queued", Message: "ready to convert"}
		if a.memory != nil {
			if song := a.memory.songFile(full); song != "" {
				target := filepath.Join(a.settings.OutputDir, song)
				if st, err := os.Stat(target); err == nil && st.Size() > 0 {
					item.State = "done"
					item.Message = song
					item.Out = target
					item.Size = st.Size()
				}
			}
		}
		if item.State == "queued" {
			if note, ok := a.skipNote(full, packStamp(full)); ok {
				item.State = "skipped"
				item.Message = note
			}
		}
		found = append(found, item)
	}
	// Files dropped on the icon — also when the window was already open.
	a.mu.Lock()
	a.dropped = append(a.dropped, takeDropQueue()...)
	extra := append([]string(nil), a.dropped...)
	a.mu.Unlock()
	for _, path := range extra {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		dup := false
		for _, f := range found {
			if f.Path == path {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		found = append(found, PackItem{
			Path:    path,
			Name:    strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
			Kind:    packKind(path),
			State:   "queued",
			Message: "added by drag and drop",
		})
	}
	sort.Slice(found, func(i, j int) bool { return strings.ToLower(found[i].Name) < strings.ToLower(found[j].Name) })

	a.mu.Lock()
	// Keep the state of packs that already ran in this session.
	old := map[string]PackItem{}
	for _, p := range a.packs {
		old[p.Path] = p
	}
	for i := range found {
		prev, ok := old[found[i].Path]
		if !ok {
			continue
		}
		// A pack in the middle of converting stays as it is; a finished pack keeps
		// its details only while its song file is still there.
		if prev.State == "working" || (prev.State == "done" && found[i].State == "done") {
			found[i] = prev
		}
	}
	a.packs = found
	a.mu.Unlock()
	a.push()
	return found
}

// listDir powers the in-app folder browser. An empty path returns the drives.
func (a *App) listDir(path string) map[string]any {
	out := map[string]any{"path": path, "folders": []string{}, "places": []map[string]string{}}
	if strings.TrimSpace(path) == "" {
		var drives []map[string]string
		for c := 'A'; c <= 'Z'; c++ {
			root := string(c) + ":\\"
			if st, err := os.Stat(root); err == nil && st.IsDir() {
				drives = append(drives, map[string]string{"path": root, "name": string(c) + ":"})
			}
		}
		out["places"] = drives
		return out
	}
	clean := filepath.Clean(path)
	out["path"] = clean
	parent := filepath.Dir(clean)
	if parent == clean {
		parent = ""
	}
	out["parent"] = parent
	entries, err := os.ReadDir(clean)
	if err != nil {
		out["error"] = "This folder cannot be opened."
		return out
	}
	var folders []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "$") {
			continue
		}
		folders = append(folders, e.Name())
	}
	sort.Slice(folders, func(i, j int) bool { return strings.ToLower(folders[i]) < strings.ToLower(folders[j]) })
	out["folders"] = folders
	return out
}

// useFolder stores the folder the user picked in the browser.
func (a *App) useFolder(kind, path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return false
	}
	switch kind {
	case "input":
		a.settings.InputDir = path
		a.settings.save()
		a.scanPacks()
	case "output":
		a.settings.OutputDir = path
		a.settings.save()
		a.recheckOutput()
		a.push()
	default:
		return false
	}
	return true
}

// recheckOutput keeps the list honest after the save folder changes: a song
// only counts as ready if its file really sits in the folder in use now.
func (a *App) recheckOutput() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.packs {
		p := &a.packs[i]
		if p.State != "done" {
			continue
		}
		base := filepath.Base(p.Out)
		if base == "." || base == "" {
			p.State = "queued"
			p.Message = "ready to convert"
			p.Out = ""
			continue
		}
		target := filepath.Join(a.settings.OutputDir, base)
		if st, err := os.Stat(target); err == nil && st.Size() > 0 {
			p.Out = target
			continue
		}
		p.State = "queued"
		p.Message = "ready to convert"
		p.Out = ""
	}
}

func (a *App) saveOptions(payload string) {
	var opt struct {
		FetchCovers bool `json:"fetchCovers"`
		KeepPreview bool `json:"keepPreview"`
		Quality     int  `json:"quality"`
	}
	if err := json.Unmarshal([]byte(payload), &opt); err != nil {
		return
	}
	a.settings.FetchCovers = opt.FetchCovers
	a.settings.KeepPreview = opt.KeepPreview
	if opt.Quality >= 10 && opt.Quality <= 100 {
		a.settings.Quality = opt.Quality
	}
	a.settings.save()
	a.push()
}

// packKind names the kind of pack the same way the list in the window does.
func packKind(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "folder"
	}
	if st.IsDir() {
		return "folder"
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip":
		return "zip"
	case ".rar":
		return "rar"
	case ".7z":
		return "7z"
	case ".sng":
		return "sng"
	case ".con", ".rb3con", ".edat":
		return "console"
	}
	return "package"
}

// notePackDone writes a finished conversion into the list and remembers it for
// next time, so the row, the disk and the next run all agree.
func (a *App) notePackDone(path string, results []*ConvertResult) {
	res := results[0]
	var size int64
	notes := make([]string, 0, len(results))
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

// notePackFailed records the reason a pack cannot be converted, so the list
// shows it at once and a later run does not try the same dead pack again.
func (a *App) notePackFailed(path string, err error) {
	msg := err.Error()
	a.setPack(path, "skipped", msg)
	a.addLog(filepath.Base(path) + ": skipped — " + msg)
	a.setSkip(path, msg)
}
