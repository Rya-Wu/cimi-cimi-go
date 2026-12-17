package tools

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTerminalSessionIsATTY(t *testing.T) {
	s := NewTerminalSession(t.TempDir())
	t.Cleanup(func() { _ = s.Close() })
	if err := s.EnsureStarted(); err != nil {
		t.Fatal(err)
	}
	if !s.Running() || !s.Connected() {
		t.Fatalf("running=%v connected=%v", s.Running(), s.Connected())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	name, _ := s.program()
	var out string
	switch {
	case strings.Contains(strings.ToLower(name), "powershell"), strings.Contains(strings.ToLower(name), "pwsh"):
		out, _ = s.Run(ctx, `{"command":"[console]::IsOutputRedirected"}`)
		if strings.Contains(strings.ToLower(out), "true") {
			t.Fatalf("stdout redirected (pipe, not ConPTY): %q", out)
		}
		if !strings.Contains(strings.ToLower(out), "false") {
			t.Fatalf("expected console IsOutputRedirected=False: %q", out)
		}
	default:
		out, _ = s.Run(ctx, `{"command":"test -t 1 && echo ISTY"}`)
		if !strings.Contains(out, "ISTY") {
			t.Fatalf("stdin is not a tty: %q os=%s shell=%s", out, runtime.GOOS, name)
		}
	}
}
