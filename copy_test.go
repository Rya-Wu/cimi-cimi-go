package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// clickNth clicks the n-th accessible element named name, top to bottom.
func clickNth(t *testing.T, tt *ui.Tester, name string, n int) {
	t.Helper()
	var hits []ui.Rect
	for _, it := range tt.AccessAll() {
		if it.Name == name {
			hits = append(hits, it.Bounds)
		}
	}
	if n >= len(hits) {
		t.Fatalf("%q #%d: found %d, texts=%v", name, n, len(hits), tt.Texts())
	}
	r := hits[n]
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
}

func TestCopyMessageShowsSuccess(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "拷贝测试")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	sent := time.Now()
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "用户原话", done: true, at: sent},
		{id: 2, role: "assistant", text: "助手回答", done: true},
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	clickNth(t, tt, "复制", 0)
	tt.Frame()
	if a.copiedMsg != 1 || !tt.HasText("复制成功") {
		t.Fatalf("user copied: id=%d texts=%v", a.copiedMsg, tt.Texts())
	}
	var copyX, timeX float32
	for _, it := range tt.AccessAll() {
		switch it.Name {
		case "复制成功":
			copyX = it.Bounds.X
		case "发送时间 " + sent.Format("15:04"):
			timeX = it.Bounds.X
		}
	}
	if timeX == 0 || copyX < timeX {
		t.Fatalf("user clock and copy should sit on the right, timeX=%v copyX=%v", timeX, copyX)
	}
	tt.Move(0, 0)
	tt.Frame()
	if a.copiedMsg != 0 || tt.HasText("复制成功") {
		t.Fatalf("check should clear after the row hides: id=%d texts=%v", a.copiedMsg, tt.Texts())
	}
	clickNth(t, tt, "复制", 1)
	tt.Frame()
	if a.copiedMsg != 2 || !tt.HasText("复制成功") {
		t.Fatalf("assistant copied: id=%d texts=%v", a.copiedMsg, tt.Texts())
	}
}
