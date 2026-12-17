package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEmptyDirectoryDrop(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "拖入")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	file := filepath.Join(a.cfg.WorkDir, "keep.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.intakeAttachmentPaths([]string{file, ""})
	if a.errText != "无法获取文件夹路径，请重新拖入" || len(a.pendingFiles) != 0 {
		t.Fatalf("drop: %q files=%v", a.errText, a.pendingFiles)
	}
	a.addAttachmentPath("   ")
	if a.errText != "请输入文件路径" || len(a.pendingFiles) != 0 {
		t.Fatalf("typed: %q files=%v", a.errText, a.pendingFiles)
	}
}

func TestMissingSessionRejectsFiles(t *testing.T) {
	a := newTestApp(t)
	a.selectedID = "missing-session"
	a.loadedID = "missing-session"
	a.page = "chat"
	file := filepath.Join(a.cfg.WorkDir, "note.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if a.composerPlaceholder() != "会话不可用" {
		t.Fatalf("placeholder %q", a.composerPlaceholder())
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("会话不可用，无法上传文件") {
		t.Fatalf("hint: %v", tt.Texts())
	}
	a.addAttachmentPath("note.txt")
	if a.errText != "会话不可用，无法上传文件" || len(a.pendingFiles) != 0 {
		t.Fatalf("add: %q files=%v", a.errText, a.pendingFiles)
	}
}

func TestBusyComposerRejectsFiles(t *testing.T) {
	a := newTestApp(t)
	file := filepath.Join(a.cfg.WorkDir, "drop.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.busy = true
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	// Busy no longer paints an in-box hint; attachments stay rejected.
	if tt.HasText("当前无法添加文件或图片") || tt.HasText("图片限制：最多 20 张，每张 20MB") {
		t.Fatalf("busy must not show attach hint: %v", tt.Texts())
	}
	r, ok := tt.Find("添加文件或调用指令")
	if !ok {
		r, ok = tt.Find("完全权限")
	}
	if !ok {
		t.Fatalf("composer missing: %v", tt.Texts())
	}
	tt.DropFiles(r.X+r.W/2, r.Y+r.H/2, file)
	tt.Frame()
	if len(a.pendingFiles) != 0 || a.errText != "当前无法添加文件或图片" {
		t.Fatalf("busy drop files=%v err=%q", a.pendingFiles, a.errText)
	}
	a.pickComposerFiles()
	if len(a.pendingFiles) != 0 || a.errText != "当前无法添加文件或图片" {
		t.Fatalf("busy pick files=%v err=%q", a.pendingFiles, a.errText)
	}
}

func TestDropAndPasteAttachments(t *testing.T) {
	a := newTestApp(t)
	file := filepath.Join(a.cfg.WorkDir, "drop.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(a.cfg.WorkDir, "folder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	r, ok := tt.Find("发送消息")
	if !ok {
		t.Fatalf("composer missing: %v", tt.Texts())
	}
	if !tt.DropFiles(r.X+r.W/2, r.Y+r.H/2, file) {
		t.Fatal("composer did not take the dropped file")
	}
	tt.Frame()
	if len(a.pendingFiles) != 1 || a.pendingFiles[0].Name != "drop.txt" || !tt.HasText("移除文件 drop.txt") || !tt.HasText("待发送附件") {
		t.Fatalf("dropped: files=%v texts=%v err=%q", a.pendingFiles, tt.Texts(), a.errText)
	}
	if tt.DropFiles(r.X+r.W/2, r.Y+r.H/2, dir) {
		tt.Frame()
	}
	if len(a.pendingFiles) != 2 || a.pendingFiles[1].Name != "folder/" || !tt.HasText("移除文件 folder/") {
		t.Fatalf("directory: files=%v texts=%v err=%q", a.pendingFiles, tt.Texts(), a.errText)
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if !tt.HasText("文件或图片拖动到此处即可添加") || !tt.HasText("图片限制：最多 20 张，每张 20MB") {
		t.Fatalf("drop hint: %v", tt.Texts())
	}
	pasted := filepath.Join(a.cfg.WorkDir, "paste.txt")
	if err := os.WriteFile(pasted, []byte("pasted"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.acceptComposerPaste([]string{pasted})
	if len(a.pendingFiles) != 3 || a.pendingFiles[2].Name != "paste.txt" {
		t.Fatalf("pasted: files=%v err=%q", a.pendingFiles, a.errText)
	}
}
