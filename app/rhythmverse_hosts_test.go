package main

import (
	"strings"
	"testing"
)

// The link shapes RhythmVerse uses for files kept on other hosts.
func TestPlanDownloadHosts(t *testing.T) {
	cases := []struct {
		link   string
		kind   string
		target string
	}{
		{"https://drive.google.com/drive/folders/1TozxHXzZkHKjQXCxAHpyfr5cZ3fzhdZ5", "drivefolder", "1TozxHXzZkHKjQXCxAHpyfr5cZ3fzhdZ5"},
		{"https://drive.google.com/drive/u/1/folders/1TozxHXzZkHKjQXCxAHpyfr5cZ3fzhdZ5?usp=sharing", "drivefolder", "1TozxHXzZkHKjQXCxAHpyfr5cZ3fzhdZ5"},
		{"https://drive.google.com/drive/folders/1TozxHXzZkHKjQXCxAHpyfr5cZ3fzhdZ5#list", "drivefolder", "1TozxHXzZkHKjQXCxAHpyfr5cZ3fzhdZ5"},
		{"https://drive.google.com/file/d/1qTqsMWdG9hj_Dibi626oVnRLqJCZCXZ8/view", "drive", "1qTqsMWdG9hj_Dibi626oVnRLqJCZCXZ8"},
		{"http://www.mediafire.com/download/im2m1x41jm25exv/RX_Necropolis_V11x_rb3con", "mediafire", "http://www.mediafire.com/download/im2m1x41jm25exv/RX_Necropolis_V11x_rb3con"},
		{"http://www.mediafire.com/?zwbv7571seps9w0", "mediafire", "http://www.mediafire.com/?zwbv7571seps9w0"},
	}
	for _, c := range cases {
		kind, target, why := planDownload(c.link)
		if kind != c.kind {
			t.Fatalf("%s: kind = %q (why %q), want %q", c.link, kind, why, c.kind)
		}
		if target != c.target {
			t.Fatalf("%s: target = %q, want %q", c.link, target, c.target)
		}
		if why != "" {
			t.Fatalf("%s: unexpected why = %q", c.link, why)
		}
	}
}

func TestMediafireLink(t *testing.T) {
	page := `<a class="input popsok" aria-label="Download file" href="http://download1076.mediafire.com/sn9c/RX_Necropolis.rarbin" id="downloadButton" rel="nofollow"> Download (4.56MB) </a>`
	got := mediafireLink(page)
	if !strings.Contains(got, "download1076.mediafire.com") {
		t.Fatalf("link = %q", got)
	}
	if got := mediafireLink("<html>File Removed for Violation</html>"); got != "" {
		t.Fatalf("link from an empty page = %q", got)
	}
}

func TestParseDriveFolderList(t *testing.T) {
	page := `<div class="flip-entries">
<div class="flip-entry" id="entry-1qTqsMWdG9hj_Dibi626oVnRLqJCZCXZ8" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/file/d/1qTqsMWdG9hj_Dibi626oVnRLqJCZCXZ8/view?usp=drive_web"><div class="flip-entry-title">album.png</div></a></div></div>
<div class="flip-entry" id="entry-1IJlsZ8coiNyAgy7CCDkk9srQXQzL92Dm" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/file/d/1IJlsZ8coiNyAgy7CCDkk9srQXQzL92Dm/view"><div class="flip-entry-title">notes.chart</div></a></div></div>
<div class="flip-entry" id="entry-1ZZzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz" tabindex="0" role="link"><div class="flip-entry-info"><a href="https://drive.google.com/drive/folders/1ZZzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"><div class="flip-entry-title">inner</div></a></div></div>
</div>`
	got := parseDriveFolderList(page)
	if len(got) != 3 {
		t.Fatalf("entries = %d, want 3: %+v", len(got), got)
	}
	if got[0].Title != "album.png" || got[0].Dir {
		t.Fatalf("first entry = %+v", got[0])
	}
	if got[1].ID != "1IJlsZ8coiNyAgy7CCDkk9srQXQzL92Dm" || got[1].Title != "notes.chart" {
		t.Fatalf("second entry = %+v", got[1])
	}
	if !got[2].Dir || got[2].Title != "inner" {
		t.Fatalf("third entry = %+v", got[2])
	}
}

func TestJunkFileName(t *testing.T) {
	for _, name := range []string{"desktop.ini", ".DS_Store", "Thumbs.db", "", ".hidden"} {
		if !junkFileName(name) {
			t.Fatalf("%q should be skipped", name)
		}
	}
	for _, name := range []string{"song.opus", "notes.chart", "pack.rar"} {
		if junkFileName(name) {
			t.Fatalf("%q should be kept", name)
		}
	}
}
