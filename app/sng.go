package main

// .sng files — one file holding a whole song, used by Clone Hero and YARG.
// Layout: header, song metadata, file index, file data.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func isSng(data []byte) bool {
	return len(data) >= 42 && string(data[:6]) == "SNGPKG"
}

// parseSng reads the song metadata and the files stored inside.
func parseSng(data []byte) (map[string]string, []packFile, error) {
	if !isSng(data) {
		return nil, nil, errors.New("this is not an .sng file")
	}
	mask := data[10:26]
	metaLen := int(binary.LittleEndian.Uint64(data[26:34]))
	metaCount := binary.LittleEndian.Uint64(data[34:42])
	if metaLen < 8 || 34+metaLen > len(data) {
		return nil, nil, errors.New("damaged .sng file (metadata table)")
	}

	meta := map[string]string{}
	pos := 42
	end := 34 + metaLen
	for i := uint64(0); i < metaCount; i++ {
		if pos+4 > end {
			return nil, nil, errors.New("damaged .sng file (song metadata)")
		}
		klen := int(int32(binary.LittleEndian.Uint32(data[pos : pos+4])))
		pos += 4
		if klen < 0 || pos+klen > end {
			return nil, nil, errors.New("damaged .sng file (metadata key)")
		}
		key := string(data[pos : pos+klen])
		pos += klen
		if pos+4 > end {
			return nil, nil, errors.New("damaged .sng file (song metadata)")
		}
		vlen := int(int32(binary.LittleEndian.Uint32(data[pos : pos+4])))
		pos += 4
		if vlen < 0 || pos+vlen > end {
			return nil, nil, errors.New("damaged .sng file (metadata value)")
		}
		meta[strings.ToLower(key)] = string(data[pos : pos+vlen])
		pos += vlen
	}

	pos = 34 + metaLen
	if pos+16 > len(data) {
		return nil, nil, errors.New("damaged .sng file (file index)")
	}
	idxLen := int(binary.LittleEndian.Uint64(data[pos : pos+8]))
	pos += 8
	fileCount := binary.LittleEndian.Uint64(data[pos : pos+8])
	pos += 8
	idxEnd := 42 + metaLen + idxLen
	if idxLen < 8 || idxEnd > len(data) {
		return nil, nil, errors.New("damaged .sng file (file index)")
	}

	files := make([]packFile, 0, fileCount)
	for i := uint64(0); i < fileCount; i++ {
		if pos+1 > idxEnd {
			return nil, nil, errors.New("damaged .sng file (file name)")
		}
		nlen := int(data[pos])
		pos++
		if pos+nlen+16 > idxEnd {
			return nil, nil, errors.New("damaged .sng file (file name)")
		}
		name := string(data[pos : pos+nlen])
		pos += nlen
		size := int(binary.LittleEndian.Uint64(data[pos : pos+8]))
		pos += 8
		off := int(binary.LittleEndian.Uint64(data[pos : pos+8]))
		pos += 8
		if size < 0 || off < 0 || off+size > len(data) {
			return nil, nil, fmt.Errorf("%q inside the .sng file is damaged", name)
		}
		raw := make([]byte, size)
		for k := 0; k < size; k++ {
			key := mask[k%16] ^ byte(k&0xFF)
			raw[k] = data[off+k] ^ key
		}
		files = append(files, packFile{Name: name, Data: raw})
	}
	return meta, files, nil
}

// buildSongInputFromSng turns the contents of an .sng file into the shared song description.
func buildSongInputFromSng(data []byte, source string) (*songInput, error) {
	meta, files, err := parseSng(data)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("the .sng file contains no files")
	}
	return buildSongInput(files, source, meta)
}

