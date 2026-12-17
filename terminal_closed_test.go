package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestTabCloseRemovesTerminal(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	t.Cleanup(func() { closeTerminals(a) })
	sh := a.rightTabs[0].shell
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if err := tt.Click("关闭「终端」"); err != nil {
		t.Fatalf("tab close icon: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if len(a.rightTabs) != 0 || !a.rightGuide || sh.Running() {
		t.Fatalf("closed: tabs=%d guide=%v running=%v", len(a.rightTabs), a.rightGuide, sh.Running())
	}
	if !tt.HasText("新建终端") || !tt.HasText("工作区文件") {
		t.Fatalf("start page: %v", tt.Texts())
	}
}

func TestTabCloseIconOnHover(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.rightWidth = 480
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	a.openFilesTab()
	a.openBlankBrowserTab()
	tt.Frame()
	if !tt.HasText("关闭「网页」") || tt.HasText("关闭「工作区文件」") || tt.HasText("关闭「开始」") {
		t.Fatalf("only the chosen tab shows its close icon: %v", tt.Texts())
	}
	files, ok := tt.Find("工作区文件")
	if !ok {
		t.Fatalf("files tab missing: %v", tt.Texts())
	}
	tt.Move(files.X+files.W/2, files.Y+files.H/2)
	tt.Frame()
	if err := tt.Click("关闭「工作区文件」"); err != nil {
		t.Fatalf("hovered close: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if len(a.rightTabs) != 1 || a.rightTabs[0].kind != "browser" || a.rightIndex != 0 || a.rightGuide {
		t.Fatalf("closing an earlier tab keeps the chosen one: index=%d tabs=%+v", a.rightIndex, a.rightTabs)
	}
}
