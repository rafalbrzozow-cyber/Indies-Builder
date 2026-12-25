package main

// Updating without a terminal: the program asks GitHub for the newest release,
// downloads the fresh program next to itself, swaps the two files and restarts.
// Everything happens in the user's own folder — no installer, no administrator.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// AppVersion is the number the program calls itself and the number the update
// check compares against. The release build stamps the real one:
//
//	cd app && go build -ldflags "-X main.AppVersion=1.5.7"
var AppVersion = "1.5.10"

const (
	releaseAPI = "https://api.github.com/repos/rafalbrzozow-cyber/Indies-Builder/releases/latest"
	// The window build is the one a user replaces; the script build is only
	// downloaded by people who ask for it.
	releaseAsset = "IndiesBuilder.exe"
)

// UpdateInfo is what the page shows: whether something newer exists, and how
// to describe it in plain words.
type UpdateInfo struct {
	Available bool   `json:"available"`
	Current   string `json:"current"`
	Version   string `json:"version"`
	Note      string `json:"note"`
	url       string
	archive   bool // the program sits inside a .zip instead of being a bare file
}

type release struct {
	TagName string `json:"tag_name"`
	Body    string `json:"body"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// CheckForUpdates asks github.com for the newest release and compares it with
// the version of this copy. A missing internet connection is not an error the
// user has to care about — it just means "nothing to install".
func CheckForUpdates() UpdateInfo {
	info := UpdateInfo{Current: AppVersion}

	req, err := http.NewRequest(http.MethodGet, releaseAPI, nil)
	if err != nil {
		info.Note = "No internet connection."
		return info
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "IndiesBuilder/"+AppVersion)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		info.Note = "No internet connection."
		return info
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		info.Note = "GitHub did not answer (" + strconv.Itoa(resp.StatusCode) + ")."
		return info
	}

	var rel release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		info.Note = "Could not read the answer from GitHub."
		return info
	}

	tag := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v"))
	if tag == "" {
		info.Note = "There is no published release yet."
		return info
	}
	info.Version = tag

	if !newerVersion(tag, AppVersion) {
		info.Note = "This is the newest version."
		return info
	}
	// Releases from the build workflow carry the program as a plain file. Older
	// ones packed it into a zip — the program is taken out of that instead.
	zipURL := ""
	for _, a := range rel.Assets {
		lower := strings.ToLower(a.Name)
		switch {
		case strings.EqualFold(a.Name, releaseAsset):
			info.url, info.archive = a.URL, false
		case strings.HasSuffix(lower, ".zip") && strings.Contains(lower, "indiesbuilder"):
			zipURL = a.URL
		}
	}
	if info.url == "" && zipURL != "" {
		info.url, info.archive = zipURL, true
	}
	if info.url == "" {
		info.Note = "The newest release has no program file yet."
		return info
	}
	info.Available = true
	info.Note = "Version " + tag + " is ready to install."
	return info
}

// newerVersion reports whether remote is a later number than local. Missing
// parts count as zero, so 1.4 equals 1.4.0.
func newerVersion(remote, local string) bool {
	a, b := versionParts(remote), versionParts(local)
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func versionParts(v string) []int {
	var out []int
	for _, field := range strings.FieldsFunc(strings.TrimPrefix(strings.TrimSpace(v), "v"), func(r rune) bool {
		return r < '0' || r > '9'
	}) {
		if n, err := strconv.Atoi(field); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// PerformSelfUpdate replaces the running program with a downloaded copy and
// starts it again. On any failure the working program is left untouched, so a
// broken download can never leave the user without a program.
func PerformSelfUpdate(downloadURL string, archive bool) error {
	if !strings.HasPrefix(downloadURL, "https://") {
		return errors.New("The update address looks wrong.")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	if err := fetchAndSwap(exe, downloadURL, archive); err != nil {
		return err
	}

	// The fresh copy has to be allowed to take over from this one.
	releaseSingleInstance()
	if err := exec.Command(exe).Start(); err != nil {
		return err
	}
	go func() {
		time.Sleep(400 * time.Millisecond)
		os.Exit(0)
	}()
	return nil
}

// fetchAndSwap downloads the new program, puts it in place of the old one and
// keeps the old one as <exe>.old until the next start. On any failure the
// working program stays exactly as it was.
func fetchAndSwap(exe, downloadURL string, archive bool) error {
	fresh, previous := exe+".new", exe+".old"

	if archive {
		if err := extractProgram(downloadURL, fresh); err != nil {
			return err
		}
	} else if err := downloadTo(downloadURL, fresh); err != nil {
		return err
	}

	// Both files sit in the same folder, so the swap is a rename — the program
	// is never half-written.
	_ = os.Remove(previous)
	if err := os.Rename(exe, previous); err != nil {
		_ = os.Remove(fresh)
		return err
	}
	if err := os.Rename(fresh, exe); err != nil {
		_ = os.Rename(previous, exe)
		return err
	}
	return nil
}

// extractProgram takes the window program out of a release zip and saves it as
// dest. The zip's inner folder name changes from release to release, so the
// file is found by its name, not by its place inside the archive.
func extractProgram(zipURL, dest string) error {
	packed, err := fetchBytes(zipURL)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(packed), int64(len(packed)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		if !strings.EqualFold(baseName(f.Name), releaseAsset) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if err := saveProgram(dest, rc); err != nil {
			rc.Close()
			return err
		}
		return rc.Close()
	}
	return errors.New("The downloaded package has no program file inside.")
}

// baseName returns the file name from a zip entry. Zips made on Windows keep
// backslashes in the path, so both separators have to be understood.
func baseName(name string) string {
	if i := strings.LastIndexAny(name, `\/`); i >= 0 {
		return name[i+1:]
	}
	return name
}

// fetchBytes reads a whole (small) file from the internet into memory.
func fetchBytes(url string) ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Download failed (%d).", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// saveProgram writes the program bytes under a temporary name first, so an
// interrupted download never looks like a finished program.
func saveProgram(dest string, r io.Reader) error {
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// downloadTo saves the file under a temporary name first, so an interrupted
// download never looks like a finished program.
func downloadTo(url, dest string) error {
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Download failed (%d).", resp.StatusCode)
	}
	return saveProgram(dest, resp.Body)
}

// cleanOldCopy removes the leftover of the last update. Called at start: the
// old program file cannot be deleted while it is still running.
func cleanOldCopy() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	_ = os.Remove(exe + ".old")
}
