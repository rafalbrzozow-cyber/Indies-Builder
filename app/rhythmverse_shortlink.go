package main

// Shortened links: following one to where it really goes.

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var shortHosts = []string{"bit.ly", "tinyurl.com", "goo.gl", "tiny.cc", "t.co", "rebrand.ly", "shorturl.at"}

func isShortLink(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Host)
	for _, h := range shortHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// shortLinkTarget follows a shortened link one hop and returns where it lands.

func shortLinkTarget(ctx context.Context, raw string) string {
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(raw), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", rvAgent)
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	loc := resp.Header.Get("Location")
	if loc == "" {
		return ""
	}
	if strings.HasPrefix(loc, "/") {
		u, err := url.Parse(raw)
		if err != nil {
			return ""
		}
		loc = u.Scheme + "://" + u.Host + loc
	}
	return loc
}
