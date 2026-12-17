package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func TestQueueDockEditsRemovesAndSteers(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.busy = true
	a.ag = &agent.Agent{}
	a.sendQueue = []queuedMessage{{text: "先做这个"}, {text: "再做那个"}}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if !tt.HasText("2 条排队消息") || tt.HasText("先做这个") {
		t.Fatalf("collapsed: %v", tt.Texts())
	}
	if err := tt.Click("2 条排队消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("先做这个") || !tt.HasText("再做那个") {
		t.Fatalf("expanded: %v", tt.Texts())
	}
	if err := tt.Click("编辑排队消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.queueDraft = "改成这样"
	if err := tt.Click("保存排队消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.sendQueue[0].text != "改成这样" || !tt.HasText("改成这样") {
		t.Fatalf("edited: %#v", a.sendQueue)
	}
	if err := tt.Click("删除排队消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.sendQueue) != 1 || a.sendQueue[0].text != "再做那个" {
		t.Fatalf("removed: %#v", a.sendQueue)
	}
	if err := tt.Click("插话发送"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.sendQueue) != 0 || !a.ag.HasPendingSteer() || !tt.HasText("再做那个") {
		t.Fatalf("steered queue=%#v texts=%v", a.sendQueue, tt.Texts())
	}
}
