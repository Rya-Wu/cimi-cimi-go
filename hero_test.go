package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEmptySessionUsesHero(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "空会话")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, want := range []string{"Cimi Harness", "Everyone, AI Native"} {
		if !tt.HasText(want) {
			t.Fatalf("hero missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("选择工作区") || tt.HasText("选择 Agent 预设") {
		t.Fatalf("composer must not show workspace/preset under the input: %v", tt.Texts())
	}
	if tt.HasText("预览版") {
		t.Fatalf("hero still shows 预览版: %v", tt.Texts())
	}
	title, _ := tt.Find("Cimi Harness")
	slogan, _ := tt.Find("Everyone, AI Native")
	if d := (title.X + title.W/2) - (slogan.X + slogan.W/2); d > 1 || d < -1 {
		t.Fatalf("slogan not centered under title: title=%+v slogan=%+v", title, slogan)
	}
	if mid := title.Y + title.H/2; mid < 800*0.25 {
		t.Fatalf("hero sits at the top (title y=%v)", title.Y)
	}
	if tt.HasText("会话已就绪") || tt.HasText("在下方输入第一条消息开始。") {
		t.Fatalf("old empty state: %v", tt.Texts())
	}
	a.msgs = []*uiMsg{{id: 1, role: "user", text: "已经开口", done: true}}
	tt.Frame()
	if tt.HasText("Everyone, AI Native") {
		t.Fatalf("hero stayed after the first message: %v", tt.Texts())
	}
	if !tt.HasText("已经开口") {
		t.Fatalf("message missing: %v", tt.Texts())
	}
}
