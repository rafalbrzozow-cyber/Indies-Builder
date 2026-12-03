package main

// Reader for console song packs (.rb3con / .con files).
// Layout: header, then data blocks; every 170 blocks come extra hash blocks.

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
	Path  int // index of the parent folder entry
}

type stfsPack struct {
	raw    []byte
	base   int
	layout int // 0 = standard (one hash block per 170 data blocks), 1 = older variant
	files  []stfsFile
	byName map[string]stfsFile
}

// openStfs opens a console song pack.
func openStfs(path string) (*stfsPack, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 0x400 {
		return nil, errors.New("the file is too small to be a console pack")
	}
	magic := string(raw[:4])
	if magic != "CON " && magic != "LIVE" && magic != "PIRS" {
		return nil, fmt.Errorf("this is not a console pack (header %q)", strings.TrimSpace(magic))
	}

	p := &stfsPack{raw: raw, byName: map[string]stfsFile{}}

	headerSize := int(binary.BigEndian.Uint32(raw[0x340:0x344]))
	base := (headerSize + 0xFFF) &^ 0xFFF
	if base >= stfsBlock {
		base += stfsBlock // hash blocks right after the header
	}
	p.base = base

	count := int(binary.LittleEndian.Uint16(raw[0x37C:0x37E]))
	tableBlock := int(uint32(raw[0x37E]) | uint32(raw[0x37F])<<8 | uint32(raw[0x380])<<16)
	if count <= 0 || count > 64 {
		count = 1
	}

	table := p.readBlocks(tableBlock, count*stfsBlock)
	if len(table) < 0x40 {
		return nil, errors.New("could not read the file table from the pack")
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

// blockOffset locates a data block, skipping the hash blocks.
// Standard layout: one hash block sits before the first data block, and one
// more after every 170 data blocks. Older variant: two blocks before the first
// data block and two after every 170.
func (p *stfsPack) blockOffset(n int) int {
	extra := n / 170
	if p.layout == 0 {
		if n >= 170 {
			extra++
		}
	} else {
		extra = 2 * extra
	}
	return p.base + (n+extra)*stfsBlock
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

// moggStream extracts a clean audio stream from a .mogg file. It tries both
// known block layouts, and if neither yields a clean stream it repairs it
// page by page.
func (p *stfsPack) moggStream(f stfsFile) ([]byte, error) {
	var lastErr error
	for _, layout := range []int{0, 1} {
		p.layout = layout
		payload := p.read(f)
		ogg, err := oggFromMogg(payload)
		if err != nil && len(payload) >= 20 && payload[0] >= 11 {
			// Rock Band 3: the stream is encrypted. Try to decrypt it.
			if plain, derr := rbmoggDecrypt(payload); derr == nil {
				ogg, err = oggFromMogg(plain)
			}
		}
		if err != nil {
			lastErr = err
			continue
		}
		pages, bad := auditOgg(ogg)
		if pages > 0 && bad == 0 {
			return ogg, nil
		}
		if fixed, fpages, fbad, ferr := repairOgg(ogg); ferr == nil && fpages > 0 && fbad == 0 {
			return fixed, nil
		}
		lastErr = fmt.Errorf("the audio in this pack is damaged (broken fragments: %d of %d)", bad, pages)
	}
	if lastErr == nil {
		lastErr = errors.New("could not read the audio from this pack")
	}
	return nil, lastErr
}
