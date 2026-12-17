// Package agent runs the tool-calling loop: stream a reply, execute the
// tools the model asked for, feed results back, until a final answer.
// Mutating tools pass an approval gate first, as the original harness
// asks the user before shell and file writes.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"mygo-harness/internal/llm"
	"mygo-harness/internal/tools"
)

// defaultMaxTurns is 0: no tool-turn ceiling so long agent runs can continue
// until the model answers or the user stops.
const defaultMaxTurns = 0

// Decision is the user's answer to a tool approval request.
type Decision int

const (
	Deny Decision = iota
	AllowOnce
	AllowAlways
)

// TodoItem is one checklist entry of the plan tool.
type TodoItem struct {
	Content string `json:"content"`
	Status  string `json:"status"` // pending | in_progress | completed
}

// Callbacks deliver progress. All run on the goroutine calling Run; the
// UI wraps them with Window.Update. Nil hooks are skipped.
type Callbacks struct {
	OnContent   func(delta string)
	OnReasoning func(delta string)
	OnToolStart func(id, name, args string)
	OnToolEnd   func(id, result string, failed bool)
	OnStatus    func(text string)
	// OnApproval gates a mutating tool; nil denies every mutating tool.
	OnApproval func(tool, args string) Decision
	// OnQuestion blocks until the user answers ask_user_question.
	// The string is the tool result. The bool reports failure.
	OnQuestion func(args string) (string, bool)
	// OnPlanReview blocks until the user approves or sends the plan back.
	OnPlanReview func(plan string) (approved bool, feedback string)
	// OnGoal runs get_goal, create_goal, and update_goal against the session goal.
	OnGoal func(name, args string) (string, bool)
	OnTodo func(items []TodoItem)
	// OnSubagentStep reports one tool call inside a running subagent.
	// start is true when the call begins; false when it finishes.
	OnSubagentStep func(desc, id, name, args, result string, failed, start bool)
	// OnSubagentStart/End bracket a task-tool delegation.
	OnSubagentStart func(description string)
	OnSubagentEnd   func(description, output string)
	// OnPTCStep reports one tool call made inside run_code. It is not a new
	// model round: the program keeps running and only its return value is
	// sent back to the model.
	OnPTCStep func(name, args, result string, failed bool)
	// OnAssistantMessage reports each assembled assistant message (one
	// per turn, tool calls included) — the trajectory's source of truth.
	OnAssistantMessage func(m llm.Message)
	// OnCompacted reports that History was replaced by a summary, before
	// the next model request.
	OnCompacted func(summary string)
	// OnRefreshTools remounts tools that can appear during a turn, such as
	// MCP servers the model just configured. It runs before each model request.
	OnRefreshTools func()
	OnDone         func(err error)
}

// Agent holds one conversation's history and settings.
type Agent struct {
	Client          *llm.Client
	Model           string
	Temperature     float64
	MaxTokens       int
	ReasoningEffort string
	SystemPrompt    string
	WorkDir         string
	MaxTurns        int
	// CompactAt is the estimated prompt-token count that compacts History
	// before the next model request. 0 leaves compaction to the caller.
	CompactAt int
	// Depth is 0 for the top-level loop; task delegates one level deeper.
	Depth int
	// PlanMode is the session's plan-mode flag. exit_plan_mode checks it.
	PlanMode bool
	// originUser is the user text that started the current RunMessage.
	originUser string
	// repeatSig / repeatN track consecutive identical tool calls.
	repeatSig string
	repeatN   int
	// repeatTool / repeatToolN track consecutive calls of one tool name,
	// even when the arguments change.
	repeatTool  string
	repeatToolN int
	// toolRounds counts tool batches in the current user turn.
	toolRounds int
	// continueNudges counts times a mid-task progress reply was sent back
	// to keep working. Two is the cap, so a real final answer can land.
	continueNudges int
	// todoNudges counts times an open task list sent the model back to
	// update it. Three is the cap.
	todoNudges int
	todos      []TodoItem
	// reasoningOnly counts replies that streamed thinking and then stopped
	// without an answer or a tool call. Two is the cap.
	reasoningOnly int
	// planStop ends the current turn after a dismissed plan review.
	planStop bool
	// verifyRuns counts automatic goal checks after the model tries to finish.
	verifyRuns int
	// verifyGiveUp accepts the next final answer after repeated failed checks.
	verifyGiveUp bool
	steerMu  sync.Mutex
	steered  []llm.Message
	// Specs is the preset tool set; todo and task are added dynamically.
	Specs      []llm.ToolSpec
	shellFails int
	// Shell, when set, runs the bash tool in a persistent shell whose
	// env/cwd survive across calls (the original's minimal preset).
	// Close it when the agent is discarded.
	Shell *tools.PersistentShell
	// PluginTool, when set, mounts the plugins management tool (list /
	// info / enable / disable) — the original only enables it for the
	// creator preset with an editable profile.
	PluginTool func(action, plugin string) (string, bool)
	// SkillTool, when set, mounts the skills tool (list / run) over the
	// discovered SKILL.md packs.
	SkillTool func(action, name string) (string, bool)
	// MemoryTool reads and writes the markdown memories shared across sessions.
	MemoryTool func(name, args string) (string, bool)
	// PackageTools routes installed plugin-package tools (name → runner);
	// MutatingTools marks which of them need the approval gate.
	PackageTools  map[string]func(ctx context.Context, argsJSON string) (string, bool)
	MutatingTools map[string]bool
	// PackageSpecs are the installed packages' tool schemas; mounted at
	// depth 0 and gated per name by PluginEnabled.
	PackageSpecs []llm.ToolSpec
	specMu       sync.Mutex
	mcpMounted   map[string]bool
	// PluginEnabled, when set, is asked for every tool spec before each
	// Run so plugins toggled off (by the user or by the plugins tool)
	// disappear from the next message's toolset.
	PluginEnabled func(id string) bool
	// Subagent builds the child agent for the task tool (depth 0 only).
	Subagent func() *Agent

	History []llm.Message
}

