package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"mygo-harness/internal/llm"
)

func TestFocusNoteNamesTheOriginalRequest(t *testing.T) {
	if got := focusNote(5, "查天气"); got != "" {
		t.Fatalf("early note %q", got)
	}
	if got := focusNote(6, "查天气"); !strings.Contains(got, "查天气") || !strings.Contains(got, "do not keep digging") {
		t.Fatalf("note %q", got)
	}
}

func TestToolFailureContinuesWithHint(t *testing.T) {
	var calls atomic.Int32
	var second string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		n := calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if n == 1 {
			_, _ = io.WriteString(w, sseTool("missing_tool"))
			return
		}
		second = string(body)
		_, _ = io.WriteString(w, sseDelta("好的"))
	}))
	defer srv.Close()
	ag := &Agent{Client: llm.New(srv.URL, "sk-test"), Model: "deepseek-chat"}
	err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "写一首诗"}, Callbacks{})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
	if !strings.Contains(second, "Stay on the user's request: 写一首诗") || !strings.Contains(second, "Try one different approach") {
		t.Fatalf("second request: %s", second)
	}
	if ag.History[len(ag.History)-1].Content != "好的" {
		t.Fatalf("history %+v", ag.History)
	}
}

func TestParallelFailureHintFollowsEveryToolResult(t *testing.T) {
	var calls atomic.Int32
	var second string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		n := calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if n == 1 {
			_, _ = io.WriteString(w, sseTwoTools("bad_tool", "ok_tool"))
			return
		}
		second = string(body)
		_, _ = io.WriteString(w, sseDelta("好的"))
	}))
	defer srv.Close()
	ag := &Agent{
		Client: llm.New(srv.URL, "sk-test"),
		Model:  "deepseek-chat",
		PackageTools: map[string]func(context.Context, string) (string, bool){
			"ok_tool": func(context.Context, string) (string, bool) { return "ok", false },
		},
	}
	if err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "装两个东西"}, Callbacks{}); err != nil {
		t.Fatal(err)
	}
	var req struct {
		Messages []llm.Message `json:"messages"`
	}
	if err := json.Unmarshal([]byte(second), &req); err != nil {
		t.Fatal(err)
	}
	var asst int = -1
	for i, m := range req.Messages {
		if m.Role == "assistant" && len(m.ToolCalls) == 2 {
			asst = i
			break
		}
	}
	if asst < 0 || asst+3 >= len(req.Messages) {
		t.Fatalf("messages %+v", req.Messages)
	}
	if req.Messages[asst+1].Role != "tool" || req.Messages[asst+1].ToolCallID != "call_a" {
		t.Fatalf("first tool %+v", req.Messages[asst+1])
	}
	if req.Messages[asst+2].Role != "tool" || req.Messages[asst+2].ToolCallID != "call_b" {
		t.Fatalf("second tool %+v", req.Messages[asst+2])
	}
	if req.Messages[asst+3].Role != "user" || !strings.Contains(req.Messages[asst+3].Content, "Try one different approach") {
		t.Fatalf("hint %+v", req.Messages[asst+3])
	}
}

func TestRepairMovesHintAfterToolBlock(t *testing.T) {
	ag := &Agent{History: []llm.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", ToolCalls: []llm.ToolCall{
			{ID: "call_a"},
			{ID: "call_b"},
		}},
		{Role: "tool", ToolCallID: "call_a", Content: "error"},
		{Role: "user", Content: "hint"},
		{Role: "tool", ToolCallID: "call_b", Content: "ok"},
	}}
	msgs := ag.requestMessages()
	if len(msgs) != 5 || msgs[2].ToolCallID != "call_a" || msgs[3].ToolCallID != "call_b" || msgs[4].Role != "user" || msgs[4].Content != "hint" {
		t.Fatalf("repaired %+v", msgs)
	}
}

