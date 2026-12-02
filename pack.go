package main

// Rozpoznaje, co uzytkownik wrzucil: paczke konsolowa, archiwum albo folder.

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type songInput struct {
	Name    string
	Artist  string
	Charter string
	Audio   []byte // czysty dzwiek Ogg Vorbis
	Midi    []byte
	Chart   []byte // gotowy notes.chart, jesli paczka go ma
	Cover   []byte
	CoverEx string
	Source  string
}

func isZip(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 4)
	if _, err := io.ReadFull(f, buf); err != nil {
		return false
	}
	return string(buf[:2]) == "PK"
}

// Wczytuje paczke z pliku albo folderu.
func loadPack(path string) (*songInput, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return loadFolder(path)
	}
	if isZip(path) {
		tmp, err := os.MkdirTemp("", "indies-zip-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		if err := unzip(path, tmp); err != nil {
			return nil, err
		}
		return loadFolder(tmp)
	}
	return loadCon(path)
}

func unzip(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		target := filepath.Join(dst, filepath.Clean(f.Name))
		if !strings.HasPrefix(target, filepath.Clean(dst)) {
			continue
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(target, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(target), 0o755)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			continue
		}
		io.Copy(out, rc)
		out.Close()
		rc.Close()
	}
	return nil
}

func loadFolder(dir string) (*songInput, error) {
	s := &songInput{Source: dir}
	ini := map[string]string{}
	files := []string{}
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		files = append(files, p)
		return nil
	})

	for _, f := range files {
		base := strings.ToLower(filepath.Base(f))
		switch {
		case base == "song.ini":
			ini = parseIni(f)
		case strings.HasSuffix(base, ".chart") && s.Chart == nil:
			s.Chart, _ = os.ReadFile(f)
		case (strings.HasSuffix(base, ".mid") || strings.HasSuffix(base, "notes.mid")) && len(s.Midi) == 0:
			s.Midi, _ = os.ReadFile(f)
		}
	}

	// dzwiek: jeden plik, pomijajac podkladki i sciezki osobne
	var audioCandidates []string
	for _, f := range files {
		base := strings.ToLower(filepath.Base(f))
		ext := filepath.Ext(base)
		if ext != ".ogg" && ext != ".mogg" && ext != ".opus" {
			continue
		}
		if base == "preview.ogg" || base == "preview.opus" || base == "merged_song.ogg" || base == "crowd.ogg" {
			continue
		}
		audioCandidates = append(audioCandidates, f)
	}
	sort.Slice(audioCandidates, func(i, j int) bool { return sizeOf(audioCandidates[i]) > sizeOf(audioCandidates[j]) })
	if len(audioCandidates) == 0 {
		return nil, errors.New("w paczce nie ma pliku z dzwiekiem")
	}
	raw, err := os.ReadFile(audioCandidates[0])
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(strings.ToLower(audioCandidates[0]), ".mogg") {
		ogg, err := oggFromMogg(raw)
		if err != nil {
			return nil, err
		}
		s.Audio = ogg
	} else {
		s.Audio = raw
	}

	// okladka
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
			continue
		}
		if sizeOf(f) < 4000 {
			continue
		}
		if s.Cover == nil {
			s.Cover, _ = os.ReadFile(f)
			s.CoverEx = ext
		}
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
	if s.Name == "" {
		s.Name = filepath.Base(dir)
	}
	if s.Artist == "" {
		s.Artist = "Unknown"
	}
	if s.Charter == "" {
		s.Charter = "Unknown"
	}
	return s, nil
}

func sizeOf(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.Size()
}

