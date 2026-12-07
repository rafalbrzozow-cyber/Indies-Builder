package main

// Opening a pack from disk: telling what kind it is and reading the songs out of it.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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
	// DeclaredSeconds is how long the song should last according to the pack
	// itself (song.ini and friends), or 0 when the pack does not say. It is the
	// only way to notice a source file whose sound was cut short.
	DeclaredSeconds float64
	// DelaySeconds is how far the pack's notes sit from its sound, in seconds:
	// positive when the notes must come later (the usual "delay = 2000" of a
	// Clone Hero pack), negative when the sound must start later.
	DelaySeconds float64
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
