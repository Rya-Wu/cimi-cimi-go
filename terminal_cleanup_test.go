package main

import (
	"errors"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestTerminalCleanupFailureCanRetry(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	prev := tools.EndShellProcess
	t.Cleanup(func() {
		tools.EndShellProcess = prev
		closeTerminals(a)
		for _, item := range a.terminalCleanups {
			if item.shell != nil {
				_ = item.shell.Close()
			}
		}
	})
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	tools.EndShellProcess = func(*os.Process) error { return errors.New("拒绝结束") }
	if err := tt.Click("关闭「终端」"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("终端「终端」未能结束：拒绝结束") || !tt.HasText("重试") || len(a.rightTabs) != 0 {
		t.Fatalf("notice: %v", tt.Texts())
	}
	if len(a.terminalCleanups) != 1 {
		t.Fatalf("cleanups: %+v", a.terminalCleanups)
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.terminalCleanups) != 1 || a.terminalCleanups[0].message != "拒绝结束" {
		t.Fatalf("still failed: %+v", a.terminalCleanups)
	}
	tools.EndShellProcess = prev
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.terminalCleanups) != 0 || tt.HasText("未能结束") {
		t.Fatalf("cleared: %+v texts=%v", a.terminalCleanups, tt.Texts())
	}
}