func loadCon(path string) (*songInput, error) {
	p, err := openStfs(path)
	if err != nil {
		return nil, err
	}
	s := &songInput{Source: path}

	var moggFile, midFile, dtaFile *stfsFile
	for i := range p.files {
		f := p.files[i]
		if f.IsDir {
			continue
		}
		low := strings.ToLower(f.Name)
		switch {
		case strings.HasSuffix(low, ".mogg"):
			if moggFile == nil || f.Size > moggFile.Size {
				moggFile = &p.files[i]
			}
		case strings.HasSuffix(low, ".mid"):
			if midFile == nil || f.Size > midFile.Size {
				midFile = &p.files[i]
			}
		case strings.HasSuffix(low, ".dta"):
			if dtaFile == nil {
				dtaFile = &p.files[i]
			}
		}
	}
	if moggFile == nil {
		return nil, errors.New("w paczce nie ma pliku z dzwiekiem (.mogg)")
	}
	ogg, err := oggFromMogg(p.read(*moggFile))
	if err != nil {
		return nil, err
	}
	s.Audio = ogg
	if midFile != nil {
		s.Midi = p.read(*midFile)
	}
	if dtaFile != nil {
		name, artist := parseDta(p.read(*dtaFile))
		s.Name, s.Artist = name, artist
	}
	var coverBest *stfsFile
	for i := range p.files {
		f := p.files[i]
		if f.IsDir || f.Size < 4000 {
			continue
		}
		low := strings.ToLower(f.Name)
		if !strings.Contains(low, ".png") && !strings.Contains(low, ".jpg") && !strings.Contains(low, ".bmp") {
			continue
		}
		if coverBest == nil {
			coverBest = &p.files[i]
			continue
		}
		// najpierw okladka albumu ("keep"), potem najwiekszy obrazek
		bestKeep := strings.Contains(strings.ToLower(coverBest.Name), "keep")
		thisKeep := strings.Contains(low, "keep")
		if (thisKeep && !bestKeep) || (thisKeep == bestKeep && f.Size > coverBest.Size) {
			coverBest = &p.files[i]
		}
	}
	if coverBest != nil {
		s.Cover = p.read(*coverBest)
		s.CoverEx = ".png"
	}
	if s.Name == "" {
		s.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if len(s.Cover) > 0 {
		if fixed, ok := normalizeCover(s.Cover); ok {
			s.Cover = fixed
		} else {
			s.Cover = nil
		}
	}
	if s.Artist == "" {
		s.Artist = "Unknown"
	}
	s.Charter = "Unknown"
	return s, nil
}

// Wyciaga czysty dzwiek z pliku .mogg.
func oggFromMogg(data []byte) ([]byte, error) {
	if len(data) < 16 {
		return nil, errors.New("plik dzwieku jest uszkodzony")
	}
	offset := int(uint32(data[4]) | uint32(data[5])<<8 | uint32(data[6])<<16 | uint32(data[7])<<24)
	if offset > 8 && offset+4 <= len(data) && string(data[offset:offset+4]) == "OggS" {
		return data[offset:], nil
	}
	if offset == 0 && len(data) > 4 && string(data[:4]) == "OggS" {
		return data, nil
	}
	version := int(uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24)
	if version >= 11 {
		return nil, fmt.Errorf("ta paczka ma zabezpieczony dzwiek (wersja %d) - potrzebna wersja niezaszyfrowana", version)
	}
	return nil, errors.New("nie udalo sie odczytac dzwieku z tej paczki")
}

var dtaName = regexp.MustCompile(`(?s)'name'\s*\n?\s*"([^"]*)"`)
var dtaArtist = regexp.MustCompile(`(?s)'artist'\s*\n?\s*"([^"]*)"`)
var dtaSongName = regexp.MustCompile(`(?s)\(\s*'name'\s*\n?\s*"([^"]*)"`)

func parseDta(data []byte) (string, string) {
	text := string(data)
	name := ""
	if m := dtaSongName.FindStringSubmatch(text); m != nil {
		name = m[1]
	} else if m := dtaName.FindStringSubmatch(text); m != nil {
		name = m[1]
	}
	artist := ""
	if m := dtaArtist.FindStringSubmatch(text); m != nil {
		artist = m[1]
	}
	return strings.TrimSpace(name), strings.TrimSpace(artist)
}

func parseIni(path string) map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, "="); i > 0 {
			key := strings.ToLower(strings.TrimSpace(line[:i]))
			val := strings.TrimSpace(line[i+1:])
			val = strings.Trim(val, `"`)
			out[key] = val
		}
	}
	return out
}
