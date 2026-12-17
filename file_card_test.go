package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFileCardMeta(t *testing.T) {
	if fileCardMeta(`C:\work\REPORT.PDF`, 3) != "PDF 3B" {
		t.Fatalf("pdf: %q", fileCardMeta(`C:\work\REPORT.PDF`, 3))
	}
	if fileCardMeta(".env", 3) != "ENV 3B" || fileCardMeta("archive.tar.gz", 3) != "GZ 3B" {
		t.Fatalf("dot: %q %q", fileCardMeta(".env", 3), fileCardMeta("archive.tar.gz", 3))
	}
	if fileCardMeta("Makefile", 12) != "12B" || fileCardMeta("trailing.", 4) != "4B" {
		t.Fatalf("empty suffix: %q %q", fileCardMeta("Makefile", 12), fileCardMeta("trailing.", 4))
	}
	if fileExtensionLabel("long.ABCDEFGHIJK") != "ABCDEFGH" {
		t.Fatalf("clip: %q", fileExtensionLabel("long.ABCDEFGHIJK"))
	}

	a := newTestApp(t)
	a.page = "chat"
	a.pendingFiles = []pendingAttachment{
		{Name: "report.pdf", Bytes: 3},
		{Name: "shot.png", IsImage: true, Bytes: 9},
		{Name: "folder/", Bytes: 0},
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("PDF 3B") || !tt.HasText("待发送文件") || !tt.HasText("待发送图片") {
		t.Fatalf("card: %v", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if text == "PNG 9B" || text == "0B" {
			t.Fatalf("unexpected meta %q in %v", text, tt.Texts())
		}
	}
}
