//go:build !windows

package main

import "unsafe"

// setWindowIcon does nothing outside Windows; the Windows build replaces the
// placeholder window icon with the app badge.
func setWindowIcon(hwnd unsafe.Pointer) {}
