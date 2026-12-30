//go:build !windows

package platform

import "os/exec"

// HideWindow does nothing: only Windows opens windows for console programs.
func HideWindow(*exec.Cmd) {}
