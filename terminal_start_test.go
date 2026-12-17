package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestTerminalShowsStartingThenClears(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	t.Cleanup(func() { closeTerminals(a) })
	if len(a.rightTabs) != 1 || a.rightTabs[0].status != "正在读取终端环境…" || a.rightTabs[0].shell.Running() {
		t.Fatalf("before frame: status=%q running=%v", a.rightTabs[0].status, a.rightTabs[0].shell.Running())
	}
	var seen []string
	noteTerminalStatus = func(status string) { seen = append(seen, status) }
	t.Cleanup(func() { noteTerminalStatus = nil })
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !containsText(seen, "正在读取终端环境…") || !containsText(seen, "正在启动…") || a.rightTabs[0].status != "" || !a.rightTabs[0].shell.Running() {
		t.Fatalf("after start status=%q running=%v seen=%v", a.rightTabs[0].status, a.rightTabs[0].shell.Running(), seen)
	}
	tt.Frame()
	if tt.HasText("正在启动…") {
		t.Fatalf("still starting: %v", tt.Texts())
	}
}

func containsText(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
