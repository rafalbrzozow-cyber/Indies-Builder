//go:build windows

// The helper that talks to the headset is a console program. Without this it
// flashes a black window on top of the app every few seconds, which looks like
// a fault to the owner, so its window is created hidden.
package main

import (
	"os/exec"
	"syscall"
)

func hideConsole(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 // CREATE_NO_WINDOW
}
