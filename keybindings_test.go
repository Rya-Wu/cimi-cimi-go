package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShortcutEditorRebindsAndConflicts(t *testing.T) {
	a := newTestApp(t)
	a.openSettings()
	tt := ui.NewTester(a.view, 1400, 2400)
	tt.Frame()
	if err := tt.Click("通用设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("编辑快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"修改新会话快捷键", "菜单与弹层", "移动菜单选择", "选择菜单项", "关闭菜单或顶层弹窗"} {
		if !tt.HasText(want) {
			t.Fatalf("editor missing %q", want)
		}
	}
	if err := tt.Click("修改新会话快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("按下快捷键") || !tt.HasText("松开组合键即保存。Tab 切换操作，Esc 退出录键。") {
		t.Fatalf("recorder: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyM)
	tt.Frame()
	if a.shortcutMsg != "请同时按下 Command、Ctrl 或 Alt 修饰键。" {
		t.Fatalf("bare key: %q", a.shortcutMsg)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.recordingID != "" {
		t.Fatal("escape did not leave recording")
	}

	if err := tt.Click("修改新会话快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyJ)
	tt.Frame()
	if a.chordFor("new-session") != "Ctrl+J" || !tt.HasText("已修改") {
		t.Fatalf("saved chord=%q msg=%q", a.chordFor("new-session"), a.shortcutMsg)
	}
	tt.Key(ui.Ctrl, ui.KeyJ)
	tt.Frame()
	if a.ses == nil {
		t.Fatal("rebound chord did not start a session")
	}
	id := a.ses.Meta.ID
	tt.Key(ui.Ctrl, ui.KeyN)
	tt.Frame()
	if a.ses == nil || a.ses.Meta.ID != id {
		t.Fatal("old Ctrl+N still starts a session")
	}
	a.openSettings()
	tt.Frame()
	if err := tt.Click("通用设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.Click("修改打开设置快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyJ)
	tt.Frame()
	if a.chordFor("open-settings") != "Ctrl+," || a.shortcutMsg != "已被「新会话」占用" {
		t.Fatalf("conflict chord=%q msg=%q", a.chordFor("open-settings"), a.shortcutMsg)
	}

	if err := tt.Click("移除新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.chordFor("new-session") != "" || !tt.HasText("暂无快捷键") {
		t.Fatalf("removed: %q", a.chordFor("new-session"))
	}
	if err := tt.Click("恢复新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.chordFor("new-session") != "Ctrl+N" {
		t.Fatalf("restored: %q", a.chordFor("new-session"))
	}
}
