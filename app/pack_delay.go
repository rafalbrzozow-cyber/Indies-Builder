package main

// The offset a pack asks for between its chart and its sound: the "delay"
// line in song.ini (whole milliseconds, the Clone Hero way) or the "Offset"
// line inside a notes.chart file (seconds). Without it the notes come in
// before or after the music by a fixed amount, and the song cannot be played.

import (
	"math"
	"strconv"
	"strings"
)

// iniDelaySeconds reads song.ini's delay. Clone Hero moves every note this
// much later when the number is positive and earlier when it is negative.
// Only the digits before the point count, exactly as Clone Hero and YARG read
// it, and a missing or zero value means the pack asks for nothing.
func iniDelaySeconds(ini map[string]string) float64 {
	raw, ok := ini["delay"]
	if !ok {
		return 0
	}
	ms := wholeNumber(raw)
	if ms == 0 {
		return 0
	}
	return float64(ms) / 1000
}

// wholeNumber takes the whole part of a number written as text, keeping its
// sign: "2000.0" and "2000" give 2000, "-12.7" gives -12, "0.1" gives 0.
func wholeNumber(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if i := strings.IndexAny(s, ".eE"); i >= 0 {
		s = s[:i]
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// chartOffsetSeconds reads [Song] Offset from a notes.chart file. It says the
// same thing as song.ini's delay, in seconds, and only counts when the pack
// has no delay of its own.
func chartOffsetSeconds(chartText string) float64 {
	for _, line := range strings.Split(chartText, "\n") {
		key, val, ok := numberAfterEquals(line)
		if !ok || !strings.EqualFold(key, "Offset") {
			continue
		}
		v, err := strconv.ParseFloat(strings.Trim(val, `"`), 64)
		if err != nil || v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0
		}
		return v
	}
	return 0
}

// shiftTiming moves every beat's moment in the audio by seconds. The beats
// themselves stay put, so the notes move with the map and keep their rhythm.
func shiftTiming(points []timingPoint, seconds float64) []timingPoint {
	out := make([]timingPoint, len(points))
	for i, p := range points {
		out[i] = timingPoint{Beat: p.Beat, Timer: math.Round((p.Timer+seconds)*1000) / 1000}
	}
	return out
}
