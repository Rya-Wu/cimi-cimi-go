package tools

import (
	"os/exec"
	"runtime"
)

// ShellChoice is one shell the sidebar can start.
type ShellChoice struct {
	Name string
	Path string
	Kind string
}

// AvailableShells lists shells this machine can start. The order is bash, then PowerShell.
func AvailableShells() []ShellChoice {
	var out []ShellChoice
	if path, err := exec.LookPath("bash"); err == nil {
		out = append(out, ShellChoice{Name: "bash", Path: path, Kind: "bash"})
	}
	if runtime.GOOS == "windows" {
		if path, err := exec.LookPath("powershell.exe"); err == nil {
			out = append(out, ShellChoice{Name: "PowerShell", Path: path, Kind: "powershell"})
		}
	}
	if path, err := exec.LookPath("pwsh"); err == nil {
		out = append(out, ShellChoice{Name: "pwsh", Path: path, Kind: "powershell"})
	}
	return out
}
