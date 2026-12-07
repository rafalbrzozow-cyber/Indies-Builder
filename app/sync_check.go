package main

// Checking that a finished chart really falls on the music, and moving it when
// it clearly does not. Used after conversion: it catches packs that never said
// they were out of step, or that said it wrongly.
//
// The check compares the drum chart against rises in the sound's spectrum.
// A single pass can be fooled by a song repeating its own bar, so a candidate
// shift must reappear when the analysis is run at a coarser step. That is what
// tells a real, constant offset (Avatar — Don't Go In The Forest sat two
// seconds off) from the false peaks of a steady groove.

import (
	"math"

	"indiesbuilder/audio"
)

const (
	// Analysis window and the two steps it is run at (about 21 ms window,
	// 10.7 ms and 21.3 ms steps at 48 kHz).
	syncWindow = 2048
	syncHop    = 512
	// syncSearch searches this many seconds either way. A larger mistake is
	// not a timing offset any more, it is a different song.
	syncSearch = 3.0
	// syncMinShift is the smallest move that matters in the hands: below it
	// nobody notices, and many packs sit a few tens of ms off by design.
	syncMinShift = 0.12
	// syncSureShift is the smallest move the check will make on its own.
	syncSureShift = 0.25
	// syncMinFit is the weakest match worth believing at all.
	syncMinFit = 0.02
	// syncAgree is how closely the coarse run must confirm the shift.
	syncAgree = 0.10
)

// syncReport says what the check found.
type syncReport struct {
	Checked   bool    // there was enough drumming to judge at all
	Shift     float64 // seconds to add to the chart so it falls on the sound
	Fit       float64 // how well the chart matches at that shift
	FitAtZero float64 // how well it matches without moving anything
	Sure      bool    // the shift survived a second, coarser look
}

// checkSync compares the drum chart against the sound and reports the shift
// that lines them up. It never guesses: a song with too few notes, too little
// sound or an unstable peak comes back unchecked or unsure.
func checkSync(t *audio.Track, m *metaFile) syncReport {
	rep, ok := checkAt(t, m, syncHop)
	if !ok {
		return syncReport{}
	}
	if math.Abs(rep.Shift) < syncMinShift {
		return rep
	}
	if rep.Fit < syncMinFit || rep.Fit < 1.5*rep.FitAtZero || math.Abs(rep.Shift) < syncSureShift {
		return rep
	}
	coarse, ok := checkAt(t, m, syncHop*2)
	if debugSync() {
		printSyncDebug(rep, coarse, ok)
	}
	if ok && math.Abs(coarse.Shift-rep.Shift) <= syncAgree {
		rep.Sure = true
	}
	return rep
}

// checkAt is one full measurement at the given step of the loudness frames.
func checkAt(t *audio.Track, m *metaFile, hop int) (syncReport, bool) {
	if t == nil || t.Rate <= 0 || t.Channels <= 0 || t.Frames <= syncWindow {
		return syncReport{}, false
	}
	notes := densestChart(m)
	if len(notes) < 40 {
		return syncReport{}, false
	}
	if seconds := float64(t.Frames) / float64(t.Rate); seconds < 20 {
		return syncReport{}, false
	}

	env := onsetEnvelope(t, hop)
	if len(env) < 8 {
		return syncReport{}, false
	}
	envMean, envStd := meanStd(env)
	if envStd == 0 {
		return syncReport{}, false
	}
	for i := range env {
		env[i] = (env[i] - envMean) / envStd
	}
	imp := smoothedImpulses(notes, m.SongTiming, t.Rate, hop, len(env))
	if impPeak(imp) == 0 {
		return syncReport{}, false
	}

	maxLag := int(syncSearch * float64(t.Rate) / float64(hop))
	if maxLag >= len(env)/2 {
		maxLag = len(env)/2 - 1
	}
	if maxLag < 1 {
		return syncReport{}, false
	}
	fit := func(lag int) (float64, bool) {
		from, to := 0, len(env)
		if lag < 0 {
			from = -lag
		} else {
			to -= lag
		}
		if to-from < len(env)/2 {
			return 0, false
		}
		sum := 0.0
		for i := from; i < to; i++ {
			sum += env[i] * imp[i+lag]
		}
		return sum / float64(len(env)), true
	}

	bestLag, best := 0, 0.0
	for lag := -maxLag; lag <= maxLag; lag++ {
		if f, ok := fit(lag); ok && f > best {
			best, bestLag = f, lag
		}
	}
	if best <= 0 {
		return syncReport{}, false
	}
	atZero, okZero := fit(0)
	if !okZero {
		atZero = 0
	}
	// A chart that sits later than the music shows as a positive lag; the move
	// that repairs it points the other way.
	shift := -float64(bestLag) * float64(hop) / float64(t.Rate)

	return syncReport{
		Checked:   true,
		Shift:     shift,
		Fit:       best,
		FitAtZero: atZero,
	}, true
}

