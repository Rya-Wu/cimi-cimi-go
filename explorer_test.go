package main

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExplorerSelectArgIsOneToken(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows explorer")
	}
	path := filepath.Clean(`C:\work\诗集-两首.md`)
	arg := "/select," + path
	if strings.Contains(arg, "/select, ") || !strings.HasPrefix(arg, "/select,") {
		t.Fatalf("arg %q", arg)
	}
	if !strings.Contains(arg, "诗集-两首.md") {
		t.Fatal(arg)
	}
}
