package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestSettingsStayInAppAndFollowSystem(t *testing.T) {
	a := newTestApp(t)
	a.openSettings()
	if a.page != "settings" || a.settingsWin != nil {
		t.Fatalf("settings left the main page: page=%s win=%v", a.page, a.settingsWin)
	}
	if a.setSection != "账号" {
		t.Fatalf("section = %q", a.setSection)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("通用设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("雾白") {
		t.Fatalf("雾白 missing: %v", tt.Texts())
	}
	for _, name := range []string{"跟随系统", "深色", "深夜"} {
		if tt.HasText(name) {
			t.Fatalf("theme choice %s still shown: %v", name, tt.Texts())
		}
	}
	a.applySkin("深夜")
	if a.cfg.Theme != "雾白" || a.theme == nil || a.theme.Dark {
		t.Fatalf("theme stayed %q dark=%v", a.cfg.Theme, a.theme != nil && a.theme.Dark)
	}
	if a.theme.Selection != harnessSelection {
		t.Fatalf("Selection = %#v", a.theme.Selection)
	}
	if themeSourceFor("雾白") != mygo.ThemeLight || themeSourceFor("深夜") != mygo.ThemeLight {
		t.Fatal("theme source should stay light")
	}
}
