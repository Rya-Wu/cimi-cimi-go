package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestShellMenuShowsLoadingThenChoices(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.rightWidth = 360
	var seen []string
	noteShellMenu = func(status string) { seen = append(seen, status) }
	t.Cleanup(func() { noteShellMenu = nil })
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if err := tt.Click("选择 Shell"); err != nil {
		t.Fatal(err)
	}
	if !containsText(seen, "正在读取 Shell…") || a.shellLoading {
		t.Fatalf("loading seen=%v loading=%v", seen, a.shellLoading)
	}
	tt.Frame()
	shells := tools.AvailableShells()
	if len(shells) == 0 {
		if !tt.HasText("没有可用的 Shell") || tt.HasText("正在读取 Shell…") {
			t.Fatalf("empty: %v", tt.Texts())
		}
		return
	}
	if !tt.HasText(shells[0].Name) || tt.HasText("正在读取 Shell…") {
		t.Fatalf("choices: %v", tt.Texts())
	}
}
