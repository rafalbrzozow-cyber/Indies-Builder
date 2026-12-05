package main

import (
	"math"
	"testing"

	"indiesbuilder/audio"
)

// tone builds a mono test track with the given frequencies mixed in.
func tone(rate, frames int, freqs ...float64) *audio.Track {
	s := make([]float32, frames)
	for i := 0; i < frames; i++ {
		v := 0.0
		for _, f := range freqs {
			v += math.Sin(2 * math.Pi * f * float64(i) / float64(rate))
		}
		s[i] = float32(v / float64(len(freqs)))
	}
	return &audio.Track{Samples: s, Channels: 1, Rate: rate, Frames: frames}
}

func TestPickSongAudioKeepsFinishedMix(t *testing.T) {
	// "song.ogg" that really holds the whole band: guitar plus drums summed.
	const rate, frames = 44100, 44100
	guitar := tone(rate, frames, 220)
	drums := tone(rate, frames, 90)
	mix := &audio.Track{Samples: make([]float32, frames), Channels: 1, Rate: rate, Frames: frames}
	for i := 0; i < frames; i++ {
		mix.Samples[i] = guitar.Samples[i] + drums.Samples[i]
	}
	got := pickSongAudio([]*audio.Track{mix, guitar, drums}, func(string) {})
	if len(got.Samples) != frames {
		t.Fatalf("got %d samples, want the untouched mix (%d)", len(got.Samples), frames)
	}
	for i := 0; i < frames; i++ {
		if math.Abs(float64(got.Samples[i]-mix.Samples[i])) > 1e-6 {
			t.Fatalf("finished mix was altered at sample %d", i)
		}
	}
}

// monoOf folds a track down to one channel so it can be compared with a mono
// test tone.
func monoOf(t *audio.Track) []float32 {
	out := make([]float32, t.Frames)
	for i := 0; i < t.Frames; i++ {
		var v float32
		for c := 0; c < t.Channels; c++ {
			v += t.Samples[i*t.Channels+c]
		}
		out[i] = v / float32(t.Channels)
	}
	return out
}

func corr(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func TestPickSongAudioMixesSingleInstrumentNamedSong(t *testing.T) {
	// "song.ogg" that is really one guitar part, with drums and bass beside it:
	// all three have to end up in the song.
	const rate, frames = 44100, 44100
	guitar := tone(rate, frames, 220)
	bass := tone(rate, frames, 55)
	drums := tone(rate, frames, 90)
	got := pickSongAudio([]*audio.Track{guitar, bass, drums}, func(string) {})
	sum := make([]float32, frames)
	for i := 0; i < frames; i++ {
		sum[i] = guitar.Samples[i] + bass.Samples[i] + drums.Samples[i]
	}
	mixMono := monoOf(got)
	if r := corr(mixMono, sum); r < 0.99 {
		t.Fatalf("mixed track does not follow the sum of the stems (r=%.3f)", r)
	}
	for name, stem := range map[string]*audio.Track{"bass": bass, "drums": drums} {
		if r := corr(mixMono, stem.Samples); r < 0.3 {
			t.Errorf("%s is missing from the mix (r=%.3f)", name, r)
		}
	}
}
