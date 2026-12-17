package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDiffRows(t *testing.T) {
	create := buildDiffRows("notes/new.txt", nil, "hello\nworld")
	if kinds(create) != "path add add" || texts(create) != "notes/new.txt hello world" {
		t.Fatalf("create %#v", create)
	}
	edit := buildDiffRows("a.ts", strp("old"), "new")
	if kinds(edit) != "path del add" || texts(edit) != "a.ts old new" {
		t.Fatalf("edit %#v", edit)
	}
	if added, removed := diffTotals(nil, "hello\n"); added != 1 || removed != 0 {
		t.Fatalf("trailing %d %d", added, removed)
	}
	if added, removed := diffTotals(strp("a\nb"), ""); added != 0 || removed != 2 {
		t.Fatalf("delete %d %d", added, removed)
	}
	if added, removed := diffTotals(strp("start\nmode = 1\nend"), "start\nmode = 2\nend"); added != 1 || removed != 1 {
		t.Fatalf("sparse small %d %d", added, removed)
	}
	copy := diffCopyText(buildDiffRows("settings.ts", strp("start\nmode = 1\nend"), "start\nmode = 2\nend"))
	if copy != "settings.ts\n  start\n- mode = 1\n+ mode = 2\n  end" {
		t.Fatalf("copy %q", copy)
	}
	before := make([]string, 50)
	after := make([]string, 50)
	for i := 0; i < 50; i++ {
		before[i] = "item " + strconv.Itoa(i)
		after[i] = before[i]
	}
	after[10] = "changed 10"
	after[40] = "changed 40"
	rows := buildDiffRows("items.txt", strp(strings.Join(before, "\n")), strings.Join(after, "\n"))
	if texts(rows) != "items.txt item 7 item 8 item 9 item 10 changed 10 item 11 item 12 item 13 ⋯ item 37 item 38 item 39 item 40 changed 40 item 41 item 42 item 43" {
		t.Fatalf("distant %q", texts(rows))
	}
	if diffCopyText(buildDiffRows("a.ts", strp("old"), "new")) != "a.ts\n- old\n+ new" {
		t.Fatalf("simple copy")
	}

	oldLines := []string{"shared context"}
	newLines := []string{"shared context"}
	for i := 0; i < 128; i++ {
		oldLines = append(oldLines, "old "+strconv.Itoa(i))
		newLines = append(newLines, "new "+strconv.Itoa(i))
	}
	added, removed := diffTotals(strp(strings.Join(oldLines, "\n")), strings.Join(newLines, "\n"))
	if added != 128 || removed != 128 {
		t.Fatalf("128 replacements %d %d", added, removed)
	}
	oldLines = append(oldLines, "old 128")
	newLines = append(newLines, "new 128")
	added, removed = diffTotals(strp(strings.Join(oldLines, "\n")), strings.Join(newLines, "\n"))
	if added != 130 || removed != 130 {
		t.Fatalf("129 replacements fallback %d %d", added, removed)
	}

	sparseOld := make([]string, 10000)
	sparseNew := make([]string, 10000)
	for i := 0; i < 10000; i++ {
		sparseOld[i] = "line " + strconv.Itoa(i)
		sparseNew[i] = sparseOld[i]
	}
	sparseNew[5000] = "changed"
	rows = buildDiffRows("sparse.txt", strp(strings.Join(sparseOld, "\n")), strings.Join(sparseNew, "\n"))
	if texts(rows) != "sparse.txt line 4997 line 4998 line 4999 line 5000 changed line 5001 line 5002 line 5003" {
		t.Fatalf("sparse %#v", rows)
	}
}

func TestDiffToolCard(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "a.ts"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	show := func(msg *uiMsg) *ui.Tester {
		showToolMsg(a, msg)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		return tt
	}
	joined := func(tt *ui.Tester) string { return strings.Join(tt.Texts(), "\n") }

	edit := show(&uiMsg{id: 1, role: "tool", done: true, tool: &toolView{
		name: "edit_file", args: `{"path":"a.ts","old_string":"old","new_string":"new"}`, result: "ok", open: true,
	}})
	text := joined(edit)
	if !strings.Contains(text, "a.ts") || !strings.Contains(text, "old") || !strings.Contains(text, "new") || !strings.Contains(text, "+1 -1") || strings.Contains(text, "参数") {
		t.Fatalf("edit: %v", edit.Texts())
	}
	if !edit.HasText("复制调用") || !edit.HasText("edit_file a.ts") || edit.HasText("自动换行") {
		t.Fatalf("call bar: %v", edit.Texts())
	}

	write := show(&uiMsg{id: 2, role: "tool", done: true, tool: &toolView{
		name: "write_file", args: `{"path":"notes/new.txt","content":"hello\nworld"}`, result: "ok", open: true,
	}})
	if !write.HasText("hello") || !write.HasText("world") || !write.HasText("+2 -0") || write.HasText("old") {
		t.Fatalf("write: %v", write.Texts())
	}

	var b strings.Builder
	for i := 1; i <= 20; i++ {
		if i > 1 {
			b.WriteByte('\n')
		}
		b.WriteString("line " + strconv.Itoa(i))
	}
	long := show(&uiMsg{id: 3, role: "tool", done: true, tool: &toolView{
		name: "write_file", args: `{"path":"a.ts","content":` + jsonQuote(b.String()) + `}`, result: "ok", open: true,
	}})
	text = joined(long)
	if !strings.Contains(text, "… 其余") || strings.Contains(text, "line 10") {
		t.Fatalf("capped: %v", long.Texts())
	}
	if err := long.Click("展开其余 12 行差异"); err != nil {
		t.Fatal(err)
	}
	long.Frame()
	if !strings.Contains(joined(long), "line 10") || !long.HasText("收起") {
		t.Fatalf("expanded: %v", long.Texts())
	}
	if err := long.Click("收起差异"); err != nil {
		t.Fatal(err)
	}
	long.Frame()
	if strings.Contains(joined(long), "line 10") {
		t.Fatalf("collapsed: %v", long.Texts())
	}

	failed := show(&uiMsg{id: 4, role: "tool", done: true, tool: &toolView{
		name: "edit_file", args: `{"path":"a.ts","old_string":"x","new_string":"y"}`, result: "error: missing", failed: true, open: true,
	}})
	if !failed.HasText("error: missing") || !failed.HasText("edit_file a.ts") || failed.HasText("自动换行") {
		t.Fatalf("failed: %v", failed.Texts())
	}

	running := show(&uiMsg{id: 5, role: "tool", tool: &toolView{
		name: "write_file", args: `{"path":"a.ts","content":"x"}`, running: true, open: true,
	}})
	if running.HasText("自动换行") || running.HasText("参数") {
		t.Fatalf("running: %v", running.Texts())
	}

	open := show(&uiMsg{id: 6, role: "tool", done: true, tool: &toolView{
		name: "edit_file", args: `{"path":"a.ts","old_string":"old","new_string":"new"}`, result: "ok", open: true,
	}})
	if err := open.Click("a.ts"); err != nil {
		t.Fatal(err)
	}
	open.Frame()
	if !a.rightOpen {
		t.Fatal("path did not open")
	}
}

func strp(s string) *string { return &s }

func kinds(rows []diffRow) string {
	parts := make([]string, len(rows))
	for i, row := range rows {
		parts[i] = row.kind
	}
	return strings.Join(parts, " ")
}

func texts(rows []diffRow) string {
	parts := make([]string, len(rows))
	for i, row := range rows {
		parts[i] = row.text
	}
	return strings.Join(parts, " ")
}

func jsonQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
