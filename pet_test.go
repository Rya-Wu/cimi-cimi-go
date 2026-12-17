package main

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPetKnockoutRemovesStudioBackdrop(t *testing.T) {
	bmp := petImageFile("")
	if bmp == nil {
		t.Fatal("default pet bitmap")
	}
	// Corners of the embedded default are studio white and must go transparent.
	img := knockoutPetBackground(mustDecodePet(t, petDefaultJPG))
	c := img.NRGBAAt(img.Rect.Min.X+2, img.Rect.Min.Y+2)
	if c.A != 0 {
		t.Fatalf("corner alpha=%d want 0 color=%v", c.A, c)
	}
}

func mustDecodePet(t *testing.T, raw []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestPetDefaults(t *testing.T) {
	cfg := defaultConfig()
	cfg.ensurePet()
	if cfg.Pet.Motion != "微光浮现" {
		t.Fatalf("motion %q", cfg.Pet.Motion)
	}
	if len(cfg.Pet.Scenes) != len(petScenes) || len(cfg.Pet.Prompts) != len(petScenes) {
		t.Fatalf("scenes %d prompts %d", len(cfg.Pet.Scenes), len(cfg.Pet.Prompts))
	}
	if got := cfg.petPrompt("wait_input"); !strings.Contains(got, "安静等你") {
		t.Fatalf("prompt %q", got)
	}
	if !cfg.Pet.Scenes["task_done"] {
		t.Fatal("task_done should default on")
	}
	if !cfg.petOnlyWhenAway() {
		t.Fatal("default should only show when client is away")
	}
	if cfg.petScale() != 1 {
		t.Fatalf("scale %v", cfg.petScale())
	}
}

func TestPetScaleClamp(t *testing.T) {
	cfg := defaultConfig()
	cfg.setPetScale(0.1)
	if cfg.petScale() != petScaleMin {
		t.Fatalf("min %v", cfg.petScale())
	}
	cfg.setPetScale(9)
	if cfg.petScale() != petScaleMax {
		t.Fatalf("max %v", cfg.petScale())
	}
	w, h, img := petScaledSize(1.5)
	if w < petWindowW || h < petWindowH || img < petImageSize {
		t.Fatalf("scaled %d %d %d", w, h, img)
	}
}

func TestPetMayShowRespectsAway(t *testing.T) {
	a := newTestApp(t)
	a.cfg.Pet.Enabled = true
	a.cfg.ensurePet()
	a.cfg.Pet.ShowWhenFocused = false
	a.petVisible = true
	// Headless: no main window → treated as away, may show intent but ensurePetWindow no-ops.
	if !a.petMayShow() {
		t.Fatal("nil main window counts as away")
	}
	a.cfg.Pet.ShowWhenFocused = true
	if !a.petMayShow() {
		t.Fatal("show when focused should allow")
	}
	a.petVisible = false
	if a.petMayShow() {
		t.Fatal("hidden intent must not show")
	}
}

func TestOptionLetter(t *testing.T) {
	if optionLetter(0) != "A" || optionLetter(1) != "B" || optionLetter(25) != "Z" {
		t.Fatalf("letters %q %q %q", optionLetter(0), optionLetter(1), optionLetter(25))
	}
}

func TestPetEntrancePose(t *testing.T) {
	p0 := petEntrancePose("微光浮现", 0)
	if p0.opacity != 0 || p0.scale < 0.8 {
		t.Fatalf("start %+v", p0)
	}
	p1 := petEntrancePose("如约而至", 1)
	if p1.opacity != 1 || p1.scale < 0.9 {
		t.Fatalf("end %+v", p1)
	}
}

func TestSessionStatusDot(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "圆点")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	if _, ok := a.sessionStatusDot(&ses.Meta); ok {
		t.Fatal("read idle session should have no dot")
	}
	a.busy = true
	color, ok := a.sessionStatusDot(&ses.Meta)
	if !ok || color != ui.Hex("#3B82F6") {
		t.Fatalf("busy %+v %v", color, ok)
	}
	a.busy = false
	a.pending = &pendingApproval{tool: "bash"}
	color, ok = a.sessionStatusDot(&ses.Meta)
	if !ok || color != ui.Hex("#EAB308") {
		t.Fatalf("wait %+v %v", color, ok)
	}
	a.pending = nil
	ses.Meta.Unread = true
	color, ok = a.sessionStatusDot(&ses.Meta)
	if !ok || color != ui.Hex("#22C55E") {
		t.Fatalf("unread %+v %v", color, ok)
	}
	ses.Meta.Archived = true
	if _, ok := a.sessionStatusDot(&ses.Meta); ok {
		t.Fatal("archived should hide dot")
	}
}

func TestPetSettingsSection(t *testing.T) {
	a := newTestApp(t)
	a.page = "settings"
	a.setSection = "桌宠"
	a.cfg.Pet.Enabled = true
	a.cfg.ensurePet()
	tt := ui.NewTester(a.settingsWindowView, 960, 700)
	tt.Frame()
	for _, want := range []string{"桌宠", "启用桌宠", "仅在客户端隐藏或遮盖时提示", "编辑提示词", "更换形象", "如约而至", "微光浮现", "等待用户输入", "任务完成"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
}

func TestPetTriggerRespectsSceneSwitch(t *testing.T) {
	a := newTestApp(t)
	a.cfg.Pet.Enabled = true
	a.cfg.ensurePet()
	a.cfg.Pet.Scenes["task_done"] = false
	a.petTrigger("task_done")
	if a.petVisible {
		t.Fatal("disabled scene should not show")
	}
	a.cfg.Pet.Scenes["task_done"] = true
	a.petTrigger("task_done")
	if !a.petVisible || a.petScene != "task_done" {
		t.Fatalf("visible=%v scene=%q", a.petVisible, a.petScene)
	}
	if !strings.Contains(a.petBubble, "灯下") {
		t.Fatalf("bubble %q", a.petBubble)
	}
	// headless: no OS window created
	if a.petWin != nil {
		t.Fatal("headless must not open pet window")
	}
	_ = time.Second
}
