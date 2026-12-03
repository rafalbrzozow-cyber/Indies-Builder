package main

// Works out what the user picked: a console package, an archive or a folder.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
)

type songInput struct {
	Name    string
	Artist  string
	Charter string
	Audio   []byte   // main audio file (Ogg, Opus, WAV, MP3 or FLAC)
	Extras  [][]byte // extra stems (guitar, bass, drums, vocals)
	Midi    []byte
	Chart   []byte // ready notes.chart when the pack ships one
	Cover   []byte
	CoverEx string
	Source  string
}

// archiveKind tells a zip, a rar or a 7z file by its first bytes.
func archiveKind(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 8)
	n, _ := f.Read(buf)
	buf = buf[:n]
	switch {
	case len(buf) >= 2 && string(buf[:2]) == "PK":
		return "zip"
	case len(buf) >= 4 && string(buf[:4]) == "Rar!":
		return "rar"
	case len(buf) >= 6 && string(buf[:6]) == "7z"+string([]byte{0xbc, 0xaf, 0x27, 0x1c}):
		return "7z"
	}
	return ""
}

// loadPack reads a pack from a folder, an archive or a console package. The
// file contents decide what it is, because downloads regularly arrive with the
// wrong extension (.con saved as .zip, .sng saved as .dat).
func loadPack(path string) (*songInput, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return loadFolder(path)
	}
	if kind := archiveKind(path); kind != "" {
		tmp, err := os.MkdirTemp("", "indies-"+kind+"-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		if err := extractArchive(kind, path, tmp); err != nil {
			return nil, err
		}
		src, err := loadFolder(tmp)
		if err != nil {
			return nil, err
		}
		// Show the name of the file the user picked, not our temp folder.
		src.Source = packDisplayName(path)
		return src, nil
	}
	head, _ := readHead(path, 64)
	switch {
	case isSng(head):
		return loadSng(path)
	case isStfs(head):
		return loadCon(path)
	case strings.HasSuffix(strings.ToLower(path), ".edat"):
		return nil, errors.New("this PlayStation 3 pack is encrypted — download the .con (Xbox 360) or the .sng release instead")
	}
	// Unknown extension: the console package reader gives the best error.
	return loadCon(path)
}

// packDisplayName is the file name without the extension, used as the song
// source when a download is really an archive.
func packDisplayName(path string) string {
	base := filepath.Base(path)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	if name == "" {
		return base
	}
	return name
}

// readHead returns up to n bytes from the start of a file.
func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	got, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	return buf[:got], nil
}

// isStfs tells the console package formats (Rock Band .con, .rb3con) apart by
// the STFS header magic.
func isStfs(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	switch string(data[:4]) {
	case "CON ", "LIVE", "PIRS":
		return true
	}
	return false
}

func extractArchive(kind, src, dst string) error {
	switch kind {
	case "zip":
		return unzip(src, dst)
	case "rar":
		return unrar(src, dst)
	case "7z":
		return un7z(src, dst)
	}
	return fmt.Errorf("unknown archive type %q", kind)
}

// safeTarget keeps every extracted file inside dst.
func safeTarget(dst, name string) (string, bool) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", false
	}
	target := filepath.Join(dst, clean)
	if !strings.HasPrefix(target, filepath.Clean(dst)+string(os.PathSeparator)) {
		return "", false
	}
	return target, true
}

func unrar(src, dst string) error {
	rr, err := rardecode.OpenReader(src)
	if err != nil {
		return err
	}
	defer rr.Close()
	for {
		hdr, err := rr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target, ok := safeTarget(dst, hdr.Name)
		if !ok {
			continue
		}
		if hdr.IsDir {
			os.MkdirAll(target, 0o755)
			continue
		}
		if err := writeFileFrom(target, rr); err != nil {
			return err
		}
	}
}

