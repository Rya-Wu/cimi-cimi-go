package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGoalBarMatchesHarness(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "目标")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	a.applyGoalCommand("写完导出")
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	for _, want := range []string{"进行中的目标", "写完导出", "暂停目标", "编辑目标", "清除目标"} {
		if !tt.HasText(want) {
			t.Fatalf("active bar missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("暂停目标"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.goalPhase != "paused" || !tt.HasText("已暂停的目标") || !tt.HasText("恢复目标") {
		t.Fatalf("paused: phase=%q texts=%v", a.goalPhase, tt.Texts())
	}
	if err := tt.Click("恢复目标"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.goalPhase != "active" || !a.goalArmed || !tt.HasText("进行中的目标") {
		t.Fatalf("resumed: phase=%q armed=%v", a.goalPhase, a.goalArmed)
	}
	if err := tt.Click("编辑目标"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.goalDraft = "改成发布"
	if err := tt.Click("保存目标"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.goal != "改成发布" || !tt.HasText("改成发布") {
		t.Fatalf("edited: %q", a.goal)
	}
	a.composeMode = "goal"
	a.input = "pause"
	a.send()
	if a.goalPhase != "paused" {
		t.Fatalf("pause command: %q", a.goalPhase)
	}
	a.composeMode = "goal"
	a.input = "clear"
	a.send()
	tt.Frame()
	if a.goal != "" || tt.HasText("进行中的目标") {
		t.Fatalf("cleared: %q texts=%v", a.goal, tt.Texts())
	}

	a.applyGoalCommand("再来一次")
	a.loadSession(ses.Meta.ID)
	if a.goal != "再来一次" || a.goalPhase != "active" {
		t.Fatalf("reloaded: %q %q", a.goal, a.goalPhase)
	}
}

func TestGoalMenuPutsGoalTokenInComposer(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "目标菜单")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("添加文件或调用指令"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("目标"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.input != goalToken || a.composeMode != "goal" {
		t.Fatalf("input=%q mode=%q", a.input, a.composeMode)
	}
	if a.attachMenu {
		t.Fatal("goal token reopened the command menu")
	}
	if !tt.HasText("输入目标，智能体将持续执行") {
		t.Fatalf("hint missing: %v", tt.Texts())
	}
	a.send()
	if a.goal != "" || a.errText != "请输入目标内容" {
		t.Fatalf("blank goal: goal=%q err=%q", a.goal, a.errText)
	}
	a.input = goalToken + "发布 0.3"
	tt.Frame()
	if tt.HasText("输入目标，智能体将持续执行") {
		t.Fatal("hint stays after typing the goal")
	}
	a.send()
	if a.goal != "发布 0.3" || a.goalPhase != "active" || a.input != "" || a.composeMode != "" {
		t.Fatalf("goal=%q phase=%q input=%q mode=%q", a.goal, a.goalPhase, a.input, a.composeMode)
	}
	a.input = "/goal 再写测试"
	a.send()
	if a.goal != "再写测试" {
		t.Fatalf("typed /goal: %q", a.goal)
	}
}
