package main

import (
	"runtime"
	"strings"
	"testing"
	cimui "mygo-harness/internal/ui"
)

func TestApplyCwdTemplateWindowsShell(t *testing.T) {
	got := applyCwdTemplate(standardPrompt, `C:\ws`, `C:\data`)
	if !strings.Contains(got, runtime.GOOS) {
		t.Fatalf("missing os: %s", got)
	}
	if runtime.GOOS == "windows" {
		if !strings.Contains(got, "pwsh") || !strings.Contains(got, "$env:NAME") || !strings.Contains(got, "write_file") {
			t.Fatalf("windows hint missing: %s", got)
		}
	} else if strings.Contains(got, "pwsh -Command") {
		t.Fatalf("windows hint on %s: %s", runtime.GOOS, got)
	}
	if strings.Contains(got, "{windows_shell}") || strings.Contains(got, "{os}") {
		t.Fatalf("unreplaced placeholders: %s", got)
	}
}

func TestMarkdownMentionsPath(t *testing.T) {
	if !cimui.MarkdownMentionsPath("见 ![cat](cat.jpg)", "cat.jpg") {
		t.Fatal("basename image")
	}
	if cimui.MarkdownMentionsPath("路径 cat.jpg", "cat.jpg") {
		t.Fatal("plain path should not count as markdown image")
	}
}
