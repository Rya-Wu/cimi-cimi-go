package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/tools"
)

func TestRightSidebarTerminalMarkdownAndWeb(t *testing.T) {
	a := newTestApp(t)
	t.Cleanup(func() {
		for i := range a.rightTabs {
			if a.rightTabs[i].shell != nil {
				a.rightTabs[i].shell.Close()
			}
		}
	})
	note := filepath.Join(a.cfg.WorkDir, "notes.md")
	if err := os.WriteFile(note, []byte("# 侧栏笔记\n\n正文一段"), 0o644); err != nil {
		t.Fatal(err)
	}
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body><p>侧栏网页内容</p></body></html>"))
	}))
	defer page.Close()

	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if err := tt.Click("打开右侧边栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新建终端"); err != nil {
		t.Fatalf("new terminal: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("终端") {
		t.Fatalf("terminal tab missing: %v", tt.Texts())
	}
	if !tt.HasText("运行") {
		t.Fatalf("run control missing: %v", tt.Texts())
	}
	if len(a.rightTabs) == 0 {
		t.Fatal("terminal tab missing")
	}
	a.rightTermIn = "echo side-ok"
	a.runTerminalLine(&a.rightTabs[a.rightIndex])
	found := false
	for i := 0; i < 8 && !found; i++ {
		tt.Frame()
		if strings.Contains(a.rightTabs[a.rightIndex].body, "side-ok") {
			found = true
			break
		}
		for _, s := range tt.Texts() {
			if strings.Contains(s, "side-ok") {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatalf("terminal output missing body=%q texts=%v", a.rightTabs[a.rightIndex].body, tt.Texts())
	}

	if err := tt.Click("开始"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("工作区文件"); err != nil {
		t.Fatalf("open files: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("notes.md"); err != nil {
		t.Fatalf("open md: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("侧栏笔记") || !tt.HasText("正文一段") {
		t.Fatalf("markdown preview missing: %v", tt.Texts())
	}

	if err := tt.Click("开始"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("浏览器"); err != nil {
		t.Fatalf("open browser: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("输入 HTTP(S) 地址开始浏览") {
		t.Fatalf("blank browser: %v", tt.Texts())
	}
	a.rightTabs[a.rightIndex].url = page.URL
	tt.Frame()
	if err := tt.Click("前往"); err != nil {
		t.Fatalf("open web: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("侧栏网页内容") {
		t.Fatalf("web preview missing: err=%q tabs=%d texts=%v", a.errText, len(a.rightTabs), tt.Texts())
	}
	a.openBrowserTab("file:///C:/notes.md")
	if len(a.rightTabs) != 4 {
		t.Fatalf("file URL opened a browser tab, tabs=%d err=%s", len(a.rightTabs), a.errText)
	}
	if a.errText != "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。" {
		t.Fatalf("file URL error = %q", a.errText)
	}
}

func TestTerminalGuideMatchesHarness(t *testing.T) {
	a := newTestApp(t)
	t.Cleanup(func() { closeTerminals(a) })
	a.rightOpen = true
	a.rightWidth = 360
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !tt.HasText("新建终端") || !tt.HasText("在会话工作区运行命令") {
		t.Fatalf("guide: %v", tt.Texts())
	}
	if err := tt.Click("选择 Shell"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	shells := tools.AvailableShells()
	if len(shells) == 0 {
		if !tt.HasText("没有可用的 Shell") {
			t.Fatalf("empty shells: %v", tt.Texts())
		}
		return
	}
	if err := tt.Click(shells[0].Name); err != nil {
		t.Fatalf("pick shell: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if len(a.rightTabs) != 1 || a.rightTabs[0].title != shells[0].Name || a.rightTabs[0].kind != "terminal" {
		t.Fatalf("tab: %+v", a.rightTabs)
	}
	if a.rightTabs[0].shell == nil || (!a.rightTabs[0].shell.Running() && !strings.HasPrefix(a.rightTabs[0].status, "终端错误：")) {
		t.Fatalf("shell did not start: status=%q", a.rightTabs[0].status)
	}
}

func TestRightSidebarNewTab(t *testing.T) {
	a := newTestApp(t)
	t.Cleanup(func() {
		for _, tab := range a.rightTabs {
			if tab.shell != nil {
				tab.shell.Close()
			}
		}
	})
	a.rightOpen = true
	a.rightWidth = 360
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新标签页"); err != nil {
		t.Fatalf("new tab: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if len(a.rightTabs) != 2 || a.rightTabs[1].kind != "guide" || a.rightTabs[1].title != "开始" {
		t.Fatalf("tabs: %+v", a.rightTabs)
	}
	if !tt.HasText("终端") || !tt.HasText("新建终端") || !tt.HasText("工作区文件") {
		t.Fatalf("guide tab: %v", tt.Texts())
	}
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.rightTabs) != 2 || a.rightTabs[1].kind != "terminal" || a.rightIndex != 1 {
		t.Fatalf("开始 tab should give way to the terminal: %+v", a.rightTabs)
	}
}

func TestGuideCardsOpenDirectly(t *testing.T) {
	a := newTestApp(t)
	t.Cleanup(func() { closeTerminals(a) })
	a.rightOpen = true
	a.rightWidth = 420
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	for _, want := range []string{"工作区文件", "浏览会话工作区的文件", "新建终端", "在会话工作区运行命令", "浏览器", "浏览网页"} {
		if !tt.HasText(want) {
			t.Fatalf("guide missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("Markdown") || tt.HasText("正在读取 Shell…") {
		t.Fatalf("guide shows removed entries: %v", tt.Texts())
	}
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.rightTabs) != 1 || a.rightTabs[0].kind != "terminal" || a.rightTabs[0].title != "终端" || a.shellMenu {
		t.Fatalf("terminal not opened directly: menu=%v tabs=%+v", a.shellMenu, a.rightTabs)
	}
	a.rightGuide = true
	tt.Frame()
	if err := tt.Click("工作区文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.rightTabs) != 2 || a.rightTabs[1].kind != "files" || !tt.HasText("工作区文件根") {
		t.Fatalf("files page: %+v texts=%v", a.rightTabs, tt.Texts())
	}
	a.rightGuide = true
	tt.Frame()
	if err := tt.Click("工作区文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.rightTabs) != 2 || a.rightIndex != 1 || a.rightGuide {
		t.Fatalf("second open should focus the file page: index=%d tabs=%d", a.rightIndex, len(a.rightTabs))
	}
}

func TestRightSidebarHasNoSplit(t *testing.T) {
	a := newTestApp(t)
	t.Cleanup(func() { closeTerminals(a) })
	a.rightOpen = true
	a.rightWidth = 480
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if err := tt.Click("新建终端"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("分栏") || tt.HasText("调整分栏") {
		t.Fatalf("split control still shown: %v", tt.Texts())
	}
	if !tt.HasText("新标签页") || !tt.HasText("关闭「终端」") {
		t.Fatalf("header controls: %v", tt.Texts())
	}
}
