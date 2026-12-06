package main

// Sound-based audit of the finished songs: reads each .indies, decodes the
// audio inside it and compares the last note with how long the sound really is.
// Anything far from the sound is a song the player will cut short or stretch.

import (
	"archive/zip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"indiesbuilder/audio"
)

func TestOutputSongsMatchSound(t *testing.T) {
	if os.Getenv("AUDIT_OUT") == "" {
		t.Skip("no AUDIT_OUT")
	}
	files, _ := filepath.Glob(filepath.Join(os.Getenv("AUDIT_OUT"), "*.indies"))
	sort.Strings(files)
	for _, p := range files {
		z, err := zip.OpenReader(p)
		if err != nil {
			t.Logf("%-45s cannot open", filepath.Base(p))
			continue
		}
		var ogg []byte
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
			rc, _ := f.Open()
			switch f.Name {
			case "audio.ogg":
				ogg, _ = io.ReadAll(rc)
			case "meta.json":
				body, _ := io.ReadAll(rc)
				_ = json.Unmarshal(body, &meta)
			}
			rc.Close()
		}
		z.Close()
		tmp := filepath.Join(t.TempDir(), "a.ogg")
		os.WriteFile(tmp, ogg, 0o600)
		tr, err := audio.DecodeOgg(tmp)
		if err != nil {
			t.Logf("%-45s audio unreadable: %v", filepath.Base(p), err)
			continue
		}
		sound := float64(tr.Frames) / float64(tr.Rate)
		// Where the music really stops: the tail of a decoded song is often
		// silent padding, which must not count as "the chart is too short".
		lastLoud := 0
		ch := tr.Channels
		if ch < 1 {
			ch = 1
		}
		for i := tr.Frames - 1; i >= 0; i-- {
			for c := 0; c < ch; c++ {
				v := tr.Samples[i*ch+c]
				if v < 0 {
					v = -v
				}
				if v > 0.01 {
					lastLoud = i
					break
				}
			}
			if lastLoud > 0 {
				break
			}
		}
		music := float64(lastLoud) / float64(tr.Rate)
		tp := meta.SongTiming
		if len(tp) < 2 || len(meta.ChartExtreme) == 0 {
			t.Logf("%-45s no notes", filepath.Base(p))
			continue
		}
		slope := (tp[len(tp)-1].Timer - tp[len(tp)-2].Timer) / (tp[len(tp)-1].Beat - tp[len(tp)-2].Beat)
		end := tp[len(tp)-1].Timer + (meta.ChartExtreme[len(meta.ChartExtreme)-1].Beat-tp[len(tp)-1].Beat)*slope
		ratio := end / sound
		mark := ""
		if ratio < 0.9 || ratio > 1.1 {
			mark = "  <-- notes do not fit the sound"
		}
		t.Logf("%-45s notes %6.1fs  sound %6.1fs  music ends %6.1fs  %.2f%s", filepath.Base(p), end, sound, music, ratio, mark)
	}
	_ = strings.TrimSpace("")
}
