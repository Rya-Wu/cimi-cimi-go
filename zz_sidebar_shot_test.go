package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSidebarShots writes full-window screenshots for visual review; set
// CIMI_SHOT to the output directory to run it.
func TestSidebarShots(t *testing.T) {
	out := os.Getenv("CIMI_SHOT")
	if out == "" {
		t.Skip("CIMI_SHOT not set")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp(t)
		root := t.TempDir()
		var dirs []string
		for _, name := range []string{"deepseek-harness", "cimi-go"} {
			dir := filepath.Join(root, name)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			dirs = append(dirs, dir)
		}
		a.cfg.WorkDir = dirs[0]
		a.fWorkDir = dirs[0]
		a.cfg.Workspaces = []string{normalizeWS(dirs[0]), normalizeWS(dirs[1])}
		seed := []struct {
			dir, title string
			ago        time.Duration
		}{
			{dirs[0], "重构侧边栏组件", 5 * time.Minute},
			{dirs[0], "修复会话拖拽排序", 2 * time.Hour},
			{dirs[0], "梳理 Lobe 组件映射", 26 * time.Hour},
			{dirs[1], "主题令牌对齐", 3 * 24 * time.Hour},
			{dirs[1], "截图对比流程", 9 * 24 * time.Hour},
		}
		for i, s := range seed {
			ses, err := a.store.New(s.dir, "标准", s.title)
			if err != nil {
				t.Fatal(err)
			}
			writeSessionUpdated(t, ses, time.Now().Add(-s.ago), false)
			if i == 0 {
				a.ses = ses
				a.selectedID = ses.Meta.ID
				a.loadedID = ses.Meta.ID
				a.page = "chat"
			}
		}
		variant := "白昼"
		if dark {
			variant = "深夜"
		}
		a.theme = dshTheme(variant)
		tt := ui.NewTester(a.view, 1440, 900)
		tt.SetScale(2)
		tt.SetLocale("zh-Hans")
		tt.SetDark(dark)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		name := "sidebar-light.png"
		if dark {
			name = "sidebar-dark.png"
		}
		sbWriteShot(t, filepath.Join(out, name), tt)

		if !dark {
			r, ok := tt.Find("会话行 修复会话拖拽排序")
			if !ok {
				t.Fatal("hover row missing")
			}
			tt.Move(r.X+60, r.Y+r.H/2)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			tt.Frame()
			sbWriteShot(t, filepath.Join(out, "sidebar-hover-light.png"), tt)
		}
	}
}

func sbWriteShot(t *testing.T, path string, tt *ui.Tester) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
