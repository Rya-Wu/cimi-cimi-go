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

	"mygo-harness/internal/agent"
)

func chatShotMessages(scene string) []*uiMsg {
	switch scene {
	case "chat":
		return []*uiMsg{
			{id: 1, role: "user", text: "帮我看看登录模块为什么偶尔会超时，顺便补一个测试。", files: []string{"auth.log"}, done: true},
			{id: 2, role: "tool", done: true, tool: &toolView{id: "t1", name: "bash", args: `{"command":"go test ./auth/..."}`,
				result: "--- FAIL: TestLoginTimeout (5.01s)\n    auth_test.go:42: context deadline exceeded\nFAIL\n[exit] rc=1", failed: true, open: true}},
			{id: 3, role: "tool", done: true, tool: &toolView{id: "t2", name: "read_file", args: `{"path":"auth/login.go","offset_line":40}`,
				result: "    40\tfunc Login(ctx context.Context, u User) error {\n    41\t\tconn, err := pool.Get()\n    42\t\tif err != nil {\n    43\t\t\treturn err\n    44\t\t}\n", open: true}},
			{id: 4, role: "tool", done: true, tool: &toolView{id: "t3", name: "edit_file",
				args:   `{"path":"auth/login.go","old_string":"\tconn, err := pool.Get()\n","new_string":"\tconn, err := pool.GetContext(ctx)\n\tdefer conn.Release()\n"}`,
				result: "ok", open: true}},
			{id: 5, role: "todo", done: true, todoOpen: true, todos: []agent.TodoItem{
				{Content: "复现超时", Status: "completed"},
				{Content: "修复连接池等待", Status: "in_progress"},
				{Content: "补充回归测试", Status: "pending"},
			}},
			{id: 6, role: "assistant", done: true, text: "问题出在 **连接池等待没有遵循上下文超时**：\n\n1. `pool.Get()` 会无限等待空闲连接；\n2. 高并发时登录请求堆积，最终触发 5 秒超时。\n\n已改为 `pool.GetContext(ctx)`：\n\n```go\nconn, err := pool.GetContext(ctx)\ndefer conn.Release()\n```"},
		}
	case "cards":
		return []*uiMsg{
			{id: 1, role: "user", text: "查一下项目里所有 const 用法，再搜一下 cimi 的官网。", done: true},
			{id: 2, role: "tool", done: true, tool: &toolView{id: "g1", name: "grep", args: `{"pattern":"const"}`,
				result: "a.ts:12: const a = 1\na.ts:40: return a\nb.ts:7: const b = 2\n", open: true}},
			{id: 3, role: "tool", done: true, tool: &toolView{id: "w1", name: "web_search", args: `{"query":"cimi harness"}`,
				result: "1. Cimi Harness 文档\n   https://cimi.example.com/docs\n   Everyone, AI Native 的智能体工作台。\n\n2. 发布说明\n   https://cimi.example.com/changelog\n   最新版本的改动。\n", open: true}},
			{id: 4, role: "tool", done: true, tool: &toolView{id: "r1", name: "read_file", args: `{"path":"missing.ts"}`,
				result: "error: no such file", failed: true, open: true}},
			{id: 5, role: "assistant", reasoning: "先确认 b.ts 是否被引用……", text: ""},
		}
	}
	return nil
}

func TestChatScreenshots(t *testing.T) {
	if os.Getenv("CIMI_SHOT") == "" {
		t.Skip("set CIMI_SHOT=1 to render conversation screenshots")
	}
	out := filepath.Join("..", "shots", "chat")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, scene := range []string{"welcome", "chat", "cards"} {
		for _, dark := range []bool{false, true} {
			a := newTestApp(t)
			ses, err := a.store.New(a.cfg.WorkDir, "标准", "登录超时排查")
			if err != nil {
				t.Fatal(err)
			}
			a.ses = ses
			a.loadedID = ses.Meta.ID
			a.selectedID = ses.Meta.ID
			a.page = "chat"
			a.msgs = chatShotMessages(scene)
			a.nextID = len(a.msgs) + 1
			if dark {
				a.cfg.Theme = "深夜"
				a.theme = dshTheme("深夜")
			}
			if dark {
				a.cfg.Theme = "深夜"
				a.theme = dshTheme("深夜")
			}
			if scene == "cards" {
				a.busy = true
				a.pending = &pendingApproval{id: "call-1", tool: "bash", args: "rm -rf ./build && make release", ch: make(chan agent.Decision, 1)}
			}
			tt := ui.NewTester(a.view, 1440, 900)
			tt.SetScale(2)
			tt.SetLocale("zh-Hans")
			tt.SetDark(dark)
			tt.Frame()
			for range 3 {
				tt.Advance(time.Second)
				tt.Frame()
			}
			name := scene + "-light.png"
			if dark {
				name = scene + "-dark.png"
			}
			chatShotWrite(t, filepath.Join(out, name), chatShotHalve(tt.Image()))
		}
	}
}

func chatShotWrite(t *testing.T, path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func chatShotHalve(src *image.RGBA) *image.RGBA {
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
