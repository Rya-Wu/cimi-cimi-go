package main

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestQuotedPathCannotBeAttached(t *testing.T) {
	a := newTestApp(t)
	a.addAttachmentPath("notes\"draft.md")
	if a.errText != "路径含有无法引用的字符，请改名后再试" || len(a.pendingFiles) != 0 {
		t.Fatalf("quoted path: %q files=%v", a.errText, a.pendingFiles)
	}
	a.addAttachmentPath("ok.md")
	if a.errText == "路径含有无法引用的字符，请改名后再试" {
		t.Fatal("plain path was rejected")
	}
}

func TestTextOnlyModelRejectsImages(t *testing.T) {
	a := newTestApp(t)
	a.cfg.CatalogCustomized = true
	a.cfg.Catalog = []CatalogModel{{ID: "text-only", Name: "Text"}}
	a.cfg.Model = "text-only"
	png := filepath.Join(a.cfg.WorkDir, "pic.png")
	if err := os.WriteFile(png, []byte{0x89, 'P', 'N', 'G'}, 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("pic.png")
	if a.errText != "当前模型不支持图片，请切换支持图片的模型" || len(a.pendingFiles) != 0 {
		t.Fatalf("text model: %q files=%v", a.errText, a.pendingFiles)
	}
	note := filepath.Join(a.cfg.WorkDir, "note.txt")
	if err := os.WriteFile(note, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("note.txt")
	if a.errText != "" || len(a.pendingFiles) != 1 {
		t.Fatalf("text file: %q files=%v", a.errText, a.pendingFiles)
	}
}

func TestImageAttachmentLimits(t *testing.T) {
	a := newTestApp(t)
	bmp := filepath.Join(a.cfg.WorkDir, "scan.bmp")
	if err := os.WriteFile(bmp, []byte("bmp"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("scan.bmp")
	if a.errText != "仅支持 PNG、JPG、WebP、GIF 格式的图片" {
		t.Fatalf("bmp: %q", a.errText)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	png := encoded.Bytes()
	for i := 0; i < 20; i++ {
		name := filepath.Join(a.cfg.WorkDir, fmt.Sprintf("img-%02d.png", i))
		if err := os.WriteFile(name, png, 0o644); err != nil {
			t.Fatal(err)
		}
		a.addAttachmentPath(filepath.Base(name))
		if a.errText != "" {
			t.Fatalf("image %d: %q", i, a.errText)
		}
	}
	extra := filepath.Join(a.cfg.WorkDir, "extra.png")
	if err := os.WriteFile(extra, png, 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("extra.png")
	if a.errText != "一条消息最多添加 20 张图片" {
		t.Fatalf("count: %q files=%d", a.errText, len(a.pendingFiles))
	}

	wide := filepath.Join(a.cfg.WorkDir, "wide.png")
	if err := os.WriteFile(wide, pngClaim(8193, 1), 0o644); err != nil {
		t.Fatal(err)
	}
	a.pendingFiles = nil
	a.addAttachmentPath("wide.png")
	if a.errText != "图片宽高不能超过 8192px，请缩小后重试" {
		t.Fatalf("dimension: %q", a.errText)
	}
	dense := filepath.Join(a.cfg.WorkDir, "dense.png")
	if err := os.WriteFile(dense, pngClaim(8192, 8192), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("dense.png")
	if a.errText != "图片分辨率过大，请压缩后重试" {
		t.Fatalf("pixels: %q", a.errText)
	}
	broken := filepath.Join(a.cfg.WorkDir, "broken.png")
	if err := os.WriteFile(broken, pngClaim(2, 2), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("broken.png")
	if a.errText != "仅支持 PNG、JPG、WebP、GIF 格式的图片" {
		t.Fatalf("malformed: %q", a.errText)
	}
}

// pngClaim is a PNG signature plus an IHDR of the given size. It is enough to
// read dimensions, and it does not decode as a finished image.
func pngClaim(w, h int) []byte {
	data := []byte{
		byte(w >> 24), byte(w >> 16), byte(w >> 8), byte(w),
		byte(h >> 24), byte(h >> 16), byte(h >> 8), byte(h),
		8, 2, 0, 0, 0,
	}
	body := append([]byte("IHDR"), data...)
	sum := crc32.ChecksumIEEE(body)
	out := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	out = append(out, byte(len(data)>>24), byte(len(data)>>16), byte(len(data)>>8), byte(len(data)))
	out = append(out, body...)
	out = append(out, byte(sum>>24), byte(sum>>16), byte(sum>>8), byte(sum))
	return out
}
