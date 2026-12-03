package main

// This file repairs the audio stream when technical blocks (checksum tables)
// turn up inside the data. Every audio page has its own checksum, so we can
// check each page in turn and cut out the foreign bytes exactly where they
// break the stream.

import (
	"encoding/binary"
	"errors"
)

var oggCRCTable [256]uint32

func init() {
	for i := 0; i < 256; i++ {
		r := uint32(i) << 24
		for j := 0; j < 8; j++ {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		oggCRCTable[i] = r
	}
}

// oggCRC computes a page checksum the way the Ogg format requires.
func oggCRC(b []byte) uint32 {
	var c uint32
	for _, x := range b {
		c = (c << 8) ^ oggCRCTable[byte(c>>24)^x]
	}
	return c
}

// oggPageLength returns the length of the page starting at offset o.
func oggPageLength(b []byte, o int) int {
	if o < 0 || o+27 > len(b) || string(b[o:o+4]) != "OggS" {
		return 0
	}
	nseg := int(b[o+26])
	if o+27+nseg > len(b) {
		return 0
	}
	total := 27 + nseg
	for i := 0; i < nseg; i++ {
		total += int(b[o+27+i])
	}
	if o+total > len(b) {
		return 0
	}
	return total
}

// oggPageSeq returns the page number.
func oggPageSeq(b []byte, o int) uint32 {
	return binary.LittleEndian.Uint32(b[o+18 : o+22])
}

// oggPageOK checks the page checksum.
func oggPageOK(b []byte, o, length int) bool {
	if length <= 0 || o+length > len(b) {
		return false
	}
	want := binary.LittleEndian.Uint32(b[o+22 : o+26])
	tmp := make([]byte, length)
	copy(tmp, b[o:o+length])
	tmp[22], tmp[23], tmp[24], tmp[25] = 0, 0, 0, 0
	return oggCRC(tmp) == want
}

// auditOgg counts the pages and the damaged pages.
func auditOgg(b []byte) (pages, bad int) {
	start := indexOgg(b, 0)
	if start < 0 {
		return 0, 1
	}
	for o := start; o+27 <= len(b); {
		l := oggPageLength(b, o)
		if l <= 0 {
			return pages, bad + 1
		}
		if !oggPageOK(b, o, l) {
			bad++
		}
		pages++
		o += l
	}
	return pages, bad
}

func indexOgg(b []byte, from int) int {
	for i := from; i+4 <= len(b); i++ {
		if b[i] == 'O' && b[i+1] == 'g' && b[i+2] == 'g' && b[i+3] == 'S' {
			return i
		}
	}
	return -1
}

// repairOgg rewrites the stream page by page, cutting out foreign blocks.
func repairOgg(src []byte) ([]byte, int, int, error) {
	start := indexOgg(src, 0)
	if start < 0 {
		return nil, 0, 1, errors.New("the stream has no audio data")
	}
	out := make([]byte, 0, len(src)-start)
	pages := 0
	repaired := 0
	for o := start; o+27 <= len(src); {
		l := oggPageLength(src, o)
		if l <= 0 {
			break
		}
		if oggPageOK(src, o, l) {
			out = append(out, src[o:o+l]...)
			pages++
			o += l
			continue
		}
		// the page is broken by a foreign block - we look for the cut point
		fixed := false
		for skip := 4096; skip <= 12288 && !fixed; skip += 4096 {
			for cut := o + 1; cut < o+l; cut++ {
				tail := l - (cut - o)
				if cut+skip+tail > len(src) {
					continue
				}
				cand := make([]byte, 0, l)
				cand = append(cand, src[o:cut]...)
				cand = append(cand, src[cut+skip:cut+skip+tail]...)
				if oggPageOK(cand, 0, l) {
					out = append(out, cand...)
					pages++
					repaired++
					o = cut + skip + tail
					fixed = true
					break
				}
			}
		}
		if fixed {
			continue
		}
		// this page cannot be repaired - we look for the next coherent one
		next := -1
		for k := o + 1; k+27 <= len(src) && k < o+400000; k++ {
			if src[k] != 'O' || src[k+1] != 'g' || src[k+2] != 'g' || src[k+3] != 'S' {
				continue
			}
			nl := oggPageLength(src, k)
			if nl > 0 && oggPageOK(src, k, nl) && oggPageSeq(src, k) == oggPageSeq(src, o)+1 {
				next = k
				break
			}
		}
		if next < 0 {
			break
		}
		repaired++
		o = next
	}
	if len(out) == 0 {
		return nil, pages, 1, errors.New("could not repair the audio")
	}
	_, bad := auditOgg(out)
	return out, pages, bad, nil
}
