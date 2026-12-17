package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFileUploadBlocksSendThenBecomesReady(t *testing.T) {
	a := newTestApp(t)
	a.cfg.APIKey = "test"
	path := filepath.Join(a.cfg.WorkDir, "note.txt")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	a.addAttachmentPath(path)
	if len(a.pendingFiles) != 1 || !a.pendingFiles[0].Uploading {
		t.Fatalf("staged: %+v", a.pendingFiles)
	}
	a.input = "发出去"
	a.send()
	if a.errText != "文件还在上传，请等待上传完成后发送" || a.input != "发出去" || len(a.msgs) != 0 {
		t.Fatalf("blocked: err=%q input=%q msgs=%d", a.errText, a.input, len(a.msgs))
	}
	var notes int
	noteFileUploadingHook = func() { notes++ }
	t.Cleanup(func() { noteFileUploadingHook = nil })
	tt.Frame()
	if notes == 0 || a.pendingFiles[0].Uploading {
		t.Fatalf("admit notes=%d uploading=%v", notes, a.pendingFiles[0].Uploading)
	}
	tt.Frame()
	if !tt.HasText("TXT 3B") || tt.HasText("上传中…") {
		t.Fatalf("ready: %v", tt.Texts())
	}
}
