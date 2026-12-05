package main

// The update steps that can be checked without the internet: comparing version
// numbers and swapping the program file in a throwaway folder.

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		remote, local string
		want          bool
	}{
		{"1.3.1", "1.3.0", true},
		{"1.4", "1.3.9", true},
		{"1.3", "1.3.0", false},
		{"1.3.0", "1.3", false},
		{"1.2.9", "1.3.0", false},
		{"v2.0.0", "1.9.9", true},
	}
	for _, c := range cases {
		if got := newerVersion(c.remote, c.local); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.remote, c.local, got, c.want)
		}
	}
}

func TestFetchAndSwap(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "IndiesBuilder.exe")
	if err := os.WriteFile(exe, []byte("old program"), 0o755); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("new program"))
	}))
	defer srv.Close()

	if err := fetchAndSwap(exe, srv.URL, false); err != nil {
		t.Fatalf("swap failed: %v", err)
	}

	running, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(running) != "new program" {
		t.Errorf("program in place = %q, want the downloaded one", running)
	}
	previous, err := os.ReadFile(exe + ".old")
	if err != nil {
		t.Fatalf("the old program was not kept: %v", err)
	}
	if string(previous) != "old program" {
		t.Errorf("kept copy = %q, want the old program", previous)
	}
	for _, suffix := range []string{".new", ".new.part"} {
		if _, err := os.Stat(exe + suffix); err == nil {
			t.Errorf("leftover file %s still exists", suffix)
		}
	}
}

// Older releases packed both programs into one zip; the window program has to
// be taken out of it whatever folder it sits in.
func TestExtractProgramFromZip(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "IndiesBuilder.exe")
	if err := os.WriteFile(exe, []byte("old program"), 0o755); err != nil {
		t.Fatal(err)
	}

	var packed bytes.Buffer
	zw := zip.NewWriter(&packed)
	w, err := zw.Create("IndiesBuilder-9.9.9/IndiesBuilder.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("zipped program")); err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Create("IndiesBuilder-9.9.9/IndiesBuilder-cli.exe"); err != nil {
		t.Fatal(err)
	}
	// A zip packed on Windows keeps backslashes in the entry names.
	w, err = zw.Create(`IndiesBuilder-9.9.9\LICENSE`)
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(packed.Bytes())
	}))
	defer srv.Close()

	if err := fetchAndSwap(exe, srv.URL, true); err != nil {
		t.Fatalf("swap from zip failed: %v", err)
	}
	running, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(running) != "zipped program" {
		t.Errorf("program in place = %q, want the one from the zip", running)
	}
}

func TestFetchAndSwapKeepsProgramOnFailure(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "IndiesBuilder.exe")
	if err := os.WriteFile(exe, []byte("old program"), 0o755); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer srv.Close()

	if err := fetchAndSwap(exe, srv.URL, false); err == nil {
		t.Fatal("a failed download was accepted")
	}
	running, err := os.ReadFile(exe)
	if err != nil {
		t.Fatalf("the program disappeared: %v", err)
	}
	if string(running) != "old program" {
		t.Errorf("program was replaced by %q", running)
	}
}
