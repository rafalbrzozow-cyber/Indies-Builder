//go:build !windows

package main

import "os/exec"

// hideConsole does nothing outside Windows, where the app window is not a
// separate console in the first place.
func hideConsole(cmd *exec.Cmd) {}
