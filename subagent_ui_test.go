package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSubagentCatalogMatchesHarness(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "父会话")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "subagent", desc: "查阅接口", text: "找到了三个入口", done: true},
		{id: 2, role: "subagent", desc: "整理笔记", done: false},
		{id: 3, role: "user", text: "请分头看一下", done: true},
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("2 个子智能体") || !tt.HasText("1 个子智能体，正在运行") {
		t.Fatalf("header count: %v", tt.Texts())
	}
	if tt.HasText("子代理") || tt.HasText("找到了三个入口") {
		t.Fatalf("timeline repeated the subagent: %v", tt.Texts())
	}
	tt.Click("2 个子智能体")
	tt.Frame()
	for _, want := range []string{"子智能体会话", "查阅接口", "一次性 · 已完成", "整理笔记", "一次性 · 正在运行", "在侧边栏打开 查阅接口"} {
		if !tt.HasText(want) {
			t.Fatalf("catalog missing %q: %v", want, tt.Texts())
		}
	}
	tt.Click("查阅接口")
	tt.Frame()
	if !tt.HasText("一次性子智能体记录") || !tt.HasText("找到了三个入口") || !tt.HasText("一次性任务不支持后续消息，可在这里查看完整执行记录。") {
		t.Fatalf("record: %v", tt.Texts())
	}
	tt.Click("返回")
	tt.Frame()
	tt.Click("在侧边栏打开 查阅接口")
	tt.Frame()
	if !a.rightOpen || len(a.rightTabs) != 1 || a.rightTabs[0].kind != "record" || a.rightTabs[0].title != "查阅接口" {
		t.Fatalf("aside: open=%v tabs=%+v", a.rightOpen, a.rightTabs)
	}
	if !tt.HasText("一次性子智能体记录") || !tt.HasText("找到了三个入口") {
		t.Fatalf("aside body: %v", tt.Texts())
	}
}
