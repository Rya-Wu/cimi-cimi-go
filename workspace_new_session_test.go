package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNewSessionInWorkspace(t *testing.T) {
	a := newTestApp(t)
	home := a.cfg.WorkDir
	homeName := filepath.Base(home)
	dir := filepath.Join(t.TempDir(), "demo-ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.addWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	aria := fmt.Sprintf("在“%s”中新建会话", homeName)
	if !tt.HasText(aria) || !tt.HasText("在“demo-ws”中新建会话") {
		t.Fatalf("workspace new-session: %v", tt.Texts())
	}
	if err := tt.Click(homeName); err != nil {
		t.Fatalf("collapse: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click(aria); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ses == nil || !samePath(a.ses.Meta.Workspace, home) || !samePath(a.cfg.WorkDir, dir) {
		t.Fatalf("session workspace=%q workdir=%q", sessionWorkspace(a), a.cfg.WorkDir)
	}
	if !tt.HasText("会话行 新会话") {
		t.Fatalf("collapsed workspace did not reopen: %v", tt.Texts())
	}
	before := len(a.store.List())
	prevID := a.ses.Meta.ID
	a.busy = true
	a.cancel = func() {}
	if err := tt.Click(aria); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.store.List()) != before+1 || a.ses == nil || a.ses.Meta.ID == prevID {
		t.Fatalf("busy create should open a new session: err=%q count=%d", a.errText, len(a.store.List()))
	}
	if lr := a.liveRuns[prevID]; lr == nil || !lr.busy {
		t.Fatalf("previous run should stay parked: %#v", a.liveRuns[prevID])
	}
	if a.busy {
		t.Fatal("new session must not inherit the parked busy flag")
	}
}

func TestFolderOpenError(t *testing.T) {
	a := newTestApp(t)
	before := append([]string(nil), a.cfg.Workspaces...)
	calls := 0
	dir := filepath.Join(t.TempDir(), "demo-ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.chooseDirectory = func() (string, error) {
		calls++
		if calls == 1 {
			return "", fmt.Errorf("没有权限")
		}
		return dir, nil
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("添加工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("无法打开文件夹") || !tt.HasText("没有权限") || !tt.HasText("重新选择") {
		t.Fatalf("dialog: %v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("无法打开文件夹") || len(a.cfg.Workspaces) != len(before) {
		t.Fatalf("cancel: texts=%v workspaces=%v", tt.Texts(), a.cfg.Workspaces)
	}
	a.chooseDirectory = func() (string, error) { return filepath.Join(t.TempDir(), "missing"), nil }
	if err := tt.Click("添加工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("无法打开文件夹") || !tt.HasText("目录不存在") {
		t.Fatalf("missing: %v", tt.Texts())
	}
	a.chooseDirectory = func() (string, error) { return dir, nil }
	if err := tt.Click("重新选择"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("无法打开文件夹") || !samePath(a.cfg.WorkDir, dir) {
		t.Fatalf("retry: workdir=%s texts=%v", a.cfg.WorkDir, tt.Texts())
	}
}

func sessionWorkspace(a *app) string {
	if a.ses == nil {
		return ""
	}
	return a.ses.Meta.Workspace
}
