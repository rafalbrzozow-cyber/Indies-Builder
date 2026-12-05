package main

// Assembling the .indies file and putting it where the game can read it.

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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
