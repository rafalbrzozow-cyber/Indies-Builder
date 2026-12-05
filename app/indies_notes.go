package main

// Cleaning up the notes of a chart before it is written out.

import (
	"math"
	"sort"
)

// tidyNotes sorts a chart, drops impossible notes and duplicates and sets the
// plain strength. Duplicates and unsorted notes are known to freeze the game.
func tidyNotes(src []chartNote) []chartNote {
	// 1. Snap to a sixteenth of a beat, drop impossible ids and set the plain
	//    strength. Real MIDI timing lands between gridlines and the game plays
	//    on the grid.
	snapped := make([]chartNote, 0, len(src))
	for _, n := range src {
		if n.Id < 0 || n.Id > 5 {
			continue
		}
		b := math.Round(n.Beat*4) / 4
		if b < 0 {
			continue
		}
		snapped = append(snapped, chartNote{Beat: b, Id: n.Id, Strength: strengthNeutral})
	}
	// 2. Sort and merge notes that landed on the same grid cell and pad.
	sort.Slice(snapped, func(i, j int) bool {
		if snapped[i].Beat != snapped[j].Beat {
			return snapped[i].Beat < snapped[j].Beat
		}
		return snapped[i].Id < snapped[j].Id
	})
	uniq := snapped[:0]
	for _, n := range snapped {
		if len(uniq) > 0 && uniq[len(uniq)-1].Beat == n.Beat && uniq[len(uniq)-1].Id == n.Id {
			continue
		}
		uniq = append(uniq, n)
	}
	uniq = limitHiHats(uniq)
	uniq = capChords(uniq)
	return uniq
}

// limitHiHats keeps at most one hi-hat per eighth of a beat — dense sixteenth
// hi-hat runs are unplayable and make the song stutter.
func limitHiHats(notes []chartNote) []chartNote {
	const slot = 0.5
	out := make([]chartNote, 0, len(notes))
	lastHat := math.Inf(-1)
	for _, n := range notes {
		if n.Id == 4 {
			if n.Beat-lastHat < slot-1e-9 {
				continue
			}
			lastHat = n.Beat
		}
		out = append(out, n)
	}
	return out
}

// capChords keeps at most two pads per hit: Smash Drums has no more than two
// hands, and a three-note wall is unhittable.
func capChords(notes []chartNote) []chartNote {
	priority := map[int]int{0: 0, 1: 1, 2: 2, 5: 3, 4: 4, 3: 5}
	const window = 1.0 / 32.0
	out := make([]chartNote, 0, len(notes))
	for i := 0; i < len(notes); {
		j := i + 1
		for j < len(notes) && notes[j].Beat-notes[i].Beat <= window+1e-9 {
			j++
		}
		group := notes[i:j]
		if len(group) <= 2 {
			out = append(out, group...)
			i = j
			continue
		}
		ranked := append([]chartNote{}, group...)
		sort.SliceStable(ranked, func(a, b int) bool {
			return priority[ranked[a].Id] < priority[ranked[b].Id]
		})
		keep := ranked[:2]
		sort.Slice(keep, func(a, b int) bool { return keep[a].Beat < keep[b].Beat })
		out = append(out, keep...)
		i = j
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Beat != out[b].Beat {
			return out[a].Beat < out[b].Beat
		}
		return out[a].Id < out[b].Id
	})
	return out
}

// thinChart keeps every note that sits on a grid of the given step, used to
// make an easier chart out of a harder one.
func thinChart(src []chartNote, step float64) []chartNote {
	out := make([]chartNote, 0, len(src))
	for _, n := range src {
		if math.Abs(n.Beat/step-math.Round(n.Beat/step)) < 1e-6 {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return src
	}
	return out
}

// ensureCharts makes all four difficulties present: the game reads every chart
// even when the pack only had one, and a missing one freezes it.
func ensureCharts(charts map[string][]chartNote) {
	order := []string{"ChartEasy", "ChartNormal", "ChartHard", "ChartExtreme"}
	for _, k := range order {
		if charts[k] == nil {
			charts[k] = []chartNote{}
		}
	}
	if len(charts["ChartExtreme"]) == 0 {
		best := ""
		for _, k := range order {
			if len(charts[k]) > len(charts[best]) {
				best = k
			}
		}
		if best != "" {
			charts["ChartExtreme"] = charts[best]
		}
	}
	if len(charts["ChartHard"]) == 0 && len(charts["ChartExtreme"]) > 0 {
		charts["ChartHard"] = thinChart(charts["ChartExtreme"], 0.5)
	}
	if len(charts["ChartNormal"]) == 0 && len(charts["ChartExtreme"]) > 0 {
		charts["ChartNormal"] = thinChart(charts["ChartExtreme"], 1)
	}
	// Easy comes last and is thinned from Normal, so a pack that only shipped
	// one difficulty still shows a playable Easy instead of an empty chart —
	// the game reads all four and an empty one makes it stall on load.
	if len(charts["ChartEasy"]) == 0 && len(charts["ChartNormal"]) > 0 {
		charts["ChartEasy"] = thinChart(charts["ChartNormal"], 2)
	}
	for _, k := range order {
		charts[k] = tidyNotes(charts[k])
	}
}

// ensurePhases gives the song at least an intro: without a phase the lighting
// system has nothing to read and the song can lock up.
func ensurePhases(phases []phasePoint, lastBeat float64) []phasePoint {
	for i := 1; i < len(phases); i++ {
		for j := i; j > 0 && phases[j].Beat < phases[j-1].Beat; j-- {
			phases[j], phases[j-1] = phases[j-1], phases[j]
		}
	}
	uniq := make([]phasePoint, 0, len(phases))
	for _, p := range phases {
		if len(uniq) > 0 && uniq[len(uniq)-1].Beat == p.Beat {
			continue
		}
		uniq = append(uniq, p)
	}
	phases = uniq
	if len(phases) == 0 || phases[0].Beat > 0 {
		phases = append([]phasePoint{{Beat: 0, Phase: 1, Power: 0.6, PhaseName: "Intro"}}, phases...)
	}
	if len(phases) == 1 && lastBeat > 16 {
		phases = append(phases, phasePoint{Beat: math.Floor(lastBeat / 2), Phase: 4, Power: 0.9, PhaseName: "Chorus"})
	}
	if lastBeat > 8 {
		outro := math.Max(1, math.Floor(lastBeat)-4)
		if outro > phases[len(phases)-1].Beat {
			phases = append(phases, phasePoint{Beat: outro, Phase: 7, Power: 0.7, PhaseName: "Outro"})
		}
	}
	return phases
}
