package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "rhythmverse-search.json"))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return data
}

func TestParseRhythmVerseKeepsWhatTheRowShows(t *testing.T) {
	hits, total, err := parseRhythmVerse(readFixture(t))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if total != len(hits) {
		t.Fatalf("total = %d, rows = %d", total, len(hits))
	}
	if len(hits) == 0 {
		t.Fatal("no rows")
	}
	sized := 0
	for _, h := range hits {
		if h.Artist == "" || h.Title == "" {
			t.Fatalf("row without a name: %+v", h)
		}
		if h.Cover == "" || !strings.HasPrefix(h.Cover, "https://") {
			t.Fatalf("cover not absolute: %q", h.Cover)
		}
		if h.Page == "" || !strings.HasPrefix(h.Page, "https://") {
			t.Fatalf("page not absolute: %q", h.Page)
		}
		if h.Format == "unknown" || h.Format == "" {
			t.Fatalf("format not named: %q", h.Format)
		}
		if h.Size > 0 {
			sized++
		}
		if h.FileID == "" {
			t.Fatalf("file id missing for %s — %s", h.Artist, h.Title)
		}
	}
	// The site itself leaves the size at zero for some rows; most must have one.
	if sized < len(hits)/2 {
		t.Fatalf("only %d of %d rows carry a size", sized, len(hits))
	}
}

func TestParseRhythmVerseSaysWhereEachFileLives(t *testing.T) {
	hits, _, err := parseRhythmVerse(readFixture(t))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var direct, drive, blocked int
	for _, h := range hits {
		switch {
		case h.CanGet && strings.HasPrefix(h.Link, "/download_file/"):
			direct++
		case h.CanGet:
			drive++
		default:
			blocked++
			if h.Why == "" {
				t.Fatalf("blocked row without a reason: %+v", h)
			}
		}
	}
	if direct == 0 || drive == 0 || blocked == 0 {
		t.Fatalf("fixture should cover all three cases: direct=%d drive=%d blocked=%d", direct, drive, blocked)
	}
}

func TestPlanDownloadRecognisesEachHost(t *testing.T) {
	cases := []struct {
		link string
		kind string
	}{
		{"/download_file/someone/abc/Name%20With%20Spaces", "site"},
		{"https://drive.google.com/file/d/18VWvAX9LMgxf7uLVHYzUJmHrRVwCXQdq/view?usp=sharing", "drive"},
		{"https://drive.google.com/open?id=18VWvAX9LMgxf7uLVHYzUJmHrRVwCXQdq", "drive"},
		{"https://drive.google.com/drive/u/0/folders/1TozxHXzZkHKjQXCx", "drivefolder"},
		{"https://mega.nz/#!UFAVmQDL!6WoDiC--dl7Ct573594w6TMBa4VS8rKlx", ""},
		{"https://marketplace.xbox.com/en-US/Product/1234", ""},
		{"", ""},
	}
	for _, c := range cases {
		kind, target, why := planDownload(c.link)
		if kind != c.kind {
			t.Errorf("%q: kind = %q, want %q", c.link, kind, c.kind)
		}
		if kind == "" && why == "" {
			t.Errorf("%q: no explanation why it cannot be fetched", c.link)
		}
		if kind != "" && target == "" {
			t.Errorf("%q: nothing to fetch", c.link)
		}
	}
}

func TestPlanDownloadBuildsAFullSiteAddress(t *testing.T) {
	kind, target, _ := planDownload("/download_file/ungratefuldead/d791/Shoji Meguro - Muladhara")
	if kind != "site" {
		t.Fatalf("kind = %q", kind)
	}
	if _, err := url.Parse(target); err != nil {
		t.Fatalf("target does not parse: %q", target)
	}
	if !strings.HasPrefix(target, rvSite+"/download_file/") {
		t.Fatalf("target = %q", target)
	}
	if !strings.Contains(target, "%20") {
		t.Fatalf("spaces must be escaped for the request: %q", target)
	}
}

