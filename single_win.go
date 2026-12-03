//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// One window only. A second copy of the program hands its files to the copy
// that is already open and closes itself, so a double click on the icon never
// leaves an invisible process behind.
var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	user32             = syscall.NewLazyDLL("user32.dll")
	procCreateMutexW   = kernel32.NewProc("CreateMutexW")
	procFindWindowW    = user32.NewProc("FindWindowW")
	procShowWindow     = user32.NewProc("ShowWindow")
	procSetForeground  = user32.NewProc("SetForegroundWindow")
	procCloseHandle    = kernel32.NewProc("CloseHandle")
	singleInstanceHeld uintptr
	errorAlreadyExists = syscall.Errno(183)
)

const windowTitle = "Indies Builder"

// claimSingleInstance reports whether this process may open the window. When
// another copy is already running, dropped files are left for it and the
// existing window comes to the front.
func claimSingleInstance(dropped []string) bool {
	name, _ := syscall.UTF16PtrFromString(`Local\IndiesBuilderWindow`)
	handle, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return true
	}
	if errno, ok := err.(syscall.Errno); ok && errno == errorAlreadyExists {
		appendDropQueue(dropped)
		focusExistingWindow()
		return false
	}
	singleInstanceHeld = handle
	return true
}

// releaseSingleInstance gives the lock up, so the copy started right after an
// update opens its window instead of closing itself as a second copy.
func releaseSingleInstance() {
	if singleInstanceHeld != 0 {
		procCloseHandle.Call(singleInstanceHeld)
		singleInstanceHeld = 0
	}
}

func focusExistingWindow() {
	title, _ := syscall.UTF16PtrFromString(windowTitle)
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd == 0 {
		return
	}
	procShowWindow.Call(hwnd, 9) // SW_RESTORE
	procSetForeground.Call(hwnd)
}

func dropQueuePath() string {
	return filepath.Join(filepath.Dir(configPath()), "dropped.txt")
}

// appendDropQueue stores files that arrived while the program was already
// open, so the running window can pick them up on its next refresh.
func appendDropQueue(paths []string) {
	if len(paths) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(dropQueuePath()), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(dropQueuePath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	for _, p := range paths {
		_, _ = f.WriteString(p + "\n")
	}
}

// takeDropQueue returns the waiting files once and clears the list.
func takeDropQueue() []string {
	data, err := os.ReadFile(dropQueuePath())
	if err != nil || len(data) == 0 {
		return nil
	}
	_ = os.Remove(dropQueuePath())
	var out []string
	for _, line := range splitLines(string(data)) {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			line := s[start:i]
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			out = append(out, line)
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
