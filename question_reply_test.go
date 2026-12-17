package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestQuestionReplyBubble(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	a.msgs = []*uiMsg{{
		id: 1, role: "tool", done: true,
		tool: &toolView{
			id:     "call-1",
			name:   "ask_user_question",
			args:   `{"questions":[{"id":"q1","header":"范围","question":"选哪个？","options":[{"label":"左边 (Recommended)"}]},{"id":"q2","question":"还要补充吗？"}]}`,
			result: `{"answers":[{"id":"q1","selected":["左边 (Recommended)"]},{"id":"q2","selected":[]}]}`,
		},
	}}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("回答先前等待中的问题") || !tt.HasText("左边 (Recommended)") || !tt.HasText("展开问题详情") {
		t.Fatalf("collapsed: %v", tt.Texts())
	}
	if tt.HasText("回答：") {
		t.Fatal("details are open before the toggle")
	}
	if err := tt.Click("展开问题详情"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"收起问题详情", "范围", "选哪个？", "回答：左边 (Recommended)", "还要补充吗？", "已跳过"} {
		if !tt.HasText(want) {
			t.Fatalf("open missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("复制回答") || tt.HasText("复制成功") {
		t.Fatalf("copy answer control must be removed: %v", tt.Texts())
	}
}
