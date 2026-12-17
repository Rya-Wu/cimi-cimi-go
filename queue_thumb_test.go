package main

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestQueueAttachmentThumbnails(t *testing.T) {
	a := newTestApp(t)
	a.page = "chat"
	a.busy = true
	pngBytes := tinyPNG(t)
	a.input = "带图消息"
	a.pendingFiles = []pendingAttachment{
		{Name: "report.csv", Bytes: 427},
		{Name: "shot.png", IsImage: true, MIME: "image/png", Data: pngBytes, Bytes: int64(len(pngBytes))},
	}
	a.enqueueDraft(a.input)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if len(a.pendingFiles) != 0 || len(a.sendQueue) != 1 || a.sendQueue[0].text != "带图消息" {
		t.Fatalf("queued: files=%v queue=%#v", a.pendingFiles, a.sendQueue)
	}
	texts := tt.Texts()
	fileAt, imageAt := -1, -1
	for i, text := range texts {
		if text == "排队文件 report.csv" {
			fileAt = i
		}
		if text == "排队消息图片" {
			imageAt = i
		}
	}
	if fileAt < 0 || imageAt < 0 || fileAt > imageAt || !tt.HasText("report.csv") || !tt.HasText("427B") || !tt.HasText("带图消息") {
		t.Fatalf("thumb order file=%d image=%d texts=%v", fileAt, imageAt, texts)
	}
	if !tt.HasText("包含非文本内容，暂不支持编辑") {
		t.Fatalf("edit hint: %v", tt.Texts())
	}
	if err := tt.Click("编辑排队消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.queueEditing {
		t.Fatal("attachment row opened the editor")
	}

	a.sendQueue = []queuedMessage{{
		files: []*queuedFile{{pendingAttachment: pendingAttachment{Name: "bad.png", IsImage: true, Data: []byte("nope")}}},
	}}
	tt.Frame()
	if tt.HasText("排队消息图片") {
		t.Fatalf("broken image drew a thumbnail: %v", tt.Texts())
	}
}
