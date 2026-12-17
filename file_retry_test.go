package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFailedFileRetry(t *testing.T) {
	a := newTestApp(t)
	a.cfg.APIKey = "test"
	path := filepath.Join(a.cfg.WorkDir, "hello.txt")
	if err := os.WriteFile(path, []byte("hello-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	prev := readAttachmentFile
	t.Cleanup(func() { readAttachmentFile = prev })
	readAttachmentFile = func(string) ([]byte, error) { return nil, errors.New("denied") }
	a.addAttachmentPath(path)
	if a.errText != "" || len(a.pendingFiles) != 1 || !a.pendingFiles[0].Failed || a.pendingFiles[0].Name != "hello.txt" {
		t.Fatalf("stage: err=%q files=%+v", a.errText, a.pendingFiles)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("上传失败，点击重试") || !tt.HasText("重试上传 hello.txt") || !tt.HasText("移除文件 hello.txt") {
		t.Fatalf("card: %v", tt.Texts())
	}
	a.input = "发出去"
	a.send()
	if a.errText != "上传失败，点击重试" || a.input != "发出去" || len(a.msgs) != 0 {
		t.Fatalf("send blocked: err=%q input=%q msgs=%d", a.errText, a.input, len(a.msgs))
	}
	readAttachmentFile = prev
	tt.Frame()
	if err := tt.Click("重试上传 hello.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pendingFiles[0].Failed || a.pendingFiles[0].Text != "hello-body" || !tt.HasText("TXT 10B") {
		t.Fatalf("retried: file=%+v texts=%v", a.pendingFiles[0], tt.Texts())
	}
}
