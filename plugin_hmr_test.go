package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/agent"
)

func specHas(ag *agent.Agent, name string) bool {
	if ag == nil {
		return false
	}
	for _, s := range ag.Specs {
		if s.Function.Name == name {
			return true
		}
	}
	return false
}

func packageSpecDesc(ag *agent.Agent, name string) string {
	if ag == nil {
		return ""
	}
	for _, s := range ag.PackageSpecs {
		if s.Function.Name == name {
			return s.Function.Description
		}
	}
	return ""
}

func TestPluginHotReloadAppliesWithoutNextMessage(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "hmr")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.ag = a.newAgentFor(ses)
	if !specHas(a.ag, "bash") {
		t.Fatal("standard agent missing bash")
	}
	live := a.ag
	a.setEnabled("bash", false)
	if a.ag != live {
		t.Fatal("idle toggle must remount in place, not drop the agent")
	}
	if specHas(a.ag, "bash") {
		t.Fatal("bash still mounted after disable")
	}
	if !strings.HasPrefix(a.pluginHMR, "已热加载：插件 bash") {
		t.Fatalf("hmr notice: %q", a.pluginHMR)
	}
	a.setEnabled("bash", true)
	if !specHas(a.ag, "bash") {
		t.Fatal("bash not remounted after enable")
	}
}

func TestPluginHotReloadKeepsShellWhileBusy(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "极简", "hmr-busy")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.ag = a.newAgentFor(ses)
	if a.ag.Shell == nil {
		t.Fatal("极简 agent missing persistent shell")
	}
	a.busy = true
	shell := a.ag.Shell
	a.setEnabled("write_file", false)
	if a.ag == nil {
		t.Fatal("busy toggle dropped the agent")
	}
	if a.ag.Shell != shell {
		t.Fatal("busy toggle replaced the persistent shell")
	}
	if specHas(a.ag, "write_file") {
		t.Fatal("write_file still mounted during busy hot reload")
	}
	if !strings.HasPrefix(a.pluginHMR, "已热加载：") {
		t.Fatalf("expected applied HMR while busy, got %q", a.pluginHMR)
	}
}

func TestPluginHotReloadRestartRequiredWithoutAgent(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "hmr-restart")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.busy = true
	a.hotReload("插件 bash", false)
	if !strings.HasPrefix(a.pluginHMR, "需要重启会话才能加载：") {
		t.Fatalf("restart-required notice: %q", a.pluginHMR)
	}
}

func TestPluginControlHotReloadCopy(t *testing.T) {
	a := newTestApp(t)
	out, failed := a.pluginControl("disable", "bash")
	if failed {
		t.Fatal(out)
	}
	if !strings.Contains(out, "已热加载") || strings.Contains(out, "下一条") {
		t.Fatalf("pluginControl copy: %q", out)
	}
}

func TestPluginPackageFileWatchReloads(t *testing.T) {
	a := newTestApp(t)
	src := t.TempDir()
	writePluginSource(t, src, "demo-pack")
	if _, err := installFromPath(a.dataDir, src); err != nil {
		t.Fatal(err)
	}
	a.refreshPackages()
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "hmr-watch")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.ag = a.newAgentFor(ses)
	if !strings.Contains(packageSpecDesc(a.ag, "demo_hello"), "v1.0.0") {
		t.Fatalf("package spec: %q", packageSpecDesc(a.ag, "demo_hello"))
	}

	man := filepath.Join(a.dataDir, "plugins", "demo-pack", "plugin.json")
	body, err := os.ReadFile(man)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(body), "1.0.0", "2.0.0", 1)
	if updated == string(body) {
		t.Fatalf("installed manifest has no 1.0.0: %s", body)
	}
	if err := os.WriteFile(man, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(man, future, future); err != nil {
		t.Fatal(err)
	}
	a.hmrLastPoll = time.Time{}
	a.settlePluginHMR()
	if !strings.Contains(packageSpecDesc(a.ag, "demo_hello"), "v2.0.0") {
		t.Fatalf("watch did not remount: %q notice=%q", packageSpecDesc(a.ag, "demo_hello"), a.pluginHMR)
	}
	if !strings.Contains(a.pluginHMR, "插件文件已更新") {
		t.Fatalf("file-watch notice: %q", a.pluginHMR)
	}
}

func TestPluginHotReloadNoticeOnPluginsPage(t *testing.T) {
	a := newTestApp(t)
	a.selectedID = "page:plugins"
	a.setEnabled("bash", false)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if !tt.HasText("已热加载：插件 bash") {
		t.Fatalf("plugins page missing HMR notice (texts=%v)", tt.Texts())
	}
	if !tt.HasText("插件") {
		t.Fatal("sidebar plugins item missing")
	}
}
