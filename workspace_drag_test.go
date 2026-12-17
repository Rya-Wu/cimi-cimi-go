package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func workspaceNames(list []string) []string {
	out := make([]string, len(list))
	for i, path := range list {
		out[i] = filepath.Base(path)
	}
	return out
}

func TestDragWorkspaceOrder(t *testing.T) {
	a := newTestApp(t)
	root := t.TempDir()
	var paths []string
	for _, name := range []string{"alpha", "beta", "gamma"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	a.cfg.Workspaces = paths
	a.cfg.WorkDir = paths[0]
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	before := append([]string(nil), a.cfg.Workspaces...)
	a.commitWorkspaceDrag(paths[0], paths[1], "before")
	if joinPaths(a.cfg.Workspaces) != joinPaths(before) {
		t.Fatalf("noop moved %v", workspaceNames(a.cfg.Workspaces))
	}
	src, ok := tt.Find("工作区标题 gamma")
	dst, ok2 := tt.Find("工作区标题 alpha")
	if !ok || !ok2 {
		t.Fatalf("headers: %v", tt.Texts())
	}
	tt.Press(src.X+src.W/2, src.Y+src.H/2)
	tt.Move(dst.X+dst.W/2, dst.Y+1)
	tt.Release(dst.X+dst.W/2, dst.Y+1)
	tt.Frame()
	got := workspaceNames(a.cfg.Workspaces)
	if len(got) != 3 || got[0] != "gamma" || got[1] != "alpha" || got[2] != "beta" {
		t.Fatalf("order %v", got)
	}

	src, ok = tt.Find("gamma")
	beta, ok2 := tt.Find("beta")
	if !ok || !ok2 {
		t.Fatalf("second drag: %v", tt.Texts())
	}
	tt.Press(src.X+src.W/2, src.Y+src.H/2)
	tt.Move(beta.X+beta.W/2, beta.Y+beta.H/2)
	tt.Frame()
	tt.Move(src.X+src.W/2, src.Y+src.H/2)
	tt.Release(src.X+src.W/2, src.Y+src.H/2)
	tt.Frame()
	if joinPaths(a.cfg.Workspaces) != joinPaths([]string{paths[2], paths[0], paths[1]}) {
		t.Fatalf("release on source moved %v", workspaceNames(a.cfg.Workspaces))
	}

	stray := filepath.Join(root, "stray")
	if err := os.MkdirAll(stray, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.New(stray, "标准", "游离"); err != nil {
		t.Fatal(err)
	}
	a.cfg.HiddenWorkspaces = append(a.cfg.HiddenWorkspaces, stray)
	tt.Frame()
	src, ok = tt.Find("gamma")
	ungrouped, ok2 := tt.Find("未分组")
	if !ok || !ok2 {
		t.Fatalf("ungrouped: %v", tt.Texts())
	}
	tt.Press(src.X+src.W/2, src.Y+src.H/2)
	tt.Move(ungrouped.X+ungrouped.W/2, ungrouped.Y+ungrouped.H/2)
	tt.Release(ungrouped.X+ungrouped.W/2, ungrouped.Y+ungrouped.H/2)
	tt.Frame()
	if joinPaths(a.cfg.Workspaces) != joinPaths([]string{paths[2], paths[0], paths[1]}) {
		t.Fatalf("ungrouped drop moved %v", workspaceNames(a.cfg.Workspaces))
	}
}

func joinPaths(list []string) string {
	out := ""
	for _, path := range list {
		out += path + "\n"
	}
	return out
}
