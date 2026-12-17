package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMarkdownFootnotes(t *testing.T) {
	a := newTestApp(t)
	path := filepath.Join(a.cfg.WorkDir, "notes.md")
	if err := os.WriteFile(path, []byte("Note[^one].\n\n[^one]: Detail.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.rightOpen = true
	a.openMarkdownTab("notes.md")
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !tt.HasText("脚注") || !tt.HasText("1. Detail.") {
		t.Fatalf("footnotes: %v", tt.Texts())
	}
	body, notes := splitFootnotes("See[^a].\n\n[^a]: Alpha.\n[^b]: Unused.\n")
	if len(notes) != 1 || notes[0] != "Alpha." || strings.Contains(body, "[^a]:") {
		t.Fatalf("split body=%q notes=%v", body, notes)
	}
}

func TestMarkdownCodeBlockChrome(t *testing.T) {
	a := newTestApp(t)
	dir := a.cfg.WorkDir
	path := filepath.Join(dir, "note.md")
	if err := os.WriteFile(path, []byte("```go\nfmt.Println(1)\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.rightOpen = true
	a.openMarkdownTab("note.md")
	tt := ui.NewTester(a.view, 1400, 800)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	if !tt.HasText("代码块") || !tt.HasText("go") || !tt.HasText("复制") || tt.HasText("自动换行") {
		t.Fatalf("chrome: %v", tt.Texts())
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if strings.TrimSpace(tt.Clipboard()) != "fmt.Println(1)" || !tt.HasText("已复制") {
		t.Fatalf("clipboard=%q texts=%v", tt.Clipboard(), tt.Texts())
	}
}
