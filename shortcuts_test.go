package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func findItem(m *mygo.Menu, id string) *mygo.MenuItem {
	for _, it := range m.Items() {
		if it.ID == id {
			return it
		}
		for _, sub := range it.Submenu {
			if sub.ID == id {
				return sub
			}
		}
	}
	return nil
}

// REQ-012 AC-1: accelerators and roles are complete.
func TestAppMenuAccelerators(t *testing.T) {
	a := newTestApp(t)
	menu := buildAppMenu(a)

	cases := map[string]string{
		"menu-new-session": "CmdOrCtrl+N",
		"menu-settings":    "CmdOrCtrl+,",
		"menu-chat":        "CmdOrCtrl+1",
		"menu-trajectory":  "CmdOrCtrl+2",
		"menu-plugins":     "CmdOrCtrl+3",
	}
	for id, acc := range cases {
		item := findItem(menu, id)
		if item == nil {
			t.Errorf("%s missing", id)
			continue
		}
		if item.Accelerator != acc {
			t.Errorf("%s accelerator = %q, want %q", id, item.Accelerator, acc)
		}
		if item.Click == nil {
			t.Errorf("%s has no Click", id)
		}
	}

	hasEdit, hasClose := false, false
	for _, it := range menu.Items() {
		if it.Role == mygo.RoleEditMenu {
			hasEdit = true
		}
		for _, sub := range it.Submenu {
			if sub.Role == mygo.RoleClose {
				hasClose = true
			}
		}
	}
	if !hasEdit || !hasClose {
		t.Errorf("roles missing: edit=%v close=%v", hasEdit, hasClose)
	}
}

func TestHarnessDesktopShortcuts(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyN)
	tt.Frame()
	if a.ses == nil {
		t.Fatal("Ctrl+N did not start a session")
	}
	tt.Key(ui.Ctrl, ui.KeyComma)
	tt.Frame()
	if a.page != "settings" {
		t.Fatalf("Ctrl+, page = %q", a.page)
	}

	a.page = "chat"
	a.busy = true
	a.ag = &agent.Agent{}
	a.cancel = func() {}
	a.focusComposer = 2
	a.input = "排队的话"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(a.sendQueue) != 1 || a.sendQueue[0].text != "排队的话" {
		t.Fatalf("queue = %v input = %q", a.sendQueue, a.input)
	}

	a.input = "插话"
	a.focusComposer = 2
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyEnter)
	tt.Frame()
	if !a.ag.HasPendingSteer() {
		t.Fatal("Ctrl+Enter did not steer")
	}

	stopped := false
	a.cancel = func() { stopped = true }
	a.focusComposer = 2
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if stopped {
		t.Fatal("one Escape stopped the turn")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !stopped || a.status != "正在停止…" {
		t.Fatalf("two Escapes: stopped=%v status=%q", stopped, a.status)
	}

	stopped = false
	a.busy = true
	a.cancel = func() { stopped = true }
	a.escAt = time.Time{}
	a.escapeStop()
	time.Sleep(600 * time.Millisecond)
	a.escapeStop()
	if stopped {
		t.Fatal("Escapes more than 500ms apart stopped the turn")
	}
}

// REQ-012 AC-2: clicking menu items runs the existing actions.
func TestAppMenuActions(t *testing.T) {
	a := newTestApp(t)
	menu := buildAppMenu(a)

	if item := findItem(menu, "menu-new-session"); item != nil {
		item.Click(item, nil)
	}
	if a.ses == nil {
		t.Fatal("new session action did not run")
	}

	if item := findItem(menu, "menu-trajectory"); item != nil {
		item.Click(item, nil)
	}
	if a.selectedID != "page:trajectory" {
		t.Fatalf("navigate: %q", a.selectedID)
	}

	// 无头模式 openSettings 回退主区设置页
	if item := findItem(menu, "menu-settings"); item != nil {
		item.Click(item, nil)
	}
	if a.page != "settings" {
		t.Fatalf("settings: page=%q", a.page)
	}
}

// REQ-012 FR-4: headless never mounts the menu (mountAppMenu is a no-op).
func TestMountAppMenuHeadlessNoop(t *testing.T) {
	a := newTestApp(t)
	mountAppMenu(a) // 不应 panic
}
