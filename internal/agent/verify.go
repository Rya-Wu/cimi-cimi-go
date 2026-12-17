package agent

import (
	"context"
	"strings"
)

// verifyMax is how many failed goal checks send the parent back to work
// before the last answer is accepted.
const verifyMax = 3

func (a *Agent) shouldVerify() bool {
	if a == nil || a.Depth > 0 || a.PlanMode || a.verifyGiveUp || a.Subagent == nil {
		return false
	}
	if a.verifyRuns >= verifyMax {
		return false
	}
	if !a.turnUsedTools() {
		return false
	}
	return userAskedVerification(a.originUser)
}

func userAskedVerification(text string) bool {
	s := strings.ToLower(text)
	for _, w := range []string{"子代理", "复查", "复核", "验证一下", "帮我验证", "请验证", "verify", "subagent"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// goalInProgress reports that this run already has the user's goal, so a
// confirmation question would pause the work instead of finishing it.
func (a *Agent) goalInProgress() bool {
	if a == nil {
		return false
	}
	if strings.TrimSpace(a.originUser) != "" {
		return true
	}
	return a.turnUsedTools()
}

// turnUsedTools reports that this user turn already ran a tool, so a finish
// is still inside the task and can be checked.
func (a *Agent) turnUsedTools() bool {
	if a == nil {
		return false
	}
	for i := len(a.History) - 1; i >= 0; i-- {
		m := a.History[i]
		switch m.Role {
		case "tool":
			return true
		case "user":
			if steeringNote(m.Content) {
				continue
			}
			return false
		}
	}
	return false
}

func steeringNote(s string) bool {
	return strings.HasPrefix(s, "The tool call failed") ||
		strings.HasPrefix(s, "Verification failed") ||
		strings.HasPrefix(s, "Verification still failed") ||
		strings.HasPrefix(s, "The user's goal is not met.") ||
		strings.HasPrefix(s, "The user's goal is still not met.") ||
		strings.HasPrefix(s, "Repeated tool call") ||
		strings.HasPrefix(s, "You are repeating") ||
		strings.HasPrefix(s, "You have called ") ||
		strings.HasPrefix(s, "The user's request is not finished.") ||
		strings.HasPrefix(s, "The task list is still open.") ||
		strings.HasPrefix(s, "The previous reply contained only reasoning")
}

func destructiveAsk(args string) bool {
	s := strings.ToLower(args)
	for _, w := range []string{"删除", "清空", "销毁", "格式化", "drop table", "drop database", "rm -rf", "rm -r", "wipe", "reset --hard"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// verifyPassed accepts only a reply whose first line is PASS.
func verifyPassed(s string) bool {
	line := strings.TrimSpace(s)
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	line = strings.Trim(line, "`*# ")
	switch strings.ToUpper(line) {
	case "PASS", "PASSED", "通过":
		return true
	default:
		return false
	}
}

// verifyGoal runs two subagents. Both must pass. The first failure is returned
// so the parent keeps working.
func (a *Agent) verifyGoal(ctx context.Context, cb Callbacks) (string, bool) {
	a.verifyRuns++
	checks := []struct{ desc, extra string }{
		{"验证", "Run the tests for this change. Execute every scenario: the main success path, each failure and edge case, and regressions around the edited code. PASS only when each scenario was actually run and passed. FAIL and name any scenario that is missing or red. Do not edit files."},
		{"复核", "Look for scenarios the first check skipped, then run those commands yourself. PASS only when the scenario set is complete and green. Do not trust the earlier report. Do not edit files."},
	}
	var reports []string
	for _, check := range checks {
		prompt := check.extra + "\nThe first line of your reply must be PASS or FAIL.\n" +
			"PASS only when the goal is already met. Otherwise FAIL and describe the remaining defect.\n" +
			"Do not ask the user.\n\nGoal:\n" + a.originUser
		out, failed := a.spawnSubagent(ctx, cb, check.desc, prompt)
		reports = append(reports, out)
		if failed || !verifyPassed(out) {
			return strings.Join(reports, "\n\n"), false
		}
	}
	return strings.Join(reports, "\n\n"), true
}

func (a *Agent) spawnSubagent(ctx context.Context, cb Callbacks, description, prompt string) (string, bool) {
	if a == nil || a.Subagent == nil {
		return "error: 子代理不可用", true
	}
	if cb.OnSubagentStart != nil {
		cb.OnSubagentStart(description)
	}
	child := a.Subagent()
	if child.Depth != a.Depth+1 {
		child.Depth = a.Depth + 1
	}
	child.Specs = a.Specs
	child.Subagent = nil
	var out strings.Builder
	err := child.Run(ctx, prompt, Callbacks{
		OnContent: func(d string) { out.WriteString(d) },
		OnToolStart: func(id, name, args string) {
			if cb.OnSubagentStep != nil {
				cb.OnSubagentStep(description, id, name, args, "", false, true)
			}
		},
		OnToolEnd: func(id, result string, failed bool) {
			if cb.OnSubagentStep != nil {
				cb.OnSubagentStep(description, id, "", "", result, failed, false)
			}
		},
		OnPTCStep: func(name, args, result string, failed bool) {
			if cb.OnSubagentStep != nil {
				cb.OnSubagentStep(description, "", name, args, result, failed, true)
			}
		},
	})
	result := strings.TrimSpace(out.String())
	if err != nil {
		if result == "" {
			result = err.Error()
		}
		result += "\n[子代理未正常结束]"
	}
	if cb.OnSubagentEnd != nil {
		cb.OnSubagentEnd(description, result)
	}
	if err != nil {
		return result, true
	}
	return result, false
}
