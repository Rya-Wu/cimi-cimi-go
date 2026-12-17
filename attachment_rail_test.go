package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func stageChips(a *app, n int) {
	a.pendingFiles = nil
	for i := 0; i < n; i++ {
		a.pendingFiles = append(a.pendingFiles, pendingAttachment{Name: string(rune('a'+i)) + ".txt"})
	}
}

func TestAttachmentRailPages(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	stageChips(a, 2)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	tt.Frame()
	if tt.HasText("向右滚动附件") || tt.HasText("向左滚动附件") || !tt.HasText("待发送附件") {
		t.Fatalf("short rail arrows=%v texts include pending=%v max=%v", tt.HasText("向右滚动附件"), tt.HasText("待发送附件"), a.attachScroll.MaxX)
	}

	stageChips(a, 12)
	a.attachRailLive = false
	a.attachShown = 0
	a.attachScroll.X = 0
	tt.Frame()
	tt.Frame()
	if !tt.HasText("向右滚动附件") || tt.HasText("向左滚动附件") {
		t.Fatalf("overflow start: left=%v right=%v x=%v max=%v", tt.HasText("向左滚动附件"), tt.HasText("向右滚动附件"), a.attachScroll.X, a.attachScroll.MaxX)
	}
	before := a.attachScroll.X
	beforeMax := a.attachScroll.MaxX
	tt.Click("向右滚动附件")
	tt.Frame()
	if !tt.HasText("向左滚动附件") || a.attachScroll.X <= before {
		t.Fatalf("page right: left=%v x=%v max=%v", tt.HasText("向左滚动附件"), a.attachScroll.X, a.attachScroll.MaxX)
	}
	step := a.attachScroll.X - before
	content := attachmentContentWidth(len(a.pendingFiles))
	view := content - beforeMax
	want := view - 64
	if want < 200 {
		want = 200
	}
	if a.attachScroll.X < beforeMax-1 && step != want {
		t.Fatalf("step %v want %v view %v content %v beforeMax %v max %v", step, want, view, content, beforeMax, a.attachScroll.MaxX)
	}

	mid := a.attachScroll.X
	a.pendingFiles = a.pendingFiles[:len(a.pendingFiles)-1]
	tt.Frame()
	if a.attachScroll.X != mid && a.attachScroll.X != a.attachScroll.MaxX {
		t.Fatalf("remove kept scroll: x=%v mid=%v max=%v", a.attachScroll.X, mid, a.attachScroll.MaxX)
	}

	a.pendingFiles = append(a.pendingFiles, pendingAttachment{Name: "z.txt"})
	tt.Frame()
	tt.Frame()
	if tt.HasText("向右滚动附件") || !tt.HasText("向左滚动附件") {
		t.Fatalf("new chip reveals the end: left=%v right=%v x=%v max=%v", tt.HasText("向左滚动附件"), tt.HasText("向右滚动附件"), a.attachScroll.X, a.attachScroll.MaxX)
	}
	tt.Click("向左滚动附件")
	tt.Frame()
	if !tt.HasText("向右滚动附件") || a.attachScroll.X >= a.attachScroll.MaxX-1 {
		t.Fatalf("page left: right=%v x=%v max=%v", tt.HasText("向右滚动附件"), a.attachScroll.X, a.attachScroll.MaxX)
	}
}