// densestChart returns the difficulty with the most notes — the best witness
// of where the drumming really is.
func densestChart(m *metaFile) []chartNote {
	best := m.ChartExtreme
	for _, c := range [][]chartNote{m.ChartEasy, m.ChartNormal, m.ChartHard} {
		if len(c) > len(best) {
			best = c
		}
	}
	return best
}

// onsetEnvelope turns the sound into one number per step: how much new sound
// arrives there, measured across the whole frequency range. Drums are
// broadband hits, so a rise marks them even when the rest of the band plays on.
func onsetEnvelope(t *audio.Track, hop int) []float64 {
	win := syncWindow
	if t.Frames < win {
		return nil
	}
	frames := (t.Frames-win)/hop + 1
	hann := make([]float64, win)
	for i := range hann {
		hann[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(win-1))
	}
	mono := make([]float64, win)
	bins := win/2 + 1
	prev := make([]float64, bins)
	mag := make([]float64, bins)
	out := make([]float64, frames)
	for f := 0; f < frames; f++ {
		base := f * hop
		for i := 0; i < win; i++ {
			idx := (base + i) * t.Channels
			var v float64
			for c := 0; c < t.Channels; c++ {
				v += float64(t.Samples[idx+c])
			}
			mono[i] = v / float64(t.Channels) * hann[i]
		}
		fftMag(mono, mag)
		if f > 0 {
			rise := 0.0
			for k := 0; k < bins; k++ {
				if d := mag[k] - prev[k]; d > 0 {
					rise += d
				}
			}
			out[f] = rise
		}
		copy(prev, mag)
	}
	return out
}

// smoothedImpulses places the chart notes on the envelope's time grid and
// blurs each into its neighbours, so a few milliseconds do not decide.
func smoothedImpulses(notes []chartNote, timing []timingPoint, rate, hop, frames int) []float64 {
	out := make([]float64, frames)
	kernel := [7]float64{}
	sum := 0.0
	for i := -3; i <= 3; i++ {
		w := math.Exp(-0.5 * float64(i*i) / 2.25)
		kernel[i+3] = w
		sum += w
	}
	for i := range kernel {
		kernel[i] /= sum
	}
	fps := float64(rate) / float64(hop)
	for _, n := range notes {
		sec := beatTime(timing, n.Beat)
		if sec < 0 {
			continue
		}
		center := int(math.Round(sec * fps))
		for k := -3; k <= 3; k++ {
			idx := center + k
			if idx >= 0 && idx < frames {
				out[idx] += kernel[k+3]
			}
		}
	}
	return out
}

// beatTime reads the song's beat map: the moment, in seconds, of a beat.
func beatTime(timing []timingPoint, beat float64) float64 {
	if len(timing) == 0 {
		return 0
	}
	if beat <= timing[0].Beat {
		return timing[0].Timer + (beat-timing[0].Beat)*0.5
	}
	for i := 0; i+1 < len(timing); i++ {
		a, b := timing[i], timing[i+1]
		if beat <= b.Beat {
			span := b.Beat - a.Beat
			if span <= 0 {
				return a.Timer
			}
			return a.Timer + (beat-a.Beat)/span*(b.Timer-a.Timer)
		}
	}
	last, prev := timing[len(timing)-1], timing[len(timing)-2]
	step := 0.5
	if last.Beat > prev.Beat {
		step = (last.Timer - prev.Timer) / (last.Beat - prev.Beat)
	}
	return last.Timer + (beat-last.Beat)*step
}

func meanStd(v []float64) (float64, float64) {
	if len(v) == 0 {
		return 0, 0
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	mean := sum / float64(len(v))
	sq := 0.0
	for _, x := range v {
		d := x - mean
		sq += d * d
	}
	return mean, math.Sqrt(sq / float64(len(v)))
}

func impPeak(v []float64) float64 {
	max := 0.0
	for _, x := range v {
		if x > max {
			max = x
		}
	}
	return max
}
