package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// longSession builds turns of a coding session: reasoning, three tool calls
// and a Markdown answer with a code block.
func longSession(turns int) []*uiMsg {
	var msgs []*uiMsg
	id := 0
	add := func(m *uiMsg) { id++; m.id = id; m.done = true; msgs = append(msgs, m) }
	answer := strings.Repeat("这是一段较长的回答，解释了修改的原因和影响范围。", 12) +
		"\n\n```go\nfunc Login(ctx context.Context) error {\n\treturn pool.GetContext(ctx)\n}\n```\n\n- 第一点\n- 第二点\n"
	for i := 0; i < turns; i++ {
		add(&uiMsg{role: "user", text: fmt.Sprintf("第 %d 个问题：帮我看看登录模块", i)})
		add(&uiMsg{role: "assistant", reasoning: strings.Repeat("思考内容。", 40)})
		add(&uiMsg{role: "tool", tool: &toolView{id: fmt.Sprintf("r%d", i), name: "read_file", args: `{"path":"auth/login.go"}`, result: strings.Repeat("line of code\n", 80)}})
		add(&uiMsg{role: "tool", tool: &toolView{id: fmt.Sprintf("b%d", i), name: "bash", args: `{"command":"go test ./..."}`, result: strings.Repeat("ok  pkg 0.1s\n", 30)}})
		add(&uiMsg{role: "tool", tool: &toolView{id: fmt.Sprintf("e%d", i), name: "edit_file",
			args: `{"path":"auth/login.go","old_string":"a\nb\n","new_string":"a\nc\nd\n"}`, result: "ok"}})
		add(&uiMsg{role: "assistant", text: answer})
	}
	return msgs
}

// TestPerfLongSession reports frame times and heap for a long session. It
// runs only with CIMI_PERF=1.
func TestPerfLongSession(t *testing.T) {
	if os.Getenv("CIMI_PERF") == "" {
		t.Skip("set CIMI_PERF=1")
	}
	sizes := []int{50, 300}
	if os.Getenv("CIMI_PERF_STREAM_ONLY") != "" {
		sizes = []int{50}
	}
	for _, turns := range sizes {
		a := newTestApp(t)
		ses, err := a.store.New(a.cfg.WorkDir, "标准", "性能")
		if err != nil {
			t.Fatal(err)
		}
		a.ses, a.loadedID, a.selectedID, a.page = ses, ses.Meta.ID, ses.Meta.ID, "chat"
		a.msgs = longSession(turns)
		a.nextID = len(a.msgs)
		tt := ui.NewTester(a.view, 1400, 900)
		start := time.Now()
		tt.Frame()
		first := time.Since(start)
		for i := 0; i < 5; i++ {
			tt.Frame()
		}
		idle := timeFrames(tt, 30, nil)
		// streaming: the newest turn grows a few characters per frame
		a.busy = true
		live := &uiMsg{id: a.nextID + 1, role: "assistant"}
		a.msgs = append(a.msgs, &uiMsg{id: a.nextID + 2, role: "user", text: "继续", done: true}, live)
		stream := timeFrames(tt, 60, func() { live.text += "流式输出的新内容，" })
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		t.Logf("turns=%d msgs=%d first=%v idle=%v/frame stream=%v/frame heap=%dMB",
			turns, len(a.msgs), first.Round(time.Millisecond), idle, stream, ms.HeapAlloc>>20)
	}
}

func timeFrames(tt *ui.Tester, n int, before func()) time.Duration {
	start := time.Now()
	for i := 0; i < n; i++ {
		if before != nil {
			before()
		}
		tt.Frame()
	}
	return (time.Since(start) / time.Duration(n)).Round(100 * time.Microsecond)
}