func TestDriveConfirmURLFollowsTheBigFilePage(t *testing.T) {
	page := `<html><body><p>Google Drive can't scan this file for viruses.</p>
<form id="download-form" action="https://drive.usercontent.google.com/download" method="get">
<input type="hidden" name="id" value="18VWvAX9LMgxf7uLVHYzUJmHrRVwCXQdq">
<input type="hidden" name="export" value="download">
<input type="hidden" name="confirm" value="t">
<input type="hidden" name="uuid" value="6a1b-2c3d">
</form></body></html>`
	got := driveConfirmURL(page)
	if got == "" {
		t.Fatal("no follow-up address built")
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("follow-up does not parse: %q", got)
	}
	if u.Host != "drive.usercontent.google.com" {
		t.Fatalf("host = %q", u.Host)
	}
	q := u.Query()
	if q.Get("id") != "18VWvAX9LMgxf7uLVHYzUJmHrRVwCXQdq" || q.Get("confirm") != "t" || q.Get("export") != "download" {
		t.Fatalf("lost the form values: %q", got)
	}
}

func TestPackExtensionNamesWhatIsInside(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		head []byte
		want string
	}{
		{"a", []byte("Rar!\x1a\x07\x00rest"), ".rar"},
		{"b", []byte("7z\xbc\xaf\x27\x1crest"), ".7z"},
		{"c", []byte("PK\x03\x04rest"), ".zip"},
		{"d", []byte("CON \x00\x00\x00rest"), ".con"},
		{"e", []byte("SNGPKGrest"), ".sng"},
		{"f", []byte("something else entirely"), ""},
	}
	for _, c := range cases {
		p := filepath.Join(dir, c.name)
		if err := os.WriteFile(p, append(c.head, make([]byte, 64)...), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		if got := packExtension(p); got != c.want {
			t.Errorf("%s: extension = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSniffLooksGoodRefusesAWebPage(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "page.bin")
	os.WriteFile(page, []byte("<!DOCTYPE html><html><body>Quota exceeded</body></html>"), 0o644)
	if err := sniffLooksGood(page); err == nil {
		t.Fatal("a web page must not be kept as a pack")
	}
	pack := filepath.Join(dir, "pack.rar")
	os.WriteFile(pack, []byte("Rar!\x1a\x07\x00payload"), 0o644)
	if err := sniffLooksGood(pack); err != nil {
		t.Fatalf("a real pack was refused: %v", err)
	}
}

func TestChartFileNameStripsWhatWindowsRefuses(t *testing.T) {
	hit := ChartHit{Artist: `AC/DC: "Live"`, Title: `Back?In*Black< >|`}
	got := chartFileName(hit)
	for _, bad := range []string{"/", ":", `"`, "?", "*", "<", ">", "|"} {
		if strings.Contains(got, bad) {
			t.Fatalf("name still holds %q: %q", bad, got)
		}
	}
	if !strings.HasPrefix(got, "AC-DC") {
		t.Fatalf("name lost the artist: %q", got)
	}
	if strings.HasSuffix(got, " ") || strings.HasSuffix(got, ".") {
		t.Fatalf("Windows drops trailing dots and spaces: %q", got)
	}
}

func TestUniqueNameDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "Avatar - Song.rar")
	os.WriteFile(first, []byte("Rar!"), 0o644)
	got := uniqueName(dir, "Avatar - Song.rar")
	if got == "Avatar - Song.rar" {
		t.Fatal("an existing pack would be overwritten")
	}
	if got != "Avatar - Song (2).rar" {
		t.Fatalf("got %q", got)
	}
}

func TestSameNameIgnoresPunctuation(t *testing.T) {
	if !sameName("Don't Go In The Forest", "dont go in the forest") {
		t.Fatal("same song should match")
	}
	if sameName("Avatar", "Avatar 2") {
		t.Fatal("different songs must not match")
	}
	if sameName("", "") {
		t.Fatal("two empty names are not a match")
	}
}
