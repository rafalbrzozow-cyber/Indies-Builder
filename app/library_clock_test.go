package main

// Library check: converts every pack in the packs folder with the current code
// and compares the last-note time with the song already sitting in OUTPUT.
// A song that was squeezed by the old clock bug shows up as a ratio near 0.4.

import (
	"archive/zip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func lastNoteSeconds(path string) (float64, bool) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return 0, false
	}
	defer z.Close()
	var meta struct {
		SongTiming []struct {
			Beat  float64 `json:"beat"`
			Timer float64 `json:"timer"`
		} `json:"SongTiming"`
		ChartExtreme []struct {
			Beat float64 `json:"Beat"`
		} `json:"ChartExtreme"`
	}
	for _, f := range z.File {
		if f.Name != "meta.json" {
			continue
		}
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		rc.Close()
		if json.Unmarshal(body, &meta) != nil {
			return 0, false
		}
	}
	if len(meta.SongTiming) < 2 || len(meta.ChartExtreme) == 0 {
		return 0, false
	}
	tp := meta.SongTiming
	slope := (tp[len(tp)-1].Timer - tp[len(tp)-2].Timer) / (tp[len(tp)-1].Beat - tp[len(tp)-2].Beat)
	last := tp[len(tp)-1]
	return last.Timer + (meta.ChartExtreme[len(meta.ChartExtreme)-1].Beat-last.Beat)*slope, true
}

func TestLibraryClock(t *testing.T) {
	if os.Getenv("VERIFY_LIB") != "1" {
		t.Skip("no VERIFY_LIB=1")
	}
	packs, _ := filepath.Glob(filepath.Join("..", "PACKS", "*"))
	sort.Strings(packs)
	out := t.TempDir()
	broken := 0
	for _, p := range packs {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
		} else if ext := strings.ToLower(filepath.Ext(p)); ext != ".sng" && ext != ".con" && ext != ".rb3con" && ext != ".zip" && ext != ".rar" && ext != ".7z" {
			continue
		}
		res, err := convertPack(p, out, ConvertOptions{Quality: 50}, nil)
		if err != nil {
			t.Logf("skip %-40s %v", filepath.Base(p), err)
			continue
		}
		name := filepath.Base(res.OutPath)
		old, ok := lastNoteSeconds(filepath.Join("..", "OUTPUT", name))
		newEnd, _ := lastNoteSeconds(res.OutPath)
		if !ok {
			t.Logf("%-45s new last note %6.1fs (not in OUTPUT)", name, newEnd)
			continue
		}
		ratio := old / newEnd
		mark := ""
		if ratio < 0.8 {
			mark = "  <-- was squeezed"
			broken++
		}
		t.Logf("%-45s old %6.1fs  new %6.1fs  old/new %.2f%s", name, old, newEnd, ratio, mark)
	}
	t.Logf("songs that were squeezed: %d", broken)
}
