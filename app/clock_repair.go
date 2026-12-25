package main

// Holding the song's beat map against the pack's own notes file.
//
// Every pack that ships a MIDI carries its own clock in it: the tempo changes
// in that file say exactly when each beat of the song sounds. The beat map
// written into the .indies is first built from the text chart, which is itself
// rebuilt from that file — and when the two disagree, the song plays with
// every note beside the music (a pack opening with a fast count-in used to
// come out half a second late this way). So, before the pack's declared delay
// is applied, the map is checked against the notes file and replaced by the
// one taken straight from it whenever the two put the beats at different
// moments. A downloaded song therefore arrives already on the music.

import (
	"math"
	"sort"
)

// clockSlack is how far two beat maps may sit apart before one is treated as
// wrong. Both are rounded to whole milliseconds, so an honest pair differs by
// one or two of them — never by twenty.
const clockSlack = 0.02

// clockStep is one tempo stretch of the pack's clock: from its beat on, a beat
// lasts perBeat seconds and begins at second seconds from the start.
type clockStep struct {
	beat    float64
	second  float64
	perBeat float64
}

// packClock reads every tempo change in the notes file — whichever track it
// sits in — into the moments the beats sound at.
func packClock(midi []byte) []clockStep {
	mf, err := parseMidi(midi)
	if err != nil || mf.PerBeat <= 0 {
		return nil
	}
	type tempoPoint struct{ tick, micros int }
	points := []tempoPoint{}
	for _, tr := range mf.Tracks {
		for _, ev := range tr.Events {
			if ev.Kind == "tempo" && ev.A > 0 {
				points = append(points, tempoPoint{ev.Tick, ev.A})
			}
		}
	}
	if len(points) == 0 {
		return nil
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].tick < points[j].tick })
	// Several tracks can repeat the same tempo; only the last one written at a
	// tick counts, the way a player reads the file.
	kept := make([]tempoPoint, 0, len(points))
	for i, p := range points {
		if i+1 < len(points) && points[i+1].tick == p.tick {
			continue
		}
		kept = append(kept, p)
	}
	// A file whose first tempo change comes after the start begins at the
	// usual 120 BPM, like any player assumes.
	if kept[0].tick != 0 {
		kept = append([]tempoPoint{{0, 500000}}, kept...)
	}
	steps := make([]clockStep, 0, len(kept))
	second := 0.0
	for i, p := range kept {
		if i > 0 {
			second += float64(p.tick-kept[i-1].tick) / float64(mf.PerBeat) * float64(kept[i-1].micros) / 1e6
		}
		steps = append(steps, clockStep{
			beat:    float64(p.tick) / float64(mf.PerBeat),
			second:  second,
			perBeat: float64(p.micros) / 1e6,
		})
	}
	return steps
}

// clockSeconds is the moment a beat sounds at, in seconds from the start.
func clockSeconds(steps []clockStep, beat float64) float64 {
	cur := steps[0]
	for _, s := range steps {
		if s.beat <= beat+1e-9 {
			cur = s
		}
	}
	return cur.second + (beat-cur.beat)*cur.perBeat
}

// packTiming is the beat map the notes file alone asks for: beat 0, the first
// beat, every tempo change rounded up to a whole beat, and a little past the
// last note — the same shape the chart reader builds.
func packTiming(midi []byte, lastBeat float64) ([]timingPoint, bool) {
	steps := packClock(midi)
	if len(steps) == 0 {
		return nil, false
	}
	anchors := []float64{0, 1}
	for _, s := range steps {
		if s.beat <= 0 {
			continue
		}
		if b := math.Ceil(s.beat); b > anchors[len(anchors)-1] {
			anchors = append(anchors, b)
		}
	}
	end := math.Ceil(lastBeat + 4)
	if end <= anchors[len(anchors)-1] {
		end = anchors[len(anchors)-1] + 1
	}
	anchors = append(anchors, end)

	out := make([]timingPoint, 0, len(anchors))
	for _, b := range anchors {
		timer := math.Round(clockSeconds(steps, b)*1000) / 1000
		if len(out) > 0 && timer < out[len(out)-1].Timer {
			timer = out[len(out)-1].Timer
		}
		out = append(out, timingPoint{Beat: b, Timer: timer})
	}
	return out, true
}

// sameTiming reports whether two beat maps put every beat at the same moment.
func sameTiming(a, b []timingPoint) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i].Beat-b[i].Beat) > 1e-6 || math.Abs(a[i].Timer-b[i].Timer) > clockSlack {
			return false
		}
	}
	return true
}

// timingGap is how far the built map sits from the pack's clock at the beats
// both share: negative when the notes came out early, positive when late.
func timingGap(built, truth []timingPoint) float64 {
	byBeat := map[float64]float64{}
	for _, p := range truth {
		byBeat[p.Beat] = p.Timer
	}
	diffs := []float64{}
	for _, p := range built {
		if p.Beat == 0 {
			continue
		}
		if t, ok := byBeat[p.Beat]; ok {
			diffs = append(diffs, t-p.Timer)
		}
	}
	if len(diffs) == 0 {
		return 0
	}
	sort.Float64s(diffs)
	return diffs[len(diffs)/2]
}

// repairTiming checks the beat map built from the text chart against the
// pack's own notes file and hands back the map taken straight from the file
// when the two disagree. It returns the map to use, how far the old one sat
// from the file, and whether anything was replaced.
func repairTiming(timing []timingPoint, midi []byte, lastBeat float64) ([]timingPoint, float64, bool) {
	truth, ok := packTiming(midi, lastBeat)
	if !ok {
		return timing, 0, false
	}
	gap := timingGap(timing, truth)
	if sameTiming(timing, truth) {
		return timing, gap, false
	}
	return truth, gap, true
}

// lastChartBeat is the beat of the last note in the song, across all charts.
func lastChartBeat(m *metaFile) float64 {
	last := 0.0
	for _, arr := range [][]chartNote{m.ChartEasy, m.ChartNormal, m.ChartHard, m.ChartExtreme} {
		for _, n := range arr {
			if n.Beat > last {
				last = n.Beat
			}
		}
	}
	return last
}