var todoSpec = llm.ToolSpec{
	Type: "function",
	Function: llm.ToolDef{
		Name: "todo",
		Description: "Replace the session task list. Use it for work with several concrete steps, not a single step. " +
			"Pass the whole list every time. Keep exactly one in_progress while work remains. " +
			"After you finish a step, call todo again before other tools: that step completed, and the step you are doing now in_progress.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"todos": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"content": map[string]any{"type": "string"},
							"status":  map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "completed"}},
						},
						"required": []string{"content", "status"},
					},
				},
			},
			"required": []string{"todos"},
		},
	},
}

var askSpec = llm.ToolSpec{
	Type: "function",
	Function: llm.ToolDef{
		Name:        "ask_user_question",
		Description: "Ask only before a destructive action the user has not already authorized. " +
			"While the user's goal is unfinished, do not ask for confirmation or which step to take. Decide and continue until that goal is met.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"questions": map[string]any{
					"type":        "array",
					"description": "Questions for an unauthorized destructive action. Do not use this to confirm the next step.",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"id":           map[string]any{"type": "string", "description": "Stable id for this question; echoed in the answer."},
							"question":     map[string]any{"type": "string", "description": "The specific question to ask the user."},
							"header":       map[string]any{"type": "string", "description": "Optional short heading for the question."},
							"multi_select": map[string]any{"type": "boolean", "description": "Whether the user may select more than one option."},
							"options": map[string]any{
								"type": "array",
								"items": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"label":       map[string]any{"type": "string"},
										"description": map[string]any{"type": "string"},
									},
									"required": []string{"label"},
								},
							},
						},
						"required": []string{"id", "question"},
					},
				},
			},
			"required": []string{"questions"},
		},
	},
}

var goalSpecs = []llm.ToolSpec{
	{Type: "function", Function: llm.ToolDef{
		Name:        "get_goal",
		Description: "Read the current session goal, including the id and revision that update_goal requires.",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
	}},
	{Type: "function", Function: llm.ToolDef{
		Name: "create_goal",
		Description: "Create a persisted goal that keeps this session working across automatic continuation rounds. " +
			"Use it when the direct human request is a long-running objective, even if the user did not say \"goal\"; " +
			"not for single-turn work.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"objective":       map[string]any{"type": "string", "description": "The concrete completion objective inferred from the direct human request."},
				"max_goal_rounds": map[string]any{"type": "number", "description": "Optional positive safe-integer limit on automatic continuation rounds."},
			},
			"required": []string{"objective"},
		},
	}},
	{Type: "function", Function: llm.ToolDef{
		Name:        "update_goal",
		Description: "Update the current goal.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"goal_id":         map[string]any{"type": "string", "description": "Exact id returned by get_goal."},
				"revision":        map[string]any{"type": "number", "description": "Exact positive revision returned by get_goal."},
				"action":          map[string]any{"type": "string", "enum": []string{"edit", "pause", "resume", "complete", "blocked"}},
				"objective":       map[string]any{"type": "string", "description": "Replacement objective; valid only with action edit."},
				"max_goal_rounds": map[string]any{"type": "number"},
				"blocked_reason":  map[string]any{"type": "string", "description": "Required only with action blocked."},
			},
			"required": []string{"goal_id", "revision", "action"},
		},
	}},
}

var exitPlanSpec = llm.ToolSpec{
	Type: "function",
	Function: llm.ToolDef{
		Name: "exit_plan_mode",
		Description: "Use only in plan mode. Present your plan for the user's review and, on approval, leave plan mode. " +
			"The user may approve (carry out the plan from your next step) or keep planning.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"plan": map[string]any{"type": "string", "description": "The complete plan, as markdown, starting with a # heading that names it."},
			},
			"required": []string{"plan"},
		},
	},
}

var taskSpec = llm.ToolSpec{
	Type: "function",
	Function: llm.ToolDef{
		Name: "task",
		Description: "Delegate one self-contained subtask to a subagent with the same tools " +
			"(except task) and report its final answer. " +
			"Use one task per independent piece of work. When those pieces can run together, such as building or inspecting several repositories, call task once for each in the same response. " +
			"Do not use task for a single quick command.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"description": map[string]any{"type": "string", "description": "Short label, shown in the timeline."},
				"prompt":      map[string]any{"type": "string", "description": "Complete, self-contained instruction for the subagent."},
			},
			"required": []string{"description", "prompt"},
		},
	},
}

