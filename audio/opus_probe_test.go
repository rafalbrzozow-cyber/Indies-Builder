package audio

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestDecodeOpusProbe(t *testing.T) {
	p := filepath.Join(os.Getenv("HOME"), "AppData", "Local", "hermes", "cache", "scratch", "chpack", "TestSong CH", "song.opus")
	if _, err := os.Stat(p); err != nil {
		t.Skip("no sample file")
	}
	tr, err := DecodeFile(p)
	if err != nil {
		t.Fatalf("reading Opus: %v", err)
	}
	sec := float64(tr.Frames) / float64(tr.Rate)
	t.Logf("channels=%d rate=%d seconds=%.3f", tr.Channels, tr.Rate, sec)
	if tr.Channels != 1 && tr.Channels != 2 {
		t.Fatalf("wrong channel count: %d", tr.Channels)
	}
	if sec < 5 || sec > 7 {
		t.Fatalf("wrong duration: %.2f s", sec)
	}
	peak := 0.0
	for _, v := range tr.Samples {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	if peak < 0.05 {
		t.Fatalf("the audio is silence (peak %.4f)", peak)
	}
}
