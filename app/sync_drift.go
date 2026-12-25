package main

// A second way a pack can be out of step: not one constant delay but a chart
// whose beat grid runs at another tempo than the recording itself. The pack
// for Myslovitz — Dla Ciebie was written for 135 BPM while the record slides
// from about 134 down to 131, so its notes ran ahead of the music a little
// more every bar and were four seconds early by the end. A constant shift
// cannot repair that, and the check in sync_check.go rightly cannot judge it.
//
// Here the recording's own beat is followed from start to end and the notes
// are laid on those beats. The new beat map is used only when the re-timed
// chart clearly sits on the sound better than the old one did.

import (
	"math"
	"sort"

	"indiesbuilder/audio"
)

const (
	// driftHop is finer than the check's step: a beat is tracked to about
	// 6 ms, and a note landing a frame away is not audible.
	driftHop = 256
	// driftMinGain is how much better the re-timed chart must fit the sound.
	driftMinGain = 1.35
	// driftMinMove is the smallest slide worth a repair.
	driftMinMove = 0.25
	// driftBeatSlack is how far the recording's tempo may sit from the
	// chart's own. A larger gap is a different song, not a drift.
	driftBeatSlack = 0.12
	// driftTrackSlack lets every single beat wander this far around the
	// average period: a tempo that sags does exactly that.
	driftTrackSlack = 0.08
	// driftAnchorEvery is the beat spacing of the new beat map: the game
	// reads the tempo as steady between two anchors, and over four beats a
	// human tempo sags by far less than a millisecond.
	driftAnchorEvery = 4
)

// driftFix is a re-timed beat map.
type driftFix struct {
	Timing  []timingPoint
	MaxMove float64 // how far the furthest note moves, in seconds
	Before  float64 // how well the old chart fitted the sound
	After   float64 // and the re-timed one
}

// repairDrift tries to lay the chart's notes on the recording's own beats. It
// answers true only when the re-timed chart clearly fits the sound better than
// the old one and some note really moves.
func repairDrift(t *audio.Track, m *metaFile) (driftFix, bool) {
	if t == nil || t.Rate <= 0 || t.Channels <= 0 || t.Frames <= syncWindow {
		return driftFix{}, false
	}
	notes := densestChart(m)
	if len(notes) < 40 || len(m.SongTiming) < 2 {
		return driftFix{}, false
	}
	if float64(t.Frames)/float64(t.Rate) < 20 {
		return driftFix{}, false
	}
	chartPeriod := chartBeatPeriod(m.SongTiming)
	if chartPeriod <= 0 {
		return driftFix{}, false
	}

	env := onsetEnvelope(t, driftHop)
	if len(env) < 8 {
		return driftFix{}, false
	}
	mean, sd := meanStd(env)
	if sd == 0 {
		return driftFix{}, false
	}
	for i := range env {
		env[i] = (env[i] - mean) / sd
	}
	fps := float64(t.Rate) / float64(driftHop)

	beats, ok := trackBeats(env, fps, chartPeriod)
	if !ok || len(beats) < 8 {
		return driftFix{}, false
	}

	oldImp := smoothedImpulses(notes, m.SongTiming, t.Rate, driftHop, len(env))
	oldFit := nearFit(env, oldImp, 0.20, fps)
	if oldFit < 0 {
		oldFit = 0
	}

	lastBeat := 0.0
	for _, n := range notes {
		if n.Beat > lastBeat {
			lastBeat = n.Beat
		}
	}

	// The chart is trusted where it was written right: at its own beginning,
	// where its beats still sit on the music. The repaired grid therefore
	// keeps the charter's beat numbering and only follows the recording where
	// the chart slid away from it. A chart that asks for any other alignment
	// is not drifting — it is something else, and left alone.
	offset, ok := startOffset(beats, notes, m.SongTiming)
	if !ok {
		return driftFix{}, false
	}
	tp, ok := reTime(beats, offset, lastBeat)
	if !ok {
		return driftFix{}, false
	}
	after := nearFit(env, smoothedImpulses(notes, tp, t.Rate, driftHop, len(env)), 0.15, fps)
	floor := math.Max(oldFit, 0.008)
	if after < syncMinFit || after < driftMinGain*floor {
		return driftFix{}, false
	}
	fix := driftFix{Timing: tp, After: after, Before: oldFit}
	for _, n := range notes {
		if d := math.Abs(beatTime(tp, n.Beat) - beatTime(m.SongTiming, n.Beat)); d > fix.MaxMove {
			fix.MaxMove = d
		}
	}
	if fix.MaxMove < driftMinMove {
		return driftFix{}, false
	}
	return fix, true
}

