package main

// Opening archives: rar, 7z and zip, safely into a temporary folder.

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
)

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
