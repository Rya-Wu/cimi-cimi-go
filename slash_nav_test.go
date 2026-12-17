package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSlashMenuKeyboardNavigateAndEnter(t *testing.T) {
	a := newTestApp(t)
	cmhHomeOverride = filepath.Join(a.dataDir, ".cmh")
	t.Cleanup(func() { cmhHomeOverride = "" })
	a.cmhHome = cmhHomeOverride
	writeSkill(t, filepath.Join(a.cmhHome, "skills"), "deploy", "description: 发布", "步骤")

	a.input = "/"
	a.slashHeld = false
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !a.attachMenu {
		t.Fatal("slash should open command menu")
	}
	_, flat := a.commandMenuSections()
	if len(flat) < 2 {
		t.Fatalf("flat=%v", flat)
	}
	if a.attachMenuIdx != 0 {
		t.Fatalf("idx=%d", a.attachMenuIdx)
	}

	// Focus composer so OnTextKey receives arrows.
	a.focusComposer = 2
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.attachMenuIdx != 1 {
		t.Fatalf("after ↓ idx=%d want 1", a.attachMenuIdx)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if a.attachMenuIdx != 0 {
		t.Fatalf("after ↑ idx=%d want 0", a.attachMenuIdx)
	}

	// Move to the skill row and confirm with Enter.
	skillIdx := -1
	for i, k := range flat {
		if k == "skill:deploy" {
			skillIdx = i
			break
		}
	}
	if skillIdx < 0 {
		t.Fatalf("skill missing in %v", flat)
	}
	a.attachMenuIdx = skillIdx
	a.focusComposer = 2
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.pendingSkill != "deploy" {
		t.Fatalf("Enter should pick skill, pending=%q idx=%d flat=%v", a.pendingSkill, a.attachMenuIdx, flat)
	}
	if a.attachMenu {
		t.Fatal("menu should close after confirm")
	}
}

func TestSlashMenuFilterResetsIndex(t *testing.T) {
	a := newTestApp(t)
	a.input = "/"
	_, flat := a.commandMenuSections()
	a.attachMenuIdx = len(flat) - 1
	a.attachMenuFilter = ""
	a.input = "/dep"
	_, flat2 := a.commandMenuSections()
	a.syncAttachMenuIndex(flat2)
	if a.attachMenuIdx != 0 {
		t.Fatalf("filter change should reset idx, got %d", a.attachMenuIdx)
	}
}

func TestSlashMenuEscapeCloses(t *testing.T) {
	a := newTestApp(t)
	a.input = "/"
	a.slashHeld = false
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !a.attachMenu {
		t.Fatal("menu closed")
	}
	a.focusComposer = 2
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.attachMenu {
		t.Fatal("Esc should close menu")
	}
}