var memorySpecs = []llm.ToolSpec{
	{
		Type: "function",
		Function: llm.ToolDef{
			Name: "memory_remember",
			Description: "Record one durable fact in the user's markdown memory so later sessions can read it. " +
				"scope=user with kind profile, habit, or machine. scope=workspace with kind project. " +
				"Use it when the user states a lasting preference, or when a tool just verified a machine or project fact.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope": map[string]any{"type": "string", "enum": []string{"user", "workspace"}, "description": "user for the person and this machine; workspace for the current project."},
					"kind":  map[string]any{"type": "string", "enum": []string{"profile", "habit", "machine", "project"}, "description": "profile, habit, and machine are user scope. project is workspace scope."},
					"text":  map[string]any{"type": "string", "description": "One short fact in the user's language, at most 200 characters. No secrets."},
				},
				"required": []string{"scope", "kind", "text"},
			},
		},
	},
	{
		Type: "function",
		Function: llm.ToolDef{
			Name:        "memory_forget",
			Description: "Remove one memory bullet that the user retracted. Match scope, kind, and the existing text.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope": map[string]any{"type": "string", "enum": []string{"user", "workspace"}},
					"kind":  map[string]any{"type": "string", "enum": []string{"profile", "habit", "machine", "project"}},
					"text":  map[string]any{"type": "string", "description": "The existing bullet text to remove."},
				},
				"required": []string{"scope", "kind", "text"},
			},
		},
	},
	{
		Type: "function",
		Function: llm.ToolDef{
			Name:        "memory_list",
			Description: "Read the markdown memories. scope is user, workspace, or all.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope": map[string]any{"type": "string", "enum": []string{"user", "workspace", "all"}},
				},
				"required": []string{"scope"},
			},
		},
	},
}

var skillSpec = llm.ToolSpec{
	Type: "function",
	Function: llm.ToolDef{
		Name: "skill",
		Description: "Use the installed skills (SKILL.md instruction packs): list them " +
			"with their descriptions, or run one to load its full instructions and follow them. " +
			"Run a skill when the task matches its description.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{"type": "string", "enum": []string{"list", "run"}, "description": "list all skills, or run one by name."},
				"name":   map[string]any{"type": "string", "description": "Skill name; required for run."},
			},
			"required": []string{"action"},
		},
	},
}

var pluginSpec = llm.ToolSpec{
	Type: "function",
	Function: llm.ToolDef{
		Name: "plugins",
		Description: "Manage the harness's plugins: list them with their on/off state, " +
			"inspect one, enable or disable it. Disabling a tool plugin removes its tool " +
			"from your toolset in the next turn — be careful, especially with bash; the " +
			"user can always re-enable it in the plugins page.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{"type": "string", "enum": []string{"list", "info", "enable", "disable"}, "description": "What to do."},
				"plugin": map[string]any{"type": "string", "description": "Plugin id; required for info/enable/disable."},
			},
			"required": []string{"action"},
		},
	},
}

func (a *Agent) toolSpecs() []llm.ToolSpec {
	if a == nil {
		return nil
	}
	a.specMu.Lock()
	defer a.specMu.Unlock()
	return a.toolSpecsLocked()
}

// toolSpecs assembles the toolset for one Run: the preset specs (minus
// plugins toggled off), the todo checklist, and — depth 0 only — the task
// delegator and the plugins manager when wired.
func (a *Agent) toolSpecsLocked() []llm.ToolSpec {
	specs := make([]llm.ToolSpec, 0, len(a.Specs)+3)
	for _, sp := range a.Specs {
		if a.PluginEnabled != nil && !a.PluginEnabled(sp.Function.Name) {
			continue
		}
		if sp.Function.Name == "run_code" {
			sp.Function.Description = a.runCodeDescription(sp.Function.Description)
		}
		specs = append(specs, sp)
	}
	specs = append(specs, todoSpec)
	if a.Depth == 0 {
		specs = append(specs, askSpec)
		specs = append(specs, exitPlanSpec)
		specs = append(specs, goalSpecs...)
	}
	if a.Depth == 0 && a.Subagent != nil {
		specs = append(specs, taskSpec)
	}
	if a.Depth == 0 && a.PluginTool != nil && (a.PluginEnabled == nil || a.PluginEnabled("plugins")) {
		specs = append(specs, pluginSpec)
	}
	if a.Depth == 0 && a.SkillTool != nil && (a.PluginEnabled == nil || a.PluginEnabled("skill")) {
		specs = append(specs, skillSpec)
	}
	if a.Depth == 0 && a.MemoryTool != nil {
		specs = append(specs, memorySpecs...)
	}
	if a.Depth == 0 {
		for _, sp := range a.PackageSpecs {
			if mcpToolName(sp.Function.Name) {
				specs = append(specs, sp)
				continue
			}
			if a.PluginEnabled != nil && !a.PluginEnabled(sp.Function.Name) {
				continue
			}
			specs = append(specs, sp)
		}
	}
	return specs
}

func mcpToolName(name string) bool {
	return strings.HasPrefix(name, "mcp__") || strings.HasPrefix(name, "mcp_")
}

// NoteMCP records which MCP tools are mounted in the system prompt so a
// standard-mode model can see them, including when none connected.
// configPath is this app's mcp.json; the model is told to edit that file.
func (a *Agent) NoteMCP(configPath string, specs []llm.ToolSpec, errs []string) {
	if a == nil {
		return
	}
	base := a.SystemPrompt
	if i := strings.Index(base, "\n\n# MCP tools\n"); i >= 0 {
		base = base[:i]
	}
	var b strings.Builder
	b.WriteString("\n\n# MCP tools\n")
	b.WriteString("MCP tools are ordinary callable tools. The set is not fixed; it is refreshed before every request.\n")
	if p := strings.TrimSpace(configPath); p != "" {
		b.WriteString("This app's MCP config file is ")
		b.WriteString(p)
		b.WriteString(". Add or remove a server only in that file, using the servers object described under App configuration. The next request mounts tools from that file.\n")
	}
	if len(specs) == 0 && len(errs) == 0 {
		b.WriteString("No MCP servers are configured.\n")
	}
	for _, sp := range specs {
		b.WriteString("- ")
		b.WriteString(sp.Function.Name)
		b.WriteString(": ")
		b.WriteString(sp.Function.Description)
		b.WriteByte('\n')
	}
	for _, err := range errs {
		b.WriteString("- failed: ")
		b.WriteString(err)
		b.WriteByte('\n')
	}
	a.SystemPrompt = base + b.String()
}

