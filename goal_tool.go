package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func newGoalID() string {
	return fmt.Sprintf("goal-%d", time.Now().UnixNano())
}

type goalToolValue struct {
	Goal       *goalToolBody `json:"goal"`
	Activation string        `json:"activation,omitempty"`
}

type goalToolBody struct {
	ID            string            `json:"id"`
	Revision      int               `json:"revision"`
	Objective     string            `json:"objective"`
	Phase         string            `json:"phase"`
	RoundsStarted int               `json:"roundsStarted"`
	MaxGoalRounds int               `json:"maxGoalRounds"`
	BlockedReason *goalBlockedValue `json:"blockedReason,omitempty"`
}

type goalBlockedValue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (a *app) goalValue() string {
	if a.goal == "" && a.goalPhase == "" {
		return `{"goal":null}`
	}
	body := goalToolBody{
		ID: a.goalID, Revision: a.goalRevision, Objective: a.goal,
		Phase: a.goalPhase, RoundsStarted: a.goalRounds, MaxGoalRounds: a.effectiveGoalMax(),
	}
	if a.goalPhase == "blocked" && a.goalBlocked != "" {
		code := a.goalBlockCode
		if code == "" {
			code = "model-reported"
		}
		body.BlockedReason = &goalBlockedValue{Code: code, Message: a.goalBlocked}
	}
	activation := "disarmed"
	if a.goalArmed {
		activation = "armed"
	}
	raw, err := json.Marshal(goalToolValue{Goal: &body, Activation: activation})
	if err != nil {
		return `{"goal":null}`
	}
	return string(raw)
}

// applyGoalTool runs get_goal, create_goal, or update_goal on the session goal.
func (a *app) applyGoalTool(name, args string) (string, bool) {
	switch name {
	case "get_goal":
		return a.goalValue(), false
	case "create_goal":
		return a.createGoalTool(args)
	case "update_goal":
		return a.updateGoalTool(args)
	default:
		return "error: unknown goal tool " + name, true
	}
}

func (a *app) createGoalTool(args string) (string, bool) {
	var body struct {
		Objective     string `json:"objective"`
		MaxGoalRounds int    `json:"max_goal_rounds"`
	}
	if err := json.Unmarshal([]byte(args), &body); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	objective := strings.TrimSpace(body.Objective)
	if objective == "" {
		return "error: objective is required", true
	}
	if a.goal != "" && a.goalPhase != "" && a.goalPhase != "complete" {
		return fmt.Sprintf("error: goal %q already exists with phase %q", a.goalID, a.goalPhase), true
	}
	a.storeGoal(objective, "active", true, "", false)
	if body.MaxGoalRounds > 0 {
		a.goalMax = body.MaxGoalRounds
	} else {
		a.goalMax = defaultMaxGoalRounds
	}
	a.commitGoal()
	if !a.busy {
		a.driveGoalRound()
	}
	return a.goalValue(), false
}

func (a *app) updateGoalTool(args string) (string, bool) {
	var body struct {
		GoalID        string `json:"goal_id"`
		Revision      int    `json:"revision"`
		Action        string `json:"action"`
		Objective     string `json:"objective"`
		MaxGoalRounds int    `json:"max_goal_rounds"`
		BlockedReason string `json:"blocked_reason"`
	}
	if err := json.Unmarshal([]byte(args), &body); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	if strings.TrimSpace(body.GoalID) == "" || body.Revision < 1 {
		return "error: goal_id must be non-empty and revision must be a positive safe integer", true
	}
	if a.goalID == "" || body.GoalID != a.goalID || body.Revision != a.goalRevision {
		return "error: goal revision mismatch", true
	}
	reason := strings.TrimSpace(body.BlockedReason)
	switch body.Action {
	case "edit":
		if reason != "" {
			return "error: blocked_reason is valid only with action blocked", true
		}
		if strings.TrimSpace(body.Objective) == "" && body.MaxGoalRounds <= 0 {
			return "error: goal edit requires objective and/or maxGoalRounds", true
		}
		next := a.goal
		if strings.TrimSpace(body.Objective) != "" {
			next = strings.TrimSpace(body.Objective)
		}
		a.storeGoal(next, a.goalPhase, a.goalArmed, "", true)
		if body.MaxGoalRounds > 0 {
			a.goalMax = body.MaxGoalRounds
			a.commitGoal()
		}
	case "pause":
		if a.goalPhase != "active" {
			return "error: pause requires an active goal", true
		}
		a.storeGoal(a.goal, "paused", false, "", true)
	case "resume":
		if a.goalPhase == "paused" {
			return "error: the model cannot resume a paused goal; the user must resume it", true
		}
		if a.goalPhase != "blocked" && !(a.goalPhase == "active" && !a.goalArmed) {
			return "error: resume requires a blocked or disarmed goal", true
		}
		a.storeGoal(a.goal, "active", true, "", true)
		if !a.busy {
			a.driveGoalRound()
		}
	case "complete":
		if reason != "" {
			return "error: blocked_reason is valid only with action blocked", true
		}
		a.storeGoal(a.goal, "complete", false, "", true)
	case "blocked":
		if reason == "" {
			return "error: blocked_reason is required with action blocked", true
		}
		if a.goalRoundActive && a.goalRounds < blockedAfterConsecutiveRounds {
			return fmt.Sprintf("error: blocked requires at least %d consecutive goal rounds; current round is %d",
				blockedAfterConsecutiveRounds, a.goalRounds), true
		}
		a.goalBlockCode = "model-reported"
		a.storeGoal(a.goal, "blocked", false, reason, true)
	default:
		return "error: unknown goal action " + body.Action, true
	}
	return a.goalValue(), false
}
