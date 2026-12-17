package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBranchOnlyOnLastCompletedMessage(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "assistant", text: "先说这个", done: true},
		{id: 2, role: "user", text: "继续", done: true},
		{id: 3, role: "assistant", text: "再说这个", done: true},
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("在新对话中分支") {
		t.Fatalf("branch: %v", tt.Texts())
	}
	before := a.selectedID
	if err := tt.Click("在新对话中分支"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.selectedID == before {
		t.Fatal("last completed message did not branch")
	}
}

func TestRunningTurnHidesActions(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	a.busy = true
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "继续", done: true, at: time.Now()},
		{id: 2, role: "assistant", text: "先写到这里", done: true, at: time.Now()},
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("好的回答") || tt.HasText("有问题的回答") || tt.HasText("回复时间") {
		t.Fatalf("actions while the turn is still running: %v", tt.Texts())
	}
	a.busy = false
	tt.Frame()
	if !tt.HasText("好的回答") || !tt.HasText("回复时间 "+a.msgs[1].at.Format("15:04")) {
		t.Fatalf("actions after the turn ends: %v", tt.Texts())
	}
}

func TestNestedWriteShowsOnLastBody(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	when := time.Date(2026, 11, 26, 8, 39, 0, 0, time.Local)
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "写诗", done: true},
		{id: 2, role: "assistant", text: "我先启动子代理。", done: true, at: when},
		{id: 3, role: "subagent", desc: "写第一首", done: true},
		{id: 4, role: "tool", parent: 3, done: true, tool: &toolView{name: "write_file", args: `{"path":"诗集-两首.md","content":"# 诗"}`, result: "ok"}},
		{id: 5, role: "assistant", text: "文档已生成：诗集-两首.md", done: true, at: when.Add(time.Minute)},
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	texts := tt.Texts()
	clocks := 0
	for _, text := range texts {
		if strings.Contains(text, "回复时间") || text == "08:39" || text == "08:40" {
			clocks++
		}
	}
	if clocks != 1 || !tt.HasText("回复时间 08:40") {
		t.Fatalf("clock should sit on the last body only: %v", texts)
	}
	if !tt.HasText("好的回答") || !tt.HasText("已编辑 诗集-两首.md") && !tt.HasText("诗集-两首.md") {
		t.Fatalf("footer or file card missing: %v", texts)
	}
	firstAt := -1
	fileAt := -1
	for i, text := range texts {
		if text == "我先启动子代理。" {
			firstAt = i
		}
		if strings.Contains(text, "诗集-两首.md") && strings.Contains(text, "已编辑") {
			fileAt = i
		}
	}
	if firstAt >= 0 && fileAt >= 0 && fileAt < firstAt {
		t.Fatalf("file card before the first paragraph: %v", texts)
	}
}

func TestTurnFileListKeepsUserFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"诗集-两首.md", "run.ps1", "shot.jpg", "dump.json", "tmp_cmd.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newTestApp(t)
	ses, err := a.store.New(dir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "写诗", done: true},
		{id: 2, role: "tool", done: true, tool: &toolView{name: "write_file", args: `{"path":"诗集-两首.md","content":"# 诗"}`, result: "ok"}},
		{id: 3, role: "tool", done: true, tool: &toolView{name: "write_file", args: `{"path":"run.ps1","content":"echo hi"}`, result: "ok"}},
		{id: 4, role: "tool", done: true, tool: &toolView{name: "write_file", args: `{"path":"shot.jpg","content":"img"}`, result: "ok"}},
		{id: 5, role: "tool", done: true, tool: &toolView{name: "write_file", args: `{"path":"dump.json","content":"{}"}`, result: "ok"}},
		{id: 6, role: "assistant", text: "文档已生成：诗集-两首.md，另外跑了 run.ps1、shot.jpg、dump.json、tmp_cmd.txt", done: true, at: time.Now()},
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("已编辑 诗集-两首.md") {
		t.Fatalf("user file missing: %v", tt.Texts())
	}
	for _, noise := range []string{"run.ps1", "shot.jpg", "dump.json", "tmp_cmd.txt"} {
		if tt.HasText("已编辑 "+noise) || tt.HasText("在侧边栏预览 "+noise) {
			t.Fatalf("scratch file %s listed: %v", noise, tt.Texts())
		}
	}
}

