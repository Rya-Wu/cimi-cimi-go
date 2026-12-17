package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarPluginsSitUnderNewSession(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("插件"); err != nil {
		t.Fatalf("sidebar plugins: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if a.page != "plugins" || !tt.HasText("安装、启用和配置插件") {
		t.Fatalf("plugins page: page=%s texts=%v", a.page, tt.Texts())
	}
}

func TestSidebarScheduleUnderPlugins(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("定时任务"); err != nil {
		t.Fatalf("sidebar schedule: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if a.page != "schedule" || !tt.HasText("还没有定时任务") {
		t.Fatalf("schedule page: page=%s texts=%v", a.page, tt.Texts())
	}
}

func TestEmptyHeaderHidesTitleAndUsesRightRailIcon(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("打开右侧边栏"); err != nil {
		t.Fatalf("right rail: %v", err)
	}
	tt.Frame()
	if !a.rightOpen {
		t.Fatal("right rail did not open from the header icon")
	}
}

func TestComposerFallsBackToDefaultWorkspace(t *testing.T) {
	a := newTestApp(t)
	a.cfg.WorkDir = ""
	a.cfg.Workspaces = nil
	a.fWorkDir = ""
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if got := a.composerPlaceholder(); got != "描述你想要构建的内容, / 调用指令, @ 文件或对话" {
		t.Fatalf("placeholder %q", got)
	}
	if ws := a.currentWorkspace(); !samePath(ws, defaultWorkspaceOverride) || !samePath(a.cfg.WorkDir, ws) {
		t.Fatalf("workspace %q workdir %q", ws, a.cfg.WorkDir)
	}
}

func TestSettingsOpensAsModalOnAccount(t *testing.T) {
	a := newTestApp(t)
	a.openSettings()
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if a.page != "settings" || a.setSection != "账号" {
		t.Fatalf("page=%s section=%s", a.page, a.setSection)
	}
	if !tt.HasText("Cimi Harness") || !tt.HasText("Everyone, AI Native") {
		t.Fatalf("chat chrome lost behind settings: %v", tt.Texts())
	}
	if tt.HasText("保存设置") {
		t.Fatalf("save button still visible: %v", tt.Texts())
	}
}

func TestComposerTakeoverHidesDraft(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "接管")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.page = "chat"
	a.planReview = true
	a.planText = "# 计划\n\n说明"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("计划待审") || !tt.HasText("同意执行") {
		t.Fatalf("takeover: %v", tt.Texts())
	}
	if tt.HasText("文件或图片拖动到此处即可添加") {
		t.Fatalf("draft chrome under takeover: %v", tt.Texts())
	}
}
