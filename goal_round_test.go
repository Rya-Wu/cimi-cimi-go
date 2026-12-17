package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestGoalRoundDriverHitsRoundLimit(t *testing.T) {
	a := newTestApp(t)
	srv := mockDeepSeek(t, "继续推进。")
	a.cfg.BaseURL = srv.URL
	a.cfg.APIKey = "sk-test"
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "目标轮次")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	got, failed := a.applyGoalTool("create_goal", `{"objective":"完成导出","max_goal_rounds":2}`)
	if failed || !strings.Contains(got, `"maxGoalRounds":2`) {
		t.Fatalf("create: %q failed=%v", got, failed)
	}
	waitFor(t, func() bool { return a.goalPhase == "blocked" && !a.busy }, "goal rounds never hit the limit")
	if a.goalRounds != 2 {
		t.Fatalf("roundsStarted=%d", a.goalRounds)
	}
	if a.goalBlockCode != "round-limit" || !strings.Contains(a.goalBlocked, "2 rounds") {
		t.Fatalf("block: code=%q msg=%q", a.goalBlockCode, a.goalBlocked)
	}
	found := false
	for _, m := range a.msgs {
		if m.role == "user" && strings.Contains(m.text, "<goal_round>") && strings.Contains(m.text, "Round: 1/2") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing goal-round prompt in %d messages", len(a.msgs))
	}
}

func TestGoalRoundDriverSkipsWhenPausedOrUnkeyed(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "目标")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.applyGoalCommand("写完导出")
	if a.busy || len(a.msgs) != 0 {
		t.Fatalf("unkeyed create started a round: busy=%v msgs=%d", a.busy, len(a.msgs))
	}
	a.cfg.APIKey = "sk-test"
	a.setGoal(a.goal, "paused", false)
	a.driveGoalRound()
	if a.busy || a.goalPhase != "paused" {
		t.Fatalf("paused goal still drove: busy=%v phase=%q", a.busy, a.goalPhase)
	}
}

func TestGoalBlockThresholdDuringRound(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "目标")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	got, failed := a.applyGoalTool("create_goal", `{"objective":"完成导出","max_goal_rounds":8}`)
	if failed {
		t.Fatal(got)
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
	a.goalRoundActive = true
	a.goalRounds = 2
	raw := `{"goal_id":"` + parsed.Goal.ID + `","revision":` + strconv.Itoa(a.goalRevision) + `,"action":"blocked","blocked_reason":"still stuck"}`
	out, failed := a.applyGoalTool("update_goal", raw)
	if !failed || !strings.Contains(out, "at least 3 consecutive goal rounds") {
		t.Fatalf("early block: %q failed=%v", out, failed)
	}
	a.goalRounds = 3
	out, failed = a.applyGoalTool("update_goal", raw)
	if failed || a.goalPhase != "blocked" {
		t.Fatalf("threshold block: %q failed=%v phase=%q", out, failed, a.goalPhase)
	}
}
