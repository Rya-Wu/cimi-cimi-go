package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkspaceShortcuts(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyF)
	tt.Frame()
	if a.errText != "请先选择一个会话" {
		t.Fatalf("fork without session: %q", a.errText)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyG)
	tt.Frame()
	if a.errText != "请先选择一个会话" || a.renameOpen {
		t.Fatalf("rename without session: %q open=%v", a.errText, a.renameOpen)
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	tt.Frame()
	if a.errText != "请先选择一个会话" {
		t.Fatalf("archive without session: %q", a.errText)
	}
	tt.Key(ui.Ctrl, ui.KeyO)
	tt.Frame()
	if a.errText != "目录选择器不可用" {
		t.Fatalf("picker: %q", a.errText)
	}
	a.directoryBusy = true
	a.chooseDirectory = func() (string, error) { return "", nil }
	tt.Key(ui.Ctrl, ui.KeyO)
	tt.Frame()
	if a.errText != "正在选择或添加工作区" {
		t.Fatalf("busy picker: %q", a.errText)
	}
	a.directoryBusy = false

	ses, err := a.store.New(a.cfg.WorkDir, "标准", "快捷会话")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyF)
	tt.Frame()
	if a.errText != "当前会话没有已结束的轮次" {
		t.Fatalf("fork: %q", a.errText)
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyG)
	tt.Frame()
	if !a.renameOpen || a.renameText != "快捷会话" {
		t.Fatalf("rename open=%v draft=%q", a.renameOpen, a.renameText)
	}
	a.renameOpen = false
	tt.Frame()
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyA)
	tt.Frame()
	if _, err := a.store.Open(ses.Meta.ID); err == nil || !tt.HasText("会话已删除") {
		t.Fatalf("archive texts=%v err=%v", tt.Texts(), err)
	}
	tt.Key(ui.Ctrl, ui.KeyK)
	if !tt.Focused("搜索会话") {
		t.Fatal("Ctrl+K did not focus session search")
	}
}
