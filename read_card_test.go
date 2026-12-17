package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func numberedRead(from, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%6d\tline %d\n", from+i, from+i)
	}
	return b.String()
}

func TestReadToolCard(t *testing.T) {
	lines, total, ok := parseReadCard(numberedRead(41, 3))
	if !ok || total != 43 || len(lines) != 3 || lines[0].number != 41 || lines[0].text != "line 41" {
		t.Fatalf("window parse %v %d %#v", ok, total, lines)
	}
	if readCopyText(lines) != "line 41\nline 42\nline 43" {
		t.Fatalf("copy %q", readCopyText(lines))
	}
	empty, total, ok := parseReadCard("(文件共 0 行，第 0 行之后没有内容)")
	if !ok || total != 0 || len(empty) != 0 {
		t.Fatalf("empty %v %d %#v", ok, total, empty)
	}
	if _, _, ok = parseReadCard("error: no such file"); ok {
		t.Fatal("error parsed")
	}

	a := newTestApp(t)
	a.page = "chat"
	src := filepath.Join(a.cfg.WorkDir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.ts"), []byte("export const a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	show := func(msg *uiMsg) *ui.Tester {
		showToolMsg(a, msg)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		return tt
	}
	joined := func(tt *ui.Tester) string { return strings.Join(tt.Texts(), "\n") }

	window := show(&uiMsg{id: 1, role: "tool", done: true, tool: &toolView{
		name: "read_file", args: `{"path":"src/a.ts","offset_line":41}`, result: numberedRead(41, 3), open: true,
	}})
	text := joined(window)
	if !strings.Contains(text, "src/a.ts") || !strings.Contains(text, "ts") || !strings.Contains(text, "显示 3 / 43 行") || !strings.Contains(text, "41") || !strings.Contains(text, "line 41") || !strings.Contains(text, "read_file src/a.ts") || !strings.Contains(text, "offset 41") || !window.HasText("复制调用") || strings.Contains(text, "自动换行") || strings.Contains(text, "参数") {
		t.Fatalf("window: %v", window.Texts())
	}

	whole := show(&uiMsg{id: 2, role: "tool", done: true, tool: &toolView{
		name: "read_file", args: `{"path":"src/a.ts"}`, result: numberedRead(1, 3), open: true,
	}})
	if strings.Contains(joined(whole), "显示") {
		t.Fatalf("whole file: %v", whole.Texts())
	}

	emptyUI := show(&uiMsg{id: 3, role: "tool", done: true, tool: &toolView{
		name: "read_file", args: `{"path":"src/a.ts"}`, result: "(文件共 0 行，第 0 行之后没有内容)", open: true,
	}})
	if strings.Contains(joined(emptyUI), "显示") || strings.Contains(joined(emptyUI), "自动换行") {
		t.Fatalf("empty ui: %v", emptyUI.Texts())
	}

	long := show(&uiMsg{id: 4, role: "tool", done: true, tool: &toolView{
		name: "read_file", args: `{"path":"src/a.ts"}`, result: numberedRead(1, 12), open: true,
	}})
	text = joined(long)
	if !strings.Contains(text, "… 其余 4 行") || !strings.Contains(text, "line 1") || strings.Contains(text, "line 5") || !strings.Contains(text, "line 12") {
		t.Fatalf("capped: %v", long.Texts())
	}
	if err := long.Click("展开其余 4 行"); err != nil {
		t.Fatal(err)
	}
	long.Frame()
	text = joined(long)
	if !strings.Contains(text, "line 5") || !strings.Contains(text, "收起") || strings.Contains(text, "其余 4 行") {
		t.Fatalf("expanded: %v", long.Texts())
	}
	if err := long.Click("收起内容"); err != nil {
		t.Fatal(err)
	}
	long.Frame()
	if strings.Contains(joined(long), "line 5") {
		t.Fatalf("collapsed: %v", long.Texts())
	}

	failed := show(&uiMsg{id: 5, role: "tool", done: true, tool: &toolView{
		name: "read_file", args: `{"path":"missing.ts"}`, result: "error: no such file", failed: true, open: true,
	}})
	if !failed.HasText("error: no such file") || !failed.HasText("read_file missing.ts") || failed.HasText("显示") {
		t.Fatalf("failed: %v", failed.Texts())
	}

	running := show(&uiMsg{id: 6, role: "tool", tool: &toolView{
		name: "read_file", args: `{"path":"src/a.ts"}`, running: true, open: true,
	}})
	if running.HasText("显示") || running.HasText("自动换行") || running.HasText("参数") {
		t.Fatalf("running: %v", running.Texts())
	}

	open := show(&uiMsg{id: 7, role: "tool", done: true, tool: &toolView{
		name: "read_file", args: `{"path":"src/a.ts"}`, result: numberedRead(1, 1), open: true,
	}})
	if err := open.Click("src/a.ts"); err != nil {
		t.Fatal(err)
	}
	open.Frame()
	if !a.rightOpen {
		t.Fatal("path did not open the right sidebar")
	}
}
