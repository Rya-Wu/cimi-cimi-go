package main

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/icon.png
var brandPNG []byte

// brandIcon is the installed Cimi Harness mark, shown in the window, the
// tray, and the product surfaces of the main window.
var brandIcon = decodeBrand()

func decodeBrand() *ui.Bitmap {
	b, err := ui.DecodeBitmap(brandPNG)
	if err != nil {
		return nil
	}
	return b
}

// brandMark draws the product icon at px by px device-independent pixels.
func brandMark(c *ui.Context, px float32) {
	if brandIcon == nil {
		ui.Icon(c, icoBot).FontSize(px)
		return
	}
	ui.Image(c, brandIcon).Size(px, px)
}
