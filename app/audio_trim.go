package main

// Skipping the first moments of a song when a pack asks for a negative offset:
// its notes are meant to come earlier, which is the same as the sound starting
// that much later.

import (
	"math"

	"indiesbuilder/audio"
)

// trimHead returns the track without its first seconds. It never cuts more
// than the track holds, and hands the track back untouched when there is
// nothing to cut.
func trimHead(t *audio.Track, seconds float64) *audio.Track {
	if t == nil || seconds <= 0 || t.Rate <= 0 || t.Channels <= 0 || t.Frames <= 0 {
		return t
	}
	cut := int(math.Round(seconds * float64(t.Rate)))
	if cut <= 0 {
		return t
	}
	if cut >= t.Frames {
		return t
	}
	return &audio.Track{
		Samples:  t.Samples[cut*t.Channels:],
		Channels: t.Channels,
		Rate:     t.Rate,
		Frames:   t.Frames - cut,
		Gaps:     t.Gaps,
	}
}
