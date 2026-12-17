package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestQuestionCardAnswerSkipAndCancel(t *testing.T) {
	a := newTestApp(t)
	q, err := parseQuestion(`{"questions":[{"id":"q1","header":"范围","question":"选哪个？","options":[{"label":"左边 (Recommended)","description":"只改工具"},{"label":"全部"}]},{"id":"q2","question":"还要补充吗？"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	q.ch = make(chan questionResult, 1)
	a.asking = q
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("范围") || !tt.HasText("选哪个？") || !tt.HasText("左边") || !tt.HasText("推荐") || !tt.HasText("A") || !tt.HasText("B") || !tt.HasText("自定义其他答案") || !tt.HasText("收起问题卡片") {
		t.Fatalf("card: %v", tt.Texts())
	}
	if !tt.HasText("问题 2") {
		t.Fatalf("multi-question categories: %v", tt.Texts())
	}
	if err := tt.Click("收起问题卡片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("自定义其他答案") || !tt.HasText("展开问题卡片") || !tt.HasText("选哪个？") {
		t.Fatalf("minimized: %v", tt.Texts())
	}
	if err := tt.Click("展开问题卡片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("下一题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("还要补充吗？") || !tt.HasText("提交") {
		t.Fatalf("second question: %v", tt.Texts())
	}
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("请选择一个选项或填写自定义答案。") {
		t.Fatalf("missing error: %v", tt.Texts())
	}
	if err := tt.Click("跳过"); err != nil {
		t.Fatal(err)
	}
	res := <-q.ch
	if res.failed || !strings.Contains(res.text, `"id":"q1"`) || !strings.Contains(res.text, "左边 (Recommended)") || !strings.Contains(res.text, `"id":"q2"`) {
		t.Fatalf("answer %q failed=%v", res.text, res.failed)
	}

	q2, err := parseQuestion(`{"questions":[{"id":"only","question":"继续？","options":[{"label":"是"}]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	q2.ch = make(chan questionResult, 1)
	a.asking = q2
	tt = ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("放弃整组问题"); err != nil {
		t.Fatal(err)
	}
	cancelled := <-q2.ch
	if !cancelled.failed || cancelled.text != "the user cancelled ask_user_question" {
		t.Fatalf("cancel %+v", cancelled)
	}

	multi, err := parseQuestion(`{"questions":[{"id":"m","question":"选多项","detail":"可多选","multi_select":true,"options":[{"label":"甲"},{"label":"乙"}]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	multi.ch = make(chan questionResult, 1)
	a.asking = multi
	tt = ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("可多选") || !tt.HasText("甲") || multi.picked["甲"] {
		t.Fatalf("multi: %v", tt.Texts())
	}
	if err := tt.Click("甲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !multi.picked["甲"] {
		t.Fatalf("checked: %v", tt.Texts())
	}
}
