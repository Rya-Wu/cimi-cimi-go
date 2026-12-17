package tools

import "testing"

func TestUnknownShellExitUsesDash(t *testing.T) {
	shell := NewPersistentShell(t.TempDir())
	shell.recordExitLocked()
	code, ended := shell.ExitStatus()
	if !ended || code != "—" {
		t.Fatalf("code=%q ended=%v", code, ended)
	}
	if err := shell.start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shell.Close() })
	if _, ended := shell.ExitStatus(); ended {
		t.Fatal("a restarted shell still looks exited")
	}
}
