package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestHarnessSelectionOverridesLobeYellow(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := cimiTheme.Theme(dark)
		if th.Selection != harnessSelection {
			t.Fatalf("dark=%v Selection = %#v, want harness blue %#v", dark, th.Selection, harnessSelection)
		}
	}
}

func TestThemeSourceForMapsSkins(t *testing.T) {
	cases := []struct {
		skin string
		want mygo.ThemeSource
	}{
		{"雾白", mygo.ThemeLight},
		{"深夜", mygo.ThemeLight},
		{"跟随系统", mygo.ThemeLight},
		{"", mygo.ThemeLight},
	}
	for _, tc := range cases {
		if got := themeSourceFor(tc.skin); got != tc.want {
			t.Fatalf("skin %q: themeSourceFor = %q, want %q", tc.skin, got, tc.want)
		}
	}
}
