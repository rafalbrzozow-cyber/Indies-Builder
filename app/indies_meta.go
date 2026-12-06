package main

// The .indies metadata file: reading the chart and writing the header the game expects.

import (
	"math"
	"strconv"
	"strings"
)

type timingPoint struct {
	Beat  float64 `json:"beat"`
	Timer float64 `json:"timer"`
}

type phasePoint struct {
	Beat      float64 `json:"beat"`
	Phase     int     `json:"phase"`
	Power     float64 `json:"power"`
	PhaseName string  `json:"phaseName"`
}

type chartNote struct {
	Beat     float64 `json:"Beat"`
	Strength int     `json:"Strength"`
	Id       int     `json:"Id"`
}

type metaFile struct {
	NameArtist        string        `json:"NameArtist"`
	NameSong          string        `json:"NameSong"`
	NameCharter       string        `json:"NameCharter"`
	FilePath          string        `json:"FilePath"`
	SongOffsetSeconds float64       `json:"SongOffsetSeconds"`
	SongTiming        []timingPoint `json:"SongTiming"`
	SongPhases        []phasePoint  `json:"SongPhases"`
	ChartEasy         []chartNote   `json:"ChartEasy"`
	ChartNormal       []chartNote   `json:"ChartNormal"`
	ChartHard         []chartNote   `json:"ChartHard"`
	ChartExtreme      []chartNote   `json:"ChartExtreme"`
}

var phaseTable = map[string]struct {
	No    int
	Power float64
}{
	"intro":      {1, 0.6},
	"verse":      {2, 0.7},
	"pre-chorus": {3, 0.75},
	"chorus":     {4, 0.9},
	"bridge":     {5, 0.8},
	"solo":       {6, 0.85},
	"outro":      {7, 0.7},
}

var diffToField = map[string]*[]chartNote{}

func chartSections(text string) map[string][]string {
	out := map[string][]string{}
	cur := ""
	// Some chart files open with a byte-order mark and use Windows line ends;
	// without cleaning both, the very first "[" of the file is hidden and the
	// whole first section (the one that says how fine the file's clock is) is
	// never read.
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			cur = line[1 : len(line)-1]
			out[cur] = []string{}
			continue
		}
		if line == "{" || line == "}" {
			continue
		}
		if cur != "" {
			out[cur] = append(out[cur], line)
		}
	}
	return out
}

func numberAfterEquals(line string) (string, string, bool) {
	i := strings.Index(line, "=")
	if i < 0 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:i])
	val := strings.TrimSpace(line[i+1:])
	return key, val, true
}

func floatVal(s string) float64 {
	v, err := strconv.ParseFloat(strings.Trim(s, `"`), 64)
	if err != nil {
		return 0
	}
	return v
}

