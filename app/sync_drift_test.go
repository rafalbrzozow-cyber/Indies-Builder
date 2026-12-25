package main

// A song whose beat sags: the chart was written for a steady 120 BPM while the
// recording slides from 120 down to about 109. Its notes sit on the music at
// the start and slide seconds ahead by the end, which no single shift can fix
// — the conversion must notice and re-time them onto the recording's beats.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// saggingBeats returns the moments of the recording's beats when the beat
// grows from 0.50 s to 0.55 s over 60 s.
func saggingBeats() []float64 {
	per := func(t float64) float64 { return 0.50 + 0.05*t/60 }
	var beats []float64
	for t := 0.5; t < 59.5; t += per(t) {
		beats = append(beats, t)
	}
	return beats
}

// saggingSamples builds a drum-like recording for those beats: a hard hit on
// every beat and a softer one on every half-beat.
func saggingSamples(beats []float64) []float32 {
	const rate = 48000
	frames := int(60 * rate)
	out := make([]float32, frames)
	add := func(at, amp float64) {
		start := int(at * rate)
		if start < 0 || start >= frames {
			return
		}
		out[start] += float32(amp * 0.9)
		for i := 0; i < rate/60 && start+i < frames; i++ {
			out[start+i] += float32(amp * 0.5 * math.Exp(-float64(i)/60) * math.Sin(float64(i)*0.8))
		}
	}
	for i, b := range beats {
		add(b, 1)
		next := b + 0.25
		if i+1 < len(beats) {
			next = b + (beats[i+1]-b)/2
		}
		add(next, 0.45)
	}
	return out
}

// writeSaggingPack writes the fixture pack: the sagging recording and a chart
// on a steady 120 BPM grid with a note every half-beat.
func writeSaggingPack(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	beats := saggingBeats()
	if err := os.WriteFile(filepath.Join(dir, "song.wav"), wavBytes(saggingSamples(beats)), 0o644); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("[Song]\n{\n  Name = \"Sagging Song\"\n  Artist = \"Fixture\"\n  Resolution = 480\n}\n")
	b.WriteString("[SyncTrack]\n{\n  0 = B 120000\n}\n")
	b.WriteString("[ExpertDrums]\n{\n")
	for i := 0; i < 209; i++ {
		beat := 4 + float64(i)*0.5
		fmt.Fprintf(&b, "  %d = N %d 0\n", int(math.Round(beat*480)), i%2)
	}
	b.WriteString("}\n")
	if err := os.WriteFile(filepath.Join(dir, "notes.chart"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	ini := "[song]\nname = Sagging Song\nartist = Fixture\ncharter = Test\nsong_length = 60000\n"
	if err := os.WriteFile(filepath.Join(dir, "song.ini"), []byte(ini), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// musicBeatAt says which beat of the recording — whole or fractional — a
// moment is.
func musicBeatAt(beats []float64, t float64) float64 {
	if len(beats) < 2 {
		return 0
	}
	last := len(beats) - 1
	if t <= beats[0] {
		return (t - beats[0]) / (beats[1] - beats[0])
	}
	if t >= beats[last] {
		return float64(last) + (t-beats[last])/(beats[last]-beats[last-1])
	}
	lo, hi := 0, last
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if beats[mid] <= t {
			lo = mid
		} else {
			hi = mid
		}
	}
	return float64(lo) + (t-beats[lo])/(beats[hi]-beats[lo])
}

func TestConvertRetimesASaggingSong(t *testing.T) {
	dir := writeSaggingPack(t)
	out := t.TempDir()
	lines := []string{}
	res, err := convertPack(dir, out, ConvertOptions{Quality: 60}, func(s string) { lines = append(lines, s) })
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "re-timed") {
		t.Fatalf("the drifting chart was not repaired:\n%s", joined)
	}

	meta, _ := readIndies(t, res.OutPath)
	notes := densestChart(meta)
	if len(notes) < 40 {
		t.Fatalf("too few notes survived: %d", len(notes))
	}
	beats := saggingBeats()
	delta := make([]float64, 0, len(notes))
	for _, n := range notes {
		delta = append(delta, musicBeatAt(beats, beatTime(meta.SongTiming, n.Beat))-n.Beat)
	}
	sorted := append([]float64{}, delta...)
	sortFloats(sorted)
	med := sorted[len(sorted)/2]
	off := 0
	for _, d := range delta {
		if math.Abs(d-med) > 0.12 {
			off++
		}
	}
	if off > len(delta)/10 {
		t.Errorf("%d of %d notes are away from the recording's beat (median alignment %.2f beats)", off, len(delta), med)
	}
}

func TestConvertKeepsASteadyTempoUntouched(t *testing.T) {
	dir, _ := writeFixturePack(t, 0)
	out := t.TempDir()
	lines := []string{}
	if _, err := convertPack(dir, out, ConvertOptions{Quality: 60}, func(s string) { lines = append(lines, s) }); err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(lines, "\n"); strings.Contains(joined, "re-timed") {
		t.Errorf("a song in step was re-timed:\n%s", joined)
	}
}

func sortFloats(v []float64) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}