// runCodeDescription adds the MCP tools mounted right now to the run_code
// description so PTC mode does not treat that list as fixed.
func (a *Agent) runCodeDescription(base string) string {
	if strings.TrimSpace(base) == "" {
		base = RunCodeSpec().Function.Description
	}
	var names []string
	for _, sp := range a.PackageSpecs {
		if strings.HasPrefix(sp.Function.Name, "mcp__") || strings.HasPrefix(sp.Function.Name, "mcp_") {
			names = append(names, sp.Function.Name)
		}
	}
	if len(names) == 0 {
		return base + " No MCP tools are mounted yet. After a server is added, the next request lists them and mcp(name, args) can call them."
	}
	return base + " Mounted MCP tools: " + strings.Join(names, ", ") + ". Call mcp(name, args) with one of these names and a JSON object of arguments."
}

// ReplaceMCP swaps the previously mounted MCP tools for specs. Names that
// are not MCP tools stay on the agent.
func (a *Agent) ReplaceMCP(specs []llm.ToolSpec, runners map[string]func(ctx context.Context, argsJSON string) (string, bool), mutating map[string]bool) {
	if a == nil {
		return
	}
	a.specMu.Lock()
	defer a.specMu.Unlock()
	if a.mcpMounted == nil {
		a.mcpMounted = map[string]bool{}
	}
	kept := make([]llm.ToolSpec, 0, len(a.PackageSpecs)+len(specs))
	for _, sp := range a.PackageSpecs {
		if a.mcpMounted[sp.Function.Name] {
			continue
		}
		kept = append(kept, sp)
	}
	for name := range a.mcpMounted {
		delete(a.PackageTools, name)
		delete(a.MutatingTools, name)
	}
	a.mcpMounted = map[string]bool{}
	if a.PackageTools == nil {
		a.PackageTools = map[string]func(ctx context.Context, argsJSON string) (string, bool){}
	}
	if a.MutatingTools == nil {
		a.MutatingTools = map[string]bool{}
	}
	a.PackageSpecs = append(kept, specs...)
	for name, run := range runners {
		a.PackageTools[name] = run
		a.mcpMounted[name] = true
	}
	for name, yes := range mutating {
		a.MutatingTools[name] = yes
	}
}

// Steer queues a user message into the running turn. The next model
// request sees it. A message that arrives after the turn already decided
// to stop keeps the turn open for one more step.
func (a *Agent) Steer(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	a.steerMu.Lock()
	a.steered = append(a.steered, llm.Message{Role: "user", Content: text})
	a.steerMu.Unlock()
}

func (a *Agent) HasPendingSteer() bool {
	a.steerMu.Lock()
	defer a.steerMu.Unlock()
	return len(a.steered) > 0
}

var planHeading = regexp.MustCompile(`^#\s+\S`)

func (a *Agent) exitPlanMode(args string, cb Callbacks) (string, bool) {
	if !a.PlanMode {
		return "error: exit_plan_mode is only available in plan mode", true
	}
	var body struct {
		Plan string `json:"plan"`
	}
	if err := json.Unmarshal([]byte(args), &body); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	plan := strings.TrimSpace(body.Plan)
	if !planHeading.MatchString(plan) {
		return "error: exit_plan_mode requires a non-empty markdown plan starting with a # heading", true
	}
	if cb.OnPlanReview == nil {
		return "error: no user-questions channel is available to review the plan", true
	}
	approved, feedback := cb.OnPlanReview(plan)
	if approved {
		a.PlanMode = false
		return "Plan approved — plan mode exited; carry out the plan starting with your next step.", false
	}
	if feedback == "rejected" {
		a.planStop = true
		return "The user dismissed the plan review to reply in their own words; plan mode remains active.", false
	}
	if strings.TrimSpace(feedback) == "" {
		return "The user chose to keep planning; revise the plan and present it again.", true
	}
	return "The user chose to keep planning; their feedback: " + strings.TrimSpace(feedback), true
}

func (a *Agent) drainSteer() bool {
	a.steerMu.Lock()
	extra := a.steered
	a.steered = nil
	a.steerMu.Unlock()
	if len(extra) == 0 {
		return false
	}
	a.History = append(a.History, extra...)
	return true
}

// Run processes one user message to completion. The returned error is
// also passed to OnDone.
func (a *Agent) Run(ctx context.Context, userText string, cb Callbacks) error {
	return a.RunMessage(ctx, llm.Message{Role: "user", Content: userText}, cb)
}

