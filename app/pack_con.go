package main

// Packs that arrive as a single .con file, including the older encrypted music.

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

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
		return nil, errors.New("this pack contains no audio (.mogg)")
	}
	ogg, err := p.moggStream(*moggFile)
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
		// prefer the album cover ("keep"), then the largest image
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

// oggFromMogg pulls clean audio out of a .mogg file.
func oggFromMogg(data []byte) ([]byte, error) {
	if len(data) < 16 {
		return nil, errors.New("the audio file inside this pack is damaged")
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
		return nil, fmt.Errorf("the audio in this pack is protected (encrypted) — download an unlocked copy or the .sng release")
	}
	return nil, errors.New("could not read the audio out of this pack")
}
