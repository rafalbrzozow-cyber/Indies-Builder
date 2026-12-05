package main

// Builds a ready .indies file: notes, tempo, sections, audio, cover, preview.

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"indiesbuilder/audio"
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
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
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

// How many seconds of music go into the short player preview.
// The game wants a short mono preview: 12 seconds at 22050 samples per second.
const (
	previewSeconds = 12.0
	previewRate    = 22050
)

// Turns samples into a WAV file (a short preview for the player in the menu).
func previewWAV(t *audio.Track, seconds float64) []byte {
	if t.Frames <= 0 || t.Rate <= 0 {
		return nil
	}
	if seconds <= 0 || seconds > previewSeconds {
		seconds = previewSeconds
	}
	outFrames := int(seconds * previewRate)
	srcFrames := int(seconds * float64(t.Rate))
	if srcFrames > t.Frames {
		srcFrames = t.Frames
	}
	if srcFrames <= 0 || outFrames <= 0 {
		return nil
	}
	var buf bytes.Buffer
	dataLen := outFrames * 2
	buf.WriteString("RIFF")
	writeU32(&buf, uint32(36+dataLen))
	buf.WriteString("WAVEfmt ")
	writeU32(&buf, 16)
	writeU16(&buf, 1)
	writeU16(&buf, 1)
	writeU32(&buf, previewRate)
	writeU32(&buf, previewRate*2)
	writeU16(&buf, 2)
	writeU16(&buf, 16)
	buf.WriteString("data")
	writeU32(&buf, uint32(dataLen))
	ratio := float64(t.Rate) / previewRate
	for i := 0; i < outFrames; i++ {
		pos := float64(i) * ratio
		j := int(pos)
		if j >= srcFrames-1 {
			j = srcFrames - 1
		}
		frac := float32(pos - float64(j))
		sample := func(idx int) float32 {
			var v float32
			for c := 0; c < t.Channels; c++ {
				v += t.Samples[idx*t.Channels+c]
			}
			return v / float32(t.Channels)
		}
		v := sample(j)
		if j+1 < srcFrames {
			v = v*(1-frac) + sample(j+1)*frac
		}
		if v > 1 {
			v = 1
		}
		if v < -1 {
			v = -1
		}
		writeU16(&buf, uint16(int16(v*32767)))
	}
	return buf.Bytes()
}

func writeU32(b *bytes.Buffer, v uint32) {
	b.Write([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)})
}

func writeU16(b *bytes.Buffer, v uint16) {
	b.Write([]byte{byte(v), byte(v >> 8)})
}

// Draws a cover when the pack has none: the Smash Drums badge on a warm
// glow, so a missing cover still looks like part of the game.
func fallbackCover(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		t := float64(y) / float64(size-1)
		r := 26 - 15*t
		g := 13 - 7*t
		b := 10 - 5*t
		for x := 0; x < size; x++ {
			dx := (float64(x) - float64(size)*0.5) / (float64(size) * 0.62)
			dy := (float64(y) - float64(size)*0.62) / (float64(size) * 0.62)
			glow := 1 - math.Sqrt(dx*dx+dy*dy)
			if glow < 0 {
				glow = 0
			}
			glow *= glow
			img.Set(x, y, color.RGBA{
				R: clamp8(r + 210*glow),
				G: clamp8(g + 96*glow),
				B: clamp8(b + 18*glow),
				A: 255,
			})
		}
	}
	drawLogo(img, brandLogoPNG(), 0.66, 0.0)
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// Draws the badge onto an image: share is the fraction of the width, dy is
// the shift down as a fraction of the height. With no badge file it does nothing.
func drawLogo(dst *image.RGBA, data []byte, share, dy float64) {
	if len(data) == 0 {
		return
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		src2, _, err2 := image.Decode(bytes.NewReader(data))
		if err2 != nil {
			return
		}
		src = src2
	}
	sb := src.Bounds()
	if sb.Dx() == 0 || sb.Dy() == 0 {
		return
	}
	db := dst.Bounds()
	w := int(float64(db.Dx()) * share)
	h := w * sb.Dy() / sb.Dx()
	if h > db.Dy()*9/10 {
		h = db.Dy() * 9 / 10
		w = h * sb.Dx() / sb.Dy()
	}
	offX := (db.Dx() - w) / 2
	offY := (db.Dy()-h)/2 + int(float64(db.Dy())*dy)
	for y := 0; y < h; y++ {
		sy := sb.Min.Y + y*sb.Dy()/h
		for x := 0; x < w; x++ {
			sx := sb.Min.X + x*sb.Dx()/w
			sr, sg, sbl, sa := src.At(sx, sy).RGBA()
			if sa == 0 {
				continue
			}
			px := offX + x
			py := offY + y
			if !(image.Point{X: px, Y: py}).In(db) {
				continue
			}
			a := float64(sa) / 65535
			dr, dg, dbl, _ := dst.At(px, py).RGBA()
			dst.Set(px, py, color.RGBA{
				R: clamp8(float64(sr>>8)*a + float64(dr>>8)*(1-a)),
				G: clamp8(float64(sg>>8)*a + float64(dg>>8)*(1-a)),
				B: clamp8(float64(sbl>>8)*a + float64(dbl>>8)*(1-a)),
				A: 255,
			})
		}
	}
}

