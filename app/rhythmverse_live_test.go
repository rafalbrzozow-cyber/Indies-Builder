package main

// Live checks against the real site. They are skipped unless the environment
// says so, because they need the internet and a real file transfer:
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

func liveOn(t *testing.T) {
	t.Helper()
	if os.Getenv("INDIESBUILDER_LIVE") != "1" {
		t.Skip("set INDIESBUILDER_LIVE=1 to talk to the real site")
	}
}

func TestLiveSearch(t *testing.T) {
	liveOn(t)
	got := searchRhythmVerse("avatar", 1)
	if !got.OK {
		t.Fatalf("search failed: %s", got.Error)
	}
	if len(got.Hits) == 0 {
		t.Fatal("no rows")
	}
	fetchable := 0
	for _, h := range got.Hits {
		if h.CanGet {
			fetchable++
		}
	}
	if fetchable == 0 {
		t.Fatalf("nothing can be fetched from the program: %+v", got.Hits[0])
	}
	t.Logf("%d rows, %d of them fetchable, total %d", len(got.Hits), fetchable, got.Total)
}

func TestLiveListen(t *testing.T) {
	liveOn(t)
	got := (&App{}).chartListen("Avatar", "Don't Go In The Forest")
	if !got.OK {
		t.Fatalf("no sample: %s", got.Error)
	}
	if !strings.HasPrefix(got.URL, "https://") {
		t.Fatalf("sample address = %q", got.URL)
	}
	if !strings.Contains(got.Match, "Avatar") {
		t.Fatalf("matched another song: %q", got.Match)
	}
	t.Logf("sample: %s (%s)", got.URL, got.Match)
}

func TestLiveDownload(t *testing.T) {
	liveOn(t)
	got := searchRhythmVerse("avatar", 1)
	if !got.OK {
		t.Fatalf("search failed: %s", got.Error)
	}
	var hit ChartHit
	for _, h := range got.Hits {
		if h.CanGet {
			hit = h
			break
		}
	}
	if hit.FileID == "" {
		t.Fatal("no fetchable row")
	}
	kind, target, why := planDownload(hit.Link)
	if kind == "" {
		t.Fatalf("cannot fetch: %s", why)
	}
	dir := t.TempDir()
	done := int64(0)
	saved, err := fetchChart(context.Background(), dir, hit, kind, target, func(d, total int64) { done = d })
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	st, err := os.Stat(saved)
	if err != nil {
		t.Fatalf("saved file: %v", err)
	}
	if st.Size() == 0 || done == 0 {
		t.Fatalf("empty transfer: size=%d progress=%d", st.Size(), done)
	}
	if filepath.Dir(saved) != filepath.Clean(dir) {
		t.Fatalf("saved outside the folder: %q", saved)
	}
	if ext := packExtension(saved); ext == "" {
		t.Fatalf("saved file is not recognised as a pack: %q", filepath.Base(saved))
	}
	t.Logf("saved %s (%d bytes)", filepath.Base(saved), st.Size())
}

func TestLiveDriveFolder(t *testing.T) {
	liveOn(t)
	dir := t.TempDir()
	hit := ChartHit{Artist: "Avatar", Title: "Drive Folder Check", FileID: "live-folder-1"}
	got, err := fetchChartFolder(context.Background(), dir, hit,
		"1TozxHXzZkHKjQXCxAHpyfr5cZ3fzhdZ5",
		func(done, total int64) {})
	if err != nil {
		t.Fatalf("folder fetch: %v", err)
	}
	st, err := os.Stat(got)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if st.IsDir() {
		entries, _ := os.ReadDir(got)
		if len(entries) == 0 {
			t.Fatal("folder came back empty")
		}
		sum := int64(0)
		for _, e := range entries {
			info, _ := e.Info()
			sum += info.Size()
			if strings.HasPrefix(e.Name(), ".indiesbuilder-") {
				t.Fatalf("left a temporary file behind: %s", e.Name())
			}
		}
		if sum < 100_000 {
			t.Fatalf("folder holds only %d bytes", sum)
		}
		return
	}
	if st.Size() < 100_000 {
		t.Fatalf("file is only %d bytes", st.Size())
	}
}

func TestLiveMediafire(t *testing.T) {
	liveOn(t)
	dir := t.TempDir()
	link := "http://www.mediafire.com/download/im2m1x41jm25exv/RX_Necropolis_V11x_rb3con"
	kind, target, why := planDownload(link)
	if kind != "mediafire" {
		t.Fatalf("plan = %q (%s)", kind, why)
	}
	hit := ChartHit{Artist: "RX", Title: "Necropolis", FileID: "live-mf-1", Link: link}
	got, err := fetchChart(context.Background(), dir, hit, kind, target, func(done, total int64) {})
	if err != nil {
		t.Fatalf("mediafire fetch: %v", err)
	}
	st, err := os.Stat(got)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if st.Size() < 100_000 {
		t.Fatalf("file is only %d bytes", st.Size())
	}
	_ = filepath.Base(got)
}

func TestLiveShortLink(t *testing.T) {
	liveOn(t)
	link := "http://tinyurl.com/h2y77d6"
	kind, target, why := planDownload(link)
	if kind != "shortlink" {
		t.Fatalf("plan = %q (%s)", kind, why)
	}
	real := shortLinkTarget(context.Background(), target)
	if real == "" {
		t.Fatal("the shortened link led nowhere")
	}
	again, againTarget, why := planDownload(real)
	if again == "" || againTarget == "" {
		t.Fatalf("landed on %q which is not a file (%s)", real, why)
	}
	t.Logf("short link leads to %s: %s", again, againTarget)
}
