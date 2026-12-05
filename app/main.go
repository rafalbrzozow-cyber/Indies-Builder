package main

// Indies Builder turns downloaded song packs into ready .indies files.
// Called with no arguments it opens the window; with paths it works as a
// command line tool. Audio decoding is built in, so nothing else is needed.

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	// The copy left behind by the last update can only be deleted now — while
	// it was running the system kept it locked.
	cleanOldCopy()

	// The window version of the program (no console) always opens the window.
	// Files passed at start — for example dropped on the program icon — go
	// straight into the queue, so the user can see the progress.
	if isCLIBuild() || hasFlag(os.Args[1:]) {
		if len(os.Args) > 1 {
			os.Exit(runCLI(os.Args[1:]))
		}
	}
	// A second copy of the program only passes the files on and closes itself,
	// so an invisible app never stays running in the background on the disk.
	if !claimSingleInstance(droppedPacks(os.Args[1:])) {
		return
	}
	runWindow(droppedPacks(os.Args[1:]))
}

// isCLIBuild recognises the script version by its name. That way the window
// version never converts silently — it always opens the window and shows progress.
func isCLIBuild() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(filepath.Base(exe)), "-cli")
}

// hasFlag reports whether a command line switch was given (e.g. -out).
func hasFlag(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return true
		}
	}
	return false
}

// droppedPacks returns those arguments that are existing files or folders.
func droppedPacks(args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if st, err := os.Stat(a); err == nil {
			_ = st
			abs, err := filepath.Abs(a)
			if err != nil {
				abs = a
			}
			out = append(out, abs)
		}
	}
	return out
}

func runCLI(args []string) int {
	fs := flag.NewFlagSet("indiesbuilder", flag.ContinueOnError)
	fs.SetOutput(os.Stdout)
	out := fs.String("out", "", "folder for finished .indies files (default: saved setting)")
	noCovers := fs.Bool("no-covers", false, "do not download covers from the internet")
	noPreview := fs.Bool("no-preview", false, "skip the short song preview for the game")
	quality := fs.Int("q", 0, "audio quality 10-100 (default: the saved setting)")
	show := fs.Bool("v", false, "show the version and exit")
	uiDump := fs.String("ui-dump", "", "save the window page to a file and exit (appearance check)")

	fs.Usage = func() {
		fmt.Printf("Indies Builder %s\n\n", AppVersion)
		fmt.Println("Usage: IndiesBuilder.exe [options] [packs...]")
		fmt.Println("\nWith no packs given, the program converts everything from the configured packs folder.")
		fmt.Println("A pack is a folder, a .zip, .rar or .7z file, or a console pack (.con / .rb3con).")
		fmt.Println("\nOptions:")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *show {
		fmt.Println("Indies Builder", AppVersion)
		return 0
	}
	if *uiDump != "" {
		page, err := buildPage()
		if err != nil {
			fmt.Println("Could not build the page:", err)
			return 1
		}
		if err := os.WriteFile(*uiDump, []byte(page), 0o644); err != nil {
			fmt.Println("Could not save the page:", err)
			return 1
		}
		fmt.Println("Page saved to", *uiDump)
		return 0
	}

	cfg := loadSettings()
	if *out != "" {
		cfg.OutputDir = *out
	}
	if *noCovers {
		cfg.FetchCovers = false
	}
	if *noPreview {
		cfg.KeepPreview = false
	}
	if *quality >= 10 && *quality <= 100 {
		cfg.Quality = *quality
	}
	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		fmt.Println("Could not create the output folder:", err)
		return 1
	}

	targets := collect(fs.Args(), cfg.InputDir)
	if len(targets) == 0 {
		fmt.Println("Nothing to convert. Point to packs on the command line or put them in:", cfg.InputDir)
		return 1
	}

	opt := ConvertOptions{FetchCovers: cfg.FetchCovers, KeepPreview: cfg.KeepPreview, Quality: cfg.Quality}
	start := time.Now()
	done, skipped := 0, 0
	for _, path := range targets {
		fmt.Println("•", filepath.Base(path))
		results, err := convertPackAll(path, cfg.OutputDir, opt, func(line string) {
			fmt.Println("   ", line)
		})
		if err != nil {
			skipped++
			fmt.Println("    skipped:", err)
			continue
		}
		done += len(results)
	}

	fmt.Printf("\nDone: %d, skipped: %d, time %.1f s\n", done, skipped, time.Since(start).Seconds())
	fmt.Println("Finished songs are in:", cfg.OutputDir)
	if done == 0 {
		return 1
	}
	return 0
}

// collect resolves the arguments into a sorted list of packs. Folders that
// are not packs themselves are searched one level deep.
func collect(args []string, fallbackDir string) []string {
	if len(args) == 0 {
		args = []string{fallbackDir}
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, arg := range args {
		st, err := os.Stat(arg)
		if err != nil {
			fmt.Println("Skipping, not found:", arg)
			continue
		}
		if !st.IsDir() {
			add(arg)
			continue
		}
		if looksLikePack(arg) {
			add(arg)
			continue
		}
		children, err := os.ReadDir(arg)
		if err != nil {
			continue
		}
		for _, child := range children {
			name := strings.ToLower(child.Name())
			if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".indies") ||
				strings.HasSuffix(name, ".txt") || strings.HasSuffix(name, ".md") ||
				strings.HasSuffix(name, ".exe") {
				continue
			}
			add(filepath.Join(arg, child.Name()))
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

func looksLikePack(dir string) bool {
	for _, name := range []string{"song.ini", "notes.mid", "notes.chart", "song.mp3", "song.ogg"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// openFolder shows a folder in the system file manager. When the path points
// to a file, the folder opens with that file selected.
// openExternal hands a link (http, https, mailto) to the default system handler
// so it opens in the user's real browser or mail app, never inside the window.
func openExternal(url string) {
	if url == "" {
		return
	}
	switch {
	case strings.HasPrefix(url, "http://"), strings.HasPrefix(url, "https://"), strings.HasPrefix(url, "mailto:"):
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	}
}

func openFolder(path string) {
	if path == "" {
		return
	}
	fi, err := os.Stat(path)
	if err == nil && !fi.IsDir() {
		_ = exec.Command("explorer", "/select,"+path).Start()
		return
	}
	_ = exec.Command("explorer", path).Start()
}
