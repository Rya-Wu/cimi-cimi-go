//go:build !windows

package mcp

import "os/exec"

func hideMCPConsole(cmd *exec.Cmd) {}