// RunMessage is Run with a prepared user message (attachments arrive as
// multimodal Parts, REQ-011).
func (a *Agent) RunMessage(ctx context.Context, user llm.Message, cb Callbacks) error {
	a.planStop = false
	a.verifyRuns = 0
	a.verifyGiveUp = false
	a.originUser = strings.TrimSpace(user.Content)
	a.repeatSig, a.repeatTool = "", ""
	a.repeatN, a.repeatToolN, a.toolRounds, a.continueNudges, a.todoNudges, a.reasoningOnly = 0, 0, 0, 0, 0, 0
	a.todos = nil
	a.History = append(a.History, user)
	maxTurns := a.MaxTurns
	if maxTurns < 0 {
		maxTurns = defaultMaxTurns
	}
	specs := a.toolSpecs()
	if a.Shell != nil {
		for i, sp := range specs {
			if sp.Function.Name == "bash" {
				sp.Function.Description += " This shell is persistent: the working " +
					"directory, exported variables and shell options persist across calls."
				specs[i] = sp
			}
		}
	}

	var runErr error
	answered := false
	for turn := 0; !answered; turn++ {
		if maxTurns > 0 && turn >= maxTurns {
			break
		}
		if err := ctx.Err(); err != nil {
			runErr = errors.New("已停止")
			break
		}
		a.drainSteer()
		if err := a.PrepareContext(ctx, cb); err != nil {
			runErr = err
			break
		}
		if cb.OnStatus != nil {
			cb.OnStatus("思考中…")
		}
		if cb.OnRefreshTools != nil {
			cb.OnRefreshTools()
		}
		req := llm.Request{
			Model:           a.Model,
			Messages:        a.requestMessages(),
			Tools:           a.toolSpecs(),
			Temperature:     a.Temperature,
			MaxTokens:       a.MaxTokens,
			ReasoningEffort: a.ReasoningEffort,
		}
		asst, err := a.Client.Chat(ctx, req, llm.StreamHandler{
			OnContent:   cb.OnContent,
			OnReasoning: cb.OnReasoning,
		})
		if err != nil && contextOverflow(err) && !alreadyCompacted(a.History) {
			if cerr := a.CompactNow(ctx, cb); cerr != nil {
				runErr = cerr
				break
			}
			continue
		}
		if err != nil {
			runErr = err
			break
		}
		if asst.Content == "" && asst.Reasoning == "" && len(asst.ToolCalls) == 0 {
			asst.Content = "(空回复)"
		}
		asst.ToolCalls = uniqueToolCallIDs(asst.ToolCalls)
		a.History = append(a.History, asst)
		if cb.OnAssistantMessage != nil {
			cb.OnAssistantMessage(asst)
		}
		if len(asst.ToolCalls) == 0 {
			if a.drainSteer() {
				continue
			}
			if strings.TrimSpace(asst.Content) == "" && strings.TrimSpace(asst.Reasoning) != "" && a.reasoningOnly < 2 {
				a.reasoningOnly++
				a.History = append(a.History, llm.Message{Role: "user", Content: "The previous reply contained only reasoning and no answer or tool call. Continue the user's request now. Call the tools or write the user-visible answer. Do not stop after reasoning."})
				continue
			}
			if a.todoNudges < 3 && a.turnUsedTools() && len(openTodos(a.todos)) > 0 {
				a.todoNudges++
				a.History = append(a.History, llm.Message{Role: "user", Content: todoFollowNote(a.todos)})
				continue
			}
			if a.continueNudges < 2 && a.turnUsedTools() && holdsForContinue(asst.Content) {
				a.continueNudges++
				a.History = append(a.History, llm.Message{Role: "user", Content: "The user's request is not finished. Continue the remaining parts now. Do not report progress and ask whether to continue. Call the tools for the next part."})
				continue
			}
			if a.shouldVerify() {
				report, passed := a.verifyGoal(ctx, cb)
				if ctx.Err() != nil {
					runErr = errors.New("已停止")
					break
				}
				if !passed {
					note := "The user's goal is not met.\n" + report + "\nFinish that goal. Do not return for confirmation."
					if a.verifyRuns >= verifyMax {
						a.verifyGiveUp = true
						note = "The user's goal is still not met.\n" + report + "\nReport the remaining gap. Do not ask the user to confirm a next step."
					}
					a.History = append(a.History, llm.Message{Role: "user", Content: note})
					continue
				}
			}
			answered = true
			break
		}
		calls := asst.ToolCalls
		type prepared struct {
			tc     llm.ToolCall
			remind string
			skip   bool
			result string
			failed bool
		}
		work := make([]prepared, len(calls))
		for i, tc := range calls {
			if ctx.Err() != nil {
				runErr = errors.New("已停止")
				work[i] = prepared{tc: tc, skip: true, result: "[canceled]", failed: true}
				continue
			}
			work[i] = prepared{tc: tc, remind: a.noteRepeat(tc.Function.Name, tc.Function.Arguments)}
		}
		runOne := func(i int) {
			tc := work[i].tc
			if cb.OnStatus != nil {
				cb.OnStatus("执行 " + tc.Function.Name + "…")
			}
			if cb.OnToolStart != nil {
				cb.OnToolStart(tc.ID, tc.Function.Name, tc.Function.Arguments)
			}
			result, failed := a.execTool(ctx, tc, cb)
			if cb.OnToolEnd != nil {
				cb.OnToolEnd(tc.ID, result, failed)
			}
			work[i].result = result
			work[i].failed = failed
		}
		var runnable []int
		for i := range work {
			if !work[i].skip {
				runnable = append(runnable, i)
			}
		}
		if a.Shell == nil && len(runnable) > 1 {
			var wg sync.WaitGroup
			for _, i := range runnable {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					runOne(i)
				}(i)
			}
			wg.Wait()
		} else {
			for _, i := range runnable {
				runOne(i)
			}
		}
		var notes []string
		seenNote := map[string]bool{}
		for i := range work {
			content := work[i].result
			if strings.TrimSpace(content) == "" {
				content = "(no output)"
			}
			a.History = append(a.History, llm.Message{
				Role:       "tool",
				ToolCallID: work[i].tc.ID,
				Content:    content,
			})
			note := ""
			if work[i].remind != "" {
				note = work[i].remind
			} else if work[i].failed && !work[i].skip && ctx.Err() == nil {
				note = toolFailureHint(a.originUser)
			}
			if note != "" && !seenNote[note] {
				seenNote[note] = true
				notes = append(notes, note)
			}
		}
		a.toolRounds++
		calledTodo := false
		for i := range work {
			if work[i].tc.Function.Name == "todo" {
				calledTodo = true
				break
			}
		}
		if !calledTodo && len(openTodos(a.todos)) > 0 {
			if note := todoFollowNote(a.todos); !seenNote[note] {
				seenNote[note] = true
				notes = append(notes, note)
			}
		}
		if note := focusNote(a.toolRounds, a.originUser); note != "" && !seenNote[note] {
			notes = append(notes, note)
		}
		if len(notes) > 0 && ctx.Err() == nil {
			a.History = append(a.History, llm.Message{Role: "user", Content: strings.Join(notes, "\n\n")})
		}
		if runErr != nil {
			break
		}
		if a.planStop {
			answered = true
			break
		}
	}
	if !answered && runErr == nil && maxTurns > 0 {
		runErr = fmt.Errorf("已达最大工具调用轮数（%d），任务未完成", maxTurns)
	}
	if runErr == nil && ctx.Err() != nil {
		runErr = errors.New("已停止")
	}
	if cb.OnDone != nil {
		cb.OnDone(runErr)
	}
	return runErr
}

