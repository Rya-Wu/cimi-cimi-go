package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestFilesAndBrowserShortcuts(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyP)
	tt.Frame()
	if a.errText != "请先选择会话" || a.rightOpen {
		t.Fatalf("files: err=%q open=%v", a.errText, a.rightOpen)
	}
	tt.Key(ui.Ctrl, ui.KeyT)
	tt.Frame()
	if a.errText != "请先打开一个会话" || a.rightOpen {
		t.Fatalf("browser: err=%q open=%v", a.errText, a.rightOpen)
	}
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "侧栏会话")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	tt.Key(ui.Ctrl, ui.KeyP)
	tt.Frame()
	if a.errText != "" || !a.rightOpen || a.rightGuide || a.rightTabs[a.rightIndex].kind != "files" || !tt.HasText("工作区文件根") {
		t.Fatalf("files open err=%q open=%v guide=%v", a.errText, a.rightOpen, a.rightGuide)
	}
	a.rightOpen = false
	tt.Key(ui.Ctrl, ui.KeyT)
	tt.Frame()
	if a.errText != "" || !a.rightOpen || a.rightTabs[a.rightIndex].kind != "browser" || !tt.HasText("输入 HTTP(S) 地址开始浏览") {
		t.Fatalf("browser open err=%q open=%v texts=%v", a.errText, a.rightOpen, tt.Texts())
	}
}

func TestTerminalExitCode(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "退出码")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	if len(a.rightTabs) != 1 || a.rightTabs[0].shell == nil {
		t.Fatalf("tab missing err status=%q", terminalStatus(a))
	}
	t.Cleanup(func() {
		if len(a.rightTabs) > 0 && a.rightTabs[0].shell != nil {
			a.rightTabs[0].shell.Close()
		}
	})
	a.rightTermIn = "exit 7"
	a.runTerminalLine(&a.rightTabs[0])
	if a.rightTabs[0].status != "进程已退出（7）" {
		t.Fatalf("status %q body %q", a.rightTabs[0].status, a.rightTabs[0].body)
	}
}

func terminalStatus(a *app) string {
	if len(a.rightTabs) == 0 {
		return ""
	}
	return a.rightTabs[0].status
}

func TestNewTerminalShortcut(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	tt.Frame()
	if a.errText != "请先选择会话" || len(a.rightTabs) != 0 {
		t.Fatalf("no session: err=%q tabs=%d", a.errText, len(a.rightTabs))
	}
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "终端会话")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	tt.Frame()
	if a.errText != "" || !a.rightOpen || len(a.rightTabs) != 1 || a.rightTabs[0].kind != "terminal" || !tt.HasText("终端") {
		t.Fatalf("terminal err=%q open=%v tabs=%d", a.errText, a.rightOpen, len(a.rightTabs))
	}
	if a.rightTabs[0].shell != nil {
		a.rightTabs[0].shell.Close()
	}
}
