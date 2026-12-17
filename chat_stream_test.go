package main

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

func TestChatStreamRevealMatchesLitextPace(t *testing.T) {
	if chatStreamReveal.Unit != markdown.ByCharacter {
		t.Fatalf("unit %+v", chatStreamReveal.Unit)
	}
	if chatStreamReveal.Fade < 400*time.Millisecond {
		t.Fatalf("fade %v too short for Litext-like soft edge", chatStreamReveal.Fade)
	}
	if chatStreamReveal.CatchUp < 150*time.Millisecond || chatStreamReveal.CatchUp > 250*time.Millisecond {
		t.Fatalf("catch-up %v", chatStreamReveal.CatchUp)
	}
}

func TestChatStreamOptionsFadeInSpans(t *testing.T) {
	const src = "按字淡入的一段中文回复，用来核验错开透明度。"
	text := ""
	tt := ui.NewTester(func(c *ui.Context) {
		theme.Apply(c)
		c.Root().Background(ui.Hex("#ffffff"))
		o := &markdown.Options{
			Theme:  &markdown.Theme{FontSize: 14, LineHeight: 1.6, Text: ui.Hex("#111111")},
			Reveal: &chatStreamReveal,
		}
		markdown.Stream(c, text, o)
	}, 640, 240)
	text = src
	tt.Frame()
	first := strings.Join(tt.Texts(), "")
	if utf8.RuneCountInString(first) >= utf8.RuneCountInString(src) {
		t.Fatalf("burst showed at once: %q", first)
	}
	faded := false
	for range 30 {
		tt.Advance(15 * time.Millisecond)
		img := tt.Image()
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				r, g, b, a := img.At(x, y).RGBA()
				r, g, b, a = r>>8, g>>8, b>>8, a>>8
				if a < 200 {
					continue
				}
				lum := r + g + b
				if absU32(r, g) < 20 && absU32(g, b) < 20 && lum > 80 && lum < 600 {
					faded = true
					break
				}
			}
			if faded {
				break
			}
		}
		if faded {
			break
		}
	}
	if !faded {
		t.Fatal("expected mid-grey fade-in pixels on white")
	}
	for range 80 {
		tt.Advance(20 * time.Millisecond)
		if strings.Contains(strings.Join(tt.Texts(), ""), "错开透明度") {
			return
		}
	}
	t.Fatalf("did not finish revealing: %v", tt.Texts())
}

func TestFinishedAnswerShowsAtOnce(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	const body = "历史回复应当整段出现，不要再按字淡入。"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "看历史", done: true},
		{id: 2, role: "assistant", text: body, done: true},
	}
	tt := ui.NewTester(a.view, 960, 720)
	tt.Frame()
	if !tt.HasText(body) {
		t.Fatalf("finished answer was not fully shown: %v", tt.Texts())
	}
}

func TestChatAssistantAnswerHasNoBubble(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "你好", done: true},
		{id: 2, role: "assistant", text: "助手正文直接铺在面板上，没有气泡底板。", done: true},
	}
	tt := ui.NewTester(a.view, 960, 720)
	tt.Frame()
	if !tt.HasText("助手正文直接铺在面板上") {
		t.Fatalf("missing answer: %v", tt.Texts())
	}
	img := tt.Image()
	var tx, ty int
	found := false
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y && !found; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			r, g, b, a = r>>8, g>>8, b>>8, a>>8
			if a > 200 && r < 50 && g < 50 && b < 50 {
				tx, ty, found = x, y, true
				break
			}
		}
	}
	if !found {
		t.Fatal("no text ink to probe")
	}
	// Sample to the right of a glyph; frameless prose keeps the near-white pane.
	sx := min(tx+20, img.Bounds().Max.X-1)
	r, g, b, _ := img.At(sx, ty).RGBA()
	r, g, b = r>>8, g>>8, b>>8
	if r+g+b < 700 {
		t.Fatalf("assistant looks boxed: neighbor=%d,%d,%d at %d,%d", r, g, b, sx, ty)
	}
}

func absU32(a, b uint32) uint32 {
	if a > b {
		return a - b
	}
	return b - a
}
