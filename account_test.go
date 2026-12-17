package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAccountSettingsMatchHarness(t *testing.T) {
	a := newTestApp(t)
	a.cfg.APIKey = ""
	a.fKey = ""
	a.openSettings()
	a.setSection = "账号"
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	for _, want := range []string{"尚未登录", "当前未登录 DeepSeek Harness 账号", "登录 DeepSeek Harness 账号获取专属 API Key", "添加 API Key"} {
		if !tt.HasText(want) {
			t.Fatalf("signed out missing %q: %v", want, tt.Texts())
		}
	}
	for _, ban := range []string{"充值余额", "赠金余额", "查询用量", "登录后查看"} {
		if tt.HasText(ban) {
			t.Fatalf("balance residue %q still visible: %v", ban, tt.Texts())
		}
	}
	if err := tt.Click("添加 API Key"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.setSection != "模型" || !tt.HasText("模型目录") {
		t.Fatalf("api key: section=%q", a.setSection)
	}

	a.cfg.APIKey = "sk-test-1234567890"
	a.fKey = a.cfg.APIKey
	a.setSection = "账号"
	tt.Frame()
	for _, want := range []string{"已登录 Cimi"} {
		if !tt.HasText(want) {
			t.Fatalf("signed in missing %q: %v", want, tt.Texts())
		}
	}
	for _, ban := range []string{"充值余额", "赠金余额", "查询用量", "充值"} {
		if tt.HasText(ban) {
			t.Fatalf("balance residue %q still visible: %v", ban, tt.Texts())
		}
	}
}

func TestSettingsMCPSection(t *testing.T) {
	a := newTestApp(t)
	a.openSettings()
	a.setSection = "MCP"
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	for _, want := range []string{"已接入的 MCP", "还没有 MCP 服务器", "添加服务器"} {
		if !tt.HasText(want) {
			t.Fatalf("mcp empty missing %q: %v", want, tt.Texts())
		}
	}
	a.mcpNameInput = "sqlite"
	a.mcpCmdInput = "uvx mcp-server-sqlite"
	a.addMCPServer()
	tt.Frame()
	if !tt.HasText("sqlite") || !tt.HasText("uvx mcp-server-sqlite") {
		t.Fatalf("mcp server missing: %v", tt.Texts())
	}
}
