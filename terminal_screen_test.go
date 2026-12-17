package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestTerminalRunStatusSentences(t *testing.T) {
	if got := terminalRunStatus("bye\n[exit] bash 会话已退出（执行了 exit 或进程终止）", false); got != "终端连接已结束，请重新连接。" {
		t.Fatalf("ended: %q", got)
	}
	if got := terminalRunStatus("error: 持久 bash 无法接收命令，已重置", false); got != "终端画面传输异常，请重新连接。" {
		t.Fatalf("screen: %q", got)
	}
	if got := terminalRunStatus("nope\n[exit] rc=1", true); got != "" {
		t.Fatalf("normal failure: %q", got)
	}
}

func TestTerminalReconnectIssues(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	t.Cleanup(func() { closeTerminals(a) })
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	a.rightTabs[0].status = "终端连接已结束，请重新连接。"
	tt.Frame()
	if !tt.HasText("终端错误：终端连接已结束，请重新连接。") || !tt.HasText("重试") || tt.HasText("不可用") || tt.HasText("运行") {
		t.Fatalf("ended view: %v", tt.Texts())
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.rightTabs[0].shell == nil || !a.rightTabs[0].shell.Connected() || terminalNeedsReconnect(a.rightTabs[0].status) {
		t.Fatalf("retried: status=%q connected=%v", a.rightTabs[0].status, a.rightTabs[0].shell != nil && a.rightTabs[0].shell.Connected())
	}
	a.rightTabs[0].status = "终端画面传输异常，请重新连接。"
	tt.Frame()
	if !tt.HasText("终端错误：终端画面传输异常，请重新连接。") || tt.HasText("不可用") {
		t.Fatalf("screen view: %v", tt.Texts())
	}
}
