package main

// A tiny memory of finished work. It answers one question when the window
// opens again: which pack already has a song file in the output folder?
// Without it a restart would offer to convert everything a second time.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type ledger struct {
	mu     sync.Mutex
	path   string
	byPack map[string]string
}

func ledgerPath() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "IndiesBuilder", "finished.json")
}

func loadLedger() *ledger {
	l := &ledger{path: ledgerPath(), byPack: map[string]string{}}
	if l.path == "" {
		return l
	}
	if raw, err := os.ReadFile(l.path); err == nil {
		_ = json.Unmarshal(raw, &l.byPack)
	}
	return l
}

func (l *ledger) remember(packPath, outName string) {
	l.mu.Lock()
	l.byPack[packPath] = outName
	snapshot, _ := json.MarshalIndent(l.byPack, "", "  ")
	path := l.path
	l.mu.Unlock()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(path, snapshot, 0o644)
}

// songFile returns the song file name remembered for a pack, if any.
func (l *ledger) songFile(packPath string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.byPack[packPath]
}

// forgetOut drops every pack whose song file was deleted, so the queue does
// not keep calling a pack finished when its file is gone.
func (l *ledger) forgetOut(outName string) {
	l.mu.Lock()
	changed := false
	for pack, name := range l.byPack {
		if name == outName {
			delete(l.byPack, pack)
			changed = true
		}
	}
	if !changed {
		l.mu.Unlock()
		return
	}
	snapshot, _ := json.MarshalIndent(l.byPack, "", "  ")
	path := l.path
	l.mu.Unlock()
	if path == "" {
		return
	}
	_ = os.WriteFile(path, snapshot, 0o644)
}
