package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFileToolRowShowsPathAndDiff(t *testing.T) {
	title, path, stat := toolSummary(&toolView{
		name: "edit_file",
		args: `{"path":"notes.go","old_string":"a\nb\n","new_string":"a\n"}`,
	})
	if title != "编辑" || path != "notes.go" || stat != "+0 -1" {
		t.Fatalf("edit summary %q %q %q", title, path, stat)
	}
	title, path, stat = toolSummary(&toolView{
		name:    "write_file",
		running: true,
		args:    `{"path":"new.txt","content":"one\ntwo"}`,
	})
	if title != "写入" || path != "new.txt" || stat != "" {
		t.Fatalf("running write %q %q %q", title, path, stat)
	}
	title, path, stat = toolSummary(&toolView{
		name: "write_file",
		args: `{"path":"new.txt","content":"one\ntwo"}`,
	})
	if stat != "+2 -0" {
		t.Fatalf("write stat %q", stat)
	}
	cases := []struct{ name, args, title, summary string }{
		{"bash", `{"command":"go test"}`, "运行命令", "go test"},
		{"read_file", `{"path":"a.go"}`, "读取", "a.go"},
		{"grep", `{"pattern":"func main"}`, "搜索文件内容", "func main"},
		{"glob", `{"pattern":"*.go"}`, "查找文件", "*.go"},
		{"web_search", `{"query":"cimi"}`, "网页搜索", "cimi"},
		{"web_fetch", `{"url":"https://example.com"}`, "网页获取", "https://example.com"},
		{"create_goal", `{"objective":"发布"}`, "创建目标", ""},
		{"todo", `{"todos":[{"content":"搭骨架","status":"completed"},{"content":"写组件","status":"in_progress"},{"content":"补测试","status":"pending"}]}`, "更新任务清单", "1/3 已完成 · 写组件"},
		{"job_kill", `{}`, "取消后台任务", ""},
	}
	for _, tc := range cases {
		title, summary, _ := toolSummary(&toolView{name: tc.name, args: tc.args})
		if title != tc.title || summary != tc.summary {
			t.Fatalf("%s summary %q %q", tc.name, title, summary)
		}
	}
	_, summary, extra := toolSummary(&toolView{name: "todo", args: `{"todos":[{"content":"搭骨架","status":"completed"},{"content":"写组件","status":"in_progress"},{"content":"跑后台构建","status":"in_progress"},{"content":"读源码","status":"in_progress"},{"content":"补测试","status":"pending"}]}`})
	if summary != "1/5 已完成 · 写组件" || extra != "+2" {
		t.Fatalf("extra active %q %q", summary, extra)
	}
	_, summary, extra = toolSummary(&toolView{name: "todo", args: `{"todos":[{"content":"   ","status":"in_progress"},{"content":"x","status":"in_progress"}]}`})
	if summary != "0/2 已完成" || extra != "" {
		t.Fatalf("whitespace first active %q %q", summary, extra)
	}
	_, summary, extra = toolSummary(&toolView{name: "todo", args: `{"todos":[{"status":"in_progress"},{"content":"x","status":"in_progress"}]}`})
	if summary != "0/2 已完成" || extra != "" {
		t.Fatalf("blank first active %q %q", summary, extra)
	}
	_, summary, extra = toolSummary(&toolView{name: "todo", args: `{"todos":[{"content":"done","status":"completed"},{"content":42,"status":"in_progress"}]}`})
	if summary != "1/2 已完成" || extra != "" {
		t.Fatalf("non-string content %q %q", summary, extra)
	}

	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "工具行")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.page = "chat"
	a.msgs = []*uiMsg{{
		id:   1,
		role: "tool",
		tool: &toolView{name: "edit_file", args: `{"path":"notes.go","old_string":"a\nb\n","new_string":"a\n"}`},
	}}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("编辑  notes.go  +0 -1") {
		t.Fatalf("row: %v", tt.Texts())
	}
}
