package main

// User preferences, stored next to the user profile so the app remembers
// folders and switches between runs.

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// skipVerdict remembers that a pack could not be converted. The pack is only
// trusted to be broken while it stays untouched (same timestamp) and was
// judged by the same build of the program, so a newer version gets a fresh try.
type skipVerdict struct {
	Reason string `json:"reason"`
	Mod    int64  `json:"mod"`
	App    string `json:"app,omitempty"`
}

func skipStorePath() string {
	return filepath.Join(filepath.Dir(configPath()), "skipped.json")
}

// packStamp returns a change marker for a pack: its own timestamp for files,
// the newest timestamp inside for folders.
func packStamp(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	if !st.IsDir() {
		return st.ModTime().Unix()
	}
	newest := st.ModTime().Unix()
	entries, err := os.ReadDir(path)
	if err != nil {
		return newest
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().Unix() > newest {
			newest = info.ModTime().Unix()
		}
	}
	return newest
}

func loadSkipStore() map[string]skipVerdict {
	out := map[string]skipVerdict{}
	data, err := os.ReadFile(skipStorePath())
	if err != nil {
		return out
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]skipVerdict{}
	}
	return out
}

func saveSkipStore(store map[string]skipVerdict) {
	if len(store) == 0 {
		_ = os.Remove(skipStorePath())
		return
	}
	if err := os.MkdirAll(filepath.Dir(skipStorePath()), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(skipStorePath(), data, 0o644)
}

type Settings struct {
	InputDir    string `json:"inputDir"`
	OutputDir   string `json:"outputDir"`
	FetchCovers bool   `json:"fetchCovers"`
	KeepPreview bool   `json:"keepPreview"`
	Quality     int    `json:"quality"`
	// HeadsetWifi is the address of the headset chosen for the cable-free way
	// in, kept so songs keep going there after a restart.
	HeadsetWifi string `json:"headsetWifi"`
}

func configPath() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = os.Getenv("HOME")
	}
	return filepath.Join(base, "IndiesBuilder", "config.json")
}

func defaultSettings() Settings {
	exeDir := "."
	if p, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(p)
	}
	return Settings{
		InputDir:    filepath.Join(exeDir, "PACKS"),
		OutputDir:   filepath.Join(exeDir, "OUTPUT"),
		FetchCovers: true,
		KeepPreview: true,
		Quality:     60,
	}
}

func loadSettings() Settings {
	s := defaultSettings()
	data, err := os.ReadFile(configPath())
	if err != nil {
		return s
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return defaultSettings()
	}
	if s.InputDir == "" {
		s.InputDir = defaultSettings().InputDir
	}
	if s.OutputDir == "" {
		s.OutputDir = defaultSettings().OutputDir
	}
	if s.Quality < 10 || s.Quality > 100 {
		s.Quality = 60
	}
	return s
}

func (s Settings) save() error {
	if err := os.MkdirAll(filepath.Dir(configPath()), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), data, 0o644)
}
