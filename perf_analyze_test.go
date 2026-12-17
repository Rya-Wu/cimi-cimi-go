package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPerfAnalyze reports the measured causes of jank. CIMI_PERF=1.
func TestPerfAnalyze(t *testing.T) {
	if os.Getenv("CIMI_PERF") == "" {
		t.Skip("set CIMI_PERF=1")
	}

	// --- A: store.List cost vs session count ---
	a := newTestApp(t)
	for n := 1; n <= 80; n *= 2 {
		for len(listMetas(a.store.Root)) < n {
			_, err := a.store.New(a.cfg.WorkDir, "标准", fmt.Sprintf("s-%d", len(listMetas(a.store.Root))))
			if err != nil {
				t.Fatal(err)
			}
		}
		start := time.Now()
		const reps = 50
		var got int
		for i := 0; i < reps; i++ {
			got = len(a.store.List())
		}
		t.Logf("List n=%d avg=%v", got, (time.Since(start) / reps).Round(10*time.Microsecond))
	}

	// --- B: visibleSessions every frame vs cached a.sessions ---
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "主会话")
	if err != nil {
		t.Fatal(err)
	}
	a.ses, a.loadedID, a.selectedID, a.page = ses, ses.Meta.ID, ses.Meta.ID, "chat"
	a.refreshSessions()
	a.msgs = longSession(50)
	tt := ui.NewTester(a.view, 1400, 900)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}

	measure := func(label string, n int, before func()) (avg time.Duration, pending int) {
		pending = 0
		start := time.Now()
		for i := 0; i < n; i++ {
			if before != nil {
				before()
			}
			tt.Frame()
			if tt.FramePending() {
				pending++
			}
		}
		return (time.Since(start) / time.Duration(n)).Round(100 * time.Microsecond), pending
	}

	idle, pIdle := measure("idle", 20, nil)
	t.Logf("frame idle avg=%v pending=%d/%d sessions=%d", idle, pIdle, 20, len(a.sessions))

	a.busy = true
	live := &uiMsg{id: 9001, role: "assistant"}
	a.msgs = append(a.msgs, &uiMsg{id: 9000, role: "user", text: "继续", done: true}, live)
	stream, pStream := measure("stream", 20, func() { live.text += "流式输出的新内容，" })
	t.Logf("frame stream avg=%v pending=%d/%d textLen=%d", stream, pStream, 20, len(live.text))

	// done text: no Animated, no growth
	live.done = true
	live.text = "已经写完的一段回答，用来对照。"
	static, pStatic := measure("static_done", 20, nil)
	t.Logf("frame static_done avg=%v pending=%d/%d", static, pStatic, 20)

	// --- C: chatRows rebuild cost alone ---
	msgs := longSession(300)
	a.msgs = msgs
	start := time.Now()
	const reps = 200
	var rows int
	for i := 0; i < reps; i++ {
		rows = len(a.chatRows())
	}
	t.Logf("chatRows 300turns rows=%d avg=%v", rows, (time.Since(start) / reps).Round(100*time.Nanosecond))

	// --- D: after caching, many sessions must stay interactive ---
	a.refreshSessions()
	live2 := &uiMsg{id: 9101, role: "assistant"}
	a.busy = true
	a.msgs = append(longSession(50),
		&uiMsg{id: 9100, role: "user", text: "继续", done: true},
		live2,
	)
	tt2 := ui.NewTester(a.view, 1400, 900)
	for i := 0; i < 3; i++ {
		tt2.Frame()
	}
	cached, _ := measure("cached_stream", 20, func() { live2.text += "流式输出的新内容，" })
	t.Logf("frame cached_stream sessions=%d avg=%v", len(a.sessions), cached)
	if cached > 80*time.Millisecond {
		t.Fatalf("sidebar cache ineffective: stream avg=%v with %d sessions", cached, len(a.sessions))
	}
}
