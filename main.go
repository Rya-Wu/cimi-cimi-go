// DeepSeek Harness — a native desktop replica of the original DeepSeek
// Harness v0.1, drawn by MyGo's native UI toolkit: no webview, no HTML,
// no cgo. Sessions grouped by workspace, four agent modes, a timeline of
// tool calls, an append-only Trajectory, tool approvals and /commands.
//
//	go run .
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.SetName("Cimi Harness")
	mygo.App.SetVersion("0.2.2")

	a := newApp()
	// Before Run: force the Windows title bar to follow 雾白/深夜 instead of
	// the OS AppsUseLightTheme bit (SetTheme alone only paints page content).
	syncNativeAppearance(a.cfg.Theme)

	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Cimi Harness",
			Width:           1200,
			Height:          780,
			MinWidth:        960,
			MinHeight:       600,
			StateKey:        "main",
			Content:         ui.View(a.view),
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  48,
			AutoHideMenuBar: true,
			CornerRadius:    16,
			BackgroundColor: "#f7f7f8",
		})
		if err := a.win.SetIcon(brandPNG); err != nil {
			log.Printf("window icon: %v", err)
		}
		if _, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "cimi",
			Icon:    brandPNG,
			ToolTip: "Cimi Harness",
		}); err != nil {
			log.Printf("tray icon: %v", err)
		}
		mountAppMenu(a)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
