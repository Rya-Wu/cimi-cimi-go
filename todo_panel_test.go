package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func TestTodoPanelMatchesHarness(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	a.msgs = []*uiMsg{{
		id: 1, role: "todo", done: true,
		todos: []agent.TodoItem{
			{Content: "搭骨架", Status: "completed"},
			{Content: "写组件", Status: "in_progress"},
			{Content: "补测试", Status: "pending"},
		},
	}}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("任务") || !tt.HasText("1 已完成 · 1 进行中 · 1 待处理") {
		t.Fatalf("header: %v", tt.Texts())
	}
	if tt.HasText("搭骨架") {
		t.Fatal("list starts expanded")
	}
	if err := tt.Click("任务"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"搭骨架", "写组件", "补测试", "已完成", "进行中", "待处理"} {
		if !tt.HasText(want) {
			t.Fatalf("expanded missing %q: %v", want, tt.Texts())
		}
	}
}