// startOffset reads the chart's own beat numbering off its first notes: by
// which part of a beat the recording's grid sits away from the chart's grid
// there. It answers false when the two are too far apart for a drift.
func startOffset(beats []float64, notes []chartNote, timing []timingPoint) (float64, bool) {
	if len(beats) < 2 || len(notes) < 8 {
		return 0, false
	}
	first, last := notes[0], notes[0]
	for _, n := range notes {
		if n.Beat < first.Beat {
			first = n
		}
		if n.Beat > last.Beat {
			last = n
		}
	}
	t0, t1 := beatTime(timing, first.Beat), beatTime(timing, last.Beat)
	var offs []float64
	for _, share := range []float64{0.25, 0.4, 0.6} {
		limit := t0 + share*(t1-t0)
		offs = offs[:0]
		for _, n := range notes {
			if beatTime(timing, n.Beat) <= limit {
				offs = append(offs, beatPosition(beats, beatTime(timing, n.Beat))-n.Beat)
			}
		}
		if len(offs) >= 8 {
			break
		}
	}
	if len(offs) < 8 {
		return 0, false
	}
	sort.Float64s(offs)
	off := offs[len(offs)/2]
	if math.Abs(off) > 2.5 {
		return 0, false
	}
	return off, true
}

// beatPosition says where a moment falls in the recording's beat numbering —
// whole or fractional, negative before the first beat.
func beatPosition(beats []float64, t float64) float64 {
	last := len(beats) - 1
	if beats[1] <= beats[0] || beats[last] <= beats[last-1] {
		return 0
	}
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

// chartBeatPeriod is the average length of one beat of the chart, in seconds.
func chartBeatPeriod(timing []timingPoint) float64 {
	if len(timing) < 2 {
		return 0
	}
	first, last := timing[0], timing[len(timing)-1]
	if last.Beat <= first.Beat {
		return 0
	}
	return (last.Timer - first.Timer) / (last.Beat - first.Beat)
}

// trackBeats follows the recording's beat from the first sound to the last and
// returns the moments of its beats, in seconds. The chart's tempo only sets
// the starting guess: every beat may wander around it, which is what a tempo
// that sags does.
func trackBeats(env []float64, fps, chartPeriod float64) ([]float64, bool) {
	n := len(env)
	if n < 16 {
		return nil, false
	}
	// Two beats' worth of sound look most like itself where the beat period
	// really sits. The window is wide enough for the recording to be a few
	// percent off the chart, but not so wide that a different rhythm inside
	// the bar can win.
	lo := int(math.Round(2 * chartPeriod * fps * (1 - driftBeatSlack)))
	hi := int(math.Round(2 * chartPeriod * fps * (1 + driftBeatSlack)))
	if lo < 2 {
		lo = 2
	}
	if hi >= n/2 {
		hi = n/2 - 1
	}
	if hi <= lo {
		return nil, false
	}
	ac := func(lag int) float64 {
		sum := 0.0
		for i := 0; i+lag < n; i++ {
			sum += env[i] * env[i+lag]
		}
		return sum / float64(n-lag)
	}
	bestLag, best := lo, math.Inf(-1)
	for lag := lo; lag <= hi; lag++ {
		if v := ac(lag); v > best {
			best, bestLag = v, lag
		}
	}
	if best <= 0 {
		return nil, false
	}
	refLag := float64(bestLag)
	if bestLag > lo && bestLag < hi {
		a, c := ac(bestLag-1), ac(bestLag+1)
		if den := a - 2*best + c; den < 0 {
			refLag += 0.5 * (a - c) / den
		}
	}
	period := refLag / 2 / fps
	if period <= 0 {
		return nil, false
	}

	// Every step back to the previous beat is worth the sound at the beat
	// minus a small charge for straying from the period: the best chain of
	// beats through the whole song wins.
	p0 := period * fps
	loLag := int(math.Round(p0 * (1 - driftTrackSlack)))
	hiLag := int(math.Round(p0 * (1 + driftTrackSlack)))
	if loLag < 1 {
		loLag = 1
	}
	if hiLag <= loLag {
		return nil, false
	}
	const charge = 80.0
	cum := make([]float64, n)
	prev := make([]int, n)
	for i := 0; i < n; i++ {
		score, from := math.Inf(-1), -1
		for lag := loLag; lag <= hiLag; lag++ {
			if i-lag < 0 {
				continue
			}
			d := math.Log(float64(lag) / p0)
			if s := cum[i-lag] - charge*d*d; s > score {
				score, from = s, i-lag
			}
		}
		prev[i] = from
		if from < 0 {
			cum[i] = env[i]
		} else {
			cum[i] = env[i] + score
		}
	}
	end := n - 1
	from := n - int(fps)
	if from < 0 {
		from = 0
	}
	for i := from; i < n; i++ {
		if cum[i] > cum[end] {
			end = i
		}
	}
	var times []float64
	for i := end; i >= 0; i = prev[i] {
		times = append(times, float64(i)/fps)
		if prev[i] < 0 {
			break
		}
	}
	for a, b := 0, len(times)-1; a < b; a, b = a+1, b-1 {
		times[a], times[b] = times[b], times[a]
	}
	return mendBeats(times), true
}

// mendBeats repairs a tracked beat list: a doubled beat is dropped, a missing
// one is put back halfway its neighbours.
func mendBeats(beats []float64) []float64 {
	out := append([]float64{}, beats...)
	for pass := 0; pass < 3 && len(out) >= 4; pass++ {
		diffs := make([]float64, 0, len(out)-1)
		for i := 1; i < len(out); i++ {
			diffs = append(diffs, out[i]-out[i-1])
		}
		sorted := append([]float64{}, diffs...)
		sort.Float64s(sorted)
		med := sorted[len(sorted)/2]
		if med <= 0 {
			break
		}
		changed := false
		next := make([]float64, 0, len(out)+4)
		for i, b := range out {
			if i > 0 {
				d := b - out[i-1]
				if d > 1.6*med {
					gap := int(math.Round(d / med))
					if gap < 2 {
						gap = 2
					}
					for k := 1; k < gap; k++ {
						next = append(next, out[i-1]+d*float64(k)/float64(gap))
					}
					changed = true
				} else if d < 0.6*med {
					changed = true
					continue
				}
			}
			next = append(next, b)
		}
		out = next
		if !changed {
			break
		}
	}
	return out
}

// reTime writes a beat map that puts chart beat b at the recording's beat
// b+offset. It runs a few beats past the last note so the game's clock can
// play out the ending, and it starts at beat zero.
func reTime(beats []float64, offset, lastBeat float64) ([]timingPoint, bool) {
	if len(beats) < 2 {
		return nil, false
	}
	at := func(u float64) float64 {
		last := len(beats) - 1
		if u <= 0 {
			return beats[0] + u*(beats[1]-beats[0])
		}
		if u >= float64(last) {
			return beats[last] + (u-float64(last))*(beats[last]-beats[last-1])
		}
		k := int(u)
		f := u - float64(k)
		return beats[k] + f*(beats[k+1]-beats[k])
	}
	end := math.Ceil(lastBeat + 4)
	tp := make([]timingPoint, 0, int(end)/driftAnchorEvery+2)
	for b := 0.0; b <= end; b += driftAnchorEvery {
		v := at(b + offset)
		if v < 0 {
			if b == 0 {
				v = 0
			} else {
				v = tp[len(tp)-1].Timer
			}
		}
		tp = append(tp, timingPoint{Beat: b, Timer: math.Round(v*1000) / 1000})
	}
	if tp[len(tp)-1].Beat < end {
		v := at(end + offset)
		if v < tp[len(tp)-1].Timer {
			v = tp[len(tp)-1].Timer
		}
		tp = append(tp, timingPoint{Beat: end, Timer: math.Round(v*1000) / 1000})
	}
	if len(tp) < 2 {
		return nil, false
	}
	return tp, true
}

// nearFit is the best match between the notes and the sound within reach
// seconds either way: a note a few frames off is still on the beat.
func nearFit(env, imp []float64, reachSec, fps float64) float64 {
	reach := int(math.Round(reachSec * fps))
	if reach < 1 {
		reach = 1
	}
	best := math.Inf(-1)
	for lag := -reach; lag <= reach; lag++ {
		a, b := 0, len(env)
		if lag < 0 {
			a = -lag
		} else {
			b -= lag
		}
		if b-a < len(env)/2 {
			continue
		}
		sum := 0.0
		for i := a; i < b; i++ {
			sum += env[i] * imp[i+lag]
		}
		if v := sum / float64(len(env)); v > best {
			best = v
		}
	}
	if math.IsInf(best, -1) {
		return 0
	}
	return best
}
