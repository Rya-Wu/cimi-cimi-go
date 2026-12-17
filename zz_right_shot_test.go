package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

// TestRightShots renders the right sidebar scenes for visual review; set CIMI_SHOT to run.
func TestRightShots(t *testing.T) {
	if os.Getenv("CIMI_SHOT") == "" {
		t.Skip("set CIMI_SHOT to render right sidebar screenshots")
	}
	out := `D:\Code\cimi-work\shots\right`
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>Lobe MyGo</title></head><body><h1>Lobe MyGo</h1>
<p>Lobe UI 的 Go 实现：原生窗口里的按钮、输入框、标签页与代码高亮。</p>
<p>Everyone, AI Native。所有组件都从同一套主题令牌取色，浅色与深色一致。</p></body></html>`)
	}))
	t.Cleanup(srv.Close)
	workspace := func(t *testing.T, a *app) {
		files := map[string]string{
			"app.go":                  "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\n// greet prints the slogan for name.\nfunc greet(name string) string {\n\treturn fmt.Sprintf(\"%s: Everyone, AI Native\", name)\n}\n\nfunc main() {\n\tif len(os.Args) < 2 {\n\t\tfmt.Println(greet(\"Cimi\"))\n\t\treturn\n\t}\n\tfor _, name := range os.Args[1:] {\n\t\tfmt.Println(greet(name))\n\t}\n}\n",
			"README.md":               "# Cimi Harness\n\n原生 Go 版本的智能体工作台，组件全部来自 **Lobe MyGo**。\n\n## 右侧栏\n\n- 终端：在会话工作区运行命令\n- 工作区文件：浏览并打开文件\n- 浏览器：阅读网页\n\n> Everyone, AI Native\n\n```bash\ngo test ./...\n```\n",
			"go.mod":                  "module mygo-harness\n\ngo 1.27\n",
			"docs/guide.md":           "# 指南\n",
			"internal/tools/shell.go": "package tools\n",
		}
		for name, body := range files {
			path := filepath.Join(a.cfg.WorkDir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		img := image.NewRGBA(image.Rect(0, 0, 640, 400))
		for y := range 400 {
			for x := range 640 {
				k := float64(x+y) / 1040
				mix := func(p, q uint8) uint8 { return uint8(float64(p)*(1-k) + float64(q)*k) }
				img.SetRGBA(x, y, color.RGBA{mix(86, 168), mix(134, 85), mix(254, 247), 255})
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(a.cfg.WorkDir, "assets"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "assets", "cover.png"), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scenes := []struct {
		name  string
		setup func(*testing.T, *app, *ui.Tester)
	}{
		{name: "terminal", setup: func(t *testing.T, a *app, tt *ui.Tester) {
			a.openTerminalTab(tools.ShellChoice{})
			t.Cleanup(func() { closeTerminals(a) })
			for range 20 {
				time.Sleep(100 * time.Millisecond)
				tt.Frame()
			}
			a.rightTermIn = "echo Everyone, AI Native"
			a.runTerminalLine(&a.rightTabs[0])
			for range 20 {
				time.Sleep(100 * time.Millisecond)
				tt.Frame()
			}
		}},
		{name: "code", setup: func(_ *testing.T, a *app, _ *ui.Tester) { a.openTextTab("app.go") }},
		{name: "markdown", setup: func(_ *testing.T, a *app, _ *ui.Tester) { a.openMarkdownTab("README.md") }},
		{name: "image", setup: func(_ *testing.T, a *app, _ *ui.Tester) { a.openTextTab("assets/cover.png") }},
		{name: "browser", setup: func(_ *testing.T, a *app, _ *ui.Tester) { a.openBrowserTab(srv.URL) }},
		{name: "files"},
	}
	for _, s := range scenes {
		for _, dark := range []bool{false, true} {
			name := s.name + "-light"
			if dark {
				name = s.name + "-dark"
			}
			t.Run(name, func(t *testing.T) {
				a := newTestApp(t)
				a.cfg.APIKey = "sk-shot"
				a.modelOptions = []string{"deepseek-chat", "deepseek-reasoner"}
				a.modelFetched = true
				a.cfg.Theme = "雾白"
				if dark {
					a.cfg.Theme = "深夜"
				}
				a.theme = dshTheme(a.cfg.Theme)
				a.rightOpen = true
				a.rightWidth = 480
				workspace(t, a)
				tt := ui.NewTester(a.view, 1440, 900)
				tt.SetScale(2)
				tt.SetLocale("zh-Hans")
				tt.SetDark(dark)
				tt.Frame()
				if s.setup != nil {
					s.setup(t, a, tt)
				}
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				rtShotWrite(t, filepath.Join(out, name+".png"), rtShotHalve(tt.Image()))
			})
		}
	}
}

func rtShotWrite(t *testing.T, path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func rtShotHalve(src *image.RGBA) *image.RGBA {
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