// Compact replaces the history with a summary message.
func (a *Agent) Compact(summary string) {
	a.History = []llm.Message{
		{Role: "user", Content: "[历史已压缩] 之前对话的摘要：\n" + summary},
	}
}

func (a *Agent) requestMessages() []llm.Message {
	msgs := make([]llm.Message, 0, len(a.History)+1)
	if strings.TrimSpace(a.SystemPrompt) != "" || a.PlanMode {
		content := a.SystemPrompt
		if a.PlanMode {
			content += "\n\nPlan mode is active. Do not carry out the requested changes yet. Investigate with read-only tools, then call exit_plan_mode with a markdown plan that starts with a # heading. After the user approves, plan mode ends and you carry out the plan."
		}
		msgs = append(msgs, llm.Message{Role: "system", Content: strings.TrimSpace(content)})
	}
	return append(msgs, repairToolSequence(a.History)...)
}

// uniqueToolCallIDs gives every tool call an id the following tool messages
// can answer. The provider rejects a request when any id is missing or repeated.
func uniqueToolCallIDs(calls []llm.ToolCall) []llm.ToolCall {
	if len(calls) == 0 {
		return calls
	}
	out := append([]llm.ToolCall(nil), calls...)
	seen := map[string]bool{}
	for i := range out {
		id := strings.TrimSpace(out[i].ID)
		if id == "" || seen[id] {
			id = fmt.Sprintf("call_%d", i+1)
			for seen[id] {
				id += "x"
			}
			out[i].ID = id
		}
		seen[id] = true
	}
	return out
}

// repairToolSequence puts one tool message for every tool_call_id directly
// after its assistant message. A user reminder that landed between those
// results is moved to after the whole tool block. DeepSeek rejects the
// request otherwise.
func repairToolSequence(history []llm.Message) []llm.Message {
	if len(history) == 0 {
		return history
	}
	out := make([]llm.Message, 0, len(history)+4)
	for i := 0; i < len(history); i++ {
		m := history[i]
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			out = append(out, m)
			continue
		}
		var tools []llm.Message
		var others []llm.Message
		j := i + 1
		for j < len(history) && history[j].Role != "assistant" {
			if history[j].Role == "tool" {
				tools = append(tools, history[j])
			} else {
				others = append(others, history[j])
			}
			j++
		}
		calls := append([]llm.ToolCall(nil), m.ToolCalls...)
		byID := map[string]int{}
		var blanks []int
		for ti := range tools {
			id := strings.TrimSpace(tools[ti].ToolCallID)
			if id == "" {
				blanks = append(blanks, ti)
				continue
			}
			if _, ok := byID[id]; !ok {
				byID[id] = ti
			}
		}
		seen := map[string]bool{}
		blankN := 0
		for ci := range calls {
			id := strings.TrimSpace(calls[ci].ID)
			if id == "" || seen[id] {
				id = fmt.Sprintf("call_%d", ci+1)
				for seen[id] {
					id += "x"
				}
				if blankN < len(blanks) {
					tools[blanks[blankN]].ToolCallID = id
					byID[id] = blanks[blankN]
					blankN++
				}
				calls[ci].ID = id
			}
			seen[id] = true
		}
		m.ToolCalls = calls
		out = append(out, m)
		taken := map[int]bool{}
		for _, tc := range calls {
			if ti, ok := byID[tc.ID]; ok && !taken[ti] {
				tm := tools[ti]
				if strings.TrimSpace(tm.Content) == "" && len(tm.Parts) == 0 {
					tm.Content = "(no output)"
				}
				out = append(out, tm)
				taken[ti] = true
				continue
			}
			out = append(out, llm.Message{Role: "tool", ToolCallID: tc.ID, Content: "(no output)"})
		}
		out = append(out, others...)
		i = j - 1
	}
	return out
}

