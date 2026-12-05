package main

// Live checks against Chorus Encore, the second library of drum charts. They
// run only when the environment allows the internet:
//
//	INDIESBUILDER_LIVE=1 go test -run Live -v
//
import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveEncoreSearch(t *testing.T) {
	liveOn(t)
	got := searchEncore("avatar", 1)
	if !got.OK {
		t.Fatalf("the search failed: %s", got.Error)
	}
	if len(got.Hits) == 0 {
		t.Fatal("no rows came back for a name that certainly has charts")
	}
	for _, h := range got.Hits {
		if h.Source != encoreSource {
			t.Errorf("row %q does not say where it came from", h.Title)
		}
		if h.FileID == "" {
			t.Errorf("row %q has no file to fetch", h.Title)
		}
		if !h.CanGet || !strings.HasSuffix(h.Link, ".sng") {
			t.Errorf("row %q cannot be fetched (%s)", h.Title, h.Link)
		}
		if h.Page == "" || !strings.Contains(h.Page, "/chart/") {
			t.Errorf("row %q has no page to open (%q)", h.Title, h.Page)
		}
	}
}

// One search has to fill the list from both sites, and say which is which.
func TestLiveSearchBothSites(t *testing.T) {
	liveOn(t)
	got := searchAllCharts("avatar", 1)
	if !got.OK {
		t.Fatalf("the search failed: %s", got.Error)
	}
	sources := map[string]int{}
	for _, h := range got.Hits {
		sources[h.Source]++
	}
	t.Logf("rows: %d, from RhythmVerse %d, from Chorus Encore %d, more pages: %v, note: %q",
		len(got.Hits), sources[rvSource], sources[encoreSource], got.More, got.Note)
	if sources[rvSource] == 0 || sources[encoreSource] == 0 {
		t.Fatalf("one of the sites is missing from the list: %v", sources)
	}
}

// A chart from Chorus Encore has to arrive as a finished pack, ready to convert.
func TestLiveEncoreDownload(t *testing.T) {
	liveOn(t)
	got := searchEncore("avatar", 1)
	if !got.OK || len(got.Hits) == 0 {
		t.Fatalf("no rows to fetch: %s", got.Error)
	}
	hit := got.Hits[0]
	kind, target, why := planDownload(hit.Link)
	if kind == "" {
		t.Fatalf("cannot fetch %q: %s", hit.Link, why)
	}
	dir := t.TempDir()
	saved, err := fetchChart(context.Background(), dir, hit, kind, target, func(done, total int64) {})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	info, err := os.Stat(saved)
	if err != nil {
		t.Fatalf("the file is not there: %v", err)
	}
	if info.Size() < 20000 {
		t.Fatalf("the file is only %d bytes — that is not a chart", info.Size())
	}
	if !strings.HasSuffix(strings.ToLower(saved), ".sng") {
		t.Fatalf("saved as %q, but Chorus Encore ships .sng packs", filepath.Base(saved))
	}
	t.Logf("saved %s (%d kB)", filepath.Base(saved), info.Size()/1024)
}