func TestPwshWrittenMarkdownShowsOnLastBody(t *testing.T) {
	dir := t.TempDir()
	name := "随机文档-20261126.md"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("# 随机"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t)
	ses, err := a.store.New(dir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "生成随即一份文档给我", done: true},
		{id: 2, role: "tool", done: true, tool: &toolView{name: "pwsh", args: `{"description":"写入随机文档","command":"Set-Content -Path '随机文档-20261126.md' -Value 'hi'"}`, result: "ok"}},
		{id: 3, role: "assistant", text: "已生成随机文档：随机文档-20261126.md（约 2.7 KB）\n\n需要我换成其他风格吗？", done: true, at: time.Now()},
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("已编辑 随机文档-20261126.md") {
		t.Fatalf("shell-written file missing: %v", tt.Texts())
	}
}

func TestReplyActionsAppearOnHover(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{{id: 1, role: "assistant", text: "这是回答", done: true, at: time.Now()}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Move(4, 4)
	tt.Frame()
	rest := actionPixel(t, tt, "好的回答")
	el, ok := tt.Find("这是回答")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.Move(el.X+el.W/2, el.Y+el.H/2)
	tt.Frame()
	shown := actionPixel(t, tt, "好的回答")
	if rest == shown {
		t.Fatalf("actions stay the same off and on the reply: %#v", rest)
	}
}

func actionPixel(t *testing.T, tt *ui.Tester, label string) [4]uint8 {
	t.Helper()
	el, ok := tt.Find(label)
	if !ok {
		t.Fatalf("missing %s: %v", label, tt.Texts())
	}
	img := tt.Image()
	x, y := int(el.X+el.W/2), int(el.Y+el.H/2)
	if !img.Rect.Overlaps(image.Rect(x, y, x+1, y+1)) {
		t.Fatalf("%s pixel %d,%d outside %v", label, x, y, img.Rect)
	}
	r, g, b, a := img.At(x, y).RGBA()
	return [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func TestPastedPNGBecomesAttachment(t *testing.T) {
	a := newTestApp(t)
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3, 4}
	if !a.addPastedPNG(png) || len(a.pendingFiles) != 1 || !a.pendingFiles[0].IsImage || a.pendingFiles[0].MIME != "image/png" {
		t.Fatalf("paste %#v", a.pendingFiles)
	}
}

func TestSlashMenuTurnFooterAndPlanReview(t *testing.T) {
	a := newTestApp(t)
	a.cfg.APIKey = "sk-test"
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.msgs = []*uiMsg{{id: 1, role: "assistant", text: "这是回答", done: true}}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if tt.HasText("已完成") || !tt.HasText("好的回答") || !tt.HasText("有问题的回答") || !tt.HasText("在新对话中分支") {
		t.Fatalf("turn footer missing: %v", tt.Texts())
	}
	a.input = "/"
	a.slashHeld = false
	tt.Frame()
	if !tt.HasText("压缩") || !tt.HasText("指令") {
		t.Fatalf("slash menu missing: %v", tt.Texts())
	}
	a.input = ""
	a.attachMenu = false
	a.slashHeld = false
	a.planOn = true
	a.planText = "# 登录计划\n\n先补测试，再改登录。"
	a.planReview = true
	tt.Frame()
	if !tt.HasText("计划待审") || !tt.HasText("登录计划") || !tt.HasText("先补测试，再改登录。") || !tt.HasText("要求修改") || !tt.HasText("同意执行") || tt.HasText("拒绝") {
		t.Fatalf("plan card missing: %v", tt.Texts())
	}
	if err := tt.Click("同意执行"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.planOn || a.planReview {
		t.Fatalf("approved plan still active: on=%v review=%v", a.planOn, a.planReview)
	}
}
