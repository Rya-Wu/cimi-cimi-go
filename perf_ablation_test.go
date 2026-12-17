package main

import (
	"os"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestPerfAblationStream isolates what makes streaming frames slow.
// Run with CIMI_PERF=1.
func TestPerfAblationStream(t *testing.T) {
	if os.Getenv("CIMI_PERF") == "" {
		t.Skip("set CIMI_PERF=1")
	}
	cases := []struct {
		name   string
		turns  int
		animate bool
		grow   bool
		busy   bool
	}{
		{name: "idle_folded_50", turns: 50},
		{name: "idle_folded_300", turns: 300},
		{name: "stream_grow_anim_50", turns: 50, animate: true, grow: true, busy: true},
		{name: "stream_grow_plain_50", turns: 50, grow: true, busy: true},
		{name: "stream_static_anim_50", turns: 50, animate: true, busy: true},
		{name: "stream_grow_anim_0hist", turns: 0, animate: true, grow: true, busy: true},
		{name: "stream_grow_anim_300", turns: 300, animate: true, grow: true, busy: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			ses, err := a.store.New(a.cfg.WorkDir, "标准", "性能")
			if err != nil {
				t.Fatal(err)
			}
			a.ses, a.loadedID, a.selectedID, a.page = ses, ses.Meta.ID, ses.Meta.ID, "chat"
			a.msgs = longSession(tc.turns)
			a.nextID = len(a.msgs)
			a.busy = tc.busy
			var live *uiMsg
			if tc.busy {
				live = &uiMsg{id: a.nextID + 1, role: "assistant", done: !tc.animate}
				if !tc.grow {
					live.text = "流式输出的新内容，流式输出的新内容，流式输出的新内容，"
				}
				a.msgs = append(a.msgs,
					&uiMsg{id: a.nextID + 2, role: "user", text: "继续", done: true},
					live,
				)
			}
			tt := ui.NewTester(a.view, 1400, 900)
			for i := 0; i < 3; i++ {
				tt.Frame()
			}
			n := 40
			start := time.Now()
			for i := 0; i < n; i++ {
				if tc.grow && live != nil {
					live.text += "流式输出的新内容，"
				}
				tt.Frame()
			}
			avg := time.Since(start) / time.Duration(n)
			rows := a.chatRows()
			t.Logf("avg=%v rows=%d msgs=%d textLen=%d", avg.Round(100*time.Microsecond), len(rows), len(a.msgs), textLen(live))
		})
	}
}

func textLen(m *uiMsg) int {
	if m == nil {
		return 0
	}
	return len(m.text)
}

func TestPerfProfileStream(t *testing.T) {
	if os.Getenv("CIMI_PERF") == "" {
		t.Skip("set CIMI_PERF=1")
	}
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "性能")
	if err != nil {
		t.Fatal(err)
	}
	a.ses, a.loadedID, a.selectedID, a.page = ses, ses.Meta.ID, ses.Meta.ID, "chat"
	a.msgs = longSession(50)
	a.nextID = len(a.msgs)
	tt := ui.NewTester(a.view, 1400, 900)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	a.busy = true
	live := &uiMsg{id: a.nextID + 1, role: "assistant"}
	a.msgs = append(a.msgs, &uiMsg{id: a.nextID + 2, role: "user", text: "继续", done: true}, live)
	path := os.TempDir() + "/cimi-stream.pprof"
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for i := 0; i < 60; i++ {
		live.text += "流式输出的新内容，"
		tt.Frame()
	}
	pprof.StopCPUProfile()
	_ = f.Close()
	t.Logf("avg=%v path=%s", (time.Since(start) / 60).Round(100*time.Microsecond), path)
}
