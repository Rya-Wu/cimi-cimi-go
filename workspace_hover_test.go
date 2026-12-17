package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAbbreviateHomePath(t *testing.T) {
	if got := abbreviateHomePath("/home/me", ""); got != "/home/me" {
		t.Fatalf("empty home %q", got)
	}
	if got := abbreviateHomePath("/home/me", "/home/me"); got != "~" {
		t.Fatalf("home %q", got)
	}
	if got := abbreviateHomePath("/home/me/proj", "/home/me"); got != "~/proj" {
		t.Fatalf("child %q", got)
	}
	if got := abbreviateHomePath(`C:\Users\me\proj`, `C:\Users\me`); got != `C:\Users\me\proj` {
		t.Fatalf("windows %q", got)
	}
}

func TestWorkspaceHoverCard(t *testing.T) {
	a := newTestApp(t)
	dir := filepath.Join(t.TempDir(), "demo-ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.addWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	a.cfg.WorkspaceCreated[normalizeWS(dir)] = at.Format(time.RFC3339)
	created := "创建于 2026年1月2日 03:04"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText(created) {
		t.Fatal("created time shows before hover")
	}
	r, ok := tt.Find("工作区标题 demo-ws")
	if !ok {
		t.Fatalf("header: %v", tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText(created) || !tt.HasText(dir) {
		t.Fatalf("hover: %v", tt.Texts())
	}
	tip := a.workspaceHover(dir, "demo-ws")
	if !strings.Contains(tip, "demo-ws") || !strings.Contains(tip, dir) || !strings.Contains(tip, created) {
		t.Fatalf("tip %q", tip)
	}
}
