//go:build windows

package tools

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

func TestHideConsoleAndProcessGroup(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/C", "echo ok")
	configureProcessGroup(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow missing after configureProcessGroup")
	}
	flags := cmd.SysProcAttr.CreationFlags
	if flags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("CREATE_NO_WINDOW missing: %#x", flags)
	}
	if flags&windows.CREATE_NEW_PROCESS_GROUP == 0 {
		t.Fatalf("CREATE_NEW_PROCESS_GROUP missing: %#x", flags)
	}

	cmd2 := exec.Command("powershell.exe", "-NoProfile", "-Command", "1")
	HideConsole(cmd2)
	if cmd2.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatal("HideConsole did not set CREATE_NO_WINDOW")
	}
}
