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

func TestChatReplyLoadsRelativeImage(t *testing.T) {
	a := newTestApp(t)
	pic := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
			pic.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, pic); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "chart.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "图片")
	if err != nil {
		t.Fatal(err)
	}
	a.ses, a.loadedID, a.selectedID, a.page = ses, ses.Meta.ID, ses.Meta.ID, "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "画个图", done: true},
		{id: 2, role: "assistant", text: "结果如下\n\n![图表](chart.png)\n", done: true},
	}
	tt := ui.NewTester(a.view, 1200, 900)
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if r, ok := tt.Find("图表"); ok {
			px := color.RGBAModel.Convert(tt.Image().At(int(r.X+r.W/2), int(r.Y+r.H/2))).(color.RGBA)
			if px.R > 150 && px.G < 80 && px.B < 80 {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("chat image never drew: %v", tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestMarkdownPreviewLoadsRelativeImage(t *testing.T) {
	a := newTestApp(t)
	dir := filepath.Join(a.cfg.WorkDir, "docs")
	if err := os.MkdirAll(filepath.Join(dir, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	pic := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
			pic.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, pic); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "img", "red dot.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	md := "# 图片\n\n![示意图](img/red%20dot.png)\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	a.rightOpen = true
	a.openMarkdownTab(filepath.Join(dir, "README.md"))
	tt := ui.NewTester(a.view, 1400, 900)
	red := func() bool {
		r, ok := tt.Find("示意图")
		if !ok {
			return false
		}
		px := color.RGBAModel.Convert(tt.Image().At(int(r.X+r.W/2), int(r.Y+r.H/2))).(color.RGBA)
		return px.R > 150 && px.G < 80 && px.B < 80
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if red() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("image never drew: %v", tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
