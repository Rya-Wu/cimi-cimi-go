package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ensures the Litext fade-up BaselineShift patch is present on the resolved
// mygo module. Re-apply with patches/apply-mygo-litext-fadeup.ps1 after a
// fresh go mod download.
func TestMygoLitextFadeUpPatched(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	spans := filepath.Join(home, "go", "pkg", "mod", "github.com", "egoist",
		"mygo@v0.8.4-0.20261108082913-9233663736ca", "ui", "markdown", "spans.go")
	b, err := os.ReadFile(spans)
	if err != nil {
		t.Fatalf("read %s: %v (run patches/apply-mygo-litext-fadeup.ps1)", spans, err)
	}
	body := string(b)
	if !strings.Contains(body, "BaselineShift = -(1 - alpha) * 6") {
		t.Fatalf("mygo fade-up missing in %s; run patches/apply-mygo-litext-fadeup.ps1", spans)
	}
	reveal := filepath.Join(filepath.Dir(spans), "reveal.go")
	rb, err := os.ReadFile(reveal)
	if err != nil {
		t.Fatal(err)
	}
	got := string(rb)
	if !strings.Contains(got, "easeOut(a)*32") || !strings.Contains(got, "14 * time.Millisecond") {
		t.Fatalf("mygo reveal stagger/32-level fade missing in %s", reveal)
	}
}
