package main

// Handling packs that contain several songs at once (e.g. a whole album in a ZIP).

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// convertPackAll does the same as convertPack, but when the archive holds
// several songs, it converts them all and returns each result.
func convertPackAll(path, outDir string, opt ConvertOptions, log func(string)) ([]*ConvertResult, error) {
	if log == nil {
		log = func(string) {}
	}
	kind := archiveKind(path)
	if kind == "" {
		res, err := convertPack(path, outDir, opt, log)
		if err != nil {
			return nil, err
		}
		return []*ConvertResult{res}, nil
	}

	tmp, err := os.MkdirTemp("", "indies-pack-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := extractArchive(kind, path, tmp); err != nil {
		return nil, fmt.Errorf("could not unpack the pack: %w", err)
	}
	roots := findSongRoots(tmp)
	if len(roots) == 0 {
		return nil, errNoChart
	}

	var out []*ConvertResult
	var firstErr error
	for i, root := range roots {
		if len(roots) > 1 {
			log(fmt.Sprintf("Song %d of %d", i+1, len(roots)))
		}
		res, err := convertPack(root, outDir, opt, log)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		res.Path = path
		out = append(out, res)
	}
	if len(out) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, errNoChart
	}
	return out, nil
}

// findSongRoots points to each song's place in the unpacked pack.
// One song is a folder with notes or a single .sng file.
func findSongRoots(root string) []string {
	var out []string
	var walk func(dir string)
	walk = func(dir string) {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		hasChart := false
		var sngs, cons []string
		var subdirs []string
		for _, e := range ents {
			name := strings.ToLower(e.Name())
			if strings.HasPrefix(name, ".") || name == "__macosx" {
				continue
			}
			if e.IsDir() {
				subdirs = append(subdirs, filepath.Join(dir, e.Name()))
				continue
			}
			switch {
			case name == "song.ini", name == "notes.mid", name == "notes.chart":
				hasChart = true
			case strings.HasSuffix(name, ".sng"):
				sngs = append(sngs, filepath.Join(dir, e.Name()))
			case strings.HasSuffix(name, ".con"), strings.HasSuffix(name, ".rb3con"):
				cons = append(cons, filepath.Join(dir, e.Name()))
			}
		}
		if hasChart {
			out = append(out, dir)
			return
		}
		if len(sngs) > 0 || len(cons) > 0 {
			out = append(out, sngs...)
			out = append(out, cons...)
			return
		}
		for _, sub := range subdirs {
			walk(sub)
		}
	}
	walk(root)
	sort.Strings(out)
	return out
}
