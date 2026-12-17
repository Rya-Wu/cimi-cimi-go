package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTrajectoryPageMatchesHarnessChrome(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "只用一个词回复: pong")
	if err != nil {
		t.Fatal(err)
	}
	a.ses, a.loadedID, a.selectedID = ses, ses.Meta.ID, ses.Meta.ID
	a.page = "trajectory"
	a.codeView = false
	ses.AppendEvent("session", map[string]any{"mode": "标准"})
	ses.AppendEvent("user", map[string]any{"text": "只用一个词回复: pong"})
	ses.AppendEvent("assistant", map[string]any{"message": map[string]any{"content": "pong"}})
	ses.AppendEvent("tool", map[string]any{"name": "bash", "result": "ok"})
	ses.AppendEvent("note", map[string]any{"text": "<system-reminder> skills"})
	a.loadTrajectory()
	a.msgs = []*uiMsg{{id: 1, role: "user", text: "只用一个词回复: pong", done: true}}
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	for _, want := range []string{
		"对话", "轨迹", "标准模式", "时长", "轮次", "调用", "输入", "模型", "工具", "第1轮",
		"只用一个词回复: pong", "bash → ok", "会话 · 模式 标准", "<system-reminder> skills",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	if tt.HasText("刷新") {
		t.Fatalf("trajectory toolbar must not show 刷新: %v", tt.Texts())
	}
	// Role-name tags must not appear as exact list labels (stack bar may show 输入/模型/工具).
	exact := map[string]bool{}
	for _, s := range tt.Texts() {
		exact[s] = true
	}
	for _, ban := range []string{"系统", "用户", "上下文"} {
		if exact[ban] {
			t.Fatalf("list must not show role tag %q: %v", ban, tt.Texts())
		}
	}
	// Select the user event by index — Click("…pong") can hit the sidebar title.
	a.trajSel = 1
	a.trajDetailTab = "overview"
	tt.Frame()
	for _, want := range []string{"概述", "预览", "原始内容", "来源", "状态", "已完成", "关闭详情"} {
		if !tt.HasText(want) {
			t.Fatalf("detail missing %q in %v", want, tt.Texts())
		}
	}
	if a.trajSel != 1 {
		t.Fatal("expected selection")
	}
	a.trajSel = -1
	a.trajQuery = "bash"
	tt.Frame()
	if !tt.HasText("bash → ok") {
		t.Fatalf("filter missing bash: %v", tt.Texts())
	}
	if tt.HasText("<system-reminder> skills") || tt.HasText("会话 · 模式 标准") {
		t.Fatalf("filter should hide non-matching rows: %v", tt.Texts())
	}
}

func TestComputeTrajStats(t *testing.T) {
	now := time.Now()
	st := computeTrajStats([]Event{
		{Time: now, Kind: "user"},
		{Time: now.Add(time.Second), Kind: "assistant"},
		{Time: now.Add(2 * time.Second), Kind: "tool"},
		{Time: now.Add(3 * time.Second), Kind: "user"},
	})
	if st.rounds != 2 || st.calls != 1 || st.model != 1 || formatTrajDuration(st.duration) != "3秒" {
		t.Fatalf("%+v dur=%s", st, formatTrajDuration(st.duration))
	}
}

func TestFilteredTrajNewestFirst(t *testing.T) {
	a := newTestApp(t)
	a.traj = []Event{
		{Kind: "session"},
		{Kind: "user", Data: map[string]any{"text": "第一轮"}},
		{Kind: "assistant", Data: map[string]any{"message": map[string]any{"content": "a"}}},
		{Kind: "user", Data: map[string]any{"text": "第二轮"}},
		{Kind: "assistant", Data: map[string]any{"message": map[string]any{"content": "b"}}},
	}
	idx := a.filteredTraj()
	if len(idx) != 5 || idx[0] != 4 || idx[len(idx)-1] != 0 {
		t.Fatalf("filteredTraj = %v, want newest-first ending at session", idx)
	}
	a.trajQuery = "第一轮"
	idx = a.filteredTraj()
	if len(idx) != 1 || idx[0] != 1 {
		t.Fatalf("filtered query = %v", idx)
	}
}
