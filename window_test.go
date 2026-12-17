package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func seedUserTurns(ses *Session, n int) {
	for i := 1; i <= n; i++ {
		ses.AppendEvent("user", map[string]any{"text": fmt.Sprintf("用户轮次-%d", i)})
		ses.AppendEvent("assistant", map[string]any{
			"message": map[string]any{"content": fmt.Sprintf("助手轮次-%d", i)},
		})
	}
}

func seedLongTurns(ses *Session, n int) {
	body := strings.Repeat("很长的回复段落。\n", 28)
	for i := 1; i <= n; i++ {
		ses.AppendEvent("user", map[string]any{"text": fmt.Sprintf("用户轮次-%d", i)})
		ses.AppendEvent("assistant", map[string]any{
			"message": map[string]any{"content": fmt.Sprintf("助手轮次-%d\n%s", i, body)},
		})
	}
}

func userTurnCount(msgs []*uiMsg) int {
	n := 0
	for _, m := range msgs {
		if m.role == "user" {
			n++
		}
	}
	return n
}

func TestPageTailTwoTurns(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "窗口")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("session", map[string]any{"mode": "标准"})
	seedUserTurns(ses, 4)
	if ses.EventCount() < 9 {
		t.Fatalf("events on disk: %d", ses.EventCount())
	}
	page, start, hasMore := ses.pageTail(2)
	if !hasMore || start <= 0 {
		t.Fatalf("tail start=%d hasMore=%v", start, hasMore)
	}
	var users []string
	for _, ev := range page {
		if ev.Kind == "user" {
			text, _ := ev.Data["text"].(string)
			users = append(users, text)
		}
	}
	if len(users) != 2 || users[0] != "用户轮次-3" || users[1] != "用户轮次-4" {
		t.Fatalf("tail users: %v", users)
	}
	older, olderStart, olderMore := ses.pageBefore(start, 1)
	var olderUsers []string
	for _, ev := range older {
		if ev.Kind == "user" {
			text, _ := ev.Data["text"].(string)
			olderUsers = append(olderUsers, text)
		}
	}
	if len(olderUsers) != 1 || olderUsers[0] != "用户轮次-2" || olderStart >= start {
		t.Fatalf("older users=%v start=%d more=%v", olderUsers, olderStart, olderMore)
	}
	if !olderMore {
		t.Fatal("turn 1 should still be older")
	}
}

func TestChatWindowLoadsTwoTurns(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "窗口")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("session", map[string]any{"mode": "标准"})
	secret := strings.Repeat("SECRET-OLD-PAYLOAD-", 200)
	ses.AppendEvent("user", map[string]any{"text": "用户轮次-1"})
	ses.AppendEvent("assistant", map[string]any{"message": map[string]any{"content": secret}})
	seedUserTurnsAfter(ses, 2, 3)
	a.page = "chat"
	a.loadSession(ses.Meta.ID)
	if userTurnCount(a.msgs) != 2 {
		t.Fatalf("resident users=%d msgs=%d", userTurnCount(a.msgs), len(a.msgs))
	}
	for _, m := range a.msgs {
		if strings.Contains(m.text, "SECRET-OLD-PAYLOAD") || m.text == "用户轮次-1" {
			t.Fatalf("older turn stayed in memory: %+v", m)
		}
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if tt.HasText("用户轮次-1") || tt.HasText("SECRET-OLD-PAYLOAD") {
		t.Fatalf("older turn painted: %v", tt.Texts())
	}
	if !tt.HasText("用户轮次-2") || !tt.HasText("用户轮次-3") || !tt.HasText("加载更早") {
		t.Fatalf("window chrome: %v", tt.Texts())
	}
	if !a.hasOlder {
		t.Fatal("hasOlder false with three turns on disk")
	}
}

func seedUserTurnsAfter(ses *Session, from, to int) {
	for i := from; i <= to; i++ {
		ses.AppendEvent("user", map[string]any{"text": fmt.Sprintf("用户轮次-%d", i)})
		ses.AppendEvent("assistant", map[string]any{
			"message": map[string]any{"content": fmt.Sprintf("助手轮次-%d", i)},
		})
	}
}

func TestChatLoadOlderButton(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "窗口")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("session", map[string]any{"mode": "标准"})
	seedUserTurns(ses, 4)
	a.page = "chat"
	a.loadSession(ses.Meta.ID)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("加载更早"); err != nil {
		t.Fatalf("click: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if userTurnCount(a.msgs) != 3 {
		t.Fatalf("after one page users=%d", userTurnCount(a.msgs))
	}
	if !tt.HasText("用户轮次-2") || tt.HasText("用户轮次-1") {
		t.Fatalf("one older turn: %v", tt.Texts())
	}
	if err := tt.Click("加载更早"); err != nil {
		t.Fatalf("second click: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if userTurnCount(a.msgs) != 4 || !tt.HasText("用户轮次-1") {
		t.Fatalf("all turns: users=%d texts=%v", userTurnCount(a.msgs), tt.Texts())
	}
	if a.hasOlder || tt.HasText("加载更早") {
		t.Fatalf("load older still armed: hasOlder=%v", a.hasOlder)
	}
}

func TestChatWindowKeepsGoalOutsideWindow(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "窗口")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("user", map[string]any{"text": "用户轮次-1"})
	ses.AppendEvent("assistant", map[string]any{"message": map[string]any{"content": "助手轮次-1"}})
	ses.AppendEvent("goal", map[string]any{
		"objective": "发布安装包", "phase": "active", "armed": true, "id": "g1",
	})
	seedUserTurnsAfter(ses, 2, 3)
	a.page = "chat"
	a.loadSession(ses.Meta.ID)
	if a.goal != "发布安装包" || a.goalPhase != "active" || !a.goalArmed {
		t.Fatalf("goal outside window: %q %q armed=%v", a.goal, a.goalPhase, a.goalArmed)
	}
	if userTurnCount(a.msgs) != 2 {
		t.Fatalf("users=%d", userTurnCount(a.msgs))
	}
}

func TestChatWindowScrollLoadsOlder(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "窗口")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("session", map[string]any{"mode": "标准"})
	seedLongTurns(ses, 5)
	a.page = "chat"
	a.loadSession(ses.Meta.ID)
	tt := ui.NewTester(a.view, 900, 420)
	tt.Frame()
	if userTurnCount(a.msgs) != 2 {
		t.Fatalf("open users=%d", userTurnCount(a.msgs))
	}
	a.list.ScrollTo(0, ui.Start)
	tt.Frame()
	tt.Frame()
	if userTurnCount(a.msgs) != 3 {
		first, last := a.list.Visible()
		t.Fatalf("scroll-to-top users=%d first=%d last=%d atEnd=%v hasOlder=%v",
			userTurnCount(a.msgs), first, last, a.list.AtEnd(), a.hasOlder)
	}
	if tt.HasText("用户轮次-1") || tt.HasText("用户轮次-2") {
		t.Fatalf("loaded more than one older turn: %v", tt.Texts())
	}
	if !tt.HasText("用户轮次-3") {
		t.Fatalf("missing newly paged turn: %v", tt.Texts())
	}
}
