package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func closeTerminals(a *app) {
	for _, tab := range a.rightTabs {
		if tab.shell != nil {
			tab.shell.Close()
		}
	}
}

func TestTerminalInputLimit(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "输入上限")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{})
	t.Cleanup(func() { closeTerminals(a) })
	if len(a.rightTabs) != 1 || a.rightTabs[0].shell == nil {
		t.Fatal("terminal missing")
	}
	tab := &a.rightTabs[0]
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	a.rightTermIn = strings.Repeat("a", maxTerminalInputBytes+1)
	a.runTerminalLine(tab)
	if tab.status != "输入缓冲区已满，请重新连接后重试。" || !tab.inputBlocked || strings.Contains(tab.body, "aaa") {
		t.Fatalf("over limit status=%q blocked=%v body=%q", tab.status, tab.inputBlocked, tab.body)
	}
	if !tab.shell.Running() {
		t.Fatal("oversized input stopped the shell")
	}
	a.rightTermIn = "echo no"
	a.runTerminalLine(tab)
	if strings.Contains(tab.body, "echo no") {
		t.Fatal("blocked terminal still ran a command")
	}
	tt.Frame()
	if err := tt.Click("重新连接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.inputBlocked || tab.status != "" {
		t.Fatalf("reconnect blocked=%v status=%q", tab.inputBlocked, tab.status)
	}
	a.rightTermIn = "echo ok"
	a.runTerminalLine(tab)
	if !strings.Contains(tab.body, "ok") {
		t.Fatalf("after reconnect body=%q", tab.body)
	}
}

func TestTerminalUnavailable(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "坏终端")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.rightOpen = true
	a.openTerminalTab(tools.ShellChoice{Name: "缺失", Path: filepath.Join(t.TempDir(), "no-such-shell"), Kind: "bash"})
	t.Cleanup(func() { closeTerminals(a) })
	var seen []string
	noteTerminalStatus = func(status string) { seen = append(seen, status) }
	t.Cleanup(func() { noteTerminalStatus = nil })
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !containsText(seen, "正在读取终端环境…") || !containsText(seen, "正在启动…") {
		t.Fatalf("starting: %v", seen)
	}
	if len(a.rightTabs) != 1 || !strings.HasPrefix(a.rightTabs[0].status, "终端错误：") {
		t.Fatalf("status %q", terminalStatus(a))
	}
	tt.Frame()
	if !tt.HasText("不可用") || !tt.HasText("重试") {
		t.Fatalf("unavailable: %v", tt.Texts())
	}
}

func TestTerminalLimitAndMissing(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "终端上限")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.rightOpen = true
	t.Cleanup(func() { closeTerminals(a) })
	for i := 0; i < maxTerminals; i++ {
		a.openTerminalTab(tools.ShellChoice{})
	}
	if a.terminalCount() != maxTerminals || a.errText != "" {
		t.Fatalf("filled count=%d err=%q", a.terminalCount(), a.errText)
	}
	a.rightTabs[0].status = "进程已退出（0）"
	a.openTerminalTab(tools.ShellChoice{})
	if a.terminalCount() != maxTerminals || a.errText != "终端数量已达上限，请关闭不用的终端后重试。已退出的终端也计入数量。" {
		t.Fatalf("limit count=%d err=%q", a.terminalCount(), a.errText)
	}
	a.rightTabs[0].shell.Close()
	a.rightTabs[0].shell = nil
	a.rightIndex = 0
	a.rightGuide = false
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !tt.HasText("此终端已不存在，请新建终端。") {
		t.Fatalf("missing: %v", tt.Texts())
	}
}
