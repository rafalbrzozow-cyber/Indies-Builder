package main

// Czytnik paczek konsolowych Rock Banda (pliki .rb3con / .con).
// Format: naglowek, potem bloki, co 170 blokow dodatkowe bloki kontrolne.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
)

const stfsBlock = 0x1000

type stfsFile struct {
	Name  string
	Start int
	Size  int
	IsDir bool
	Path  int // numer wpisu folderu nadrzednego
}

type stfsPack struct {
	raw    []byte
	base   int
	files  []stfsFile
	byName map[string]stfsFile
}

// Otwiera plik paczki konsolowej.
func openStfs(path string) (*stfsPack, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 0x400 {
		return nil, errors.New("plik jest za maly, to nie jest paczka Rock Banda")
	}
	magic := string(raw[:4])
	if magic != "CON " && magic != "LIVE" && magic != "PIRS" {
		return nil, fmt.Errorf("to nie jest paczka Rock Banda (naglowek %q)", strings.TrimSpace(magic))
	}

	p := &stfsPack{raw: raw, byName: map[string]stfsFile{}}

	headerSize := int(binary.BigEndian.Uint32(raw[0x340:0x344]))
	base := (headerSize + 0xFFF) &^ 0xFFF
	if base >= stfsBlock {
		base += stfsBlock // bloki kontrolne tuz po naglowku
	}
	p.base = base

	count := int(binary.LittleEndian.Uint16(raw[0x37C:0x37E]))
	tableBlock := int(uint32(raw[0x37E]) | uint32(raw[0x37F])<<8 | uint32(raw[0x380])<<16)
	if count <= 0 || count > 64 {
		count = 1
	}

	table := p.readBlocks(tableBlock, count*stfsBlock)
	if len(table) < 0x40 {
		return nil, errors.New("nie mozna odczytac spisu plikow w paczce")
	}

	for i := 0; i+0x40 <= len(table); i += 0x40 {
		e := table[i : i+0x40]
		nameBytes := e[:0x28]
		end := 0
		for end < len(nameBytes) && nameBytes[end] != 0 {
			end++
		}
		name := string(nameBytes[:end])
		flags := e[0x28]
		if name == "" && flags == 0 {
			break
		}
		nBlocks := int(uint32(e[0x29]) | uint32(e[0x2A])<<8 | uint32(e[0x2B])<<16)
		start := int(uint32(e[0x2F]) | uint32(e[0x30])<<8 | uint32(e[0x31])<<16)
		parent := int(binary.BigEndian.Uint16(e[0x32:0x34]))
		size := int(binary.BigEndian.Uint32(e[0x34:0x38]))
		isDir := flags&0x80 != 0
		if !isDir && nBlocks == 0 {
			continue
		}
		p.files = append(p.files, stfsFile{Name: name, Start: start, Size: size, IsDir: isDir, Path: parent})
	}

	for i, f := range p.files {
		full := p.fullPath(i)
		p.byName[strings.ToLower(full)] = f
		p.byName[strings.ToLower(f.Name)] = f
	}
	return p, nil
}

func (p *stfsPack) fullPath(index int) string {
	var parts []string
	seen := 0
	for cur := index; cur >= 0 && cur < len(p.files) && seen < 32; seen++ {
		parts = append([]string{p.files[cur].Name}, parts...)
		if p.files[cur].Path == 0xFFFF {
			break
		}
		cur = p.files[cur].Path
	}
	return strings.Join(parts, "/")
}

// Wylicza polozenie bloku danych (z pominieciem blokow kontrolnych).
func (p *stfsPack) blockOffset(n int) int {
	return p.base + (n+2*(n/170))*stfsBlock
}

func (p *stfsPack) readBlocks(n, length int) []byte {
	out := make([]byte, 0, length)
	left := length
	cur := n
	for left > 0 {
		off := p.blockOffset(cur)
		if off < 0 || off >= len(p.raw) {
			break
		}
		take := stfsBlock
		if take > left {
			take = left
		}
		if off+take > len(p.raw) {
			take = len(p.raw) - off
		}
		out = append(out, p.raw[off:off+take]...)
		left -= take
		cur++
	}
	return out
}

func (p *stfsPack) read(f stfsFile) []byte {
	data := p.readBlocks(f.Start, f.Size)
	if len(data) > f.Size {
		data = data[:f.Size]
	}
	return data
}
