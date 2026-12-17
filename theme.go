package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// harnessSelection is deepseek-harness --dsw-alias-bg-document-selection:
// blue-500 (59,130,246) at 40% opacity, used in both light and dark themes.
// Lobe maps Selection to Yellow9 by default; we always override it.
var harnessSelection = ui.RGBA(59, 130, 246, 0.4)

// cimiTheme is Lobe UI's token set recolored to the 雾白 (light) and 深夜
// (dark) palettes. Lobe components only pick these colors up when the frame
// uses one of its two *ui.Theme values, so callers must pass those pointers
// to SetTheme rather than copies.
var cimiTheme = func() *theme.Config {
	l := *theme.Default().Tokens(false)
	l.BgLayout, l.BgContainer, l.BgElevated = ui.Hex("#f9fafb"), ui.Hex("#ffffff"), ui.Hex("#ffffff")
	l.Primary, l.PrimaryHover, l.PrimaryActive, l.PrimaryForeground = ui.Hex("#0f1115"), ui.Hex("#2c2c2e"), ui.Hex("#000000"), ui.Hex("#ffffff")
	l.Text = ui.Hex("#0f1115")
	d := *theme.Default().Tokens(true)
	d.BgLayout, d.BgContainer, d.BgElevated = ui.Hex("#232324"), ui.Hex("#151517"), ui.Hex("#2c2c2e")
	d.Primary, d.PrimaryHover, d.PrimaryActive, d.PrimaryForeground = ui.Hex("#f9fafb"), ui.Hex("#ffffff"), ui.Hex("#e9ecf2"), ui.Hex("#151517")
	d.Text = ui.Hex("#f9fafb")
	cfg := theme.NewConfig(l, d)
	applyHarnessSelection(cfg.Theme(false))
	applyHarnessSelection(cfg.Theme(true))
	return cfg
}()

func applyHarnessSelection(th *ui.Theme) {
	if th == nil {
		return
	}
	th.Selection = harnessSelection
}

// dshTheme is the fixed 雾白 window theme. The variant argument is ignored.
func dshTheme(variant string) *ui.Theme {
	_ = variant
	th := cimiTheme.Theme(false)
	applyHarnessSelection(th)
	return th
}

// themeSourceFor is the fixed light appearance for the OS window chrome.
func themeSourceFor(variant string) mygo.ThemeSource {
	_ = variant
	return mygo.ThemeLight
}

// syncNativeAppearance drives the OS window chrome to the fixed light appearance.
//
// Call only from the process main goroutine before App.Run, or from the UI
// thread after the app is ready. Off the main thread before Run, SetSource
// waits forever for an event loop that does not exist yet (headless tests).
func syncNativeAppearance(variant string) {
	mygo.Theme.SetSource(themeSourceFor(variant))
}
