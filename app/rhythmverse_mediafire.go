package main

// MediaFire: turning a share page into the file behind it.

import (
	"context"
	"errors"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var mediafireDirectRe = regexp.MustCompile(`href="(https?://download[0-9]*\.mediafire\.com/[^"]+)"`)

// mediafireOpen turns a MediaFire page into the file behind it. Small files
// come straight from the first answer; everything else needs the page read
// once to find the real download address.

func mediafireOpen(ctx context.Context, page string) (*http.Response, error) {
	resp, err := downloadGet(ctx, page, "")
	if err != nil {
		return nil, errors.New("MediaFire did not answer")
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.Contains(ct, "text/html") {
		return resp, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	text := html.UnescapeString(string(body))
	if link := mediafireLink(text); link != "" {
		out, err := downloadGet(ctx, link, page)
		if err != nil {
			return nil, errors.New("MediaFire did not answer")
		}
		if strings.Contains(strings.ToLower(out.Header.Get("Content-Type")), "text/html") {
			out.Body.Close()
			return nil, errors.New("MediaFire asked for a sign-in — open the page and fetch it there")
		}
		return out, nil
	}
	if strings.Contains(strings.ToLower(text), "file has been removed") || strings.Contains(strings.ToLower(text), "file is no longer available") {
		return nil, errors.New("MediaFire no longer holds this file — open the page")
	}
	return nil, errors.New("MediaFire hid the download behind a waiting page — open the page and fetch it there")
}

// mediafireLink finds the real file address on a MediaFire page.

func mediafireLink(page string) string {
	if m := mediafireDirectRe.FindStringSubmatch(page); m != nil {
		return m[1]
	}
	return ""
}

/* ---------- Google Drive folders ---------- */
