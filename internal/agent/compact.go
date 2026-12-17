package agent

import (
	"context"
	"errors"
	"strings"

	"mygo-harness/internal/llm"
)

const compactPrompt = "请把以下 agent 对话历史压缩成一份摘要，保留：任务目标、关键决定、涉及的文件路径、执行过的命令、未完成事项，以及用户刚刚提出、尚未完成的请求。直接输出摘要正文。\n\n"

// PrepareContext compacts History before a model request once its estimated
// size reaches CompactAt. A history that is already a single summary is left
// as it is.
func (a *Agent) PrepareContext(ctx context.Context, cb Callbacks) error {
	if a == nil || a.CompactAt <= 0 || a.Client == nil || len(a.History) == 0 || alreadyCompacted(a.History) {
		return nil
	}
	if estimateHistoryTokens(a.History) < a.CompactAt {
		return nil
	}
	return a.CompactNow(ctx, cb)
}

// CompactNow replaces History with one summary message.
func (a *Agent) CompactNow(ctx context.Context, cb Callbacks) error {
	if a == nil || a.Client == nil || len(a.History) == 0 {
		return errors.New("没有可压缩的历史")
	}
	if cb.OnStatus != nil {
		cb.OnStatus("压缩历史中…")
	}
	transcript := historyTranscript(a.History)
	msg, err := a.Client.Chat(ctx, llm.Request{
		Model: a.Model,
		Messages: []llm.Message{{
			Role:    "user",
			Content: compactPrompt + transcript,
		}},
		Temperature: 0.3,
	}, llm.StreamHandler{})
	if err != nil {
		return err
	}
	summary := strings.TrimSpace(msg.Content)
	if summary == "" {
		return errors.New("压缩结果为空")
	}
	a.Compact(summary)
	if cb.OnCompacted != nil {
		cb.OnCompacted(summary)
	}
	return nil
}

func alreadyCompacted(h []llm.Message) bool {
	return len(h) == 1 && strings.HasPrefix(h[0].Content, "[历史已压缩]")
}

func contextOverflow(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "context_length") || strings.Contains(s, "maximum context") || strings.Contains(s, "context length") || strings.Contains(s, "too many tokens") || strings.Contains(s, "prompt is too long")
}

func estimateHistoryTokens(msgs []llm.Message) int {
	n := 0
	for _, m := range msgs {
		n += (len(m.Content)+1)/2 + 4
		for _, tc := range m.ToolCalls {
			n += (len(tc.Function.Name) + len(tc.Function.Arguments) + 1) / 2
		}
	}
	return n
}

func historyTranscript(msgs []llm.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		switch m.Role {
		case "user":
			b.WriteString("用户: " + m.Content + "\n")
		case "assistant":
			b.WriteString("助手: " + m.Content + "\n")
		case "tool":
			text := m.Content
			if len(text) > 200 {
				text = text[:200]
			}
			b.WriteString("工具结果: " + text + "\n")
		}
	}
	return tailText(b.String(), 60000)
}

func tailText(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	s = s[len(s)-maxBytes:]
	for len(s) > 0 && s[0]&0xC0 == 0x80 {
		s = s[1:]
	}
	return s
}