func TestOpenTaskListIsUpdatedBeforeTheAnswer(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		switch n.Add(1) {
		case 1:
			_, _ = io.WriteString(w, sseNamed("todo", `{"todos":[{"content":"搭骨架","status":"in_progress"},{"content":"补测试","status":"pending"}]}`))
		case 2:
			_, _ = io.WriteString(w, sseNamed("check", `{}`))
		case 3:
			_, _ = io.WriteString(w, sseDelta("做完了"))
		case 4:
			_, _ = io.WriteString(w, sseNamed("todo", `{"todos":[{"content":"搭骨架","status":"completed"},{"content":"补测试","status":"completed"}]}`))
		case 5:
			_, _ = io.WriteString(w, sseDelta("全部完成"))
		default:
			t.Errorf("unexpected call %d", n.Load())
			_, _ = io.WriteString(w, sseDelta("全部完成"))
		}
	}))
	defer srv.Close()
	var lists [][]TodoItem
	ag := &Agent{
		Client: llm.New(srv.URL, "sk-test"),
		Model:  "deepseek-chat",
		PackageTools: map[string]func(context.Context, string) (string, bool){
			"check": func(context.Context, string) (string, bool) { return "ok", false },
		},
	}
	err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "搭好并补测试"}, Callbacks{
		OnTodo: func(items []TodoItem) { lists = append(lists, items) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if n.Load() != 5 {
		t.Fatalf("calls=%d", n.Load())
	}
	if len(lists) != 2 || lists[1][0].Status != "completed" || lists[1][1].Status != "completed" {
		t.Fatalf("lists %+v", lists)
	}
	if ag.History[len(ag.History)-1].Content != "全部完成" {
		t.Fatalf("history %+v", ag.History)
	}
}

func sseNamed(name, args string) string {
	payload, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"delta": map[string]any{
			"tool_calls": []any{map[string]any{
				"index": 0, "id": "call_1", "type": "function",
				"function": map[string]any{"name": name, "arguments": args},
			}},
		}}},
	})
	return "data: " + string(payload) + "\n\ndata: [DONE]\n\n"
}

func TestReasoningOnlyDoesNotEndTheTurn(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		switch n.Add(1) {
		case 1:
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"还在想\"}}]}\n\ndata: [DONE]\n\n")
		case 2:
			_, _ = io.WriteString(w, sseDelta("正文到了"))
		default:
			t.Errorf("unexpected call %d", n.Load())
			_, _ = io.WriteString(w, sseDelta("正文到了"))
		}
	}))
	defer srv.Close()
	ag := &Agent{Client: llm.New(srv.URL, "sk-test"), Model: "glm-4.6"}
	if err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "继续做"}, Callbacks{}); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 2 {
		t.Fatalf("calls=%d", n.Load())
	}
	if ag.History[len(ag.History)-1].Content != "正文到了" {
		t.Fatalf("history %+v", ag.History)
	}
}

func TestCheckpointDoesNotEndTheRequest(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		switch n.Add(1) {
		case 1:
			_, _ = io.WriteString(w, sseTool("check"))
		case 2:
			_, _ = io.WriteString(w, sseDelta("第一部分做完了，要不要继续？"))
		case 3:
			_, _ = io.WriteString(w, sseDelta("全部完成"))
		default:
			t.Errorf("unexpected call %d", n.Load())
			_, _ = io.WriteString(w, sseDelta("全部完成"))
		}
	}))
	defer srv.Close()
	ag := &Agent{
		Client: llm.New(srv.URL, "sk-test"),
		Model:  "deepseek-chat",
		PackageTools: map[string]func(context.Context, string) (string, bool){
			"check": func(context.Context, string) (string, bool) { return "ok", false },
		},
	}
	if err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "把三部分都做完"}, Callbacks{}); err != nil {
		t.Fatal(err)
	}
	if n.Load() != 3 {
		t.Fatalf("calls=%d", n.Load())
	}
	if ag.History[len(ag.History)-1].Content != "全部完成" {
		t.Fatalf("history %+v", ag.History)
	}
}

func sseTool(name string) string {
	payload, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"delta": map[string]any{
			"tool_calls": []any{map[string]any{
				"index": 0, "id": "call_1", "type": "function",
				"function": map[string]any{"name": name, "arguments": "{}"},
			}},
		}}},
	})
	return "data: " + string(payload) + "\n\ndata: [DONE]\n\n"
}
