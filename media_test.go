package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// The player and the cover tiles reach their bytes over a loopback server, so
// these checks keep the wiring honest without launching the window.
func TestMediaServerServesCoverAndPreview(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "Song.indies")
	f, err := os.Create(song)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	add := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	add("meta.json", []byte("{}"))
	add("cover.png", []byte("PNGDATA"))
	add("preview.wav", []byte("RIFFDATA"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	m := startMediaServer()
	if m == nil {
		t.Fatal("media server did not start")
	}
	id := m.add(song)
	if id == "" {
		t.Fatal("no id for song")
	}

	get := func(url string) (int, []byte) {
		resp, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, body
	}

	code, body := get(m.coverURL(id))
	if code != http.StatusOK || !bytes.Equal(body, []byte("PNGDATA")) {
		t.Fatalf("cover: code=%d body=%q", code, body)
	}
	code, body = get(m.previewURL(id))
	if code != http.StatusOK || !bytes.Equal(body, []byte("RIFFDATA")) {
		t.Fatalf("preview: code=%d body=%q", code, body)
	}

	// a song that has no artwork must answer "not here", so the tile falls back
	// to the drawn square instead of showing a broken picture
	plain := filepath.Join(dir, "Plain.indies")
	pf, _ := os.Create(plain)
	pz := zip.NewWriter(pf)
	pw, _ := pz.Create("meta.json")
	pw.Write([]byte("{}"))
	pz.Close()
	pf.Close()
	pid := m.add(plain)
	if code, _ := get(m.coverURL(pid)); code != http.StatusNotFound {
		t.Fatalf("missing cover: want 404, got %d", code)
	}
	if code, _ := get(m.coverURL("999")); code != http.StatusNotFound {
		t.Fatalf("unknown id: want 404, got %d", code)
	}
}

func TestMediaServerNilIsSafe(t *testing.T) {
	var m *mediaServer
	if m.coverURL("1") != "" || m.previewURL("1") != "" {
		t.Fatal("nil server should answer with empty links")
	}
	if m.add("x") != "" {
		t.Fatal("nil server should not hand out ids")
	}
}
