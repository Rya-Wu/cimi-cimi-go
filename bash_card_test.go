package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	cimui "mygo-harness/internal/ui"
)

// showToolMsg puts one tool on the timeline and opens the steps row around it.
func showToolMsg(a *app, msg *uiMsg) {
	a.msgs = []*uiMsg{msg}
	if a.stepsOpen == nil {
		a.stepsOpen = map[int]bool{}
	}
	a.stepsOpen[msg.id] = true
}

func TestBashToolCardStatus(t *testing.T) {
	if code, ok := cimui.BashExitCode("boom\n[exit] rc=2"); !ok || code != 2 {
		t.Fatalf("code: %v %v", code, ok)
	}
	if code, ok := cimui.BashExitCode("ok\n[exit] rc=0"); !ok || code != 0 {
		t.Fatalf("zero: %v %v", code, ok)
	}
	if !cimui.BashOutputEmpty("(no output)") || !cimui.BashOutputEmpty("  \n[exit] rc=1") || !cimui.BashOutputEmpty(" \n ") || cimui.BashOutputEmpty("files\n") {
		t.Fatal("empty detection")
	}
	a := newTestApp(t)
	a.page = "chat"

	show := func(msg *uiMsg) []string {
		showToolMsg(a, msg)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		return tt.Texts()
	}
	has := func(texts []string, needle string) bool {
		for _, text := range texts {
			if strings.Contains(text, needle) {
				return true
			}
		}
		return false
	}
	empty := show(&uiMsg{id: 1, role: "tool", done: true, tool: &toolView{name: "bash", args: `{"command":"true"}`, result: "(no output)", open: true}})
	if !has(empty, "无输出") || has(empty, "退出码") {
		t.Fatalf("empty: %v", empty)
	}
	blank := show(&uiMsg{id: 2, role: "tool", done: true, tool: &toolView{name: "bash", args: `{"command":"true"}`, result: "  \n ", open: true}})
	if !has(blank, "无输出") {
		t.Fatalf("blank: %v", blank)
	}
	zero := show(&uiMsg{id: 3, role: "tool", done: true, tool: &toolView{name: "bash", args: `{"command":"true"}`, result: "ok\n[exit] rc=0", open: true}})
	if has(zero, "退出码") || has(zero, "无输出") || has(zero, "未正常退出") {
		t.Fatalf("zero: %v", zero)
	}
	failed := show(&uiMsg{id: 4, role: "tool", done: true, tool: &toolView{name: "bash", args: `{"command":"false"}`, result: "nope\n[exit] rc=2", failed: true, open: true}})
	if !has(failed, "退出码 2") || !has(failed, "失败") || has(failed, "无输出") || has(failed, "未正常退出") {
		t.Fatalf("failed: %v", failed)
	}
	noCode := show(&uiMsg{id: 5, role: "tool", done: true, tool: &toolView{name: "bash", result: "error: boom", failed: true, open: true}})
	if !has(noCode, "未正常退出") || has(noCode, "退出码") || has(noCode, "无输出") {
		t.Fatalf("no code: %v", noCode)
	}
	running := show(&uiMsg{id: 6, role: "tool", tool: &toolView{name: "bash", args: `{"command":"sleep 1"}`, result: "", running: true, open: true}})
	if !has(running, "运行中") || has(running, "运行中…") || has(running, "无输出") {
		t.Fatalf("running: %v", running)
	}
	longCmd := "echo " + strings.Repeat("token ", 40) + "end"
	detail := show(&uiMsg{id: 7, role: "tool", done: true, tool: &toolView{name: "bash", args: `{"command":` + strconv.Quote(longCmd) + `}`, result: "ok\n[exit] rc=0", open: true}})
	if !has(detail, "echo token") || !has(detail, "复制命令") || !has(detail, "ok") || has(detail, "自动换行") {
		t.Fatalf("detail: %v", detail)
	}
	brief := show(&uiMsg{id: 9, role: "tool", done: true, tool: &toolView{name: "bash", args: `{"description":"列出当前目录","command":"ls -la"}`, result: "a.go\n", open: false}})
	if !has(brief, "列出当前目录") || !has(brief, "运行命令") {
		t.Fatalf("description summary: %v", brief)
	}
	other := show(&uiMsg{id: 8, role: "tool", tool: &toolView{name: "read_file", running: true, open: true}})
	if !has(other, "运行中…") {
		t.Fatalf("other: %v", other)
	}
}
