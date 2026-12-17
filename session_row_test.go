package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestRelativeTimeBuckets(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		ago            time.Duration
		compact, hover string
	}{
		{0, "刚刚", "刚刚"},
		{-time.Hour, "刚刚", "刚刚"},
		{time.Minute - time.Millisecond, "刚刚", "刚刚"},
		{time.Minute, "1分钟", "1分钟前"},
		{5 * time.Minute, "5分钟", "5分钟前"},
		{time.Hour - time.Second, "59分钟", "59分钟前"},
		{time.Hour, "1小时", "1小时前"},
		{3 * time.Hour, "3小时", "3小时前"},
		{24 * time.Hour, "1天", "1天前"},
		{2 * 24 * time.Hour, "2天", "2天前"},
		{29 * 24 * time.Hour, "29天", "29天前"},
		{30 * 24 * time.Hour, "1个月", "1个月前"},
		{60 * 24 * time.Hour, "2个月", "2个月前"},
		{364 * 24 * time.Hour, "12个月", "12个月前"},
		{365 * 24 * time.Hour, "1年", "1年前"},
		{400 * 24 * time.Hour, "1年", "1年前"},
	}
	for _, tc := range cases {
		compact, hover := relativeTimeParts(now.Add(-tc.ago), now)
		if compact != tc.compact || hover != tc.hover {
			t.Fatalf("ago %s: got %q %q want %q %q", tc.ago, compact, hover, tc.compact, tc.hover)
		}
	}
}

func writeSessionUpdated(t *testing.T, ses *Session, at time.Time, archived bool) {
	t.Helper()
	ses.Meta.UpdatedAt = at
	ses.Meta.Archived = archived
	b, err := json.MarshalIndent(&ses.Meta, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ses.dir, "meta.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if ses.store != nil {
		ses.store.invalidateList()
	}
}

func TestSessionRowRelativeTime(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "五分钟会话")
	if err != nil {
		t.Fatal(err)
	}
	writeSessionUpdated(t, ses, time.Now().Add(-5*time.Minute), false)
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("5分钟") || tt.HasText("5分钟前") {
		t.Fatalf("row time: %v", tt.Texts())
	}
	r, ok := tt.Find("5分钟")
	if !ok {
		t.Fatal("time label missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("5分钟前") {
		t.Fatalf("hover time: %v", tt.Texts())
	}

	tt.Move(0, 0)
	tt.Frame()
	a.pending = &pendingApproval{tool: "bash"}
	tt.Frame()
	if !tt.HasText("待审批") || tt.HasText("5分钟") {
		t.Fatalf("approval replaces time: %v", tt.Texts())
	}
	if tipVisible, tip := a.sessionTrailing(&ses.Meta); tipVisible != "待审批" || !strings.Contains(tip, "5分钟前") || !strings.Contains(tip, "等待审批") {
		t.Fatalf("approval tip: %q %q", tipVisible, tip)
	}

	a.pending = nil
	a.planReview = true
	tt.Frame()
	if !tt.HasText("计划待审") || tt.HasText("5分钟") {
		t.Fatalf("plan replaces time: %v", tt.Texts())
	}
	a.planReview = false
	a.asking = &questionAsk{}
	tt.Frame()
	if !tt.HasText("待回答") || tt.HasText("5分钟") {
		t.Fatalf("question replaces time: %v", tt.Texts())
	}
	a.asking = nil
	a.busy = true
	a.msgs = []*uiMsg{{id: 1, role: "subagent", desc: "查阅", done: false}}
	tt.Frame()
	if !tt.HasText("5分钟") || !tt.HasText("会话状态 运行中") {
		t.Fatalf("running keeps time: %v", tt.Texts())
	}
	if _, tip := a.sessionTrailing(&ses.Meta); !strings.Contains(tip, "5分钟前") || !strings.Contains(tip, "进行中") || !strings.Contains(tip, "1 个子智能体运行中") {
		t.Fatalf("running tip: %q", tip)
	}

	old, err := a.store.New(a.cfg.WorkDir, "标准", "两天前会话")
	if err != nil {
		t.Fatal(err)
	}
	writeSessionUpdated(t, old, time.Now().Add(-48*time.Hour), true)
	a.cfg.ArchivedFilter = "show"
	tt.Frame()
	if !tt.HasText("2天") || !tt.HasText("会话已归档标记") {
		t.Fatalf("archived time: %v", tt.Texts())
	}
	if visible, tip := a.sessionTrailing(&old.Meta); visible != "2天" || !strings.Contains(tip, "2天前") || !strings.Contains(tip, "已归档") {
		t.Fatalf("archived tip: %q %q", visible, tip)
	}
}

func TestSessionScheduleTag(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "绑定提醒")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	a.refreshSessions()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("会话定时任务标记") {
		t.Fatalf("tag before bind: %v", tt.Texts())
	}
	if _, err := a.sched.Create(ses.Meta.ID, "每早检查", "检查构建", "daily", scheduleCreateOpts{
		Time: "09:00", TimeZone: "Asia/Shanghai",
	}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("会话定时任务标记") || !tt.HasText("定时任务") {
		t.Fatalf("tag after bind: %v", tt.Texts())
	}
}

func TestSessionRenameDialog(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "原来的标题")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.page = "chat"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	r, ok := tt.Find("会话行 原来的标题")
	if !ok {
		t.Fatalf("row: %v", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if !tt.HasText("重命名会话") || !tt.HasText("会话名称") {
		t.Fatalf("double-click dialog: %v", tt.Texts())
	}
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("重命名会话") || a.ses.Meta.Title != "原来的标题" {
		t.Fatalf("unchanged title: open=%v title=%q", tt.HasText("重命名会话"), a.ses.Meta.Title)
	}

	if err := tt.Click("会话菜单 原来的标题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if strings.TrimSpace(a.renameText) != "" {
		t.Fatalf("draft %q", a.renameText)
	}
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("重命名会话") || a.ses.Meta.Title != "原来的标题" {
		t.Fatalf("empty rename applied: %v title=%q", tt.Texts(), a.ses.Meta.Title)
	}
	tt.Type("新的标题")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if tt.HasText("重命名会话") || a.ses.Meta.Title != "新的标题" {
		t.Fatalf("enter rename: open=%v title=%q texts=%v", tt.HasText("重命名会话"), a.ses.Meta.Title, tt.Texts())
	}

	if err := tt.Click("会话菜单 新的标题"); err != nil {
		t.Fatalf("menu: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("重命名会话") || a.ses.Meta.Title != "新的标题" {
		t.Fatalf("cancel: open=%v title=%q", tt.HasText("重命名会话"), a.ses.Meta.Title)
	}
}
