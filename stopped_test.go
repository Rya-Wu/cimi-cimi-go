package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStoppedTurnLabel(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "停止")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{{id: 1, role: "assistant", text: "写到一半", done: true, stopped: true}}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("用户已取消") || !tt.HasText("写到一半") {
		t.Fatalf("label: %v", tt.Texts())
	}
	a.msgs = nil
	a.applyEvent(&a.msgs, Event{Kind: "assistant", Data: map[string]any{"message": map[string]any{"role": "assistant", "content": "再写一点"}}})
	a.applyEvent(&a.msgs, Event{Kind: "stopped"})
	if len(a.msgs) != 1 || !a.msgs[0].stopped || a.errText != "" {
		t.Fatalf("replay stopped=%v err=%q n=%d", len(a.msgs) == 1 && a.msgs[0].stopped, a.errText, len(a.msgs))
	}
}

func TestCanceledErrorReplaysAsUserCanceled(t *testing.T) {
	a := newTestApp(t)
	a.applyEvent(&a.msgs, Event{Kind: "assistant", Data: map[string]any{"message": map[string]any{"role": "assistant", "content": "半句"}}})
	a.applyEvent(&a.msgs, Event{Kind: "error", Data: map[string]any{"text": "llm: Post \"https://x\": context canceled"}})
	if len(a.msgs) != 1 || !a.msgs[0].stopped || a.errText != "" {
		t.Fatalf("n=%d err=%q", len(a.msgs), a.errText)
	}
}