func un7z(src, dst string) error {
	zr, err := sevenzip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		target, ok := safeTarget(dst, f.Name)
		if !ok {
			continue
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(target, 0o755)
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFileFrom(target, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func writeFileFrom(target string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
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

// packFile is a single pack file — from a folder or from a .sng file.
type packFile struct {
	Name string
	Data []byte
}

// folderEntry is one file of an unpacked folder together with its path on disk,
// so an inner package can be handed to the regular loaders.
type folderEntry struct {
	rel  string
	path string
	data []byte
}

// loadFolder turns an unpacked pack into songInput. When the folder itself has
// no chart and no audio (a zip that only wraps a single .con or .sng is very
// common) the one inner package found in it is converted instead.
func loadFolder(dir string) (*songInput, error) {
	return loadFolderDepth(dir, 0)
}

// loadFolderDepth is loadFolder with a recursion limit for archives that only
// hold another archive (Mega and Google Drive downloads often come double
// zipped).
func loadFolderDepth(dir string, depth int) (*songInput, error) {
	entries := []folderEntry{}
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			rel = filepath.Base(p)
		}
		// Finder/Explorer leftovers are not part of the song.
		if strings.HasPrefix(filepath.Base(p), ".") || strings.Contains(strings.ToLower(rel), "__macosx") {
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		entries = append(entries, folderEntry{rel: rel, path: p, data: data})
		return nil
	})
	if len(entries) == 0 {
		return nil, errors.New("the folder is empty")
	}
	files := make([]packFile, 0, len(entries))
	for _, e := range entries {
		files = append(files, packFile{Name: e.rel, Data: e.data})
	}
	src, err := buildSongInput(files, filepath.Base(dir), nil)
	if err == nil {
		return src, nil
	}
	inner := nestedPacks(entries)
	switch len(inner) {
	case 0:
		// An archive inside the archive: unpack one level and look again.
		if depth < 2 {
			if arch, ok := singleInnerArchive(entries); ok {
				tmp, terr := os.MkdirTemp("", "indies-nested-*")
				if terr != nil {
					return nil, terr
				}
				defer os.RemoveAll(tmp)
				if aerr := extractArchive(archiveKind(arch.path), arch.path, tmp); aerr == nil {
					return loadFolderDepth(tmp, depth+1)
				}
			}
		}
		return nil, err
	case 1:
		out, nerr := loadNestedPack(inner[0].path)
		if nerr != nil {
			return nil, nerr
		}
		out.Source = filepath.Base(dir)
		return out, nil
	default:
		return nil, fmt.Errorf("this folder holds %d song packs — unpack it and convert them one by one", len(inner))
	}
}

// nestedPacks lists the .con/.rb3con packages and .sng files inside a folder,
// including subfolders. The contents decide, so a renamed download still counts.
func nestedPacks(entries []folderEntry) []folderEntry {
	out := []folderEntry{}
	for _, e := range entries {
		low := strings.ToLower(e.rel)
		switch {
		case isSng(e.data), isStfs(e.data):
			out = append(out, e)
		case strings.HasSuffix(low, ".sng"), strings.HasSuffix(low, ".con"), strings.HasSuffix(low, ".rb3con"):
			out = append(out, e)
		}
	}
	return out
}

// singleInnerArchive reports the one archive file inside a folder, if the
// folder holds no song data of its own.
func singleInnerArchive(entries []folderEntry) (folderEntry, bool) {
	var found folderEntry
	count := 0
	for _, e := range entries {
		if archiveKind(e.path) == "" {
			continue
		}
		if !isArchiveHead(e.data) {
			continue
		}
		found = e
		count++
	}
	return found, count == 1
}

// isArchiveHead checks the ZIP and 7z signatures, so a renamed download is not
// fed to the wrong unpacker.
func isArchiveHead(data []byte) bool {
	switch {
	case len(data) >= 4 && string(data[:2]) == "PK" && (data[2] == 0x03 || data[2] == 0x05 || data[2] == 0x07):
		return true
	case bytes.HasPrefix(data, []byte("7z\xbc\xaf\x27\x1c")):
		return true
	case bytes.HasPrefix(data, []byte("Rar!\x1a\x07")):
		return true
	}
	return false
}

// loadNestedPack reads one inner pack through the regular loaders, sniffing the
// first bytes so a renamed file still works.
func loadNestedPack(path string) (*songInput, error) {
	head, err := readHead(path, 64)
	if err != nil {
		return nil, err
	}
	if isSng(head) {
		return loadSng(path)
	}
	if isStfs(head) {
		return loadCon(path)
	}
	if strings.HasSuffix(strings.ToLower(path), ".sng") {
		return loadSng(path)
	}
	return loadCon(path)
}

func sizeOf(p string) int64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return st.Size()
}

func trimExt(name string) string {
	return strings.TrimSuffix(name, strings.ToLower(filepath.Ext(name)))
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

// parseSongYml reads the simple song description from song.yml (YARG packs).
func parseSongYml(data []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "" || v == "" || strings.HasPrefix(k, " ") {
			continue
		}
		if i := strings.Index(v, " #"); i > 0 {
			v = strings.TrimSpace(v[:i])
		}
		v = strings.Trim(v, "\"'")
		if strings.HasPrefix(v, "{") || v == "[]" {
			continue
		}
		out[k] = v
	}
	return out
}

func parseIni(path string) map[string]string {
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}
	}
	return parseIniData(data)
}

func parseIniData(data []byte) map[string]string {
	out := map[string]string{}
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
