package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func TestQueueShowsSendingThenAdmits(t *testing.T) {
	a := newTestApp(t)
	a.busy = true
	a.ag = &agent.Agent{}
	a.input = "稍后发出"
	var notes int
	noteQueueSendingHook = func() { notes++ }
	t.Cleanup(func() { noteQueueSendingHook = nil })
	a.enqueueDraft(a.input)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if notes == 0 || len(a.sendQueue) != 1 || a.sendQueue[0].sending || a.sendQueue[0].text != "稍后发出" {
		t.Fatalf("admit notes=%d queue=%#v", notes, a.sendQueue)
	}
	if !tt.HasText("稍后发出") {
		t.Fatalf("row: %v", tt.Texts())
	}

	notes = 0
	a.sendQueue = []queuedMessage{{text: "甲", sending: true, admitGen: 0}, {text: "乙"}}
	a.queueExpanded = false
	tt.Frame()
	if notes == 0 || !tt.HasText("2 条排队消息") || a.sendQueue[0].sending {
		t.Fatalf("collapsed notes=%d sending=%v texts=%v", notes, a.sendQueue[0].sending, tt.Texts())
	}
}