func (a *Agent) execTool(ctx context.Context, tc llm.ToolCall, cb Callbacks) (result string, failed bool) {
	defer func() {
		if r := recover(); r != nil {
			result, failed = fmt.Sprintf("error: tool panic: %v", r), true
		}
	}()
	if ctx.Err() != nil {
		return "[canceled]", true
	}

	switch tc.Function.Name {
	case "todo":
		var a2 struct {
			Todos []TodoItem `json:"todos"`
		}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &a2); err != nil {
			return "error: 参数不是合法 JSON: " + err.Error(), true
		}
		a.todos = normalizeTodos(a2.Todos)
		if cb.OnTodo != nil {
			cb.OnTodo(a.todos)
		}
		return fmt.Sprintf("ok，清单已更新（%d 项）", len(a.todos)), false

	case "task":
		return a.runSubagent(ctx, tc, cb)

	case "ask_user_question":
		if a.goalInProgress() && !destructiveAsk(tc.Function.Arguments) {
			return "Finish the user's goal. Do not return for confirmation. Decide the next step and continue.", false
		}
		if cb.OnQuestion == nil {
			return "error: 当前无法提交，请稍候再试。", true
		}
		return cb.OnQuestion(tc.Function.Arguments)

	case "exit_plan_mode":
		return a.exitPlanMode(tc.Function.Arguments, cb)

	case "get_goal", "create_goal", "update_goal":
		if cb.OnGoal == nil {
			return "error: goal tools are not available", true
		}
		return cb.OnGoal(tc.Function.Name, tc.Function.Arguments)

	case "plugins":
		if a.PluginTool == nil {
			return "error: plugins 工具未挂载（当前预设不提供插件管理）", true
		}
		var a2 struct {
			Action string `json:"action"`
			Plugin string `json:"plugin"`
		}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &a2); err != nil {
			return "error: 参数不是合法 JSON: " + err.Error(), true
		}
		return a.PluginTool(a2.Action, a2.Plugin)

	case "memory_remember", "memory_forget", "memory_list":
		if a.MemoryTool == nil {
			return "error: memory 未挂载", true
		}
		return a.MemoryTool(tc.Function.Name, tc.Function.Arguments)

	case "skill":
		if a.SkillTool == nil {
			return "error: skill 工具未挂载（当前预设不提供技能）", true
		}
		var a2 struct {
			Action string `json:"action"`
			Name   string `json:"name"`
		}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &a2); err != nil {
			return "error: 参数不是合法 JSON: " + err.Error(), true
		}
		return a.SkillTool(a2.Action, a2.Name)

	case "run_code":
		if d := a.approve(cb, tc, "run_code"); d == Deny {
			return deniedResult(), true
		}
		return a.runCode(ctx, tc, cb)

	default:
		if runner, ok := a.PackageTools[tc.Function.Name]; ok {
			if a.MutatingTools[tc.Function.Name] {
				if d := a.approve(cb, tc, tc.Function.Name); d == Deny {
					return deniedResult(), true
				}
			}
			return runner(ctx, tc.Function.Arguments)
		}
		t := tools.ByName(tc.Function.Name)
		if t == nil {
			return "error: unknown tool " + tc.Function.Name, true
		}
		if t.Mutating {
			if d := a.approve(cb, tc, t.Name); d == Deny {
				return deniedResult(), true
			}
		}
		if tc.Function.Name == "bash" || tc.Function.Name == "pwsh" {
			if a.Shell != nil && tc.Function.Name == "bash" {
				out, failed := a.Shell.Run(ctx, tc.Function.Arguments)
				return a.noteShell(out, failed)
			}
			out, failed := t.Run(ctx, tc.Function.Arguments, a.WorkDir)
			return a.noteShell(out, failed)
		}
		return t.Run(ctx, tc.Function.Arguments, a.WorkDir)
	}
}

func (a *Agent) approve(cb Callbacks, tc llm.ToolCall, name string) Decision {
	if cb.OnApproval == nil {
		return Deny
	}
	brief := tc.Function.Arguments
	if len(brief) > 400 {
		brief = brief[:400] + "…"
	}
	return cb.OnApproval(name, brief)
}

func (a *Agent) noteShell(out string, failed bool) (string, bool) {
	if !failed {
		a.shellFails = 0
		return out, false
	}
	a.shellFails++
	return out, true
}

func toolSig(name, args string) string {
	args = strings.TrimSpace(args)
	var v any
	if json.Unmarshal([]byte(args), &v) == nil {
		if b, err := json.Marshal(v); err == nil {
			args = string(b)
		}
	}
	return name + "\n" + args
}

// noteRepeat nudges an identical call at 3 and 5, and the same tool with
// drifting arguments at 6. It does not tell the model to stop calling tools.
// A new user message clears the counters.
func (a *Agent) noteRepeat(name, args string) (remind string) {
	sig := toolSig(name, args)
	if sig == a.repeatSig {
		a.repeatN++
	} else {
		a.repeatSig = sig
		a.repeatN = 1
	}
	if name == a.repeatTool {
		a.repeatToolN++
	} else {
		a.repeatTool = name
		a.repeatToolN = 1
	}
	origin := a.originUser
	if origin == "" {
		origin = "(the latest user request)"
	}
	switch {
	case a.repeatN == 5:
		preview := args
		if len(preview) > 500 {
			preview = preview[:500] + "…"
		}
		return "Repeated tool call detected:\n- tool: " + name + "\n- consecutive_calls: 5\n- arguments: " + preview +
			"\nThe repeated calls are not making progress. Do not call this tool with these exact arguments again. Return to the user's request: " + origin
	case a.repeatN == 3:
		return "You are repeating the exact same tool call with identical arguments. Carefully analyze the previous result before calling again: if the task is not complete, try a different approach or different arguments instead of repeating the call. Stay on the user's request: " + origin
	case a.repeatToolN == 6:
		return "You have called " + name + " many times in a row and are drifting from the user's original request: " + origin + "\nInspect what you already learned and either finish or switch to a different tool."
	default:
		return ""
	}
}

