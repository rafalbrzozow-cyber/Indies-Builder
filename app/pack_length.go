package main

// A pack often states how long its song is. That number is the only witness
// when the audio file carries less sound than the chart expects, which is how a
// whole batch of songs ended up playing twice as fast in the game.

import (
	"strconv"
	"strings"
)

// declaredSeconds reads the song length out of the pack's own description.
// Values of a thousand and more are milliseconds (the usual unit in song.ini),
// smaller ones are already seconds. Zero means the pack does not say.
func declaredSeconds(ini map[string]string) float64 {
	for _, key := range []string{"song_length", "songlength", "length", "duration"} {
		raw, ok := ini[key]
		if !ok {
			continue
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || value <= 0 {
			continue
		}
		if value >= 1000 {
			value /= 1000
		}
		return value
	}
	return 0
}

// shortAudio says whether the sound that came out of a pack is far too short to
// be the whole song. The cutoff is generous on purpose: a chart may honestly
// end before its music does, and a missing tail must not throw a working pack
// away — a missing half is certain damage.
func shortAudio(audioSeconds, declaredSeconds float64) bool {
	if declaredSeconds <= 0 || audioSeconds <= 0 {
		return false
	}
	return audioSeconds < declaredSeconds*0.75
}
