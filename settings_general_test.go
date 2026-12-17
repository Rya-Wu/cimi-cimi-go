package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGeneralSettingsMatchHarness(t *testing.T) {
	a := newTestApp(t)
	a.openSettings()
	tt := ui.NewTester(a.view, 1400, 1600)
	tt.Frame()
	if err := tt.Click("通用设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{
		"外观", "主题", "雾白",
		"显示代码工作视图",
		"开启后，显示轨迹、本轮代码差异，以及设置里完整的 Agent 预设列表",
		"快捷键", "查看和编辑当前可用的快捷键和输入操作",
		"当前版本：0.2.2", "打开配置文件",
	} {
		if !tt.HasText(want) {
			t.Fatalf("general missing %q: %v", want, tt.Texts())
		}
	}
	if a.codeView {
		t.Fatal("coding view starts off")
	}
	if err := tt.Click("显示代码工作视图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.codeView || !a.cfg.CodeView {
		t.Fatalf("switch code=%v cfg=%v", a.codeView, a.cfg.CodeView)
	}
	if tt.HasText("深色") || tt.HasText("跟随系统") || tt.HasText("深夜") {
		t.Fatalf("theme choices still shown: %v", tt.Texts())
	}
	if a.cfg.Theme != "雾白" || a.theme == nil || a.theme.Dark {
		t.Fatalf("theme = %q dark=%v", a.cfg.Theme, a.theme != nil && a.theme.Dark)
	}
	if tt.HasText("快捷键速查") || tt.HasText("编辑快捷键") {
		t.Fatalf("shortcut buttons still shown: %v", tt.Texts())
	}

	a.page = "chat"
	a.codeView = false
	tt.Frame()
	if tt.HasText("轨迹") || tt.HasText("改动") {
		t.Fatalf("coding surfaces leaked: %v", tt.Texts())
	}

	a.codeView = true
	a.page = "chat"
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "笔记")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("session", map[string]any{"mode": "标准"})
	ses.AppendEvent("user", map[string]any{"text": "写文件"})
	ses.AppendEvent("tool", map[string]any{"name": "write_file", "args": `{"path":"notes.md","content":"a\nb"}`})
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "写文件", done: true},
		{id: 2, role: "tool", done: true, tool: &toolView{name: "write_file", args: `{"path":"notes.md","content":"a\nb"}`}},
	}
	tt.Frame()
	if !tt.HasText("标准模式") {
		t.Fatalf("header mode label missing: %v", tt.Texts())
	}
	if err := tt.Click("标准模式"); err == nil {
		tt.Frame()
		if tt.HasText("PTC 模式") || tt.HasText("极简模式") || tt.HasText("创造模式") {
			t.Fatalf("mode label must not open a preset menu: %v", tt.Texts())
		}
	}
	if tt.HasText("改动") && !tt.HasText("已编辑") {
		// Header must no longer expose a 改动 page tab next to 轨迹.
		t.Fatalf("改动 tab should be removed: %v", tt.Texts())
	}
	if !tt.HasText("轨迹") || !tt.HasText("对话") {
		t.Fatalf("expected 对话/轨迹 tabs: %v", tt.Texts())
	}
}

func TestSettingsOpenWithShortAPIKey(t *testing.T) {
	for _, key := range []string{"x", "ab", "abcde", "sk-12345678"} {
		a := newTestApp(t)
		a.cfg.APIKey = key
		a.openSettings()
		tt := ui.NewTester(a.view, 1400, 1000)
		tt.Frame()
		if !tt.HasText("已登录 Cimi") {
			t.Fatalf("key %q: account section missing: %v", key, tt.Texts())
		}
		if len(key) < 6 && tt.HasText(key) {
			t.Fatalf("key %q shown unmasked", key)
		}
	}
}
