package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestComposerShots renders the composer scenes for visual review; set CIMI_SHOT to run.
func TestComposerShots(t *testing.T) {
	if os.Getenv("CIMI_SHOT") == "" {
		t.Skip("set CIMI_SHOT to render composer screenshots")
	}
	out := `D:\Code\cimi-work\shots\composer`
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	gradient := func(from, to color.RGBA) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 320, 200))
		for y := range 200 {
			for x := range 320 {
				k := float64(x+y) / 520
				mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-k) + float64(b)*k) }
				img.SetRGBA(x, y, color.RGBA{mix(from.R, to.R), mix(from.G, to.G), mix(from.B, to.B), 255})
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	chat := func(a *app, withFiles bool) {
		ses, err := a.store.New(a.cfg.WorkDir, "标准", "重构输入框")
		if err != nil {
			t.Fatal(err)
		}
		a.ses, a.loadedID, a.selectedID, a.page = ses, ses.Meta.ID, ses.Meta.ID, "chat"
		a.msgs = []*uiMsg{
			{id: 1, role: "user", text: "把输入框按 Harness 的结构重做，组件全部用 Lobe MyGo。", done: true},
			{id: 2, role: "assistant", text: "已把输入框换成 `TextArea`，附件用 `Image` 与 `Tag`，菜单用 `DropdownMenu`。", done: true},
		}
		if !withFiles {
			return
		}
		a.pendingFiles = []pendingAttachment{
			{Name: "shot-a.png", IsImage: true, MIME: "image/png", Data: gradient(color.RGBA{86, 134, 254, 255}, color.RGBA{168, 85, 247, 255})},
			{Name: "shot-b.png", IsImage: true, MIME: "image/png", Data: gradient(color.RGBA{34, 197, 94, 255}, color.RGBA{14, 165, 233, 255})},
			{Name: "recording.png", IsImage: true, MIME: "image/png", Data: gradient(color.RGBA{250, 200, 80, 255}, color.RGBA{240, 90, 60, 255}), Uploading: true},
			{Name: "design-spec.pdf", Bytes: 2_400_000},
			{Name: "app.go", Bytes: 4300},
			{Name: "notes.txt", Path: "notes.txt", Failed: true},
		}
	}
	scenes := []struct {
		name  string
		dark  bool
		setup func(*app)
		act   func(*testing.T, *ui.Tester, *app)
	}{
		{name: "welcome-light"},
		{name: "welcome-dark", dark: true},
		{name: "chat-light", setup: func(a *app) { chat(a, false) }},
		{name: "chat-dark", dark: true, setup: func(a *app) { chat(a, false) }},
		{name: "attachments-light", setup: func(a *app) { chat(a, true) }},
		{name: "attachments-dark", dark: true, setup: func(a *app) { chat(a, true) }},
		{name: "access-menu-light", setup: func(a *app) { chat(a, false) }, act: cmpClickShot("工作区内修改")},
		{name: "access-menu-dark", dark: true, setup: func(a *app) { chat(a, false) }, act: cmpClickShot("工作区内修改")},
		{name: "model-menu-light", setup: func(a *app) { chat(a, false) }, act: func(t *testing.T, tt *ui.Tester, a *app) {
			cmpClickShot(a.modelTriggerLabel())(t, tt, a)
		}},
		{name: "model-menu-dark", dark: true, setup: func(a *app) { chat(a, false) }, act: func(t *testing.T, tt *ui.Tester, a *app) {
			cmpClickShot(a.modelTriggerLabel())(t, tt, a)
		}},
		{name: "full-access-light", setup: func(a *app) { chat(a, false) }, act: cmpClickShot("工作区内修改", "完全权限")},
		{name: "full-access-dark", dark: true, setup: func(a *app) { chat(a, false) }, act: cmpClickShot("工作区内修改", "完全权限")},
		{name: "command-menu-light", setup: func(a *app) { chat(a, false) }, act: cmpClickShot("添加文件或调用指令")},
		{name: "queue-goal-light", setup: func(a *app) {
			chat(a, false)
			a.busy = true
			a.input = "再补一个测试"
			a.sendQueue = []queuedMessage{{text: "先跑一遍全部测试"}}
			a.goal, a.goalPhase, a.goalArmed = "把输入框重构完并通过测试", "active", true
		}},
	}
	for _, s := range scenes {
		t.Run(s.name, func(t *testing.T) {
			a := newTestApp(t)
			a.cfg.APIKey = "sk-shot"
			a.modelOptions = []string{"deepseek-chat", "deepseek-reasoner"}
			a.modelFetched = true
			a.cfg.Theme = "雾白"
			if s.dark {
				a.cfg.Theme = "深夜"
			}
			a.theme = dshTheme(a.cfg.Theme)
			if s.setup != nil {
				s.setup(a)
			}
			tt := ui.NewTester(a.view, 1440, 900)
			tt.SetScale(2)
			tt.SetLocale("zh-Hans")
			tt.SetDark(s.dark)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			if s.act != nil {
				s.act(t, tt, a)
			}
			tt.Advance(time.Second)
			tt.Frame()
			pins := 0
			noteFileUploadingHook = func() {
				for i := range a.pendingFiles {
					if a.pendingFiles[i].Uploading && pins < 1000 {
						a.pendingFiles[i].UploadGen = a.viewGen
					}
				}
				pins++
			}
			for i := range a.pendingFiles {
				if a.pendingFiles[i].Name == "recording.png" {
					a.pendingFiles[i].Uploading = true
					a.pendingFiles[i].UploadGen = a.viewGen + 1
				}
			}
			tt.Frame()
			noteFileUploadingHook = nil
			cmpShotWrite(t, filepath.Join(out, s.name+".png"), cmpShotHalve(tt.Image()))
		})
	}
}

func cmpClickShot(labels ...string) func(*testing.T, *ui.Tester, *app) {
	return func(t *testing.T, tt *ui.Tester, _ *app) {
		for _, l := range labels {
			if err := tt.Click(l); err != nil {
				t.Fatalf("click %q: %v texts=%v", l, err, tt.Texts())
			}
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
		}
	}
}

func cmpShotWrite(t *testing.T, path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func cmpShotHalve(src *image.RGBA) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()/2, b.Dy()/2))
	for y := range b.Dy() / 2 {
		for x := range b.Dx() / 2 {
			var sum [4]int
			for _, p := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				px := src.RGBAAt(b.Min.X+2*x+p[0], b.Min.Y+2*y+p[1])
				sum[0] += int(px.R)
				sum[1] += int(px.G)
				sum[2] += int(px.B)
				sum[3] += int(px.A)
			}
			out.SetRGBA(x, y, color.RGBA{uint8((sum[0] + 2) / 4), uint8((sum[1] + 2) / 4), uint8((sum[2] + 2) / 4), uint8((sum[3] + 2) / 4)})
		}
	}
	return out
}
