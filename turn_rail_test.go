package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLoadedRailMarksKeepQuestionAndAnswer(t *testing.T) {
	rows := []chatRow{
		{msg: &uiMsg{role: "user", text: "登录超时出在哪\n多看一眼"}},
		{msg: &uiMsg{role: "assistant", text: "出在读会话。"}},
		{msg: &uiMsg{role: "assistant", text: "下一句覆盖上一句。"}},
		{msg: &uiMsg{role: "user", text: "把超时改成可配置"}},
		{msg: &uiMsg{role: "assistant", text: "已收进配置。"}},
	}
	marks := loadedRailMarks(rows)
	if len(marks) != 2 || marks[0].row != 0 || marks[0].prompt != "登录超时出在哪" || marks[0].response != "下一句覆盖上一句。" {
		t.Fatalf("first %+v", marks)
	}
	if marks[1].row != 3 || marks[1].prompt != "把超时改成可配置" || marks[1].response != "已收进配置。" {
		t.Fatalf("second %+v", marks[1])
	}
}

func TestActiveRailFollowsTheTopOfTheViewport(t *testing.T) {
	marks := []railMark{
		{unloaded: true},
		{row: 0, prompt: "第一"},
		{row: 4, prompt: "第二"},
		{row: 9, prompt: "第三"},
	}
	if got := activeRail(marks, 5, 8); got != 2 {
		t.Fatalf("top inside the second loaded turn: %d", got)
	}
	if got := activeRail(marks, 0, 3); got != 1 {
		t.Fatalf("first loaded turn owns the top: %d", got)
	}
	if got := activeRail(marks, 0, -1); got != 3 {
		t.Fatalf("unlaid list keeps the newest turn: %d", got)
	}
}

func TestTurnRailHidesUntilTwoQuestions(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	a.msgs = []*uiMsg{{id: 1, role: "user", text: "只有一个问题", done: true}}
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if _, ok := tt.Find("回合 1"); ok {
		t.Fatal("a single question drew a rail")
	}
	a.msgs = append(a.msgs,
		&uiMsg{id: 2, role: "assistant", text: "好。", done: true},
		&uiMsg{id: 3, role: "user", text: "再问一句", done: true},
	)
	tt = ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if _, ok := tt.Find("回合 1"); !ok {
		t.Fatalf("first mark missing: %v", tt.Texts())
	}
	second, ok := tt.Find("回合 2")
	if !ok {
		t.Fatalf("second mark missing: %v", tt.Texts())
	}
	tt.Move(second.X+second.W-4, second.Y+second.H/2)
	tt.Frame()
	if a.railHot != 1 {
		t.Fatalf("hover mark %d", a.railHot)
	}
}
