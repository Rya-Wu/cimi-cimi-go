package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"mygo-harness/internal/llm"
)

// dreamOp is one change a background dream pass applies to a markdown file.
type dreamOp struct {
	Op   string `json:"op"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type dreamOps struct {
	User      []dreamOp `json:"user"`
	Workspace []dreamOp `json:"workspace"`
}

// shouldDream reports whether a finished turn learned something worth
// consolidating. A greeting with no tool call and no remember-request stays quiet.
func shouldDream(history []llm.Message) bool {
	idx := -1
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != "user" {
			continue
		}
		text := strings.TrimSpace(history[i].Content)
		if strings.HasPrefix(text, "The tool call failed") ||
			strings.HasPrefix(text, "Stop. You are looping") ||
			strings.HasPrefix(text, "Repeated tool call") ||
			strings.HasPrefix(text, "You are repeating") ||
			strings.HasPrefix(text, "You have called ") {
			continue
		}
		idx = i
		break
	}
	if idx < 0 {
		return false
	}
	user := history[idx].Content
	lower := strings.ToLower(user)
	if strings.Contains(user, "记住") || strings.Contains(user, "记得") || strings.Contains(lower, "remember") {
		return true
	}
	for _, m := range history[idx+1:] {
		if m.Role == "tool" {
			return true
		}
	}
	return false
}

func dreamTranscript(history []llm.Message) string {
	idx := 0
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" {
			text := strings.TrimSpace(history[i].Content)
			if strings.HasPrefix(text, "The tool call failed") || strings.HasPrefix(text, "Stop. You are looping") || strings.HasPrefix(text, "Repeated tool call") || strings.HasPrefix(text, "You are repeating") || strings.HasPrefix(text, "You have called ") {
				continue
			}
			idx = i
			break
		}
	}
	var b strings.Builder
	for _, m := range history[idx:] {
		switch m.Role {
		case "user":
			b.WriteString("用户: ")
			b.WriteString(trimDream(m.Content, 1000))
		case "assistant":
			b.WriteString("助手: ")
			b.WriteString(trimDream(m.Content, 800))
			for _, tc := range m.ToolCalls {
				b.WriteString("\n调用 ")
				b.WriteString(tc.Function.Name)
				b.WriteString(" ")
				b.WriteString(trimDream(tc.Function.Arguments, 240))
			}
		case "tool":
			b.WriteString("工具结果: ")
			b.WriteString(trimDream(m.Content, 300))
		default:
			continue
		}
		b.WriteByte('\n')
	}
	return trimDream(b.String(), 8000)
}

func trimDream(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

const dreamPrompt = "You update Cimi Harness memory after a finished turn. Reply with one JSON object and nothing else:\n" +
	"{\"user\":[{\"op\":\"add\"|\"forget\",\"kind\":\"profile\"|\"habit\"|\"machine\",\"text\":\"...\"}],\"workspace\":[{\"op\":\"add\"|\"forget\",\"kind\":\"project\",\"text\":\"...\"}]}\n" +
	"Add a durable preference the user stated, or a machine or project fact a tool in this turn verified. Forget a fact the user retracted. " +
	"Do not store secrets, one-off task progress, or guesses. Each text stays under 200 characters, in the user's language. " +
	"If nothing should change, return empty arrays.\n\n"

func parseDreamOps(raw string) (dreamOps, error) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "{"); i >= 0 {
		if j := strings.LastIndex(raw, "}"); j > i {
			raw = raw[i : j+1]
		}
	}
	var ops dreamOps
	err := json.Unmarshal([]byte(raw), &ops)
	return ops, err
}

func applyDreamOps(dataDir, workspace string, ops dreamOps) error {
	if err := applyOneMemory(userMemoryPath(dataDir), "用户记忆", "", ops.User, []string{"profile", "habit", "machine"}); err != nil {
		return err
	}
	if workspace == "" {
		return nil
	}
	return applyOneMemory(workspaceMemoryPath(dataDir, workspace), "工作区记忆", workspace, ops.Workspace, []string{"project"})
}

func applyOneMemory(path, title, workspace string, ops []dreamOp, allowed []string) error {
	if len(ops) == 0 {
		return nil
	}
	memoryMu.Lock()
	defer memoryMu.Unlock()
	doc := loadMemoryFile(path)
	changed := false
	for _, op := range ops {
		kind := canonMemoryKind(op.Kind)
		if kind == "" || !memoryKindAllowed(kind, allowed) {
			continue
		}
		text, err := limitMemoryText(op.Text)
		if err != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(op.Op)) {
		case "add":
			exists := false
			for _, item := range doc.Bullets {
				if item.Kind == kind && item.Text == text {
					exists = true
					break
				}
			}
			if exists || len(doc.Bullets) >= memoryMaxItems {
				continue
			}
			doc.Bullets = append(doc.Bullets, memoryBullet{Kind: kind, Text: text})
			changed = true
		case "forget":
			next := make([]memoryBullet, 0, len(doc.Bullets))
			for _, item := range doc.Bullets {
				if item.Kind == kind && item.Text == text {
					changed = true
					continue
				}
				next = append(next, item)
			}
			doc.Bullets = next
		}
	}
	if !changed {
		return nil
	}
	return saveMemoryFile(path, title, workspace, doc)
}

func runDream(ctx context.Context, client *llm.Client, model, dataDir, workspace string, history []llm.Message) error {
	if client == nil || strings.TrimSpace(model) == "" {
		return nil
	}
	var b strings.Builder
	b.WriteString(dreamPrompt)
	b.WriteString("Existing user memory:\n")
	if body := memoryMarkdown(userMemoryPath(dataDir)); body != "" {
		b.WriteString(body)
	} else {
		b.WriteString("(empty)")
	}
	b.WriteString("\n\nExisting workspace memory:\n")
	if workspace != "" {
		if body := memoryMarkdown(workspaceMemoryPath(dataDir, workspace)); body != "" {
			b.WriteString(body)
		} else {
			b.WriteString("(empty)")
		}
	} else {
		b.WriteString("(no workspace)")
	}
	b.WriteString("\n\nTurn:\n")
	b.WriteString(dreamTranscript(history))
	msg, err := client.Chat(ctx, llm.Request{
		Model:       model,
		Messages:    []llm.Message{{Role: "user", Content: b.String()}},
		Temperature: 0.2,
	}, llm.StreamHandler{})
	if err != nil {
		return err
	}
	ops, err := parseDreamOps(msg.Content)
	if err != nil {
		return err
	}
	return applyDreamOps(dataDir, workspace, ops)
}

// startDream consolidates one finished turn without blocking the UI.
// The model call and the file write both run on a background goroutine.
func (a *app) startDream(workspace string, history []llm.Message) {
	if a == nil || !a.dreamOn || !shouldDream(history) {
		return
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return
	}
	hist := append([]llm.Message(nil), history...)
	client := llm.New(a.cfg.BaseURL, a.cfg.APIKey)
	model := a.effectiveModel()
	dataDir := a.dataDir
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_ = runDream(ctx, client, model, dataDir, workspace, hist)
	}()
}
