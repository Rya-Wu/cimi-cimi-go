package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBashOutputCard(t *testing.T) {
	hidden, head, tail, capped := bashHeadTail(20, 16, false)
	if hidden != 4 || head != 8 || tail != 8 || !capped {
		t.Fatalf("cap %d %d %d %v", hidden, head, tail, capped)
	}
	if _, _, _, capped = bashHeadTail(20, 16, true); capped {
		t.Fatal("expanded stays uncapped")
	}
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = "line-" + strings.Repeat("0", 1) + string(rune('A'+i))
	}
	body := strings.Join(lines, "\n") + "\n"
	a := newTestApp(t)
	a.page = "chat"
	msg := &uiMsg{id: 8, role: "tool", done: true, tool: &toolView{
		name: "bash", args: `{"command":"seq 20"}`, result: body, open: true,
	}}
	showToolMsg(a, msg)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, "运行命令") || !strings.Contains(texts, "seq 20") || !strings.Contains(texts, "line-0A") || !strings.Contains(texts, "line-0I") || strings.Contains(texts, "其余") {
		t.Fatalf("scroll output: %v", tt.Texts())
	}

	short := &uiMsg{id: 9, role: "tool", done: true, tool: &toolView{
		name: "bash", args: `{"command":"true"}`, result: "ok\n[exit] rc=0", open: true,
	}}
	showToolMsg(a, short)
	tt = ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "运行命令") || !strings.Contains(joined, "复制命令") || strings.Contains(joined, "退出码") || strings.Contains(joined, "无输出") {
		t.Fatalf("short: %v", tt.Texts())
	}

	empty := &uiMsg{id: 10, role: "tool", done: true, tool: &toolView{
		name: "bash", args: `{"command":"true"}`, result: "(no output)", open: true,
	}}
	showToolMsg(a, empty)
	tt.Frame()
	joined = strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "无输出") || !strings.Contains(joined, "运行命令") || !strings.Contains(joined, "复制命令") {
		t.Fatalf("empty: %v", tt.Texts())
	}

	running := &uiMsg{id: 11, role: "tool", tool: &toolView{
		name: "bash", args: `{"command":"tail"}`, result: "live\n", running: true, open: true,
	}}
	showToolMsg(a, running)
	tt.Frame()
	joined = strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "运行中") || !strings.Contains(joined, "live") || strings.Contains(joined, "已完成") || strings.Contains(joined, "无输出") {
		t.Fatalf("running output: %v", tt.Texts())
	}
}
