package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUntitledSessionAndFork(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("未命名") || !tt.HasText("会话行 未命名") {
		t.Fatalf("untitled: %v", tt.Texts())
	}
	if err := tt.Click("会话菜单 未命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("分叉会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.errText != "当前会话没有已结束的轮次" || len(a.store.List()) != 1 {
		t.Fatalf("empty fork: %q count=%d", a.errText, len(a.store.List()))
	}
	ses.AppendEvent("assistant", map[string]any{"message": map[string]any{"content": "已经完成"}})
	a.msgs = []*uiMsg{{id: 1, role: "assistant", text: "已经完成", done: true}}
	if err := tt.Click("会话菜单 未命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("分叉会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.errText != "" || a.ses == nil || a.ses.Meta.Title != "未命名 (fork)" {
		t.Fatalf("fork: err=%q title=%q", a.errText, sessionWorkspaceTitle(a))
	}

	a.store.Root = filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(a.store.Root, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.forkSession()
	if a.errText != "无法分叉会话，请重试" {
		t.Fatalf("failed fork: %q", a.errText)
	}
}

func sessionWorkspaceTitle(a *app) string {
	if a.ses == nil {
		return ""
	}
	return a.ses.Meta.Title
}
