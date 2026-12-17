package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSettingsShots renders the settings sections and the plugins page for
// visual review; it only runs with CIMI_SHOT set.
func TestSettingsShots(t *testing.T) {
	if os.Getenv("CIMI_SHOT") == "" {
		t.Skip("set CIMI_SHOT to render screenshots")
	}
	out := `D:\Code\cimi-work\shots\settings`
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	type shot struct {
		name, page, section string
		prep                func(a *app)
	}
	shots := []shot{
		{name: "general", page: "settings", section: "通用设置"},
		{name: "account", page: "settings", section: "账号"},
		{name: "model", page: "settings", section: "模型"},
		{name: "builtin", page: "settings", section: "内置插件"},
		{name: "skills", page: "settings", section: "技能"},
		{name: "mcp", page: "settings", section: "MCP"},
		{name: "presets", page: "settings", section: "Agent 预设"},
		{name: "shortcut-editor", page: "settings", section: "通用设置", prep: func(a *app) { a.shortcutEdit = true }},
		{name: "plugins", page: "plugins"},
		{name: "plugins-sections", page: "plugins", prep: func(a *app) { a.pluginQuery = "zzz" }},
		{name: "plugins-open", page: "plugins", prep: func(a *app) {
			*a.boolRef(a.pluginOpen, "bash") = true
		}},
	}
	for _, s := range shots {
		for _, dark := range []bool{false, true} {
			a := newTestApp(t)
			a.page, a.setSection = s.page, s.section
			a.cfg.Theme = "雾白"
			if dark {
				a.cfg.Theme = "深夜"
			}
			a.theme = dshTheme(a.cfg.Theme)
			if s.prep != nil {
				s.prep(a)
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetScale(2)
			tt.SetLocale("zh-Hans")
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			name := s.name + "-light.png"
			if dark {
				name = s.name + "-dark.png"
			}
			settingsShotWrite(t, filepath.Join(out, name), settingsShotHalve(tt.Image()))
		}
	}
}

func settingsShotWrite(t *testing.T, path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func settingsShotHalve(src *image.RGBA) *image.RGBA {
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
