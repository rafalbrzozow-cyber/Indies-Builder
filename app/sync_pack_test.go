package main

// One pack that is out of step without saying so, and one that is in step:
// the conversion must move the first onto the music and leave the second be.

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"indiesbuilder/audio"
)

// wavBytes writes a mono 16-bit WAV of the given samples at 48 kHz.
func wavBytes(samples []float32) []byte {
	const rate = 48000
	dataLen := len(samples) * 2
	buf := make([]byte, 0, 44+dataLen)
	put32 := func(v uint32) { buf = append(buf, byte(v), byte(v>>8), byte(v>>16), byte(v>>24)) }
	put16 := func(v uint16) { buf = append(buf, byte(v), byte(v>>8)) }
	buf = append(buf, "RIFF"...)
	put32(uint32(36 + dataLen))
	buf = append(buf, "WAVEfmt "...)
	put32(16)
	put16(1)
	put16(1)
	put32(rate)
	put32(rate * 2)
	put16(2)
	put16(16)
	buf = append(buf, "data"...)
	put32(uint32(dataLen))
	for _, s := range samples {
		v := int16(math.Max(-1, math.Min(1, float64(s))) * 32767)
		put16(uint16(v))
	}
	return buf
}

// clickSamples builds a drum-like track: a sharp hit at each moment.
func clickSamples(seconds float64, hits []float64) []float32 {
	frames := int(seconds * 48000)
	out := make([]float32, frames)
	for _, h := range hits {
		start := int(h * 48000)
		if start < 0 || start >= frames {
			continue
		}
		out[start] += 0.9
		for i := 0; i < 48000/60 && start+i < frames; i++ {
			out[start+i] += float32(0.5 * math.Exp(-float64(i)/60) * math.Sin(float64(i)*0.8))
		}
	}
	return out
}

// chartText writes a drum chart whose notes sit shift seconds away from the
// hits they were written for.
func chartText(hits []float64, shift float64) string {
	var b strings.Builder
	b.WriteString("[Song]\n{\n  Name = \"Fixture Song\"\n  Artist = \"Fixture\"\n  Resolution = 480\n}\n")
	b.WriteString("[SyncTrack]\n{\n  0 = B 120000\n}\n")
	b.WriteString("[ExpertDrums]\n{\n")
	for i, h := range hits {
		tick := int(math.Round((h + shift) / 0.5 * 480))
		lane := i % 2
		fmt.Fprintf(&b, "  %d = N %d 0\n", tick, lane)
	}
	b.WriteString("}\n")
	return b.String()
}

func writeFixturePack(t *testing.T, shift float64) (string, []float64) {
	t.Helper()
	dir := t.TempDir()
	beat := 0.5
	hits := []float64{}
	gaps := []float64{1, 2, 1, 3, 2, 3, 1, 2, 3, 1, 2, 1}
	b := 4.0
	for i := 0; b <= 76; i++ {
		hits = append(hits, b*beat)
		b += gaps[i%len(gaps)]
	}
	if err := os.WriteFile(filepath.Join(dir, "song.wav"), wavBytes(clickSamples(40, hits)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.chart"), []byte(chartText(hits, shift)), 0o644); err != nil {
		t.Fatal(err)
	}
	ini := "[song]\nname = Fixture Song\nartist = Fixture\ncharter = Test\nsong_length = 40000\n"
	if err := os.WriteFile(filepath.Join(dir, "song.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, hits
}

// readIndies returns the metadata and the audio duration of a finished song.
func readIndies(t *testing.T, path string) (*metaFile, float64) {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var meta *metaFile
	var audioSec float64
	for _, f := range zr.File {
		if f.Name != "meta.json" && f.Name != "audio.ogg" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "meta.json" {
			var m metaFile
			if err := json.NewDecoder(rc).Decode(&m); err != nil {
				t.Fatal(err)
			}
			meta = &m
			rc.Close()
			continue
		}
		tmp := filepath.Join(t.TempDir(), "a.ogg")
		data := make([]byte, f.UncompressedSize64)
		if _, err := io.ReadFull(rc, data); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			t.Fatal(err)
		}
		tr, err := audio.DecodeFile(tmp)
		if err != nil {
			t.Fatal(err)
		}
		audioSec = float64(tr.Frames) / float64(tr.Rate)
	}
	if meta == nil {
		t.Fatal("no meta.json")
	}
	return meta, audioSec
}

func TestConvertWarnsAboutAnUndeclaredOffset(t *testing.T) {
	dir, _ := writeFixturePack(t, 0.6)
	out := t.TempDir()
	lines := []string{}
	res, err := convertPack(dir, out, ConvertOptions{Quality: 60}, func(s string) { lines = append(lines, s) })
	if err != nil {
		t.Fatal(err)
	}
	if !res.SyncChecked {
		t.Fatal("the check did not judge the song")
	}
	if res.SyncShift > -0.4 || res.SyncShift < -0.8 {
		t.Errorf("measured shift: got %.2f s, want about -0.6", res.SyncShift)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "does not declare it") {
		t.Errorf("the pack was not flagged:\n%s", joined)
	}
	meta, sec := readIndies(t, res.OutPath)
	if math.Abs(sec-40) > 0.1 {
		t.Errorf("audio was touched: got %.2f s, want about 40", sec)
	}
	if meta.SongTiming[0].Timer != 0 {
		t.Errorf("timing was moved: %+v", meta.SongTiming)
	}
}

func TestConvertLeavesASteadySongAlone(t *testing.T) {
	dir, _ := writeFixturePack(t, 0)
	out := t.TempDir()
	lines := []string{}
	res, err := convertPack(dir, out, ConvertOptions{Quality: 60}, func(s string) { lines = append(lines, s) })
	if err != nil {
		t.Fatal(err)
	}
	if !res.SyncChecked {
		t.Fatal("the check did not judge the song")
	}
	if math.Abs(res.SyncShift) >= syncMinShift {
		t.Errorf("a song in step was measured %.2f s off", res.SyncShift)
	}
	if strings.Contains(strings.Join(lines, "\n"), "moved onto the music") {
		t.Error("a song in step was moved")
	}
	if _, sec := readIndies(t, res.OutPath); math.Abs(sec-40) > 0.1 {
		t.Errorf("audio was trimmed: got %.2f s, want about 40", sec)
	}
}
