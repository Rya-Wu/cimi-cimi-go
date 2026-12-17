package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBlockedGoalShowsReason(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "目标")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	a.storeGoal("导出安装包", "blocked", false, "No progress in 3 rounds", false)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("受阻的目标") || !tt.HasText("导出安装包") {
		t.Fatalf("bar: %v", tt.Texts())
	}
	r, ok := tt.Find("受阻的目标")
	if !ok {
		t.Fatal("phase label missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("No progress in 3 rounds") {
		t.Fatalf("tooltip: %v", tt.Texts())
	}
	a.storeGoal("导出安装包", "blocked", false, "", true)
	tt.Frame()
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if tt.HasText("No progress in 3 rounds") {
		t.Fatal("blocked goal without a reason still shows the old tooltip")
	}
	a.loadSession(ses.Meta.ID)
	if a.goalPhase != "blocked" || a.goalBlocked != "" || a.goal != "导出安装包" {
		t.Fatalf("reloaded phase=%q reason=%q goal=%q", a.goalPhase, a.goalBlocked, a.goal)
	}
}

func TestGoalToolsCreateAndBlock(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "目标")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	got, failed := a.applyGoalTool("get_goal", "{}")
	if failed || got != `{"goal":null}` {
		t.Fatalf("empty: %q failed=%v", got, failed)
	}
	got, failed = a.applyGoalTool("create_goal", `{"objective":"写完导出","max_goal_rounds":4}`)
	if failed || !strings.Contains(got, `"phase":"active"`) || !strings.Contains(got, `"activation":"armed"`) {
		t.Fatalf("create: %q failed=%v", got, failed)
	}
	var parsed struct {
		Goal struct {
			ID       string `json:"id"`
			Revision int    `json:"revision"`
		} `json:"goal"`
	}
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatal(err)
	}
	again, failed := a.applyGoalTool("create_goal", `{"objective":"另一个"}`)
	if !failed || !strings.Contains(again, "already exists") {
		t.Fatalf("duplicate: %q failed=%v", again, failed)
	}
	raw, _ := json.Marshal(map[string]any{
		"goal_id": parsed.Goal.ID, "revision": parsed.Goal.Revision, "action": "blocked",
	})
	missing, failed := a.applyGoalTool("update_goal", string(raw))
	if !failed || !strings.Contains(missing, "blocked_reason is required") {
		t.Fatalf("missing reason: %q", missing)
	}
	raw, _ = json.Marshal(map[string]any{
		"goal_id": parsed.Goal.ID, "revision": parsed.Goal.Revision, "action": "blocked",
		"blocked_reason": "No progress in 3 rounds",
	})
	got, failed = a.applyGoalTool("update_goal", string(raw))
	if failed || a.goalPhase != "blocked" || a.goalBlocked != "No progress in 3 rounds" {
		t.Fatalf("block: %q phase=%q reason=%q", got, a.goalPhase, a.goalBlocked)
	}
	raw, _ = json.Marshal(map[string]any{
		"goal_id": parsed.Goal.ID, "revision": a.goalRevision, "action": "resume",
	})
	got, failed = a.applyGoalTool("update_goal", string(raw))
	if failed || a.goalPhase != "active" || !a.goalArmed || a.goalBlocked != "" {
		t.Fatalf("resume blocked: %q phase=%q armed=%v reason=%q", got, a.goalPhase, a.goalArmed, a.goalBlocked)
	}
	raw, _ = json.Marshal(map[string]any{
		"goal_id": parsed.Goal.ID, "revision": a.goalRevision, "action": "pause",
	})
	if _, failed = a.applyGoalTool("update_goal", string(raw)); failed || a.goalPhase != "paused" {
		t.Fatalf("pause: phase=%q", a.goalPhase)
	}
	raw, _ = json.Marshal(map[string]any{
		"goal_id": parsed.Goal.ID, "revision": a.goalRevision, "action": "resume",
	})
	paused, failed := a.applyGoalTool("update_goal", string(raw))
	if !failed || !strings.Contains(paused, "the model cannot resume a paused goal") {
		t.Fatalf("paused resume: %q failed=%v", paused, failed)
	}
}
