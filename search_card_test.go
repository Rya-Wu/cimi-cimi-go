package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSearchToolCard(t *testing.T) {
	files, total, ok := parseGrepCard("a.ts:12: const a = 1\na.ts:40: return a\nb.ts:7: const b = 2\n")
	if !ok || total != 3 || len(files) != 2 || files[0].path != "a.ts" || files[0].matches[0].lineNumber != 12 {
		t.Fatalf("grep parse %v %d %#v", ok, total, files)
	}
	if grepCopyText(files) != "a.ts\n12: const a = 1\n40: return a\n\nb.ts\n7: const b = 2" {
		t.Fatalf("copy %q", grepCopyText(files))
	}
	paths, total, truncated, ok := parseGlobCard("src/a.ts\nsrc/b.ts\n…[共 50 个匹配，仅显示前 500 个]")
	if !ok || !truncated || total != 50 || len(paths) != 2 {
		t.Fatalf("glob %v %v %d %v", ok, truncated, total, paths)
	}
	empty, total, ok := parseGrepCard("(no matches)")
	if !ok || total != 0 || len(empty) != 0 {
		t.Fatalf("empty grep %v %d %#v", ok, total, empty)
	}

	aRows := make([]searchMatch, 10)
	bRows := make([]searchMatch, 10)
	for i := 0; i < 10; i++ {
		aRows[i] = searchMatch{lineNumber: i + 1, line: fmt.Sprintf("hit %d", i+1)}
		bRows[i] = searchMatch{lineNumber: i + 11, line: fmt.Sprintf("hit %d", i+11)}
	}
	rows := grepRows([]searchFile{{path: "a.ts", matches: aRows}, {path: "b.ts", matches: bRows}}, nil)
	head, tail, header, hidden := searchHeadTail(rows, 8, false)
	if hidden != 14 || header == nil || header.path != "b.ts" || len(head)+1+len(tail) != 8 {
		t.Fatalf("tail header hidden=%d header=%v head=%d tail=%d", hidden, header, len(head), len(tail))
	}

	a := newTestApp(t)
	a.page = "chat"
	show := func(msg *uiMsg) *ui.Tester {
		showToolMsg(a, msg)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		return tt
	}
	joined := func(tt *ui.Tester) string { return strings.Join(tt.Texts(), "\n") }

	grep := show(&uiMsg{id: 1, role: "tool", done: true, tool: &toolView{
		name: "grep", args: `{"pattern":"const"}`, result: "a.ts:12: const a = 1\na.ts:40: return a\nb.ts:7: const b = 2\n", open: true,
	}})
	text := joined(grep)
	if !strings.Contains(text, "3 处匹配 · 2 个文件") || !strings.Contains(text, "12: const a = 1") || !strings.Contains(text, "7: const b = 2") || strings.Contains(text, "参数") {
		t.Fatalf("grep: %v", grep.Texts())
	}
	if err := grep.Click("折叠文件 a.ts"); err != nil {
		t.Fatal(err)
	}
	grep.Frame()
	text = joined(grep)
	if strings.Contains(text, "12: const a = 1") || !strings.Contains(text, "7: const b = 2") {
		t.Fatalf("collapsed file: %v", grep.Texts())
	}
	if grep.HasText("自动换行") || grep.HasText("复制调用") {
		t.Fatalf("grep list has no code-block copy: %v", grep.Texts())
	}

	glob := show(&uiMsg{id: 2, role: "tool", done: true, tool: &toolView{
		name: "glob", args: `{"pattern":"**/*.ts"}`, result: "src/a.ts\nsrc/b.ts\n", open: true,
	}})
	if !strings.Contains(joined(glob), "2 个路径") || !glob.HasText("src/a.ts") || strings.Contains(joined(glob), "处匹配") {
		t.Fatalf("glob: %v", glob.Texts())
	}

	capped := show(&uiMsg{id: 3, role: "tool", done: true, tool: &toolView{
		name: "glob", args: `{"pattern":"**/*"}`, result: "src/a.ts\nsrc/b.ts\n…[共 50 个匹配，仅显示前 500 个]", open: true,
	}})
	if !capped.HasText("显示 2 / 共 50 个路径") {
		t.Fatalf("truncated: %v", capped.Texts())
	}

	none := show(&uiMsg{id: 4, role: "tool", done: true, tool: &toolView{
		name: "grep", args: `{"pattern":"zzz"}`, result: "(no matches)", open: true,
	}})
	if !none.HasText("无结果") || !none.HasText("0 处匹配 · 0 个文件") || none.HasText("复制调用") {
		t.Fatalf("empty: %v", none.Texts())
	}

	var b strings.Builder
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&b, "p%d\n", i)
	}
	long := show(&uiMsg{id: 5, role: "tool", done: true, tool: &toolView{
		name: "glob", args: `{"pattern":"*"}`, result: b.String(), open: true,
	}})
	text = joined(long)
	if !strings.Contains(text, "… 其余 4 行") || !strings.Contains(text, "p1") || strings.Contains(text, "p5") || !strings.Contains(text, "p12") {
		t.Fatalf("capped glob: %v", long.Texts())
	}
	if err := long.Click("展开其余 4 行结果"); err != nil {
		t.Fatal(err)
	}
	long.Frame()
	if !strings.Contains(joined(long), "p5") || !long.HasText("收起") {
		t.Fatalf("expanded: %v", long.Texts())
	}
	if err := long.Click("收起结果"); err != nil {
		t.Fatal(err)
	}
	long.Frame()
	if strings.Contains(joined(long), "p5") {
		t.Fatalf("collapsed: %v", long.Texts())
	}

	failed := show(&uiMsg{id: 6, role: "tool", done: true, tool: &toolView{
		name: "grep", args: `{"pattern":"["}`, result: "error: 无效正则", failed: true, open: true,
	}})
	if !failed.HasText("error: 无效正则") || failed.HasText("处匹配") {
		t.Fatalf("failed: %v", failed.Texts())
	}

	running := show(&uiMsg{id: 7, role: "tool", tool: &toolView{
		name: "glob", args: `{"pattern":"*"}`, running: true, open: true,
	}})
	if running.HasText("个路径") || running.HasText("参数") {
		t.Fatalf("running: %v", running.Texts())
	}
}
