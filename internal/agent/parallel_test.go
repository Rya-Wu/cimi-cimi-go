package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mygo-harness/internal/llm"
)

func TestIndependentToolsRunTogether(t *testing.T) {
	var mu sync.Mutex
	current, max := 0, 0
	run := func(context.Context, string) (string, bool) {
		mu.Lock()
		current++
		if current > max {
			max = current
		}
		mu.Unlock()
		time.Sleep(180 * time.Millisecond)
		mu.Lock()
		current--
		mu.Unlock()
		return "done", false
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		if n == 1 {
			_, _ = io.WriteString(w, sseTwoTools("slow_a", "slow_b"))
			return
		}
		_, _ = io.WriteString(w, sseDelta("好的"))
	}))
	defer srv.Close()
	ag := &Agent{
		Client: llm.New(srv.URL, "sk-test"),
		Model:  "deepseek-chat",
		PackageTools: map[string]func(context.Context, string) (string, bool){
			"slow_a": run,
			"slow_b": run,
		},
	}
	start := time.Now()
	if err := ag.RunMessage(context.Background(), llm.Message{Role: "user", Content: "构建两个仓库"}, Callbacks{}); err != nil {
		t.Fatal(err)
	}
	if max < 2 {
		t.Fatalf("tools did not overlap, max in flight %d", max)
	}
	if time.Since(start) > 350*time.Millisecond {
		t.Fatalf("ran too slowly: %s", time.Since(start))
	}
	var got []string
	for _, m := range ag.History {
		if m.Role == "tool" {
			got = append(got, m.ToolCallID+":"+m.Content)
		}
	}
	if len(got) != 2 || got[0] != "call_a:done" || got[1] != "call_b:done" {
		t.Fatalf("order %+v", got)
	}
}

func sseTwoTools(a, b string) string {
	payload, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"delta": map[string]any{
			"tool_calls": []any{
				map[string]any{"index": 0, "id": "call_a", "type": "function", "function": map[string]any{"name": a, "arguments": "{}"}},
				map[string]any{"index": 1, "id": "call_b", "type": "function", "function": map[string]any{"name": b, "arguments": "{}"}},
			},
		}}},
	})
	return "data: " + string(payload) + "\n\ndata: [DONE]\n\n"
}
