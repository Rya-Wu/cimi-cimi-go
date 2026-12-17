package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestTerminalRename(t *testing.T) {
	if got := limitUTF16(strings.Repeat("名", 121), 120); len([]rune(got)) != 120 {
		t.Fatalf("limit %d", len([]rune(got)))
	}
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "改名")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	t.Cleanup(func() {
		if len(a.rightTabs) > 0 && a.rightTabs[0].shell != nil {
			a.rightTabs[0].shell.Close()
		}
	})
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	tab, ok := tt.Find("重命名终端「终端」")
	if !ok {
		t.Fatalf("tab: %v", tt.Texts())
	}
	x, y := tab.X+tab.W/2, tab.Y+tab.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if !tt.HasText("终端名称") {
		t.Fatalf("editor: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("构建机")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.rightTabs[0].title != "构建机" || !tt.HasText("重命名终端「构建机」") {
		t.Fatalf("renamed title=%q texts=%v", a.rightTabs[0].title, tt.Texts())
	}
	tab, ok = tt.Find("重命名终端「构建机」")
	if !ok {
		t.Fatal("renamed tab missing")
	}
	x, y = tab.X+tab.W/2, tab.Y+tab.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.rightTabs[0].title != "构建机" {
		t.Fatalf("empty rename %q", a.rightTabs[0].title)
	}
	tab, ok = tt.Find("重命名终端「构建机」")
	if !ok {
		t.Fatal("tab after empty rename")
	}
	x, y = tab.X+tab.W/2, tab.Y+tab.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	tt.Type("临时")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.rightTabs[0].title != "构建机" || a.termRenameID != 0 {
		t.Fatalf("escape title=%q editing=%d", a.rightTabs[0].title, a.termRenameID)
	}
}
