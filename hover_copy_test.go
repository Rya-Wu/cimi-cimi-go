package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarHoverHasNoCopyButtons(t *testing.T) {
	a := newTestApp(t)
	dir := filepath.Join(t.TempDir(), "demo-ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.addWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.New(dir, "标准", "标题甲"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, label := range []string{"会话行 标题甲", "工作区标题 demo-ws"} {
		el, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%s: %v", label, tt.Texts())
		}
		tt.Move(el.X+4, el.Y+el.H/2)
		tt.Frame()
		if tt.HasText("复制") || tt.HasText("已复制") {
			t.Fatalf("%s hover still shows copy: %v", label, tt.Texts())
		}
	}
}
