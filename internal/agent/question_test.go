package agent

import (
	"context"
	"strings"
	"testing"

	"mygo-harness/internal/llm"
)

func TestSteerKeepsTheTurnOpen(t *testing.T) {
	a := &Agent{History: []llm.Message{{Role: "user", Content: "hi"}}}
	if a.drainSteer() {
		t.Fatal("empty inbox drained")
	}
	a.Steer("  改一下  ")
	if !a.HasPendingSteer() || !a.drainSteer() {
		t.Fatal("steer was not pending")
	}
	last := a.History[len(a.History)-1]
	if last.Role != "user" || last.Content != "改一下" {
		t.Fatalf("history %+v", a.History)
	}
	if a.HasPendingSteer() {
		t.Fatal("inbox not cleared")
	}
}

func TestExitPlanModeReviewsThePlan(t *testing.T) {
	a := &Agent{PlanMode: true}
	_, failed := a.exitPlanMode(`{"plan":"no heading"}`, Callbacks{
		OnPlanReview: func(string) (bool, string) { t.Fatal("reviewed a bad plan"); return false, "" },
	})
	if !failed {
		t.Fatal("bad plan should fail")
	}
	off := &Agent{}
	if _, failed = off.exitPlanMode(`{"plan":"# T\n\nbody"}`, Callbacks{}); !failed {
		t.Fatal("exit outside plan mode should fail")
	}
	got, failed := a.exitPlanMode(`{"plan":"# 登录计划\n\n先补测试"}`, Callbacks{
		OnPlanReview: func(plan string) (bool, string) {
			if !strings.Contains(plan, "登录计划") {
				t.Fatalf("plan %s", plan)
			}
			return true, ""
		},
	})
	if failed || !strings.Contains(got, "Plan approved") || a.PlanMode {
		t.Fatalf("approved %q failed=%v mode=%v", got, failed, a.PlanMode)
	}
	a.PlanMode = true
	got, failed = a.exitPlanMode(`{"plan":"先写一段\n# 标题"}`, Callbacks{
		OnPlanReview: func(string) (bool, string) { t.Fatal("heading was not at the start"); return false, "" },
	})
	if !failed {
		t.Fatal("heading after prose should fail")
	}
	got, failed = a.exitPlanMode(`{"plan":"# 再改\n\nbody"}`, Callbacks{
		OnPlanReview: func(string) (bool, string) { return false, "补上失败场景" },
	})
	if !failed || !strings.Contains(got, "补上失败场景") || !a.PlanMode {
		t.Fatalf("revise %q failed=%v mode=%v", got, failed, a.PlanMode)
	}
	names := map[string]bool{}
	for _, sp := range a.toolSpecs() {
		names[sp.Function.Name] = true
	}
	if !names["exit_plan_mode"] {
		t.Fatal("exit_plan_mode missing from specs")
	}
}

func TestAskUserQuestionReturnsAnswer(t *testing.T) {
	a := &Agent{}
	var tc llm.ToolCall
	tc.Function.Name = "ask_user_question"
	tc.Function.Arguments = `{"questions":[{"id":"q","question":"去哪？"}]}`
	got, failed := a.execTool(context.Background(), tc, Callbacks{
		OnQuestion: func(args string) (string, bool) {
			if !strings.Contains(args, "去哪？") {
				t.Fatalf("args %s", args)
			}
			return `{"answers":[{"id":"q","selected":["左"]}]}`, false
		},
	})
	if failed || !strings.Contains(got, `"selected":["左"]`) {
		t.Fatalf("result %q failed=%v", got, failed)
	}
	tc.Function.Arguments = `{}`
	_, failed = a.execTool(context.Background(), tc, Callbacks{})
	if !failed {
		t.Fatal("missing handler should fail")
	}
	names := map[string]bool{}
	for _, sp := range a.toolSpecs() {
		names[sp.Function.Name] = true
	}
	if !names["ask_user_question"] {
		t.Fatal("ask_user_question missing from tool specs")
	}
}
