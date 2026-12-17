package main

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
)

// petImageFile loads a custom skin or the embedded default, then knocks out
// light studio backgrounds so only the character remains on a transparent
// desktop pet window.
func petImageFile(path string) *ui.Bitmap {
	path = strings.TrimSpace(path)
	var raw []byte
	if path != "" {
		b, err := os.ReadFile(path)
		if err == nil {
			raw = b
		}
	}
	if raw == nil {
		raw = petDefaultJPG
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		bmp, err := ui.DecodeBitmap(raw)
		if err != nil {
			return nil
		}
		return bmp
	}
	return ui.NewBitmap(knockoutPetBackground(img))
}

// knockoutPetBackground flood-fills light edge pixels to alpha 0 so JPEG
// studio backdrops do not paint a gray plate behind the character.
func knockoutPetBackground(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return dst
	}
	visited := make([]bool, w*h)
	queue := make([]int, 0, w*h/4)
	push := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		i := y*w + x
		if visited[i] || !petBackgroundPixel(dst, x, y) {
			return
		}
		visited[i] = true
		queue = append(queue, i)
	}
	for x := 0; x < w; x++ {
		push(x, 0)
		push(x, h-1)
	}
	for y := 0; y < h; y++ {
		push(0, y)
		push(w-1, y)
	}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		x, y := i%w, i/w
		off := dst.PixOffset(b.Min.X+x, b.Min.Y+y)
		// Premultiplied paths need zero RGB with zero alpha, not white+A0.
		dst.Pix[off+0] = 0
		dst.Pix[off+1] = 0
		dst.Pix[off+2] = 0
		dst.Pix[off+3] = 0
		push(x-1, y)
		push(x+1, y)
		push(x, y-1)
		push(x, y+1)
	}
	// Soften the cut edge: near-transparent fringe where neighbors were cleared.
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			if visited[i] {
				continue
			}
			clear := 0
			for _, d := range [...][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				ni := (y+d[1])*w + (x + d[0])
				if visited[ni] {
					clear++
				}
			}
			if clear == 0 {
				continue
			}
			off := dst.PixOffset(b.Min.X+x, b.Min.Y+y)
			a := dst.Pix[off+3]
			if a == 0 {
				continue
			}
			factor := 1 - float64(clear)/4
			dst.Pix[off+3] = uint8(float64(a) * factor)
		}
	}
	return dst
}

func petBackgroundPixel(img *image.NRGBA, x, y int) bool {
	c := img.NRGBAAt(img.Rect.Min.X+x, img.Rect.Min.Y+y)
	if c.A == 0 {
		return true
	}
	max := c.R
	if c.G > max {
		max = c.G
	}
	if c.B > max {
		max = c.B
	}
	min := c.R
	if c.G < min {
		min = c.G
	}
	if c.B < min {
		min = c.B
	}
	// Light gray / white studio backdrop: bright and low chroma.
	lum := (uint16(c.R)*3 + uint16(c.G)*6 + uint16(c.B)) / 10
	sat := max - min
	return lum >= 210 && sat <= 28 || lum >= 235 && sat <= 48
}
