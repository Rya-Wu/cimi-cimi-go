package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBrowserRestoreAndUnknownAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><body>侧栏网页内容</body></html>"))
	}))
	t.Cleanup(srv.Close)
	a := newTestApp(t)
	a.rightOpen = true
	a.openBrowserTab(srv.URL)
	if len(a.rightTabs) != 1 || a.lastBrowserURL != srv.URL {
		t.Fatalf("opened tabs=%d url=%q err=%q", len(a.rightTabs), a.lastBrowserURL, a.errText)
	}
	a.rightTabs[0].addressUnknown = true
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !tt.HasText("URL 已变化") || !tt.HasText("页面已跳转；当前载体无法读取新的 URL。") {
		t.Fatalf("unknown address: %v", tt.Texts())
	}
	a.closeRightTab(0)
	tt.Frame()
	if !tt.HasText("上次打开") || !tt.HasText(srv.URL) || !tt.HasText("恢复页面") || !tt.HasText("网页") {
		t.Fatalf("restore: %v", tt.Texts())
	}
	if err := tt.Click("恢复页面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.rightTabs) != 1 || a.rightTabs[0].url != srv.URL || a.rightGuide {
		t.Fatalf("restored tabs=%d guide=%v url=%q err=%q", len(a.rightTabs), a.rightGuide, tabURL(a), a.errText)
	}
}

func tabURL(a *app) string {
	if len(a.rightTabs) == 0 {
		return ""
	}
	return a.rightTabs[0].url
}
