package main

import (
	"math"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
)

var petAnimLoop atomic.Bool

// pet runtime state lives on app; this file owns the floating window.

func (a *app) petBitmap() *ui.Bitmap {
	path := ""
	if a.cfg != nil {
		path = a.cfg.Pet.ImagePath
	}
	if a.petBmp != nil && a.petBmpPath == path {
		return a.petBmp
	}
	a.petBmp = petImageFile(path)
	a.petBmpPath = path
	return a.petBmp
}

func (a *app) invalidatePetBitmap() {
	a.petBmp = nil
	a.petBmpPath = ""
}

// petTrigger shows the desktop pet for a scene when enabled.
func (a *app) petTrigger(scene string) {
	if a.cfg == nil || !a.cfg.petSceneOn(scene) {
		return
	}
	now := time.Now()
	if scene == a.petScene && now.Sub(a.petShownAt) < 4*time.Second {
		return
	}
	a.petScene = scene
	a.petBubble = a.cfg.petPrompt(scene)
	a.petShownAt = now
	a.petAnimAt = now
	a.petVisible = true
	a.ensurePetWindow()
}

func (a *app) petDismiss() {
	a.petVisible = false
	a.petScene = ""
	a.persistPetGeom()
	if a.petWin != nil && !a.petWin.IsDestroyed() {
		a.petWin.Hide()
	}
}

func (a *app) clientIsAway() bool {
	w := a.win
	if w == nil || w.IsDestroyed() {
		return true
	}
	if !w.IsVisible() || w.IsMinimized() {
		return true
	}
	// Covered / behind another window: best available proxy without occlusion APIs.
	return !w.IsFocused()
}

func (a *app) petMayShow() bool {
	if a.cfg == nil || !a.cfg.Pet.Enabled || !a.petVisible {
		return false
	}
	if a.cfg.petOnlyWhenAway() && !a.clientIsAway() {
		return false
	}
	return true
}

func (a *app) ensurePetWindow() {
	if a.win == nil {
		return
	}
	if !a.petMayShow() {
		if a.petWin != nil && !a.petWin.IsDestroyed() && a.petWin.IsVisible() {
			a.petWin.Hide()
		}
		return
	}
	if a.petWin != nil && !a.petWin.IsDestroyed() {
		a.layoutPetWindow()
		a.petWin.ShowInactive()
		a.startPetAnimLoop()
		a.petWin.Update(func() {})
		return
	}
	w, h, _ := a.petWindowSize()
	x, y := a.petDefaultPos()
	a.petWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Cimi 桌宠",
		Width:           w,
		Height:          h,
		X:               x,
		Y:               y,
		Frameless:       true,
		Transparent:     true,
		BackgroundColor: "rgba(0,0,0,0)",
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableResize:   true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableShadow:   true,
		Parent:          a.win,
		Content:         ui.View(a.petWindowView),
	})
	a.petWin.OnClosed(func() {
		a.persistPetGeom()
		a.petWin = nil
		a.petVisible = false
	})
	a.petWin.ShowInactive()
	a.startPetAnimLoop()
}

func (a *app) startPetAnimLoop() {
	if !petAnimLoop.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer petAnimLoop.Store(false)
		tick := time.NewTicker(33 * time.Millisecond)
		defer tick.Stop()
		for range tick.C {
			w := a.petWin
			if w == nil || w.IsDestroyed() || !a.petVisible {
				return
			}
			w.Update(func() {})
		}
	}()
}

func (a *app) petWindowSize() (w, h, img int) {
	scale := 1.0
	if a.cfg != nil {
		scale = a.cfg.petScale()
	}
	return petScaledSize(scale)
}

