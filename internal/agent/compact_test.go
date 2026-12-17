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

func sseDelta(content string) string {
	b, _ := json.Marshal(content)
	return `data: {"choices":[{"delta":{"content":` + string(b) + `}}]}` + "\n\ndata: [DONE]\n\n"
}

func TestPrepareContextCompactsBeforeReply(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(string(body), "请把以下") {
			_, _ = io.WriteString(w, sseDelta("摘要"))
			return
		}
		_, _ = io.WriteString(w, sseDelta("回答"))
	}))
	defer srv.Close()
	big := strings.Repeat("历史", 4000)
	ag := &Agent{
		Client:    llm.New(srv.URL, "sk-test"),
		Model:     "deepseek-chat",
		CompactAt: 100,
		History: []llm.Message{
			{Role: "user", Content: big},
			{Role: "assistant", Content: big},
		},
	}
	var status string
	var summary string
	err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "继续写诗"}, Callbacks{
		OnStatus:    func(s string) { status = s },
		OnCompacted: func(s string) { summary = s },
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || summary != "摘要" || status != "思考中…" {
		t.Fatalf("calls=%d summary=%q status=%q", calls.Load(), summary, status)
	}
	if len(ag.History) != 2 || !strings.Contains(ag.History[0].Content, "摘要") || ag.History[1].Content != "回答" {
		t.Fatalf("history %+v", ag.History)
	}
}

func TestShortHistorySkipsCompact(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sseDelta("回答"))
	}))
	defer srv.Close()
	ag := &Agent{Client: llm.New(srv.URL, "sk-test"), Model: "deepseek-chat", CompactAt: 100_000}
	if err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "你好"}, Callbacks{}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestOverflowCompactsThenAnswers(t *testing.T) {
	var overflowed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "请把以下") {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, sseDelta("摘要"))
			return
		}
		if !overflowed.Swap(true) {
			http.Error(w, `{"error":{"message":"maximum context length exceeded"}}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sseDelta("回答"))
	}))
	defer srv.Close()
	ag := &Agent{
		Client: llm.New(srv.URL, "sk-test"),
		Model:  "deepseek-chat",
		History: []llm.Message{
			{Role: "user", Content: "旧任务"},
			{Role: "assistant", Content: "旧回复"},
		},
	}
	err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "继续"}, Callbacks{})
	if err != nil {
		t.Fatal(err)
	}
	if len(ag.History) < 2 || !strings.HasPrefix(ag.History[0].Content, "[历史已压缩]") || ag.History[len(ag.History)-1].Content != "回答" {
		t.Fatalf("history %+v", ag.History)
	}
}
