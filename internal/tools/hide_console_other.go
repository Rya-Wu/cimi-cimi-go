//go:build !windows

package tools

import "os/exec"

// HideConsole is a no-op off Windows.
func HideConsole(cmd *exec.Cmd) {}