func normalizeTodos(items []TodoItem) []TodoItem {
	var out []TodoItem
	seenProgress := false
	for _, it := range items {
		it.Content = strings.TrimSpace(it.Content)
		if it.Content == "" {
			continue
		}
		switch it.Status {
		case "completed", "in_progress", "pending":
		default:
			it.Status = "pending"
		}
		if it.Status == "in_progress" {
			if seenProgress {
				it.Status = "pending"
			}
			seenProgress = true
		}
		out = append(out, it)
	}
	return out
}

func openTodos(items []TodoItem) []TodoItem {
	var out []TodoItem
	for _, it := range items {
		if it.Status != "completed" {
			out = append(out, it)
		}
	}
	return out
}

func todoFollowNote(items []TodoItem) string {
	var b strings.Builder
	b.WriteString("The task list is still open. Call the todo tool with the full list before other tools or a final answer. Mark the step you finished as completed, and exactly one current step as in_progress.\n")
	for _, it := range items {
		fmt.Fprintf(&b, "- [%s] %s\n", it.Status, it.Content)
	}
	b.WriteString("Do not ask whether to continue. Do the in_progress item next.")
	return b.String()
}

func focusNote(round int, origin string) string {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		origin = "the latest user request"
	}
	switch round {
	case 6:
		return "Stay on the user's request: " + origin + ". Do not switch to an unrelated task, and do not keep digging into one error, file, or command that the request does not need."
	case 12:
		return "You have used many tool rounds on: " + origin + ". Keep working through the remaining parts of that request. Do not stop to ask whether to continue, and do not open a side investigation."
	default:
		return ""
	}
}

// holdsForContinue reports that a tool-free reply is a checkpoint: it asks
// to go on, or it announces the next part instead of doing it.
func holdsForContinue(text string) bool {
	s := strings.ToLower(text)
	for _, p := range []string{
		"要不要继续", "是否继续", "要我继续", "需要我继续", "要不要我继续",
		"要继续吗", "要不要接着", "接下来要不要", "是否需要我继续",
		"要不要我接着", "如果需要我继续", "需要的话我继续",
		"should i continue", "shall i continue", "want me to continue",
		"should i proceed", "shall i proceed",
		"接下来我将", "接下来我会", "下一步我将", "下一步我会",
		"next i will", "next i'll",
	} {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func toolFailureHint(origin string) string {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		origin = "the latest user request"
	}
	return "The tool call failed. Stay on the user's request: " + origin + ". Try one different approach. If that also fails, stop investigating this detail and answer the original request, including the blocker. Do not open a new task."
}

func deniedResult() string {
	return "[用户拒绝了本次工具调用] 请尊重用户决定，不要原样重试；如确有必要，换一种方式并先说明理由。"
}

func (a *Agent) runSubagent(ctx context.Context, tc llm.ToolCall, cb Callbacks) (string, bool) {
	if a.Depth > 0 || a.Subagent == nil {
		return "error: 子代理不可用（已达最大深度）", true
	}
	var a2 struct {
		Description string `json:"description"`
		Prompt      string `json:"prompt"`
	}
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &a2); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	if strings.TrimSpace(a2.Prompt) == "" {
		return "error: prompt 为空", true
	}
	return a.spawnSubagent(ctx, cb, a2.Description, a2.Prompt)
}

// packageRunner returns a mounted package or MCP tool, if the name is live.
func (a *Agent) packageRunner(name string) (func(ctx context.Context, argsJSON string) (string, bool), bool) {
	if a == nil || name == "" {
		return nil, false
	}
	a.specMu.Lock()
	defer a.specMu.Unlock()
	run, ok := a.PackageTools[name]
	return run, ok
}

// callMountedMCP runs mcp(name, args) from inside run_code.
func (a *Agent) callMountedMCP(ctx context.Context, argsJSON string) (string, bool) {
	var wrap struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal([]byte(argsJSON), &wrap) != nil || strings.TrimSpace(wrap.Name) == "" {
		return "error: mcp(name, args) 需要已挂载的工具名，例如 mcp(\"mcp__server__tool\", {})", true
	}
	run, ok := a.packageRunner(wrap.Name)
	if !ok {
		return "error: MCP 工具未挂载: " + wrap.Name, true
	}
	arg := "{}"
	if len(wrap.Args) > 0 && string(wrap.Args) != "null" {
		arg = string(wrap.Args)
	}
	return run(ctx, arg)
}

// runCode executes PTC mode: the model's JavaScript with the tools bound
// as functions (implemented with a pure-Go interpreter).
func (a *Agent) runCode(ctx context.Context, tc llm.ToolCall, cb Callbacks) (string, bool) {
	var a2 struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &a2); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	if strings.TrimSpace(a2.Code) == "" {
		return "error: code 为空", true
	}
	return runPTCCode(ctx, a2.Code, a.WorkDir, func(rawName, argsJSON string) (string, bool) {
		name := strings.TrimSuffix(rawName, "_raw")
		var out string
		var failed bool
		if name == "mcp" {
			out, failed = a.callMountedMCP(ctx, argsJSON)
		} else if (name == "bash" || name == "pwsh") && a.Shell != nil && name == "bash" {
			out, failed = a.Shell.Run(ctx, argsJSON)
		} else if run, ok := a.packageRunner(name); ok {
			out, failed = run(ctx, argsJSON)
		} else if t := tools.ByName(name); t == nil {
			out, failed = "error: unknown tool "+name, true
		} else {
			out, failed = t.Run(ctx, argsJSON, a.WorkDir)
		}
		if cb.OnPTCStep != nil {
			cb.OnPTCStep(name, argsJSON, out, failed)
		}
		return out, failed
	})
}
