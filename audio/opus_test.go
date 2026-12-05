package audio

// Opus files pack more than one block of sound into a single packet. A reader
// that takes only the first block turns a three-minute song into ninety seconds
// of fast-forward, which is exactly what players heard in the game: the song
// half as long, twice as fast, while the notes stayed where they were.

import (
	"math"
	"os"
	"testing"
)

const opusFixtureSeconds = 1.5065

func decodeFixture(t *testing.T, name string) *Track {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	tr, err := DecodeOpus(data)
	if err != nil {
		t.Fatalf("DecodeOpus(%s): %v", name, err)
	}
	return tr
}

// The same second and a half of sound is stored two ways: one block per packet
// and three blocks per packet. Both must come out the same length — the whole
// file, not a piece of it.
func TestDecodeOpusKeepsWholeFile(t *testing.T) {
	short := decodeFixture(t, "testdata/opus_20ms.opus")
	long := decodeFixture(t, "testdata/opus_60ms.opus")

	for name, tr := range map[string]*Track{"one block per packet": short, "three blocks per packet": long} {
		secs := float64(tr.Frames) / float64(tr.Rate)
		if math.Abs(secs-opusFixtureSeconds) > 0.06 {
			t.Errorf("%s: got %.3f s of sound, want about %.3f s", name, secs, opusFixtureSeconds)
		}
		if tr.Channels != 2 || tr.Rate != 48000 {
			t.Errorf("%s: got %d channels at %d Hz, want 2 at 48000", name, tr.Channels, tr.Rate)
		}
		// Silence would also be the right length, so the sound itself is checked.
		var peak float32
		for _, s := range tr.Samples {
			if v := float32(math.Abs(float64(s))); v > peak {
				peak = v
			}
		}
		if peak < 0.05 {
			t.Errorf("%s: the sound is silent (peak %.3f)", name, peak)
		}
	}
}

// A file that is not an Opus stream must be refused with words a person can
// read, not with a crash.
func TestDecodeOpusRefusesGarbage(t *testing.T) {
	if _, err := DecodeOpus([]byte("this is not audio at all")); err == nil {
		t.Fatal("a text file was accepted as Opus audio")
	}
}
