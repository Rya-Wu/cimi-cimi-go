package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTurnChangesCard(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "改动卡")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "改两个文件", done: true},
		{id: 2, role: "tool", done: true, tool: &toolView{name: "write_file", args: `{"path":"a.go","content":"x\ny"}`}},
		{id: 3, role: "tool", done: true, tool: &toolView{name: "edit_file", args: `{"path":"b.go","old_string":"a","new_string":"b\nc"}`}},
		{id: 4, role: "assistant", text: "好了", done: true},
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if tt.HasText(" · 已完成") || !tt.HasText("已编辑 2 个文件") || !tt.HasText("a.go") || !tt.HasText("b.go") {
		t.Fatalf("card: %v", tt.Texts())
	}
	if !tt.HasText("在侧边栏预览") {
		t.Fatalf("preview hint: %v", tt.Texts())
	}
	if err := tt.Click("在侧边栏查看本轮改动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.rightOpen || !tt.HasText("改动 · 2 个文件") {
		t.Fatalf("review: open=%v texts=%v", a.rightOpen, tt.Texts())
	}

	a.rightOpen = false
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "只改一个", done: true},
		{id: 2, role: "tool", done: true, tool: &toolView{name: "write_file", args: `{"path":"only.go","content":"z"}`}},
		{id: 3, role: "assistant", text: "好了", done: true},
	}
	tt.Frame()
	if !tt.HasText("已编辑 only.go") || !tt.HasText("+1") || !tt.HasText("-0") {
		t.Fatalf("single: %v", tt.Texts())
	}
}

func TestTurnPresentedFileOpensSidebar(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "交付卡")
	if err != nil {
		t.Fatal(err)
	}
	cat := filepath.Join(a.cfg.WorkDir, "cat.jpg")
	if err := os.WriteFile(cat, []byte{0xff, 0xd8, 0xff, 0xd9}, 0o644); err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "小猫图", done: true},
		{id: 2, role: "tool", done: true, tool: &toolView{
			name: "web_fetch", args: `{"url":"https://example.com/cat","path":"cat.jpg"}`,
			result: "已保存 cat.jpg（HTTP 200，4 字节，image/jpeg）",
		}},
		{id: 3, role: "assistant", text: "已保存 [cat.jpg](cat.jpg)", done: true},
	}
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	if !tt.HasText("已编辑 cat.jpg") || !tt.HasText("二进制") || !tt.HasText("在侧边栏预览 cat.jpg") {
		t.Fatalf("present card: %v", tt.Texts())
	}
	if err := tt.Click("在侧边栏预览 cat.jpg"); err != nil {
		t.Fatalf("%v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	tabs, index, _ := a.paneSlots(0)
	if !a.rightOpen || *index < 0 || (*tabs)[*index].kind != "image" {
		t.Fatalf("preview open=%v tabs=%+v", a.rightOpen, *tabs)
	}
}

func TestChatOpenLinkRoutes(t *testing.T) {
	a := newTestApp(t)
	note := filepath.Join(a.cfg.WorkDir, "note.md")
	if err := os.WriteFile(note, []byte("# hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.chatOpenLink("note.md")
	tabs, index, _ := a.paneSlots(0)
	if !a.rightOpen || *index < 0 || (*tabs)[*index].kind != "markdown" {
		t.Fatalf("path link open=%v tabs=%+v", a.rightOpen, *tabs)
	}
	// Headless tests cannot keep a live browser page; routing still reaches openWebLink.
	a.chatOpenLink("https://example.com/x")
	if !a.rightOpen {
		t.Fatal("http link should open the right rail")
	}
}
