package main

// Working out where a chart really lives, and pulling it off the web.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func planDownload(raw string) (kind, target, why string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", "The site lists no file for this chart."
	}
	low := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(raw, "/download_file/"):
		return "site", rvRequestURL(raw), ""
	case strings.Contains(low, "drive.google.com/file/d/"), strings.Contains(low, "drive.google.com/open?id="), strings.Contains(low, "drive.google.com/uc?id="):
		if id := driveFileID(raw); id != "" {
			return "drive", id, ""
		}
		return "", "", "The file is on Google Drive in a form this program cannot open — use the page."
	case strings.Contains(low, "/folders/") || strings.Contains(low, "drive.google.com/drive"):
		if id := driveFolderID(raw); id != "" {
			return "drivefolder", id, ""
		}
		return "", "", "The file sits inside a Google Drive folder — open the page and fetch it there."
	case strings.Contains(low, "mediafire.com/"):
		return "mediafire", raw, ""
	case strings.Contains(low, "files.enchor.us/"):
		// Chorus Encore keeps every chart as a ready .sng file.
		return "file", raw, ""
	case isShortLink(raw):
		return "shortlink", raw, ""
	case strings.Contains(low, "xbox.com"):
		return "", "", "Only a store page is listed — there is no file to fetch."
	case strings.Contains(low, "mega.nz"):
		return "", "", "Hosted on Mega — the page handles that transfer."
	case strings.Contains(low, "1fichier"), strings.Contains(low, "dropbox"):
		return "", "", "Hosted elsewhere — open the page to fetch it."
	}
	return "", "", "Hosted elsewhere — open the page to fetch it."
}

// driveFolderID finds the folder number in any of the shapes a Drive folder
// link comes in.

func driveFolderID(raw string) string {
	low := strings.ToLower(raw)
	if i := strings.Index(low, "/folders/"); i >= 0 {
		if id := lastIDPart(raw[i+len("/folders/"):]); id != "" {
			return id
		}
	}
	if u, err := url.Parse(raw); err == nil {
		if id := u.Query().Get("id"); id != "" {
			return lastIDPart(id)
		}
	}
	return ""
}

func lastIDPart(s string) string {
	if i := strings.IndexAny(s, "/?#&"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func driveFileID(raw string) string {
	if i := strings.Index(raw, "/file/d/"); i >= 0 {
		rest := raw[i+len("/file/d/"):]
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	// Older links pass the file number as a parameter: open?id=… or uc?id=…
	if u, err := url.Parse(raw); err == nil {
		if id := u.Query().Get("id"); id != "" && !strings.Contains(strings.ToLower(raw), "/folders/") {
			return lastIDPart(id)
		}
	}
	return ""
}

/* ---------- the 30-second listen ---------- */

func fetchChart(ctx context.Context, dir string, hit ChartHit, kind, target string, progress func(done, total int64)) (string, error) {
	var resp *http.Response
	var err error
	switch kind {
	case "site":
		resp, err = downloadGet(ctx, target, rvSite+"/download/"+hit.FileID)
	case "drive":
		resp, err = driveOpen(ctx, target)
	case "mediafire":
		resp, err = mediafireOpen(ctx, target)
	case "file":
		resp, err = downloadGet(ctx, target, encoreSite+"/")
	case "shortlink":
		real := shortLinkTarget(ctx, target)
		if real == "" {
			return "", errors.New("the shortened link did not lead anywhere — open the page")
		}
		againKind, againTarget, _ := planDownload(real)
		if againKind == "" || againKind == "shortlink" {
			return "", errors.New("the shortened link leads to a page, not a file — open it in the browser")
		}
		return fetchChart(ctx, dir, hit, againKind, againTarget, progress)
	default:
		return "", errors.New("This chart cannot be fetched from inside the program.")
	}
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("the server answered with code %d", resp.StatusCode)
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

func downloadGet(ctx context.Context, target, referer string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("the download address is not valid")
	}
	req.Header.Set("User-Agent", rvAgent)
	req.Header.Set("Accept", "*/*")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	client := &http.Client{Timeout: 0}
	return client.Do(req)
}

// driveOpen fetches a single shared file from Google Drive. Small files arrive
// at once; big ones first show a confirmation page, which is followed here.

func driveOpen(ctx context.Context, id string) (*http.Response, error) {
	base := "https://drive.google.com/uc?export=download&id=" + url.QueryEscape(id)
	resp, err := downloadGet(ctx, base, "")
	if err != nil {
		return nil, errors.New("Google Drive did not answer")
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(ct, "text/html") {
		return resp, nil
	}
	page, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	text := string(page)
	if strings.Contains(strings.ToLower(text), "quota") {
		return nil, errors.New("Google Drive has used up its download limit for this file — open the page and try there")
	}
	next := driveConfirmURL(text)
	if next == "" {
		return nil, errors.New("Google Drive asked for a sign-in, so this file cannot be fetched here — open the page")
	}
	resp2, err := downloadGet(ctx, next, "https://drive.google.com/")
	if err != nil {
		return nil, errors.New("Google Drive did not answer")
	}
	if strings.Contains(strings.ToLower(resp2.Header.Get("Content-Type")), "text/html") {
		resp2.Body.Close()
		return nil, errors.New("Google Drive refused the transfer — open the page and fetch it there")
	}
	return resp2, nil
}

var (
	driveFormRe = regexp.MustCompile(`(?s)<form[^>]+action="([^"]+)"[^>]*>(.*?)</form>`)
	driveInRe   = regexp.MustCompile(`name="([^"]+)"\s+value="([^"]*)"`)
)

// driveConfirmURL rebuilds the "download anyway" address from Google's
// confirmation page.

func driveConfirmURL(page string) string {
	m := driveFormRe.FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	action := strings.ReplaceAll(m[1], "&amp;", "&")
	vals := url.Values{}
	for _, in := range driveInRe.FindAllStringSubmatch(m[2], -1) {
		vals.Set(in[1], strings.ReplaceAll(in[2], "&amp;", "&"))
	}
	if action == "" {
		return ""
	}
	if len(vals) == 0 {
		return action
	}
	sep := "?"
	if strings.Contains(action, "?") {
		sep = "&"
	}
	return action + sep + vals.Encode()
}

// sniffLooksGood refuses to keep an error page saved under a pack name.
