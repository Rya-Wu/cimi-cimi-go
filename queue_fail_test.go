package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func TestQueueActionFailures(t *testing.T) {
	a := newTestApp(t)
	a.busy = true
	a.ag = &agent.Agent{}
	a.sendQueue = []queuedMessage{{text: "甲"}}
	a.queueExpanded = true
	a.queueEditing = true
	a.queueEditAt = 0
	a.queueDraft = "改"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	a.sendQueue[0].sending = true
	a.saveQueuedEdit(0)
	tt.Frame()
	if a.errText != "编辑失败：这条消息可能已经开始发送。" || a.sendQueue[0].text != "甲" || a.queueEditing {
		t.Fatalf("edit: err=%q text=%q editing=%v", a.errText, a.sendQueue[0].text, a.queueEditing)
	}
	if !tt.HasText("编辑失败：这条消息可能已经开始发送。") {
		t.Fatalf("edit banner: %v", tt.Texts())
	}

	a.errText = ""
	a.sendQueue[0].sending = true
	a.removeQueued(0)
	if a.errText != "删除失败：这条消息可能已经开始发送。" || len(a.sendQueue) != 1 {
		t.Fatalf("remove: err=%q n=%d", a.errText, len(a.sendQueue))
	}
	a.errText = ""
	a.sendQueue[0].sending = true
	a.steerQueued(0)
	if a.errText != "插话发送失败，请重试。" || len(a.sendQueue) != 1 {
		t.Fatalf("steer: err=%q n=%d", a.errText, len(a.sendQueue))
	}
}
