package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestTerminalDisconnectAndReconnect(t *testing.T) {
	a := newTestApp(t)
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	t.Cleanup(func() { closeTerminals(a) })
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !a.rightTabs[0].shell.Connected() || tt.HasText("连接已断开。") {
		t.Fatalf("live shell disconnected: connected=%v texts=%v", a.rightTabs[0].shell.Connected(), tt.Texts())
	}
	a.rightTabs[0].shell.Interrupt()
	tt.Frame()
	if a.rightTabs[0].status != "连接已断开。" || !tt.HasText("连接已断开。") || !tt.HasText("重新连接") {
		t.Fatalf("dropped: status=%q texts=%v", a.rightTabs[0].status, tt.Texts())
	}
	if err := tt.Click("重新连接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.rightTabs[0].shell == nil || !a.rightTabs[0].shell.Connected() || a.rightTabs[0].status == "连接已断开。" || tt.HasText("连接已断开。") {
		t.Fatalf("reconnected: status=%q connected=%v texts=%v", a.rightTabs[0].status, a.rightTabs[0].shell != nil && a.rightTabs[0].shell.Connected(), tt.Texts())
	}
}