func clamp8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// uniquePath stops a second song with the same name from overwriting the
// first. The same song (same name, artist and charter) is simply written again.
func uniquePath(path string, meta *metaFile) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	if sameSongFile(path, meta) {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 2; i < 1000; i++ {
		cand := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return path
}

// sameSongFile reports whether the finished file at this path is the same song.
func sameSongFile(path string, meta *metaFile) bool {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "meta.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return false
		}
		var old struct {
			NameArtist  string `json:"NameArtist"`
			NameSong    string `json:"NameSong"`
			NameCharter string `json:"NameCharter"`
		}
		err = json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&old)
		rc.Close()
		return err == nil && old.NameArtist == meta.NameArtist &&
			old.NameSong == meta.NameSong && old.NameCharter == meta.NameCharter
	}
	return false
}

func safeFileName(s string) string {
	bad := `\/:*?"<>|`
	out := strings.Map(func(r rune) rune {
		if strings.ContainsRune(bad, r) {
			return -1
		}
		return r
	}, s)
	out = strings.TrimSpace(out)
	if out == "" {
		out = "song"
	}
	return out
}

// Assembles the .indies file.
func writeIndies(outDir string, meta *metaFile, ogg []byte, cover []byte, preview []byte, display string) (string, error) {
	os.MkdirAll(outDir, 0o755)
	target := uniquePath(filepath.Join(outDir, safeFileName(display)+".indies"), meta)
	tmp := target + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)

	// The game reads the archive entry by entry, following the sizes written in
	// each local header. Go's plain Create() streams entries and therefore leaves
	// the sizes at zero with a "data descriptor" behind the data - Smash Drums
	// then shows no cover and hangs on such a file. Every entry is compressed
	// here up front so the sizes and the checksum are known before the header is
	// written, exactly like the archive the game ships itself.
	stamp := time.Now()
	dosTime := uint16(stamp.Hour()<<11 | stamp.Minute()<<5 | stamp.Second()/2)
	dosDate := uint16((stamp.Year()-1980)<<9 | int(stamp.Month())<<5 | stamp.Day())

	add := func(name string, data []byte, attrs uint32) error {
		var packed bytes.Buffer
		fw, err := flate.NewWriter(&packed, flate.DefaultCompression)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
		if err := fw.Close(); err != nil {
			return err
		}
		hdr := &zip.FileHeader{
			Name:               name,
			Method:             zip.Deflate,
			ModifiedTime:       dosTime,
			ModifiedDate:       dosDate,
			CRC32:              crc32.ChecksumIEEE(data),
			CompressedSize64:   uint64(packed.Len()),
			UncompressedSize64: uint64(len(data)),
			ExternalAttrs:      attrs,
		}
		w, err := zw.CreateRaw(hdr)
		if err != nil {
			return err
		}
		_, err = w.Write(packed.Bytes())
		return err
	}

	sanitizeMeta(meta)
	metaJSON, err := json.MarshalIndent(meta, "", "    ")
	if err != nil {
		zw.Close()
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := add("meta.json", metaJSON, 0x01800000); err != nil {
		zw.Close()
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := add("audio.ogg", ogg, 0x81B60000); err != nil {
		zw.Close()
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if len(cover) > 0 {
		if err := add("cover.png", cover, 0x81B60000); err != nil {
			zw.Close()
			f.Close()
			os.Remove(tmp)
			return "", err
		}
	}
	if len(preview) > 0 {
		if err := add("preview.wav", preview, 0x81B60000); err != nil {
			zw.Close()
			f.Close()
			os.Remove(tmp)
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := verifyIndiesLayout(tmp); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := placeFile(tmp, target); err != nil {
		return "", err
	}
	return target, nil
}

// verifyIndiesLayout re-reads the finished file the way the game does - entry by
// entry, trusting only the sizes stored in each local header. An entry with a
// zero size there (the way a streaming zip writer records it) makes the game
// show no cover and hang, so such a file must never leave the program.
func verifyIndiesLayout(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	need := map[string]bool{"meta.json": false, "audio.ogg": false}
	pos := 0
	for len(raw)-pos >= 30 && string(raw[pos:pos+4]) == "PK\x03\x04" {
		flags := int(raw[pos+6]) | int(raw[pos+7])<<8
		packed := int(uint32(raw[pos+18]) | uint32(raw[pos+19])<<8 | uint32(raw[pos+20])<<16 | uint32(raw[pos+21])<<24)
		plain := int(uint32(raw[pos+22]) | uint32(raw[pos+23])<<8 | uint32(raw[pos+24])<<16 | uint32(raw[pos+25])<<24)
		nameLen := int(raw[pos+26]) | int(raw[pos+27])<<8
		extraLen := int(raw[pos+28]) | int(raw[pos+29])<<8
		if flags&0x08 != 0 || packed == 0 || plain == 0 {
			return errors.New("the file cannot be built correctly — internal archive problem")
		}
		body := pos + 30 + nameLen + extraLen
		if body+packed > len(raw) {
			return errors.New("the file cannot be built correctly — the audio was not written in full")
		}
		name := string(raw[pos+30 : pos+30+nameLen])
		if _, ok := need[name]; ok {
			need[name] = true
		}
		pos = body + packed
	}
	if string(raw[pos:min(pos+4, len(raw))]) != "PK\x01\x02" {
		return errors.New("the file cannot be built correctly — the archive is incomplete")
	}
	for name, found := range need {
		if !found {
			return fmt.Errorf("the file cannot be built correctly — %s missing", name)
		}
	}
	return nil
}

// placeFile moves the finished file to its destination. Windows can lock a
// file for a moment (antivirus scan, an open preview), so we try a few times
// before calling the write failed. On every failure we clean up the leftover.
func placeFile(tmp, target string) error {
	var last error
	for attempt := 0; attempt < 6; attempt++ {
		if err := os.Rename(tmp, target); err == nil {
			return nil
		} else {
			last = err
		}
		if os.IsPermission(last) && attempt == 2 {
			// the old file may have been marked read-only
			_ = os.Chmod(target, 0o644)
		}
		time.Sleep(time.Duration(120+attempt*120) * time.Millisecond)
	}
	// Last attempt: remove the old file and move the new one in.
	if err := os.Remove(target); err == nil {
		if err := os.Rename(tmp, target); err == nil {
			return nil
		}
	}
	os.Remove(tmp)
	if os.IsPermission(last) {
		return errors.New("cannot save the file in the output folder — the file is open in another program or the folder is read-only")
	}
	if last == nil {
		last = errors.New("cannot save the file in the output folder")
	}
	return fmt.Errorf("cannot save the file in the output folder: %w", last)
}

var errNoChart = errors.New("the pack has no notes")
var errNoAudio = errors.New("could not read the audio from this pack")
var errNoDrums = errors.New("this pack has no drum notes — guitar only, and the game needs drums")
var _ = fmt.Sprintf
