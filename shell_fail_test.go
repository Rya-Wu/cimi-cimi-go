package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestShellDiscoveryFailureRetries(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.rightWidth = 360
	prev := loadShellChoices
	t.Cleanup(func() { loadShellChoices = prev })
	loadShellChoices = func() ([]tools.ShellChoice, error) {
		return nil, errors.New("offline")
	}
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if err := tt.Click("选择 Shell"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("终端错误：offline") || !tt.HasText("重试") || len(a.rightTabs) != 0 {
		t.Fatalf("failed discovery: tabs=%d texts=%v", len(a.rightTabs), tt.Texts())
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.shellLoadErr != "offline" || len(a.rightTabs) != 0 {
		t.Fatalf("retry kept looking: err=%q tabs=%d", a.shellLoadErr, len(a.rightTabs))
	}
	loadShellChoices = prev
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	shells := tools.AvailableShells()
	if a.shellLoadErr != "" || len(a.rightTabs) != 0 {
		t.Fatalf("recovered err=%q tabs=%d", a.shellLoadErr, len(a.rightTabs))
	}
	if len(shells) == 0 {
		if !tt.HasText("没有可用的 Shell") {
			t.Fatalf("empty: %v", tt.Texts())
		}
		return
	}
	if !tt.HasText(shells[0].Name) || tt.HasText("终端错误：offline") {
		t.Fatalf("choices: %v", tt.Texts())
	}
}
