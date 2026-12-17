package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func TestAtMentionQueueAndZipExport(t *testing.T) {
	a := newTestApp(t)
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "notes.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.busy = true
	a.input = "稍后继续"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("停止生成") {
		t.Fatalf("stop label: %v", tt.Texts())
	}
	if tt.HasText("排队发送") || tt.HasText("插话发送") {
		t.Fatalf("composer should not offer queue or steer: %v", tt.Texts())
	}
	a.enqueueDraft(a.input)
	if len(a.sendQueue) != 1 || a.sendQueue[0].text != "稍后继续" || a.input != "" {
		t.Fatalf("queue = %#v input=%q", a.sendQueue, a.input)
	}
	tt.Frame()
	if !tt.HasText("稍后继续") || !tt.HasText("编辑排队消息") || !tt.HasText("删除排队消息") {
		t.Fatalf("queue dock: %v", tt.Texts())
	}
	a.sendQueue = nil
	a.ag = &agent.Agent{}
	a.input = "现在改"
	tt.Frame()
	if err := tt.Click("发送并开始新一轮"); err != nil {
		t.Fatalf("interrupt: %v texts=%v", err, tt.Texts())
	}
	if a.input != "" || a.followupText != "现在改" || a.followupSession != ses.Meta.ID {
		t.Fatalf("followup input=%q text=%q session=%q", a.input, a.followupText, a.followupSession)
	}
	a.followupText = ""
	a.followupSession = ""

	a.busy = false
	a.input = "@no"
	tt.Frame()
	if !tt.HasText("@notes.md") {
		t.Fatalf("mention missing: %v", tt.Texts())
	}
	if err := tt.Click("@notes.md"); err != nil {
		t.Fatal(err)
	}
	if a.input != "@notes.md " {
		t.Fatalf("input = %q", a.input)
	}

	ses.AppendEvent("note", map[string]any{"text": "hi"})
	a.exportSession()
	f, err := os.Open(filepath.Join(ses.dir, "dsh-session-"+ses.Meta.ID+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := zip.NewReader(f, fileSize(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "session.jsonl" {
		t.Fatalf("zip = %+v", zr.File)
	}
}

func fileSize(t *testing.T, f *os.File) int64 {
	t.Helper()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}
