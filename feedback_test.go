package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMessageFeedbackDialog(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "反馈")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{{id: 1, role: "assistant", text: "回答", done: true}}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	if err := tt.Click("好的回答"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"提交反馈", "反馈分类", "任务结果", "指令理解与遵循", "产品功能与交互", "稳定性和速度", "资源使用与费用", "安全隐私与权限", "其他", "反馈详情", "提交"} {
		if !tt.HasText(want) {
			t.Fatalf("dialog missing %q", want)
		}
	}
	if err := tt.Click("任务结果"); err != nil {
		t.Fatal(err)
	}
	a.feedbackNote = "结果偏了"
	tt.Frame()
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.msgs[0].feedback != "positive" || !tt.HasText("感谢你的反馈") || !tt.HasText("取消标记") {
		t.Fatalf("recorded: %q toast=%q", a.msgs[0].feedback, a.feedbackToast)
	}
	if err := tt.Click("取消标记"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.msgs[0].feedback != "" || !tt.HasText("好的回答") {
		t.Fatalf("retracted: %q", a.msgs[0].feedback)
	}

	a.composeMode = "feedback"
	a.input = "太慢了"
	a.send()
	tt.Frame()
	if !a.feedbackOpen || a.feedbackNote != "太慢了" || !tt.HasText("提交反馈") {
		t.Fatalf("session dialog: open=%v note=%q", a.feedbackOpen, a.feedbackNote)
	}
	a.feedbackNote = strings.Repeat("长", 1025)
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("描述太长，请缩短后再提交") || !a.feedbackOpen {
		t.Fatalf("overlong: open=%v toast=%q", a.feedbackOpen, a.feedbackToast)
	}
}