func (a *app) petDefaultPos() (x, y int) {
	w, h, _ := a.petWindowSize()
	if a.cfg != nil && a.cfg.Pet.PosSet {
		return a.cfg.Pet.PosX, a.cfg.Pet.PosY
	}
	d := mygo.Screen.PrimaryDisplay()
	wa := d.WorkArea
	margin := petOutsideGap
	// Prefer outside the main client's bottom-right corner.
	if a.win != nil && !a.win.IsDestroyed() {
		b := a.win.Bounds()
		x = b.X + b.Width + margin
		y = b.Y + b.Height - h - margin
		if x+w > wa.X+wa.Width {
			x = b.X + b.Width - w - margin
			y = b.Y + b.Height + margin
		}
		if y+h > wa.Y+wa.Height {
			y = wa.Y + wa.Height - h - margin
		}
		if x < wa.X {
			x = wa.X + margin
		}
		if y < wa.Y {
			y = wa.Y + margin
		}
		return x, y
	}
	x = wa.X + wa.Width - w - margin
	y = wa.Y + wa.Height - h - margin
	if x < wa.X {
		x = wa.X + margin
	}
	if y < wa.Y {
		y = wa.Y + margin
	}
	return x, y
}

func (a *app) layoutPetWindow() {
	if a.petWin == nil || a.petWin.IsDestroyed() {
		return
	}
	w, h, _ := a.petWindowSize()
	b := a.petWin.Bounds()
	if b.Width != w || b.Height != h {
		a.petWin.SetSize(w, h)
	}
}

func (a *app) persistPetGeom() {
	if a.cfg == nil || a.petWin == nil || a.petWin.IsDestroyed() {
		return
	}
	b := a.petWin.Bounds()
	a.cfg.Pet.PosX = b.X
	a.cfg.Pet.PosY = b.Y
	a.cfg.Pet.PosSet = true
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) applyPetScale(next float64) {
	if a.cfg == nil {
		return
	}
	prev := a.cfg.petScale()
	a.cfg.setPetScale(next)
	if a.cfg.petScale() == prev {
		return
	}
	_ = saveConfig(a.cfg, a.cfgPath)
	if a.petWin == nil || a.petWin.IsDestroyed() {
		return
	}
	w, h, _ := a.petWindowSize()
	b := a.petWin.Bounds()
	// Keep the bottom-right corner stable while resizing.
	nx := b.X + b.Width - w
	ny := b.Y + b.Height - h
	a.petWin.SetSize(w, h)
	a.petWin.SetPosition(nx, ny)
	a.cfg.Pet.PosX = nx
	a.cfg.Pet.PosY = ny
	a.cfg.Pet.PosSet = true
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) syncPetWindow() {
	if a.cfg == nil || !a.cfg.Pet.Enabled {
		a.petDismiss()
		return
	}
	if !a.petVisible {
		if a.petWin != nil && !a.petWin.IsDestroyed() && a.petWin.IsVisible() {
			a.petWin.Hide()
		}
		return
	}
	if !a.petMayShow() {
		if a.petWin != nil && !a.petWin.IsDestroyed() && a.petWin.IsVisible() {
			a.persistPetGeom()
			a.petWin.Hide()
		}
		return
	}
	a.ensurePetWindow()
}

func (a *app) petWindowView(c *ui.Context) {
	// Root must be transparent; otherwise theme.Background paints an opaque plate.
	c.Root().Background(ui.Transparent)
	if !a.petVisible || !a.petMayShow() {
		return
	}
	_, _, img := a.petWindowSize()
	progress := a.petEntranceProgress(c.Now())
	pose := a.petEntrancePose(progress)
	idleY := float32(math.Sin(float64(c.Now().UnixNano())/1e9*1.6)) * 4
	if progress < 1 {
		idleY = 0
	}
	capMax := float32(img) + 40
	root := ui.Column(c).Fill().Padding(8, 10).Gap(6).AlignItems(ui.Center).
		Background(ui.Transparent).
		DragWindow().
		Cursor(ui.CursorPointer)
	root.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputScroll:
			if ev.DY == 0 {
				return false
			}
			cur := 1.0
			if a.cfg != nil {
				cur = a.cfg.petScale()
			}
			if ev.DY < 0 {
				a.applyPetScale(cur + petScaleStep)
			} else {
				a.applyPetScale(cur - petScaleStep)
			}
			return true
		case ui.InputZoom:
			if ev.Scale == 0 || ev.Scale == 1 {
				return false
			}
			cur := 1.0
			if a.cfg != nil {
				cur = a.cfg.petScale()
			}
			a.applyPetScale(cur * float64(ev.Scale))
			return true
		default:
			return false
		}
	})
	root.Children(func() {
		// Bare caption only — no message card behind the text.
		if strings.TrimSpace(a.petBubble) != "" {
			caption := ui.Column(c).MaxWidth(capMax).AlignItems(ui.Center).
				Opacity(pose.opacity).Translate(pose.x, pose.y+idleY-6)
			caption.Children(func() {
				fs := float32(13)
				if img < 120 {
					fs = 11
				}
				display.Text(c, a.petBubble, display.TextProps{
					FontSize: fs, Strong: true, Rows: 3,
				}).TextColor(ui.RGBA(15, 23, 42, 0.92))
			})
		}
		stage := ui.Box(c).Size(float32(img), float32(img)).
			Background(ui.Transparent).
			Opacity(pose.opacity).
			Scale(pose.scale, pose.scale).
			Translate(pose.x, pose.y+idleY)
		stage.Children(func() {
			if bmp := a.petBitmap(); bmp != nil {
				ui.Image(c, bmp).Size(float32(img), float32(img))
			} else {
				ui.Box(c).Size(float32(img), float32(img)).Radius(float32(img)/2).
					Background(ui.Hex("#91CAFF"))
			}
		})
	})
	if root.RightClicked() {
		a.petDismiss()
		return
	}
	if root.Clicked() {
		a.petDismiss()
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Focus()
		}
	}
}

