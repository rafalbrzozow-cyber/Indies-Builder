package main

// The music library view.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (a *App) library() []map[string]any {
	entries, err := os.ReadDir(a.settings.OutputDir)
	if err != nil {
		return nil
	}
	var out []map[string]any
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".indies") {
			continue
		}
		full := filepath.Join(a.settings.OutputDir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		id := ""
		if a.media != nil {
			id = a.media.add(full)
		}
		out = append(out, map[string]any{
			"name":    strings.TrimSuffix(e.Name(), ".indies"),
			"path":    full,
			"size":    info.Size(),
			"date":    info.ModTime().Format("2006-01-02 15:04"),
			"cover":   a.media.coverURL(id),
			"preview": a.media.previewURL(id),
			"audio":   a.media.audioURL(id),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return out
}
