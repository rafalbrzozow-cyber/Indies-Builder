//go:build windows

// Native window icon: the real logo in the Windows title bar, the taskbar
// button and the Alt+Tab switcher, instead of the generic placeholder Windows
// draws for programs that never declared one.
package main

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	procLoadImageW      = user32.NewProc("LoadImageW")
	procSendMessageW    = user32.NewProc("SendMessageW")
	procSetClassLongPtr = user32.NewProc("SetClassLongPtrW")
	procGetTempPathW    = kernel32.NewProc("GetTempPathW")
)

const (
	imageIcon      = 1
	lrLoadFromFile = 0x00000010
	lrDefaultSize  = 0x00000040
	wmSetIcon      = 0x0080
	iconSmall      = 0
	iconBig        = 1
	gclpHicon      = ^uintptr(13) // GCLP_HICON = -14
	gclpHiconSm    = ^uintptr(33) // GCLP_HICONSM = -34
)

// setWindowIcon loads the icon embedded in the program and hands it to the
// window: small size for the title bar, big size for the taskbar and Alt+Tab.
func setWindowIcon(hwnd unsafe.Pointer) {
	if hwnd == nil {
		return
	}
	ico, err := uiFiles.ReadFile("ui/assets/app.ico")
	if err != nil || len(ico) == 0 {
		return
	}
	path := filepath.Join(tempDir(), "indies-builder-window.ico")
	if err := os.WriteFile(path, ico, 0o600); err != nil {
		return
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	for _, size := range []struct {
		kind   uintptr
		metric uintptr
		class  uintptr
	}{
		{iconBig, 256, gclpHicon},
		{iconSmall, 32, gclpHiconSm},
	} {
		h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), imageIcon,
			size.metric, size.metric, lrLoadFromFile)
		if h == 0 {
			h, _, _ = procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize)
		}
		if h == 0 {
			continue
		}
		procSendMessageW.Call(uintptr(hwnd), wmSetIcon, size.kind, h)
		procSetClassLongPtr.Call(uintptr(hwnd), size.class, h)
	}
}

func tempDir() string {
	buf := make([]uint16, syscall.MAX_PATH)
	n, _, _ := procGetTempPathW.Call(uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if n == 0 {
		return os.TempDir()
	}
	return syscall.UTF16ToString(buf[:n])
}