// Turns notes.chart into the contents of meta.json.
func buildMeta(chartText, name, artist, charter string) (*metaFile, map[string]int, error) {
	sections := chartSections(chartText)

	res := 480
	for _, line := range sections["Song"] {
		if key, val, ok := numberAfterEquals(line); ok {
			switch key {
			case "Name":
				if v := strings.Trim(val, `"`); v != "" {
					name = v
				}
			case "Artist":
				if v := strings.Trim(val, `"`); v != "" {
					artist = v
				}
			case "Charter":
				if v := strings.Trim(val, `"`); v != "" {
					charter = v
				}
			case "Resolution":
				if r := int(floatVal(val)); r > 0 {
					res = r
				}
			}
		}
	}

	// tempo map
	type tempo struct {
		tick int
		bpm  float64
	}
	var tempos []tempo
	for _, line := range sections["SyncTrack"] {
		parts := strings.Fields(line)
		if len(parts) >= 4 && parts[1] == "=" && parts[2] == "B" {
			tick, err := strconv.Atoi(parts[0])
			if err != nil {
				continue
			}
			bpm := floatVal(parts[3]) / 1000.0
			if bpm > 0 {
				tempos = append(tempos, tempo{tick, bpm})
			}
		}
	}
	for i := 1; i < len(tempos); i++ {
		for j := i; j > 0 && tempos[j].tick < tempos[j-1].tick; j-- {
			tempos[j], tempos[j-1] = tempos[j-1], tempos[j]
		}
	}
	if len(tempos) == 0 || tempos[0].tick != 0 {
		tempos = append([]tempo{{0, 120}}, tempos...)
	}

	// The tempo map, kept as whole seconds-from-start per beat.
	type tempoSeg struct{ beat, timer, bpm float64 }
	segs := []tempoSeg{}
	timer := 0.0
	prevTick, prevBPM := tempos[0].tick, tempos[0].bpm
	for i, t := range tempos {
		if i > 0 {
			timer += float64(t.tick-prevTick) / float64(res) * (60.0 / prevBPM)
		}
		segs = append(segs, tempoSeg{beat: float64(t.tick) / float64(res), timer: timer, bpm: t.bpm})
		prevTick, prevBPM = t.tick, t.bpm
	}
	// Seconds at a given beat: the game only accepts whole-beat anchors, so we
	// round each tempo change up to the next beat and never go backwards.
	timeAtBeat := func(b float64) float64 {
		s := segs[0]
		for _, x := range segs {
			if x.beat <= b+1e-9 {
				s = x
			}
		}
		return s.timer + (b-s.beat)*(60.0/s.bpm)
	}

	// sections
	phases := []phasePoint{}
	for _, line := range sections["Events"] {
		if !strings.Contains(line, `= E "section `) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		tick, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		idx := strings.Index(line, `"section `)
		nm := strings.Trim(strings.TrimSpace(line[idx+len(`"section `):]), `"`)
		info, ok := phaseTable[strings.ToLower(nm)]
		if !ok {
			info.No, info.Power = 2, 0.7
		}
		phases = append(phases, phasePoint{
			Beat:      math.Round(float64(tick)/float64(res)*10000) / 10000,
			Phase:     info.No,
			Power:     info.Power,
			PhaseName: nm,
		})
	}

	// notes
	charts := map[string][]chartNote{}
	diffs := map[string]string{
		"EasyDrums":   "ChartEasy",
		"MediumDrums": "ChartNormal",
		"HardDrums":   "ChartHard",
		"ExpertDrums": "ChartExtreme",
	}
	for diff, field := range diffs {
		perTick := map[int]map[int]int{}
		for _, line := range sections[diff] {
			parts := strings.Fields(line)
			if len(parts) < 5 || parts[2] != "N" {
				continue
			}
			tick, err1 := strconv.Atoi(parts[0])
			lane, err2 := strconv.Atoi(parts[3])
			if err1 != nil || err2 != nil {
				continue
			}
			if perTick[tick] == nil {
				perTick[tick] = map[int]int{}
			}
			perTick[tick][lane]++
		}
		ticks := make([]int, 0, len(perTick))
		for t := range perTick {
			ticks = append(ticks, t)
		}
		sortInts(ticks)

		for _, tick := range ticks {
			lanes := perTick[tick]
			var upper []int
			for _, l := range []int{2, 3, 4} {
				if _, ok := lanes[l]; ok {
					upper = append(upper, l)
				}
			}
			isCym := map[int]bool{}
			for _, l := range upper {
				isCym[l] = (l == 2 && hasLane(lanes, 66)) || (l == 3 && hasLane(lanes, 67)) || (l == 4 && hasLane(lanes, 68))
			}
			assigned := pickUpperLaneIDs(upper, isCym)
			beat := float64(tick) / float64(res)

			for _, lane := range []int{0, 1} {
				if !hasLane(lanes, lane) {
					continue
				}
				charts[field] = append(charts[field], chartNote{Beat: beat, Strength: strengthNeutral, Id: lane})
			}
			for _, lane := range upper {
				inst, ok := assigned[lane]
				if !ok {
					continue
				}
				charts[field] = append(charts[field], chartNote{Beat: beat, Strength: strengthNeutral, Id: inst})
			}
		}
	}

	ensureCharts(charts)

	lastBeat := 0.0
	for _, arr := range charts {
		for _, n := range arr {
			if n.Beat > lastBeat {
				lastBeat = n.Beat
			}
		}
	}

	// Anchors: beat 0, every tempo change (rounded up to a whole beat) and one
	// beat past the last note, so the game never runs off the end of the map.
	anchors := []float64{0, 1}
	for _, s := range segs {
		if s.beat <= 0 {
			continue
		}
		b := math.Ceil(s.beat)
		if b > anchors[len(anchors)-1] {
			anchors = append(anchors, b)
		}
	}
	// The game needs the map to run a few beats past the last note, otherwise
	// the song clock reaches the end while pads are still falling.
	end := math.Ceil(lastBeat + 4)
	if end <= anchors[len(anchors)-1] {
		end = anchors[len(anchors)-1] + 1
	}
	anchors = append(anchors, end)
	timing := make([]timingPoint, 0, len(anchors))
	for _, b := range anchors {
		timing = append(timing, timingPoint{Beat: b, Timer: math.Round(timeAtBeat(b)*1000) / 1000})
	}
	phases = ensurePhases(phases, lastBeat)

	meta := &metaFile{
		NameArtist:   artist,
		NameSong:     name,
		NameCharter:  charter,
		FilePath:     "audio.ogg",
		SongTiming:   timing,
		SongPhases:   phases,
		ChartEasy:    charts["ChartEasy"],
		ChartNormal:  charts["ChartNormal"],
		ChartHard:    charts["ChartHard"],
		ChartExtreme: charts["ChartExtreme"],
	}
	counts := map[string]int{}
	for key, field := range diffs {
		counts[key] = len(charts[field])
	}
	return meta, counts, nil
}

// The game treats strength 1 as a plain note. 0 and 2 are the special
// "Crystal" and "Burning" notes used only by the arcade mode, so a converted
// classic chart always uses 1.
const strengthNeutral = 1

// sanitizeMeta is the last check before saving: whole-beat timing anchors in
// order, all four charts present, no empty lists left as null.
func sanitizeMeta(m *metaFile) {
	outTiming := make([]timingPoint, 0, len(m.SongTiming))
	for _, p := range m.SongTiming {
		b := math.Round(p.Beat)
		if len(outTiming) > 0 && b <= outTiming[len(outTiming)-1].Beat {
			continue
		}
		outTiming = append(outTiming, timingPoint{Beat: b, Timer: math.Round(p.Timer*1000) / 1000})
	}
	if len(outTiming) == 0 {
		outTiming = []timingPoint{{Beat: 0, Timer: 0}}
	}
	m.SongTiming = outTiming
	if m.SongPhases == nil {
		m.SongPhases = []phasePoint{}
	}
	m.ChartEasy = tidyNotes(m.ChartEasy)
	m.ChartNormal = tidyNotes(m.ChartNormal)
	m.ChartHard = tidyNotes(m.ChartHard)
	m.ChartExtreme = tidyNotes(m.ChartExtreme)
}

func hasLane(m map[int]int, lane int) bool {
	_, ok := m[lane]
	return ok
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