// loadSng reads an .sng file from disk.
func loadSng(path string) (*songInput, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return buildSongInputFromSng(data, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
}

// buildSongInput picks everything the conversion needs out of a file list.
func buildSongInput(files []packFile, source string, ini0 map[string]string) (*songInput, error) {
	s := &songInput{Source: source}
	ini := map[string]string{}
	for k, v := range ini0 {
		ini[k] = v
	}
	var dta []byte
	var yml map[string]string
	for _, f := range files {
		base := strings.ToLower(filepath.Base(f.Name))
		switch {
		case base == "song.ini":
			ini = parseIniData(f.Data)
		case (base == "song.yml" || base == "song.yaml") && dta == nil:
			if yml == nil {
				yml = parseSongYml(f.Data)
			}
		case strings.HasSuffix(base, ".dta") && dta == nil:
			dta = f.Data
		case strings.HasSuffix(base, ".chart") && s.Chart == nil:
			s.Chart = f.Data
		case strings.HasSuffix(base, ".mid") && len(s.Midi) == 0:
			s.Midi = f.Data
		}
	}

	// YARG packs keep the song description in song.yml instead of song.ini.
	if yml != nil {
		for k, v := range yml {
			if _, ok := ini[k]; !ok {
				ini[k] = v
			}
		}
	}

	s.DeclaredSeconds = declaredSeconds(ini)
	s.DelaySeconds = iniDelaySeconds(ini)

	// Audio: either the whole song in one file, or separate stems (guitar,
	// bass, drums, vocals) that get mixed into one track. A file named like the
	// whole song is tried first, but the name alone does not settle it: some
	// packs call one lone guitar part "song". Whether that file really holds the
	// whole band is decided from the sound in convertPack.
	var fullMix, stems []packFile
	for _, f := range files {
		base := strings.ToLower(filepath.Base(f.Name))
		ext := strings.ToLower(filepath.Ext(base))
		if ext != ".ogg" && ext != ".opus" && ext != ".wav" && ext != ".mogg" &&
			ext != ".mp3" && ext != ".flac" {
			continue
		}
		switch trimExt(base) {
		case "preview", "merged_song", "crowd", "preview_wav", "sfx":
			continue
		case "song", "music", "full", "mixdown", "master", "mix":
			fullMix = append(fullMix, f)
		default:
			stems = append(stems, f)
		}
	}
	sort.Slice(fullMix, func(i, j int) bool { return len(fullMix[i].Data) > len(fullMix[j].Data) })
	sort.Slice(stems, func(i, j int) bool { return len(stems[i].Data) > len(stems[j].Data) })
	candidates := append(append([]packFile{}, fullMix...), stems...)
	if len(candidates) == 0 {
		return nil, errors.New("this pack has no audio file")
	}
	unmogg := func(f packFile) []byte {
		if strings.HasSuffix(strings.ToLower(f.Name), ".mogg") {
			if ogg, err := oggFromMogg(f.Data); err == nil {
				return ogg
			}
			return nil
		}
		return f.Data
	}
	// Keep every track, not just the first: the converter compares them and
	// decides whether the first one is a finished mix or one instrument among
	// many. See pickSongAudio.
	for _, f := range candidates {
		part := unmogg(f)
		if len(part) == 0 {
			continue
		}
		if len(s.Audio) == 0 {
			s.Audio = part
			continue
		}
		s.Extras = append(s.Extras, part)
	}
	if len(s.Audio) == 0 {
		return nil, errors.New("could not read the audio out of this pack")
	}

	// cover art
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f.Name))
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
			continue
		}
		if len(f.Data) < 4000 {
			continue
		}
		s.Cover = f.Data
		s.CoverEx = ext
		break
	}

	if v, ok := ini["name"]; ok {
		s.Name = v
	}
	if v, ok := ini["artist"]; ok {
		s.Artist = v
	}
	if v, ok := ini["charter"]; ok {
		s.Charter = v
	}
	if dta != nil && (s.Name == "" || s.Artist == "") {
		name, artist := parseDta(dta)
		if s.Name == "" {
			s.Name = name
		}
		if s.Artist == "" {
			s.Artist = artist
		}
	}
	if s.Name == "" {
		s.Name = source
	}
	if s.Artist == "" {
		s.Artist = "Unknown"
	}
	if s.Charter == "" {
		s.Charter = "Unknown"
	}
	return s, nil
}
