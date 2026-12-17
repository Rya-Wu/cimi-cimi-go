package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mygo-harness/internal/llm"
)

func scheduleToolSpecs() []llm.ToolSpec {
	return []llm.ToolSpec{
		{
			Type: "function",
			Function: llm.ToolDef{
				Name: "schedule_create",
				Description: "Create a durable reminder bound to this Session. " +
					"Kinds: after (delay seconds), at (absolute time), every (≥60s interval), " +
					"daily (local HH:mm[:ss] + IANA zone), workdays (Mon–Fri local time + zone), " +
					"weekly (local time + ISO weekdays 1=Mon…7=Sun + zone). " +
					"The Scheduled tasks page lists all reminders.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"title":         map[string]any{"type": "string", "description": "Short task name (≤120 chars)."},
						"prompt":        map[string]any{"type": "string", "description": "Instruction delivered when due."},
						"kind":          map[string]any{"type": "string", "enum": []string{"after", "at", "every", "daily", "workdays", "weekly"}},
						"after_seconds": map[string]any{"type": "integer", "description": "For kind=after: delay in whole seconds ≥1."},
						"every_seconds": map[string]any{"type": "integer", "description": "For kind=every: interval ≥60."},
						"at":            map[string]any{"type": "string", "description": "For kind=at: RFC3339 or 'YYYY-MM-DD HH:mm[:ss]'."},
						"time":          map[string]any{"type": "string", "description": "For daily/workdays/weekly: local HH:mm or HH:mm:ss."},
						"time_zone":     map[string]any{"type": "string", "description": "IANA zone for at/daily/workdays/weekly."},
						"weekdays":      map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "ISO weekdays 1–7 for weekly."},
					},
					"required": []string{"prompt", "kind"},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolDef{
				Name:        "schedule_list",
				Description: "List retained reminders for this Session (active and inactive).",
				Parameters: map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolDef{
				Name: "schedule_update",
				Description: "Update an active reminder's title, prompt, and/or next scheduled_at (RFC3339). " +
					"For every rules, every_seconds may also change (≥60).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":            map[string]any{"type": "string"},
						"title":         map[string]any{"type": "string"},
						"prompt":        map[string]any{"type": "string"},
						"scheduled_at":  map[string]any{"type": "string", "description": "RFC3339 future instant."},
						"every_seconds": map[string]any{"type": "integer"},
					},
					"required": []string{"id"},
				},
			},
		},
		{
			Type: "function",
			Function: llm.ToolDef{
				Name:        "schedule_delete",
				Description: "Delete a reminder and its delivery history by id.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id": map[string]any{"type": "string"},
					},
					"required": []string{"id"},
				},
			},
		},
	}
}

func (a *app) mountScheduleTools(runners map[string]func(ctx context.Context, argsJSON string) (string, bool), mutating map[string]bool, sessionID string) []llm.ToolSpec {
	if a.sched == nil || !a.enabledTool("schedule") {
		return nil
	}
	specs := scheduleToolSpecs()
	runners["schedule_create"] = func(_ context.Context, argsJSON string) (string, bool) {
		return a.scheduleCreateTool(sessionID, argsJSON)
	}
	runners["schedule_list"] = func(_ context.Context, argsJSON string) (string, bool) {
		return a.scheduleListTool(sessionID)
	}
	runners["schedule_update"] = func(_ context.Context, argsJSON string) (string, bool) {
		return a.scheduleUpdateTool(argsJSON)
	}
	runners["schedule_delete"] = func(_ context.Context, argsJSON string) (string, bool) {
		return a.scheduleDeleteTool(argsJSON)
	}
	mutating["schedule_create"] = true
	mutating["schedule_update"] = true
	mutating["schedule_delete"] = true
	return specs
}

func (a *app) scheduleCreateTool(sessionID, argsJSON string) (string, bool) {
	var body struct {
		Title        string `json:"title"`
		Prompt       string `json:"prompt"`
		Kind         string `json:"kind"`
		AfterSeconds int    `json:"after_seconds"`
		EverySeconds int    `json:"every_seconds"`
		At           string `json:"at"`
		Time         string `json:"time"`
		TimeZone     string `json:"time_zone"`
		Weekdays     []int  `json:"weekdays"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &body); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	task, err := a.sched.Create(sessionID, body.Title, body.Prompt, body.Kind, scheduleCreateOpts{
		AfterSeconds: body.AfterSeconds,
		EverySeconds: body.EverySeconds,
		At:           body.At,
		Time:         body.Time,
		TimeZone:     body.TimeZone,
		Weekdays:     body.Weekdays,
	})
	if err != nil {
		return "error: " + err.Error(), true
	}
	b, _ := json.Marshal(map[string]any{
		"id": task.ID, "title": task.Title, "kind": task.Kind,
		"status": task.Status, "scheduled_at": task.ScheduledAt,
		"frequency": scheduleFrequency(task),
	})
	return string(b), false
}

func (a *app) scheduleListTool(sessionID string) (string, bool) {
	var rows []map[string]any
	for _, t := range a.sched.List() {
		if t.SessionID != sessionID {
			continue
		}
		rows = append(rows, map[string]any{
			"id": t.ID, "title": t.Title, "kind": t.Kind, "status": t.Status,
			"scheduled_at": t.ScheduledAt, "prompt": t.Prompt,
			"frequency": scheduleFrequency(t),
		})
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	b, _ := json.Marshal(rows)
	return string(b), false
}

func (a *app) scheduleUpdateTool(argsJSON string) (string, bool) {
	var body struct {
		ID           string `json:"id"`
		Title        string `json:"title"`
		Prompt       string `json:"prompt"`
		ScheduledAt  string `json:"scheduled_at"`
		EverySeconds int    `json:"every_seconds"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &body); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	var at time.Time
	if strings.TrimSpace(body.ScheduledAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(body.ScheduledAt))
		if err != nil {
			return "error: scheduled_at must be RFC3339", true
		}
		at = parsed
	}
	task, err := a.sched.UpdateTiming(body.ID, at, body.Title, body.Prompt, body.EverySeconds)
	if err != nil {
		return "error: " + err.Error(), true
	}
	b, _ := json.Marshal(map[string]any{
		"id": task.ID, "title": task.Title, "status": task.Status,
		"scheduled_at": task.ScheduledAt, "frequency": scheduleFrequency(task),
	})
	return string(b), false
}

func (a *app) scheduleDeleteTool(argsJSON string) (string, bool) {
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &body); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	if !a.sched.Delete(strings.TrimSpace(body.ID)) {
		return "error: task not found", true
	}
	return fmt.Sprintf(`{"deleted":%q}`, body.ID), false
}
