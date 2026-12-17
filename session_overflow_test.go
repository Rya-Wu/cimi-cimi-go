package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func seedFoldedSessions(t *testing.T, a *app, n int) []*Session {
	t.Helper()
	out := make([]*Session, n)
	for i := 0; i < n; i++ {
		ses, err := a.store.New(a.cfg.WorkDir, "标准", fmt.Sprintf("折叠 %02d", i))
		if err != nil {
			t.Fatal(err)
		}
		writeSessionUpdated(t, ses, time.Now().Add(-time.Duration(i)*time.Minute), false)
		out[i] = ses
	}
	return out
}

func TestSessionOverflow(t *testing.T) {
	a := newTestApp(t)
	seedFoldedSessions(t, a, 8)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("折叠 04") || tt.HasText("折叠 05") || !tt.HasText("展开其余 3 个会话") {
		t.Fatalf("collapsed: %v", tt.Texts())
	}
	if err := tt.Click("展开其余 3 个会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("折叠 07") || !tt.HasText("收起") {
		t.Fatalf("expanded: %v", tt.Texts())
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("折叠 05") || !tt.HasText("展开其余 3 个会话") {
		t.Fatalf("collapsed again: %v", tt.Texts())
	}

	a.setGroupMode("flat")
	tt.Frame()
	if !tt.HasText("折叠 07") || tt.HasText("展开其余 3 个会话") {
		t.Fatalf("flat list: %v", tt.Texts())
	}
}

func TestSessionOverflowStepsAndCurrent(t *testing.T) {
	a := newTestApp(t)
	sessions := seedFoldedSessions(t, a, 11)
	current := sessions[6]
	a.selectedID = current.Meta.ID
	a.loadedID = current.Meta.ID
	a.ses = current
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("折叠 06") || tt.HasText("折叠 07") || !tt.HasText("展开其余 4 个会话") {
		t.Fatalf("current raises watermark: %v", tt.Texts())
	}
	if err := tt.Click("展开其余 4 个会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("折叠 10") || !tt.HasText("收起") {
		t.Fatalf("four remaining expands all: %v", tt.Texts())
	}

	late := make([]*SessionMeta, 51)
	for i := range late {
		late[i] = &SessionMeta{ID: fmt.Sprintf("id-%02d", i), Title: fmt.Sprintf("远 %02d", i)}
	}
	a.selectedID = late[50].ID
	if got := a.requiredWatermark(late); got != sessionWatermarkBase {
		t.Fatalf("past fifty stays %d, got %d", sessionWatermarkBase, got)
	}
	a.selectedID = late[49].ID
	if got := a.requiredWatermark(late); got != 50 {
		t.Fatalf("fiftieth current watermark %d", got)
	}

	a = newTestApp(t)
	seedFoldedSessions(t, a, 11)
	tt = ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("展开其余 6 个会话") || tt.HasText("折叠 05") {
		t.Fatalf("eleven collapsed: %v", tt.Texts())
	}
	if err := tt.Click("展开其余 6 个会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("折叠 09") || tt.HasText("折叠 10") || !tt.HasText("展开其余 1 个会话") {
		t.Fatalf("step: %v", tt.Texts())
	}
}
