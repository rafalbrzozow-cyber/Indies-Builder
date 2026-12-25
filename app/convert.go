package main

// The conversion pipeline: one pack in, one ready .indies file out.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"indiesbuilder/audio"
)

type ConvertOptions struct {
	FetchCovers bool
	KeepPreview bool
	Quality     int
}

type ConvertResult struct {
	Path     string         `json:"path"`
	Title    string         `json:"title"`
	Artist   string         `json:"artist"`
	Display  string         `json:"display"`
	Notes    map[string]int `json:"notes"`
	Seconds  float64        `json:"seconds"`
	Channels int            `json:"channels"`
	Cover    string         `json:"cover"`
	OutPath  string         `json:"outPath"`
	Size     int64          `json:"size"`
	Took     float64        `json:"took"`
	// What the timing check found: how far the notes sat from the music, and
	// whether it had enough drumming to judge at all.
	SyncChecked bool    `json:"syncChecked"`
	SyncSure    bool    `json:"syncSure"`
	SyncShift   float64 `json:"syncShift"`
}

// convertPack turns a single pack (folder, zip or console package) into an
// .indies file inside outDir. The log callback receives short, human lines
// that both the CLI and the window show.
func convertPack(path, outDir string, opt ConvertOptions, log func(string)) (*ConvertResult, error) {
	if log == nil {
		log = func(string) {}
	}
	start := time.Now()
	src, err := loadPack(path)
	if err != nil {
		return nil, err
	}
	src.Name = plainTitle(src.Name)
	src.Artist = plainTitle(src.Artist)
	res := &ConvertResult{Path: path, Title: src.Name, Artist: src.Artist}
	log(fmt.Sprintf("Song: %s - %s", src.Artist, src.Name))

	// Notes: prefer the chart shipped inside the pack, otherwise rebuild it
	// from the MIDI file.
	var chartText string
	if len(src.Chart) > 0 {
		chartText = string(src.Chart)
		log("Notes: from the pack")
	} else if len(src.Midi) > 0 {
		text, counts, err := midiToChart(src.Midi, 480)
		if err != nil {
			return nil, err
		}
		chartText = text
		res.Notes = counts
		log("Notes: " + countsText(counts))
	} else {
		return nil, errNoChart
	}

	// Some packs keep their chart against a different point of the sound and
	// say so: song.ini's delay, or the Offset line of a shipped .chart. Without
	// it every note lands beside the music by the same amount and the song
	// cannot be played.
	offset := src.DelaySeconds
	if offset == 0 && len(src.Chart) > 0 {
		offset = chartOffsetSeconds(chartText)
	}

	meta, counts, err := buildMeta(chartText, src.Name, src.Artist, src.Charter)
	if err != nil {
		return nil, err
	}
	// The beat map was built from the text chart; the pack's notes file still
	// knows the real moments of its beats. Hold the two together before any
	// declared delay moves the notes, and take the map straight from the file
	// if they disagree — a downloaded song must not arrive with every note
	// beside the music.
	if len(src.Midi) > 0 {
		if fixed, gap, changed := repairTiming(meta.SongTiming, src.Midi, lastChartBeat(meta)); changed {
			meta.SongTiming = fixed
			log(fmt.Sprintf("Timing: beat map taken straight from the pack's notes file — the chart text put the beats %.2f s off", math.Abs(gap)))
		}
	}
	if offset > 0 {
		meta.SongTiming = shiftTiming(meta.SongTiming, offset)
		log(fmt.Sprintf("Timing: notes moved %.2g s later, as the pack asks", offset))
	}
	if res.Notes == nil {
		res.Notes = counts
		log("Notes: " + countsText(counts))
	}
	if src.Name != "" {
		meta.NameSong = src.Name
	}
	if src.Artist != "" {
		meta.NameArtist = src.Artist
	}
	// The game is a drum game — a pack without drum notes would give an empty song.
	if totalNotes(res.Notes) == 0 {
		return nil, errNoDrums
	}

	// Audio: decode, fold the surround channels down to stereo, re-encode.
	tmpDir, err := os.MkdirTemp("", "indies-audio-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	parts := append([][]byte{src.Audio}, src.Extras...)
	decoded := make([]*audio.Track, 0, len(parts))
	for i, part := range parts {
		srcPath := filepath.Join(tmpDir, fmt.Sprintf("src-%d.bin", i))
		if err := os.WriteFile(srcPath, part, 0o644); err != nil {
			return nil, err
		}
		tr, err := audio.DecodeFile(srcPath)
		if err != nil {
			if i == 0 {
				return nil, err
			}
			continue
		}
		decoded = append(decoded, tr)
	}
	if len(decoded) == 0 {
		return nil, errNoAudio
	}
	track := decoded[0]
	if len(decoded) > 1 {
		track = pickSongAudio(decoded, log)
	}
	res.Channels = track.Channels
	log(fmt.Sprintf("Audio: %d channels, %.0f s", track.Channels, float64(track.Frames)/float64(track.Rate)))

	mixed := mixForGame(track, log)
	// A negative delay wants the notes earlier than the sound, which is the
	// same as the sound reaching the timeline that much later: silence is laid
	// in front of it, so no note has to move before zero.
	if offset < 0 {
		mixed = padHead(mixed, -offset)
		log(fmt.Sprintf("Timing: sound given %.2g s of silence in front, as the pack asks", -offset))
	}

	// Last line of defence: measure the finished chart against the sound. Some
	// packs never admit they are out of step, and some say it wrongly. A
	// constant offset is only reported: a song's own repeat pattern can look
	// like one (an official track and a well-known rip both measured about a
	// second "off" while playing correctly), so a pack without a declared
	// delay is left alone. What the pack cannot say at all is that its beat
	// grid runs at a different tempo than the record — a chart can sit on the
	// music at the start and slide seconds away by the end. Such a chart
	// cannot be saved by any single shift, so the notes are laid on the
	// recording's own beats instead, and only when that clearly fits better.
	rep := checkSync(mixed, meta)
	explained := rep.Checked && rep.Fit >= syncMinFit && (math.Abs(rep.Shift) < syncMinShift || rep.Sure)
	if rep.Checked && !explained {
		if fix, ok := repairDrift(mixed, meta); ok {
			meta.SongTiming = fix.Timing
			log(fmt.Sprintf("Timing: notes re-timed to follow the recording — they slid up to %.1f s away by the end", fix.MaxMove))
			rep = checkSync(mixed, meta)
		}
	}
	res.SyncChecked, res.SyncSure, res.SyncShift = rep.Checked, rep.Sure, rep.Shift
	switch {
	case !rep.Checked:
		log("Timing check: too little drumming to judge — left as it is")
	case math.Abs(rep.Shift) < syncMinShift:
		log("Timing check: notes fall on the music")
	case !rep.Sure:
		log(fmt.Sprintf("Timing check: the notes look %.2f s off, but not clearly enough — left as it is", math.Abs(rep.Shift)))
	default:
		log(fmt.Sprintf("Timing check: the notes look %.2f s off, but the pack does not declare it — left as it is", math.Abs(rep.Shift)))
	}
	res.Seconds = float64(mixed.Frames) / float64(mixed.Rate)
	log(fmt.Sprintf("Audio ready: %.0f s, %.0f Hz", res.Seconds, float64(mixed.Rate)))

	// A source file whose sound was cut short plays fast in the game while the
	// notes stay where they are — a broken song that looks finished. When the
	// pack itself says how long the song is, refuse such a file outright.
	if shortAudio(res.Seconds, src.DeclaredSeconds) {
		return nil, fmt.Errorf("the sound in this pack lasts %.0f s, but the pack says the song runs %.0f s — the audio file inside is cut short, so the song would play too fast. Get a complete copy of the pack",
			res.Seconds, src.DeclaredSeconds)
	}

	outOggPath := filepath.Join(tmpDir, "song.ogg")
	if err := mixed.EncodeOgg(outOggPath, float32(opt.Quality)/100); err != nil {
		return nil, err
	}
	ogg, err := os.ReadFile(outOggPath)
	if err != nil {
		return nil, err
	}

	var preview []byte
	if opt.KeepPreview {
		preview = previewWAV(mixed, previewSeconds)
		log(fmt.Sprintf("Preview: %.0f s", float64(len(preview)-44)/2/float64(previewRate)))
	}

	// Artwork: pack -> internet -> drawn placeholder. Always saved as the
	// square 500x500 PNG the game expects, whatever came out of the pack.
	raw := src.Cover
	res.Cover = "pack"
	if raw == nil && opt.FetchCovers {
		if raw = fetchCover(src.Artist, src.Name); raw != nil {
			res.Cover = "online"
			log("Cover: downloaded from the internet")
		}
	}
	cover, ok := coverForGame(raw)
	if !ok {
		cover = fallbackCover(coverSize)
		res.Cover = "generated"
		log("Cover: fallback (drawn)")
	} else if raw != nil && res.Cover == "pack" {
		log("Cover: converted to 500x500 PNG")
	}

	display := strings.TrimSpace(src.Artist + " - " + src.Name)
	if src.Artist == "" || src.Artist == "Unknown" {
		display = src.Name
	}
	res.Display = display

	out, err := writeIndies(outDir, meta, ogg, cover, preview, display)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(out); err == nil {
		res.Size = st.Size()
	}
	res.OutPath = out
	res.Took = time.Since(start).Seconds()
	log(fmt.Sprintf("Saved: %s (%.1f MB)", filepath.Base(out), float64(res.Size)/1024/1024))
	return res, nil
}

// mixForGame folds a multi-channel track down to stereo without losing the
// parts that sit on rear or centre channels.
func mixForGame(t *audio.Track, log func(string)) *audio.Track {
	if t.Channels <= 2 {
		return t
	}
	level := channelLevels(t)
	var loud []int
	for ch, db := range level {
		if db > -55 {
			loud = append(loud, ch)
		}
	}
	sort.Ints(loud)

	if len(loud) == 2 && loud[0]%2 == 0 {
		log(fmt.Sprintf("Audio: using channels %d and %d", loud[0], loud[1]))
		return t.MixStereo([][2]int{{loud[0], loud[1]}}, 1.0)
	}

	var pairs [][2]int
	for _, ch := range loud {
		if ch%2 == 0 && hasInt(loud, ch+1) {
			pairs = append(pairs, [2]int{ch, ch + 1})
		}
	}
	if len(pairs) > 0 {
		log(fmt.Sprintf("Audio: mixing %d channel pairs", len(pairs)))
		return t.MixStereo(pairs, 0.45)
	}
	if len(loud) >= 2 {
		return t.MixStereo([][2]int{{loud[0], loud[1]}}, 1.0)
	}
	var all [][2]int
	for i := 0; i+1 < t.Channels; i += 2 {
		all = append(all, [2]int{i, i + 1})
	}
	return t.MixStereo(all, 0.45)
}

func hasInt(arr []int, v int) bool {
	for _, x := range arr {
		if x == v {
			return true
		}
	}
	return false
}

// channelLevels reports the loudness of every channel in decibels.
func channelLevels(t *audio.Track) []float64 {
	sums := make([]float64, t.Channels)
	counts := make([]int, t.Channels)
	const step = 7
	for i := 0; i < t.Frames; i += step {
		for c := 0; c < t.Channels; c++ {
			v := float64(t.Samples[i*t.Channels+c])
			sums[c] += v * v
			counts[c]++
		}
	}
	out := make([]float64, t.Channels)
	for c := range sums {
		if counts[c] == 0 {
			out[c] = -999
			continue
		}
		rms := math.Sqrt(sums[c] / float64(counts[c]))
		if rms <= 0.000001 {
			out[c] = -999
			continue
		}
		out[c] = 20 * math.Log10(rms)
	}
	return out
}

func totalNotes(counts map[string]int) int {
	sum := 0
	for _, n := range counts {
		sum += n
	}
	return sum
}

func countsText(counts map[string]int) string {
	names := map[string]string{
		"EasyDrums":   "easy",
		"MediumDrums": "normal",
		"HardDrums":   "hard",
		"ExpertDrums": "expert",
	}
	var parts []string
	for _, key := range []string{"EasyDrums", "MediumDrums", "HardDrums", "ExpertDrums"} {
		if n, ok := counts[key]; ok && n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", names[key], n))
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ", ")
}

// pickSongAudio decides what the song should sound like when a pack brings more
// than one audio track. Some packs keep the finished mix in one file next to
// the separate instruments ("song.ogg" plus guitar, bass, drums), others only
// have the instruments and call one of them "song". The difference is audible:
// a finished mix matches the sum of the other tracks, an extra instrument does
// not. Guessing from the file name alone used to leave such songs playing one
// guitar and nothing else.
func pickSongAudio(tracks []*audio.Track, log func(string)) *audio.Track {
	if r, ok := stemAgreement(tracks); ok {
		if r >= fullMixMatch {
			log(fmt.Sprintf("Audio: the first track already holds the whole band (match %.0f%%), using it alone", r*100))
			return tracks[0]
		}
		log(fmt.Sprintf("Audio: the first track is one instrument (match %.0f%%), mixing all %d tracks", r*100, len(tracks)))
		return audio.MixTracks(tracks)
	}
	log(fmt.Sprintf("Audio: mixing %d tracks", len(tracks)))
	return audio.MixTracks(tracks)
}

// fullMixMatch is how closely one track has to follow the sum of the others to
// count as the finished mix. Stems of one song agree far more loosely than that.
const fullMixMatch = 0.75

// stemAgreement reports how well the first track matches the sum of the rest,
// as a number from -1 (opposite) to 1 (the same sound). It compares mono
// downmixes so a wide or narrow stereo image does not change the verdict.
func stemAgreement(tracks []*audio.Track) (float64, bool) {
	first := tracks[0]
	if first.Channels == 0 || first.Rate == 0 || first.Frames == 0 {
		return 0, false
	}
	frames := 0
	for _, t := range tracks {
		if t.Rate != first.Rate {
			return 0, false
		}
		if t.Frames > frames {
			frames = t.Frames
		}
	}
	sum := make([]float32, frames)
	for _, t := range tracks[1:] {
		for i := 0; i < t.Frames; i++ {
			var v float32
			for c := 0; c < t.Channels; c++ {
				v += t.Samples[i*t.Channels+c]
			}
			sum[i] += v / float32(t.Channels)
		}
	}
	var dot, na, nb float64
	for i := 0; i < frames; i++ {
		var a float32
		if i < first.Frames {
			for c := 0; c < first.Channels; c++ {
				a += first.Samples[i*first.Channels+c]
			}
			a /= float32(first.Channels)
		}
		b := sum[i]
		dot += float64(a) * float64(b)
		na += float64(a) * float64(a)
		nb += float64(b) * float64(b)
	}
	if na == 0 || nb == 0 {
		return 0, false
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb)), true
}
