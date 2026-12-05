package main

// Naming and checking a file that is about to land in the packs folder.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func sniffLooksGood(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return errors.New("the saved file cannot be read back")
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if n == 0 {
		return errors.New("the server sent an empty file")
	}
	low := strings.ToLower(string(head))
	if strings.HasPrefix(low, "<!doctype html") || strings.HasPrefix(low, "<html") {
		return errors.New("the server sent a web page instead of a pack — open the page and fetch it there")
	}
	return nil
}

// packExtension names the downloaded file the way the converter expects, by
// looking at what is really inside it.

func packExtension(path string) string {
	switch archiveKind(path) {
	case "zip":
		return ".zip"
	case "rar":
		return ".rar"
	case "7z":
		return ".7z"
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 64)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if isStfs(head) {
		return ".con"
	}
	if len(head) >= 6 && string(head[:6]) == "SNGPKG" {
		return ".sng"
	}
	return ""
}

// chartFileName is the name a pack gets in the folder: artist and song, with
// anything a file system dislikes removed.

func chartFileName(hit ChartHit) string {
	name := strings.TrimSpace(hit.Artist + " - " + hit.Title)
	name = strings.Trim(name, " -")
	if name == "" {
		name = "chart"
	}
	return safeFilePart(name)
}

func safeFilePart(s string) string {
	var out strings.Builder
	for _, r := range s {
		switch {
		case r < 32:
			continue
		case strings.ContainsRune(`\/:*?"<>|`, r):
			out.WriteRune('-')
		default:
			out.WriteRune(r)
		}
	}
	t := strings.TrimSpace(out.String())
	t = strings.TrimRight(t, ". ")
	if len(t) > 120 {
		t = strings.TrimSpace(t[:120])
	}
	return t
}

// uniqueName never overwrites a pack that is already in the folder.

func uniqueName(dir, name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	candidate := name
	for i := 2; i < 1000; i++ {
		if _, err := os.Stat(filepath.Join(dir, candidate)); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
	return candidate
}
