package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAppConfigGuideIsInPrompt(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "guide")
	if err != nil {
		t.Fatal(err)
	}
	prompt := a.newAgentFor(ses).SystemPrompt
	want := []string{
		filepath.Join(a.dataDir, "config.json"),
		filepath.Join(a.dataDir, "mcp.json"),
		filepath.Join(a.dataDir, "presets.json"),
		filepath.Join(a.dataDir, "plugins"),
		filepath.Join(a.dataDir, "markets.json"),
		filepath.Join(a.dataDir, "profiles", "schedule.json"),
		"enabled_tools",
		"SKILL.md",
		filepath.Join(ses.Meta.Workspace, "AGENTS.md"),
		"# App configuration",
	}
	if a.cmhHome != "" {
		want = append(want, filepath.Join(a.cmhHome, ".credentials.yaml"))
	}
	for _, needle := range want {
		if !strings.Contains(prompt, needle) {
			t.Errorf("prompt missing %s", needle)
		}
	}
}
