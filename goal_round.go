package main

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	defaultMaxGoalRounds          = 256
	blockedAfterConsecutiveRounds = 3
)

func (a *app) effectiveGoalMax() int {
	if a.goalMax > 0 {
		return a.goalMax
	}
	return defaultMaxGoalRounds
}

func renderGoalRoundPrompt(objective string, round, max int) string {
	return "<goal_round>\n" +
		"Objective: " + strconv.Quote(objective) + "\n" +
		fmt.Sprintf("Round: %d/%d\n\n", round, max) +
		"Continue working toward the objective in this same session. Treat the current workspace, " +
		"tool results, and durable session state as authoritative; inspect them instead of assuming " +
		"earlier narration is still current. Make concrete progress and verify the result. Before " +
		"claiming completion, gather evidence that the whole objective is achieved, read the current " +
		"goal, and mark it complete. If work remains, leave the goal active for the next round. Follow " +
		"the configured goal-tool policy before reporting a blocker.\n" +
		"</goal_round>"
}

// driveGoalRound starts the next automatic continuation when the session is
// idle with an armed active goal. Human queued messages win; a missing API
// key leaves the goal armed without starting a round.
func (a *app) driveGoalRound() {
	if a.busy || a.ses == nil || len(a.sendQueue) > 0 {
		return
	}
	if a.goal == "" || a.goalPhase != "active" || !a.goalArmed {
		return
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return
	}
	max := a.effectiveGoalMax()
	if a.goalRounds >= max {
		a.goalBlockCode = "round-limit"
		a.storeGoal(a.goal, "blocked", false,
			fmt.Sprintf("Goal reached its configured limit of %d rounds.", max), true)
		return
	}
	a.startGoalRound()
}

func (a *app) startGoalRound() {
	a.goalRounds++
	a.commitGoal()
	a.sendingGoalRound = true
	a.goalRoundActive = true
	a.input = renderGoalRoundPrompt(a.goal, a.goalRounds, a.effectiveGoalMax())
	a.send()
	a.sendingGoalRound = false
}
