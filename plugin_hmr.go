package main

import (
	"os"
	"path/filepath"
	"time"
)

const pluginHMRPoll = time.Second

// hotReload remounts the live agent toolset after a plugin, package, or MCP
// change. When a session is already running, bindSessionAgent updates Specs
// in place (Cordis applied). When there is no agent to bind during a turn,
// the notice is restart-required.
func (a *app) hotReload(reason string, rescan bool) {
	if rescan {
		a.refreshPackages()
	}
	applied := "已热加载：" + reason
	if a.ses == nil {
		if !a.busy {
			a.dropAgent()
		}
		a.pluginHMR = applied
		return
	}
	if a.ag != nil {
		a.bindSessionAgent(a.ag, a.ses)
		a.pluginHMR = applied
		return
	}
	if a.busy {
		a.pluginHMR = "需要重启会话才能加载：" + reason
		return
	}
	a.ag = a.newAgentFor(a.ses)
	a.pluginHMR = applied
}

// settlePluginHMR remounts when installed plugin.json or scripts change.
func (a *app) settlePluginHMR() {
	if time.Since(a.hmrLastPoll) < pluginHMRPoll {
		return
	}
	a.hmrLastPoll = time.Now()
	if a.pluginFilesChanged() {
		a.hotReload("插件文件已更新", false)
	}
}

func (a *app) pluginFilesChanged() bool {
	pkgs := installedPackages(a.dataDir)
	next := pluginFileMTimes(a.dataDir, pkgs)
	if mtimeMapsEqual(a.pluginMTimes, next) {
		return false
	}
	a.pkgCache = pkgs
	a.pluginMTimes = next
	return true
}

func pluginFileMTimes(dataDir string, pkgs []PluginPackage) map[string]time.Time {
	out := make(map[string]time.Time, len(pkgs)*2)
	root := pluginsRoot(dataDir)
	for _, pkg := range pkgs {
		paths := []string{filepath.Join(root, pkg.ID, "plugin.json")}
		for _, tl := range pkg.Tools {
			paths = append(paths, filepath.Join(root, pkg.ID, tl.Script))
		}
		for _, p := range paths {
			st, err := os.Stat(p)
			if err != nil {
				continue
			}
			out[p] = st.ModTime()
		}
	}
	return out
}

func mtimeMapsEqual(a, b map[string]time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for k, t := range a {
		u, ok := b[k]
		if !ok || !t.Equal(u) {
			return false
		}
	}
	return true
}
