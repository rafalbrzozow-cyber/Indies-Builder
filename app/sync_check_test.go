package main

// The timing check is judged on made-up songs first: clicks where the drums
// are, and a chart that either falls on them or misses them by a known amount.

import (
	"math"
	"testing"

	"indiesbuilder/audio"
)

const testRate = 48000

// hitBeats is an irregular run of drum strokes: no steady pulse and no short
// repeat, so a match cannot come from the pattern meeting itself.
func hitBeats() []float64 {
	gaps := []float64{1, 2, 1, 3, 2, 3, 1, 2, 3, 1, 2, 1, 3, 2}
	beats := []float64{}
	b := 4.0
	for i := 0; b <= 84; i++ {
		beats = append(beats, b)
		b += gaps[i%len(gaps)]
	}
	return beats
}

// clickTrack builds a mono track of short sharp hits at the given moments.
func clickTrack(seconds float64, hits []float64) *audio.Track {
	frames := int(seconds * testRate)
	s := make([]float32, frames)
	for _, h := range hits {
		start := int(h * testRate)
		if start < 0 || start >= frames {
			continue
		}
		s[start] += 0.9
		for i := 0; i < testRate/40 && start+i < frames; i++ {
			decay := math.Exp(-float64(i) / float64(testRate/300))
			s[start+i] += float32(0.5 * decay * math.Sin(float64(i)*0.9))
		}
	}
	return &audio.Track{Samples: s, Channels: 1, Rate: testRate, Frames: frames}
}

// chart puts a note on each given beat of a steady song.
func chart(beatSeconds float64, beats []float64, shift float64) *metaFile {
	notes := make([]chartNote, 0, len(beats))
	for _, b := range beats {
		notes = append(notes, chartNote{Beat: b, Strength: 1, Id: 1})
	}
	return &metaFile{
		SongTiming: []timingPoint{
			{Beat: 0, Timer: shift},
			{Beat: 1, Timer: shift + beatSeconds},
			{Beat: 200, Timer: shift + 200*beatSeconds},
		},
		ChartExtreme: notes,
	}
}

// played returns the moments the drummer really hit, a few milliseconds loose
// around the beat — as real drumming is.
func played(beatSeconds float64, beats []float64) []float64 {
	times := make([]float64, 0, len(beats))
	for _, b := range beats {
		times = append(times, b*beatSeconds+0.008*math.Sin(b*2.7))
	}
	return times
}

func TestCheckSyncFindsStraightChart(t *testing.T) {
	const beat = 0.5
	beats := hitBeats()
	track := clickTrack(45, played(beat, beats))
	rep := checkSync(track, chart(beat, beats, 0))

	if !rep.Checked {
		t.Fatal("a song with a clear beat came back unchecked")
	}
	if math.Abs(rep.Shift) >= syncMinShift {
		t.Errorf("shift: got %.3f s, want under %.2f", rep.Shift, syncMinShift)
	}
}

func TestCheckSyncFindsLateChart(t *testing.T) {
	const beat = 0.5
	beats := hitBeats()
	track := clickTrack(45, played(beat, beats))
	// the chart thinks every note comes 0.4 s later than it does
	rep := checkSync(track, chart(beat, beats, 0.4))

	if !rep.Checked {
		t.Fatal("checked was false")
	}
	if math.Abs(rep.Shift+0.4) > 0.03 {
		t.Errorf("shift: got %.3f s, want within 0.03 of -0.4", rep.Shift)
	}
	if !rep.Sure {
		t.Errorf("not sure (fit %.3f, at zero %.3f)", rep.Fit, rep.FitAtZero)
	}
}

func TestCheckSyncFindsEarlyChart(t *testing.T) {
	const beat = 0.5
	beats := hitBeats()
	track := clickTrack(45, played(beat, beats))
	rep := checkSync(track, chart(beat, beats, -0.35))

	if !rep.Checked || !rep.Sure {
		t.Fatalf("checked=%v sure=%v", rep.Checked, rep.Sure)
	}
	if math.Abs(rep.Shift-0.35) > 0.03 {
		t.Errorf("shift: got %.3f s, want within 0.03 of +0.35", rep.Shift)
	}
}

func TestCheckSyncPrefersTheSmallestMove(t *testing.T) {
	// A perfectly steady song matches equally well one beat away. The check
	// must never act on such a tie: either it sees the chart in place or it
	// admits it cannot tell.
	const beat = 0.5
	beats := []float64{}
	for b := 4.0; b <= 84; b++ {
		beats = append(beats, b)
	}
	track := clickTrack(45, played(beat, beats))
	rep := checkSync(track, chart(beat, beats, 0))
	if rep.Checked && rep.Sure {
		t.Errorf("a steady pattern was judged sure at %.3f s (fit %.3f, at zero %.3f)", rep.Shift, rep.Fit, rep.FitAtZero)
	}
}

func TestCheckSyncRefusesThinSongs(t *testing.T) {
	track := clickTrack(45, []float64{2, 4})
	meta := &metaFile{
		SongTiming:   []timingPoint{{Beat: 0, Timer: 0}},
		ChartExtreme: []chartNote{{Beat: 4, Id: 1}, {Beat: 8, Id: 1}},
	}
	if rep := checkSync(track, meta); rep.Checked {
		t.Errorf("two notes were judged: %+v", rep)
	}

	many := chart(0.5, hitBeats(), 0)
	short := clickTrack(10, []float64{2, 3, 4})
	if rep := checkSync(short, many); rep.Checked {
		t.Errorf("a ten second song was judged: %+v", rep)
	}

	silent := &audio.Track{Samples: make([]float32, testRate*30), Channels: 1, Rate: testRate, Frames: testRate * 30}
	if rep := checkSync(silent, many); rep.Checked {
		t.Errorf("silence was judged: %+v", rep)
	}
	if rep := checkSync(nil, many); rep.Checked {
		t.Errorf("nil track was judged: %+v", rep)
	}
}

func TestBeatTimeReadsTheMap(t *testing.T) {
	timing := []timingPoint{{Beat: 0, Timer: 2}, {Beat: 1, Timer: 2.435}, {Beat: 657, Timer: 287.652}}
	cases := map[float64]float64{
		0: 2, 1: 2.435, 0.5: 2.2175, 657: 287.652,
	}
	for beat, want := range cases {
		if got := beatTime(timing, beat); math.Abs(got-want) > 0.002 {
			t.Errorf("beat %v: got %v, want %v", beat, got, want)
		}
	}
	// beyond the last anchor the last tempo carries on
	if got := beatTime(timing, 700); got <= 287.652 {
		t.Errorf("beat past the end: got %v", got)
	}
	if got := beatTime(nil, 4); got != 0 {
		t.Errorf("no map: got %v", got)
	}
}
