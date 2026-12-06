package main

// Whole-program check for packs whose chart hides its clock behind a
// byte-order mark (the "notes stop after a minute" report). Runs only when a
// real pack is handed over, because it needs one.

import (
	"archive/zip"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestConvertKeepsWholeSong(t *testing.T) {
	pack := os.Getenv("BOM_PACK")
	if pack == "" {
		t.Skip("no BOM_PACK")
	}
	out := t.TempDir()
	res, err := convertPack(pack, out, ConvertOptions{Quality: 60}, func(string) {})
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if head, err := os.ReadFile(res.Path); err == nil {
		n := 12
		if len(head) < n {
			n = len(head)
		}
		t.Logf("result %q first bytes %q", res.OutPath, head[:n])
	}
	if res.Notes["ExpertDrums"] < 100 {
		t.Fatalf("too few notes: %v", res.Notes)
	}

	z, err := zip.OpenReader(res.OutPath)
	if err != nil {
		t.Fatalf("open result: %v", err)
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
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("meta: %v", err)
		}
		body, _ := io.ReadAll(rc)
		rc.Close()
		if err := json.Unmarshal(body, &meta); err != nil {
			t.Fatalf("meta json: %v", err)
		}
	}
	if len(meta.ChartExtreme) == 0 || len(meta.SongTiming) < 2 {
		t.Fatalf("meta has no notes or no tempo: %d / %d", len(meta.ChartExtreme), len(meta.SongTiming))
	}
	lastBeat := meta.ChartExtreme[len(meta.ChartExtreme)-1].Beat
	tp := meta.SongTiming
	b1, t1 := tp[len(tp)-2].Beat, tp[len(tp)-2].Timer
	b2, t2 := tp[len(tp)-1].Beat, tp[len(tp)-1].Timer
	slope := (t2 - t1) / (b2 - b1)
	end := t2 + (lastBeat-b2)*slope

	// The file's own "seconds" comes from the audio. A chart that stops well
	// before it is the bug; a few seconds of trailing silence is normal.
	audio := res.Seconds
	t.Logf("last note %.1fs, sound %.1fs, %.1f beats, notes %v", end, audio, lastBeat, res.Notes)
	if end > audio*1.02 || end < audio*0.85 {
		t.Fatalf("last note at %.1fs but the sound runs %.1fs (beat %.1f)", end, audio, lastBeat)
	}
	_ = filepath.Base(pack)
	_ = math.Abs(0)
}
