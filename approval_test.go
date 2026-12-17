package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func TestApprovalSitsOnTheToolRow(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "审批")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.page = "chat"
	ch := make(chan agent.Decision, 1)
	a.pending = &pendingApproval{id: "call-1", tool: "bash", args: "rm -rf /tmp/demo", ch: ch}
	a.msgs = []*uiMsg{{
		id:   1,
		role: "tool",
		tool: &toolView{id: "call-1", name: "bash", args: "rm -rf /tmp/demo", running: true},
	}}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	for _, want := range []string{"等待审批", "工具 bash 请求越权执行", "审批详情", "rm -rf /tmp/demo", "拒绝", "允许一次"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if tt.HasText("总是允许") {
		t.Fatal("always-allow is still on the approval row")
	}
	if err := tt.Click("允许一次"); err != nil {
		t.Fatal(err)
	}
	if got := <-ch; got != agent.AllowOnce {
		t.Fatalf("decision %v", got)
	}

	ch = make(chan agent.Decision, 1)
	a.pending = &pendingApproval{id: "call-1", tool: "bash", args: "rm -rf /tmp/demo", ch: ch}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	select {
	case got := <-ch:
		if got != agent.Deny {
			t.Fatalf("escape decision %v", got)
		}
	default:
		t.Fatal("escape did not reject")
	}
}
