package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorkspaceFileBrowser(t *testing.T) {
	a := newTestApp(t)
	if err := os.Mkdir(filepath.Join(a.cfg.WorkDir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "docs", "child.md"), []byte("# 子页\n\n正文"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "notes.txt"), []byte("纯文本"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.rightOpen = true
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	if err := tt.Click("工作区文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"工作区文件", "docs/", "notes.txt", "重新读取"} {
		if !tt.HasText(want) {
			t.Fatalf("browser missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("docs/"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("child.md") {
		t.Fatalf("child: %v dir=%q", tt.Texts(), a.rightFilesDir)
	}
	if err := tt.Click("child.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("子页") || !tt.HasText("正文") {
		t.Fatalf("markdown: %v", tt.Texts())
	}
	if err := tt.Click("工作区文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("工作区文件根"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("notes.txt"); err != nil {
		t.Fatalf("text: %v", tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("纯文本") {
		t.Fatalf("text body: %v", tt.Texts())
	}

	a.rightFilesDir = ".."
	a.rightTabs = []sideTab{{id: 1, kind: "files", title: "工作区文件"}}
	a.rightIndex = 0
	a.rightGuide = false
	tt.Frame()
	if !tt.HasText("这个目录在工作区之外，侧栏不会读取它。") {
		t.Fatalf("outside: %v", tt.Texts())
	}
}
