package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionZipMatchesHarnessLayout(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "导出")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	note := filepath.Join(a.cfg.WorkDir, "notes.md")
	if err := os.WriteFile(note, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	png := filepath.Join(a.cfg.WorkDir, "shot.png")
	if err := os.WriteFile(png, []byte{0x89, 0x50, 0x4e, 0x47}, 0o644); err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("user", map[string]any{"text": "看附件", "attachments": []string{"notes.md", "shot.png"}})
	a.exportSession()
	if !strings.Contains(a.msgs[len(a.msgs)-1].text, "Session 导出已开始下载") {
		t.Fatalf("note: %v", a.msgs)
	}
	f, err := os.Open(filepath.Join(ses.dir, "dsh-session-"+ses.Meta.ID+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, entry := range zr.File {
		names[entry.Name] = true
	}
	if !names["session.jsonl"] {
		t.Fatalf("missing log: %v", names)
	}
	var filePath, mediaPath string
	for name := range names {
		if strings.HasPrefix(name, "files/") && strings.HasSuffix(name, "/notes.md") {
			filePath = name
		}
		if strings.HasPrefix(name, "media/") && strings.HasSuffix(name, ".png") {
			mediaPath = name
		}
	}
	if filePath == "" || mediaPath == "" {
		t.Fatalf("attachments: %v", names)
	}
	parts := strings.Split(filePath, "/")
	if len(parts) != 4 || parts[1] != parts[2][:2] {
		t.Fatalf("file path: %s", filePath)
	}

	a.command("/export extra")
	if a.errText != "无法启动 Session 导出。" {
		t.Fatalf("path export: %q", a.errText)
	}
}
