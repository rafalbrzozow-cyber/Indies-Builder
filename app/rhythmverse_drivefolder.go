package main

// Google Drive folders: reading what is inside and bringing all of it in.

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type driveEntry struct {
	ID    string
	Title string
	Dir   bool
}

// driveFolderList reads a shared folder the way Drive shows it to a visitor:
// a plain list of names, no account needed.

func driveFolderList(ctx context.Context, folderID string) ([]driveEntry, error) {
	target := "https://drive.google.com/embeddedfolderview?id=" + url.QueryEscape(folderID) + "#list"
	resp, err := downloadGet(ctx, target, "https://drive.google.com/")
	if err != nil {
		return nil, errors.New("Google Drive did not answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("Google Drive answered with code %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, errors.New("Google Drive sent something unreadable")
	}
	page := string(body)
	if !strings.Contains(page, `class="flip-entry"`) && !strings.Contains(page, "flip-entries-empty") {
		return nil, errors.New("Google Drive did not show this folder — open the page and fetch it there")
	}
	return parseDriveFolderList(page), nil
}

// parseDriveFolderList reads the names of the files a shared folder shows.

func parseDriveFolderList(page string) []driveEntry {
	var out []driveEntry
	for _, chunk := range strings.Split(page, `<div class="flip-entry" id="entry-`)[1:] {
		id := chunk
		if i := strings.IndexByte(chunk, '"'); i >= 0 {
			id = chunk[:i]
		}
		if id == "" {
			continue
		}
		e := driveEntry{ID: id}
		if i := strings.Index(chunk, `<div class="flip-entry-title">`); i >= 0 {
			rest := chunk[i+len(`<div class="flip-entry-title">`):]
			if j := strings.IndexByte(rest, '<'); j >= 0 {
				e.Title = strings.TrimSpace(html.UnescapeString(rest[:j]))
			}
		}
		e.Dir = !strings.Contains(chunk, "/file/d/"+id)
		out = append(out, e)
	}
	return out
}

// collectDriveFiles lists a folder, looking one level into sub-folders when
// the top level holds none — packs are sometimes wrapped in a folder of one.

func collectDriveFiles(ctx context.Context, folderID string, depth int) ([]driveEntry, error) {
	entries, err := driveFolderList(ctx, folderID)
	if err != nil {
		return nil, err
	}
	var files, dirs []driveEntry
	for _, e := range entries {
		if e.Dir {
			dirs = append(dirs, e)
			continue
		}
		files = append(files, e)
	}
	if len(files) == 0 && depth < 2 {
		for _, d := range dirs {
			more, err := collectDriveFiles(ctx, d.ID, depth+1)
			if err != nil {
				continue
			}
			files = append(files, more...)
		}
	}
	return files, nil
}

func junkFileName(name string) bool {
	switch strings.ToLower(name) {
	case "", ".ds_store", "thumbs.db", "desktop.ini":
		return true
	}
	return strings.HasPrefix(name, ".")
}

// fetchChartFolder pulls a whole Drive folder into the packs folder: a folder
// holding one file becomes that file, anything else becomes a pack folder.

func fetchChartFolder(ctx context.Context, dir string, hit ChartHit, folderID string, progress func(done, total int64)) (string, error) {
	files, err := collectDriveFiles(ctx, folderID, 0)
	if err != nil {
		return "", err
	}
	var keep []driveEntry
	for _, f := range files {
		if !junkFileName(f.Title) {
			keep = append(keep, f)
		}
	}
	if len(keep) == 0 {
		return "", errors.New("That Drive folder holds no files this program can read — open the page.")
	}

	if len(keep) == 1 {
		return saveDriveFile(ctx, dir, hit, keep[0].ID, progress)
	}

	outDir := filepath.Join(dir, uniqueName(dir, chartFileName(hit)))
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", errors.New("the packs folder cannot be written to")
	}

	var done, total int64
	for _, f := range keep {
		if ctx.Err() != nil {
			return "", errors.New("Stopped before it finished.")
		}
		resp, err := driveOpen(ctx, f.ID)
		if err != nil {
			return "", err
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			resp.Body.Close()
			return "", fmt.Errorf("Google Drive answered with code %d", resp.StatusCode)
		}
		name := safeFilePart(f.Title)
		if name == "" || name == "." || name == ".." {
			name = "file"
		}
		tmp := filepath.Join(outDir, ".indiesbuilder-"+name+".part")
		base, size := done, resp.ContentLength
		n, err := saveFromResponse(ctx, resp, tmp, base, total+size, progress)
		resp.Body.Close()
		if err != nil {
			os.Remove(tmp)
			return "", err
		}
		if err := sniffLooksGood(tmp); err != nil {
			os.Remove(tmp)
			return "", err
		}
		if err := os.Rename(tmp, filepath.Join(outDir, uniqueName(outDir, name))); err != nil {
			os.Remove(tmp)
			return "", errors.New("the file could not be put into the packs folder")
		}
		done = base + n
		if size > 0 {
			total += size
		} else {
			total = done
		}
		progress(done, total)
	}
	return outDir, nil
}

// saveDriveFile saves one Drive file under the chart name, the way a single
// downloaded pack is saved.

func saveDriveFile(ctx context.Context, dir string, hit ChartHit, fileID string, progress func(done, total int64)) (string, error) {
	resp, err := driveOpen(ctx, fileID)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("Google Drive answered with code %d", resp.StatusCode)
	}
	tmp := filepath.Join(dir, ".indiesbuilder-"+safeFilePart(hit.FileID)+".part")
	written, err := saveFromResponse(ctx, resp, tmp, 0, resp.ContentLength, progress)
	if err != nil {
		return "", err
	}
	if err := sniffLooksGood(tmp); err != nil {
		os.Remove(tmp)
		return "", err
	}
	final := filepath.Join(dir, uniqueName(dir, chartFileName(hit)+packExtension(tmp)))
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return "", errors.New("the file could not be put into the packs folder")
	}
	progress(written, written)
	return final, nil
}

/* ---------- shared transfer loop ---------- */

// saveFromResponse writes a response body to tmp, reporting how far it got.
// base lets a folder transfer count the files already saved before this one.