type petPose struct {
	opacity, scale, x, y float32
}

func (a *app) petEntranceProgress(now time.Time) float32 {
	if a.petAnimAt.IsZero() {
		return 1
	}
	d := now.Sub(a.petAnimAt)
	if d >= petAnimDur {
		return 1
	}
	if d <= 0 {
		return 0
	}
	t := float32(d) / float32(petAnimDur)
	// ease-out cubic
	u := 1 - t
	return 1 - u*u*u
}

func (a *app) petEntrancePose(t float32) petPose {
	motion := ""
	if a.cfg != nil {
		motion = a.cfg.Pet.Motion
	}
	return petEntrancePose(motion, t)
}

func petEntrancePose(motion string, t float32) petPose {
	switch motion {
	case "如约而至":
		s := 0.35 + 0.75*t
		if t > 0.7 {
			over := (t - 0.7) / 0.3
			s = 1.12 - 0.12*over
		}
		return petPose{opacity: t, scale: s, y: (1 - t) * 24}
	case "从容落座":
		return petPose{opacity: t, scale: 0.92 + 0.08*t, y: (1 - t) * 56}
	case "悄然靠近":
		return petPose{opacity: t, scale: 0.96 + 0.04*t, x: (1 - t) * 48}
	default: // 微光浮现
		return petPose{opacity: t, scale: 0.88 + 0.12*t, y: (1 - t) * 12}
	}
}

// settlePet runs once per main-window frame: idle detection and window sync.
func (a *app) settlePet() {
	if a.cfg == nil {
		return
	}
	a.cfg.ensurePet()
	if !a.cfg.Pet.Enabled {
		if a.petVisible {
			a.petDismiss()
		}
		return
	}
	if a.petLastAct.IsZero() {
		a.petLastAct = time.Now()
	}
	if a.cfg.petSceneOn("idle") && !a.busy && a.pending == nil && a.asking == nil && !a.planReview {
		if time.Since(a.petLastAct) >= petIdleAfter {
			a.petTrigger("idle")
			a.petLastAct = time.Now() // avoid retrigger storm
		}
	}
	a.syncPetWindow()
}

func (a *app) touchPetActivity() {
	a.petLastAct = time.Now()
	if a.petScene == "idle" && a.petVisible {
		a.petDismiss()
	}
}

// watchPetScenes edges waiting / approval scenes while the main view paints.
func (a *app) watchPetScenes() {
	if a.cfg == nil || !a.cfg.Pet.Enabled {
		a.petWaitLatched = false
		a.petApproveLatched = false
		return
	}
	waiting := a.asking != nil || a.planReview
	if waiting && !a.petWaitLatched {
		a.petTrigger("wait_input")
	}
	a.petWaitLatched = waiting

	need := a.pending != nil
	if need && !a.petApproveLatched {
		a.petTrigger("need_approval")
	}
	a.petApproveLatched = need
}

func (a *app) closePetWindow() {
	a.persistPetGeom()
	if a.petWin != nil && !a.petWin.IsDestroyed() {
		a.petWin.Close()
	}
	a.petWin = nil
	a.petVisible = false
}
