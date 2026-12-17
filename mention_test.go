package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAtQueryKeepsAtInsideOpenQuote(t *testing.T) {
	q, ok := atQuery(`@"foo@bar`)
	if !ok || q != "foo@bar" {
		t.Fatalf("open quote: %q %v", q, ok)
	}
	if _, ok := atQuery(`@"foo"`); ok {
		t.Fatal("closed quote still active")
	}
	name := "a\u00a0b.md"
	got, ok := fileMention(name, false)
	if !ok || got != `@"`+name+`"` {
		t.Fatalf("nbsp file: %q %v", got, ok)
	}
	got, ok = fileMention("a\u00a0b", true)
	if !ok || got != `@"a`+"\u00a0"+`b/` {
		t.Fatalf("nbsp folder: %q %v", got, ok)
	}
}

func TestMentionListsFoldersAndSessions(t *testing.T) {
	a := newTestApp(t)
	if err := os.Mkdir(filepath.Join(a.cfg.WorkDir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "notes.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	other, err := a.store.New(a.cfg.WorkDir, "标准", "调研记录")
	if err != nil {
		t.Fatal(err)
	}
	current, err := a.store.New(a.cfg.WorkDir, "标准", "当前")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = current
	a.loadedID = current.Meta.ID
	a.selectedID = current.Meta.ID
	a.page = "chat"
	a.input = "@"
	a.focusComposer = 2
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, want := range []string{"文件与文件夹", "@notes.md", "@docs/", "对话", "调研记录"} {
		if !tt.HasText(want) {
			t.Fatalf("menu missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("对话 " + current.Meta.ID) {
		t.Fatalf("current session listed: %v", tt.Texts())
	}
	if err := tt.Click("@docs/"); err != nil {
		t.Fatal(err)
	}
	if a.input != "@docs/ " {
		t.Fatalf("folder mention: %q", a.input)
	}
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "my notes.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(a.cfg.WorkDir, "my docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.input = "@my"
	tt.Frame()
	if err := tt.Click(`@"my notes.md"`); err != nil {
		t.Fatalf("spaced file: %v texts=%v", err, tt.Texts())
	}
	if a.input != `@"my notes.md" ` {
		t.Fatalf("spaced file mention: %q", a.input)
	}
	a.input = "@my"
	tt.Frame()
	if err := tt.Click(`@"my docs/`); err != nil {
		t.Fatalf("spaced folder: %v texts=%v", err, tt.Texts())
	}
	if a.input != `@"my docs/` {
		t.Fatalf("spaced folder mention: %q", a.input)
	}
	a.input = "@调"
	tt.Frame()
	if err := tt.Click("对话 " + other.Meta.ID); err != nil {
		t.Fatalf("session click: %v texts=%v", err, tt.Texts())
	}
	want := sessionMention(other.Meta.ID, "调研记录") + " "
	if a.input != want {
		t.Fatalf("session mention:\n got %q\nwant %q", a.input, want)
	}
	payload := base64.RawURLEncoding.EncodeToString([]byte(strconv.Quote(other.Meta.ID)))
	if !strings.Contains(a.input, "dsh-session:"+payload) {
		t.Fatalf("uri: %q", a.input)
	}
}
