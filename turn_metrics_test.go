package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mygo-harness/internal/llm"
)

func TestTurnMetricsFormatting(t *testing.T) {
	m := turnMetrics{
		promptTokens:     64000,
		completionTokens: 156,
		cacheHitTokens:   61440,
		ttft:             1300 * time.Millisecond,
		decode:           time.Second,
		have:             true,
	}
	if pct, ok := m.contextPercent("deepseek-chat"); !ok || pct != 50 {
		t.Fatalf("context percent = %d ok=%v", pct, ok)
	}
	if s, ok := m.ttftText(); !ok || s != "1.3s" {
		t.Fatalf("ttft = %q ok=%v", s, ok)
	}
	if s, ok := m.tokPerSecText(); !ok || s != "156tok/s" {
		t.Fatalf("tok/s = %q ok=%v", s, ok)
	}
	if s, ok := m.cacheText(); !ok || s != "96%" {
		t.Fatalf("cache = %q ok=%v", s, ok)
	}
	svg := contextRingSVG(50)
	if svg == nil {
		t.Fatal("ring svg nil")
	}
}

func TestAutoCompactAtSeventyPercent(t *testing.T) {
	a := newTestApp(t)
	a.newSession()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"摘要"}}]}`))
	}))
	t.Cleanup(srv.Close)
	a.cfg.BaseURL = srv.URL
	a.ag = a.newAgentFor(a.ses)
	a.pump = newPump(nil)
	a.ag.History = []llm.Message{
		{Role: "user", Content: "a"},
		{Role: "assistant", Content: "b"},
		{Role: "user", Content: "c"},
		{Role: "assistant", Content: "d"},
	}
	if a.cfg.compactAtPercent() != 70 {
		t.Fatalf("default compact threshold %d", a.cfg.compactAtPercent())
	}
	a.metrics = turnMetrics{promptTokens: 60_000, have: true}
	if a.maybeAutoCompact() {
		t.Fatal("60k of 128k should stay under 70%")
	}
	a.metrics.promptTokens = 90_000
	if !a.maybeAutoCompact() || a.status != "压缩历史中…" {
		t.Fatalf("expected auto compact, busy=%v status=%q", a.busy, a.status)
	}
}

func TestModelContextTokens(t *testing.T) {
	if modelContextTokens("deepseek-chat") != 128_000 {
		t.Fatal("chat window")
	}
	if n := modelContextTokens("deepseek-v4-pro"); n != 1_000_000 {
		t.Fatalf("v4 window %d", n)
	}
	hint := windowsShellHintText()
	if !strings.Contains(hint, "pwsh") || !strings.Contains(hint, "$env:NAME") {
		t.Fatal("windows hint should tell the model to skip cd and use write_file")
	}
}

func TestSessionMetricsAverage(t *testing.T) {
	a := newTestApp(t)
	a.newSession()
	id := a.ses.Meta.ID
	a.recordUsageFor(id, llm.Usage{
		PromptTokens: 100, CompletionTokens: 50, PromptCacheHitTokens: 40,
		TTFT: 2 * time.Second, Decode: time.Second,
	})
	a.recordUsageFor(id, llm.Usage{
		PromptTokens: 300, CompletionTokens: 150, PromptCacheHitTokens: 150,
		TTFT: 4 * time.Second, Decode: time.Second,
	})
	if s, ok := a.metrics.tokPerSecText(); !ok || s != "100tok/s" {
		t.Fatalf("tok/s = %q ok=%v", s, ok)
	}
	if s, ok := a.metrics.ttftText(); !ok || s != "3.0s" {
		t.Fatalf("ttft = %q ok=%v", s, ok)
	}
	if s, ok := a.metrics.cacheText(); !ok || s != "48%" {
		t.Fatalf("cache = %q ok=%v", s, ok)
	}
	if pct, ok := a.metrics.contextPercent("deepseek-chat"); !ok || a.metrics.promptTokens != 300 || pct != 0 {
		t.Fatalf("latest prompt %d pct %d ok=%v", a.metrics.promptTokens, pct, ok)
	}
	a.recordUsageFor("other", llm.Usage{
		PromptTokens: 9000, CompletionTokens: 9000, PromptCacheHitTokens: 9000,
		TTFT: time.Second, Decode: time.Second,
	})
	if s, _ := a.metrics.tokPerSecText(); s != "100tok/s" {
		t.Fatalf("foreground polluted: %s", s)
	}
	delete(a.sessionMetrics, id)
	restored := a.metricsView(id)
	if s, ok := restored.tokPerSecText(); !ok || s != "100tok/s" {
		t.Fatalf("reloaded tok/s = %q ok=%v", s, ok)
	}
}
