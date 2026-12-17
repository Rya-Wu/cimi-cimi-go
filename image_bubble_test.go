package main

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBrokenSentImageOffersRetry(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	a.msgs = []*uiMsg{{
		id: 1, role: "user", text: "图", done: true,
		images: []sentImage{{name: "broken.png", data: []byte("not an image")}},
	}}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("图片加载失败，点击重试") || tt.HasText("查看原图") {
		t.Fatalf("broken: %v", tt.Texts())
	}
	if err := tt.Click("图片加载失败，点击重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("图片加载失败，点击重试") {
		t.Fatalf("retry still broken: %v", tt.Texts())
	}

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	a.msgs[0].images[0].data = encoded.Bytes()
	a.msgs[0].images[0].failed = false
	tt.Frame()
	if !tt.HasText("查看原图") || tt.HasText("图片加载失败，点击重试") {
		t.Fatalf("recovered: %v", tt.Texts())
	}
}
