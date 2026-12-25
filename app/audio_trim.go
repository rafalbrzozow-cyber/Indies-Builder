package main

// Giving the sound a longer run-up when a pack asks for a negative offset:
// its notes are meant to come earlier, so the music itself must reach the
// timeline that much later.

import (
	"math"

	"indiesbuilder/audio"
)

// padHead returns the track with the given seconds of silence laid in front
// of it. It hands the track back untouched when there is nothing to add.
func padHead(t *audio.Track, seconds float64) *audio.Track {
	if t == nil || seconds <= 0 || t.Rate <= 0 || t.Channels <= 0 || t.Frames <= 0 {
		return t
	}
	pad := int(math.Round(seconds * float64(t.Rate)))
	if pad <= 0 {
		return t
	}
	out := make([]float32, (pad+t.Frames)*t.Channels)
	copy(out[pad*t.Channels:], t.Samples[:t.Frames*t.Channels])
	return &audio.Track{
		Samples:  out,
		Channels: t.Channels,
		Rate:     t.Rate,
		Frames:   pad + t.Frames,
		Gaps:     t.Gaps,
	}
}
