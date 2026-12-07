package main

// Whether the VR headset is plugged in, and whether Smash Drums on it is ready
// to take songs. The window asks for this every few seconds and shows it in the
// sidebar, so the page never touches the cable, the helper tool or the folders
// on the goggles itself.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Where Smash Drums keeps the songs it can see, inside the headset.
const (
	smashPackage = "com.PotamWorks.SmashDrums"
	smashFolder  = "/sdcard/Android/data/" + smashPackage + "/files/Indies"
)

// GogglesState is one reading of the cable. State picks the colour of the dot
// in the sidebar; Title and Detail are the two lines the owner reads.
type GogglesState struct {
	State  string `json:"state"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Model  string `json:"model"`
	Name   string `json:"name"`
	Maker  string `json:"maker"`
	Device string `json:"device"`
	Art    string `json:"art"`
	Serial string `json:"serial"`
	// Source says how the headset was reached: "usb" over the cable, "wifi"
	// over the local network.
	Source string `json:"source"`
	Songs  int    `json:"songs"`
	Ready  bool   `json:"ready"`
	At     int64  `json:"at"`
}

// The reading is kept for a moment, so several views asking at once still
// start only one helper call.
var (
	gogglesAt   time.Time
	gogglesHave GogglesState
	gogglesMu   sync.Mutex

	// lastWifiTry keeps the quiet reconnect from running on every look: the
	// page asks every few seconds, and each attempt costs a helper call.
	lastWifiTry time.Time
)

const gogglesFresh = 2 * time.Second

// wifiRetryEvery is how often the saved Wi-Fi address is offered again.
const wifiRetryEvery = 15 * time.Second

// wifiTryDue says whether the quiet reconnect may run now. It counts as a try,
// so two views asking at once start only one helper call.
func wifiTryDue() bool {
	if !lastWifiTry.IsZero() && time.Since(lastWifiTry) < wifiRetryEvery {
		return false
	}
	lastWifiTry = time.Now()
	return true
}

// goggles answers the window: what is on the other end of the cable right now.
func (a *App) goggles() GogglesState {
	gogglesMu.Lock()
	defer gogglesMu.Unlock()
	if !gogglesAt.IsZero() && time.Since(gogglesAt) < gogglesFresh {
		return gogglesHave
	}
	adb := findAdb()
	a.mu.Lock()
	prefer := strings.TrimSpace(a.settings.HeadsetWifi)
	a.mu.Unlock()
	// A headset reached over Wi-Fi goes to sleep and drops the link; when the
	// owner has chosen that way in, quietly offer it again, but not on every
	// single look.
	if prefer != "" && adb != "" && wifiTryDue() {
		connectWifi(adb, runAdb, prefer)
	}
	state := readGogglesPrefer(func() string { return adb }, runAdb, prefer)
	state.At = time.Now().UnixMilli()
	gogglesHave = state
	gogglesAt = time.Now()
	return state
}

// Forget the cached reading, so the next ask looks at the cable again instead
// of repeating an answer that may already be stale.
func forgetGoggles() {
	gogglesMu.Lock()
	gogglesAt = time.Time{}
	gogglesMu.Unlock()
}

type adbRunner func(adb string, args ...string) (string, error)

// readGoggles walks the cable once: is a headset there, is it allowed, is
// Smash Drums on it, and can songs be dropped in.
func readGoggles(find func() string, run adbRunner) GogglesState {
	return readGogglesPrefer(find, run, "")
}

// readGogglesPrefer is readGoggles with a headset the owner reaches over
// Wi-Fi: when that address is in the list, it is the one used, even if a cable
// happens to be plugged in at the same time.
func readGogglesPrefer(find func() string, run adbRunner, prefer string) GogglesState {
	adb := find()
	if adb == "" {
		return GogglesState{
			State:  "nohelper",
			Title:  "Headset link missing",
			Detail: "The helper that talks to the goggles was not found on this PC.",
		}
	}
	out, err := run(adb, "devices", "-l")
	devs := parseAdbDevices(out)
	if len(devs) == 0 {
		if err != nil && strings.TrimSpace(out) == "" {
			return GogglesState{
				State:  "error",
				Title:  "Headset check failed",
				Detail: "The helper did not answer. Unplug the cable and plug it back in.",
			}
		}
		if prefer != "" {
			return GogglesState{
				State:  "off",
				Title:  "No headset on Wi-Fi",
				Detail: "Nothing answered at " + prefer + ". Wake the goggles and check the address, or plug the cable in.",
			}
		}
		return GogglesState{
			State:  "off",
			Title:  "No headset",
			Detail: "Plug the goggles in with the USB cable, or connect them over Wi-Fi.",
		}
	}

	d := pickDevicePrefer(devs, prefer)
	base := GogglesState{Model: d.Model, Serial: d.Serial, Name: d.Model}
	if strings.Contains(d.Serial, ":") {
		base.Source = "wifi"
	} else {
		base.Source = "usb"
	}
	switch d.State {
	case "unauthorized":
		base.State = "waiting"
		base.Title = "Allow this computer"
		base.Detail = "Put the goggles on and tap Allow, then the songs can go in."
		return base
	case "offline":
		base.State = "waiting"
		base.Title = nameOr(d.Model, "Headset") + " waking up"
		base.Detail = "Give it a few seconds and check again."
		return base
	}

	// The headset answers: ask it who it is, so the window can show the right
	// picture and write the maker's name next to the connection dot.
	props := gogglesProps(adb, d.Serial, run)
	base.Device = props["ro.product.device"]
	base.Maker = props["ro.product.manufacturer"]
	if market := strings.TrimSpace(props["ro.product.marketname"]); market != "" {
		base.Model = market
	} else if model := strings.TrimSpace(props["ro.product.model"]); model != "" && base.Model == "" {
		base.Model = model
	}
	base.Name = gogglesName(base.Maker, base.Model)
	base.Art = gogglesArtKey(base.Model, base.Device, base.Maker)

	// The headset answers, so look for the folder the game reads songs from.
	if ls, lsErr := run(adb, "-s", d.Serial, "shell", "ls", "-d", smashFolder, "2>/dev/null"); folderReady(ls, lsErr) {
		songs := 0
		if list, _ := run(adb, "-s", d.Serial, "shell", "ls", smashFolder); list != "" {
			songs = countSongs(list)
		}
		base.State = "ready"
		base.Ready = true
		base.Songs = songs
		base.Title = nameOr(base.Name, "Headset") + " ready"
		base.Detail = songsNote(songs)
		if base.Source == "wifi" {
			base.Detail = songsNote(songs) + " · via Wi-Fi"
		}
		return base
	}

	// No folder yet: either the game is missing, or it was never started.
	if pkgs, _ := run(adb, "-s", d.Serial, "shell", "pm", "list", "packages", smashPackage); !strings.Contains(pkgs, smashPackage) {
		base.State = "noapp"
		base.Title = nameOr(base.Name, "Headset") + " connected"
		base.Detail = "Smash Drums is not installed on it."
		return base
	}
	base.State = "nofolder"
	base.Title = nameOr(base.Name, "Headset") + " connected"
	base.Detail = "Open Smash Drums once, so it makes its songs folder."
	return base
}

func songsNote(n int) string {
	switch n {
	case 0:
		return "No songs on it yet — send some across."
	case 1:
		return "1 song is already on it."
	default:
		return strconv.Itoa(n) + " songs are already on it."
	}
}

func nameOr(name, fallback string) string {
	if strings.TrimSpace(name) == "" {
		return fallback
	}
	return name
}

type adbDevice struct {
	Serial string
	State  string
	Model  string
}

// parseAdbDevices reads the table the helper prints: one line per headset,
// with the name the maker gave it ("Quest_3") at the end.
func parseAdbDevices(out string) []adbDevice {
	var devs []adbDevice
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "List of devices") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := adbDevice{Serial: fields[0], State: fields[1]}
		for _, f := range fields[2:] {
			if rest, ok := strings.CutPrefix(f, "model:"); ok {
				d.Model = prettyHeadset(rest)
			}
		}
		devs = append(devs, d)
	}
	return devs
}

// A headset that is allowed comes first; a half-connected one only afterwards.
func pickDevice(devs []adbDevice) adbDevice {
	return pickDevicePrefer(devs, "")
}

// pickDevicePrefer chooses the headset the owner asked for: the address saved
// in the settings wins over whatever else is plugged in or connected.
func pickDevicePrefer(devs []adbDevice, prefer string) adbDevice {
	if prefer != "" {
		for _, d := range devs {
			if d.Serial == prefer && d.State == "device" {
				return d
			}
		}
		for _, d := range devs {
			if d.Serial == prefer {
				return d
			}
		}
	}
	return pickDeviceOld(devs)
}

func pickDeviceOld(devs []adbDevice) adbDevice {
	for _, d := range devs {
		if d.State == "device" {
			return d
		}
	}
	return devs[0]
}

// "Quest_3" reads better as "Quest 3", and that is the name worth showing.
func prettyHeadset(raw string) string {
	name := strings.TrimSpace(strings.ReplaceAll(raw, "_", " "))
	if name == "" {
		return ""
	}
	low := strings.ToLower(name)
	switch {
	case strings.HasPrefix(low, "quest"):
		return "Quest" + name[len("quest"):]
	case strings.HasPrefix(low, "oculus"):
		return "Oculus" + name[len("oculus"):]
	}
	return name
}

// The helper prints the folder back when it is there, and fails when not; an
// older helper still answers 0, so the printed path has to match as well.
func folderReady(out string, err error) bool {
	if err != nil {
		return false
	}
	return strings.TrimSpace(out) == smashFolder
}

func countSongs(out string) int {
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), ".indies") {
			n++
		}
	}
	return n
}

// findAdb locates the helper that talks to Android. The headset cannot be
// reached without it, and it hides in a few well-known places.
func findAdb() string {
	var tries []string
	if custom := strings.TrimSpace(os.Getenv("ADB")); custom != "" {
		tries = append(tries, custom)
	}
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if root := strings.TrimSpace(os.Getenv(env)); root != "" {
			tries = append(tries, filepath.Join(root, "platform-tools", "adb"+exeSuffix()))
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		tries = append(tries,
			filepath.Join(local, "Android", "Sdk", "platform-tools", "adb"+exeSuffix()),
			filepath.Join(local, "Programs", "SideQuest", "resources", "app.asar.unpacked", "build", "platform-tools", "adb"+exeSuffix()),
			filepath.Join(local, "Programs", "SideQuest", "resources", "app.asar.unpacked", "build", "adb", "adb"+exeSuffix()),
		)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		tries = append(tries, filepath.Join(home, "AppData", "Local", "Android", "Sdk", "platform-tools", "adb"+exeSuffix()))
	}
	tries = append(tries,
		`C:\Android\platform-tools\adb.exe`,
		`C:\platform-tools\adb.exe`,
	)
	for _, p := range tries {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath("adb"); err == nil {
		return p
	}
	return ""
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// runAdb calls the helper and waits for its answer, but never forever: a
// sleeping headset must not freeze the window.
func runAdb(adb string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, adb, args...)
	hideConsole(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
