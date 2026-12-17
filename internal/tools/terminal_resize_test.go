package tools

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTerminalSessionFollowsViewSize(t *testing.T) {
	s := NewTerminalSession(t.TempDir())
	probe := "tput cols"
	if runtime.GOOS == "windows" {
		s.Use("powershell.exe", "powershell")
		probe = "[Console]::WindowWidth"
	}
	if err := s.EnsureStarted(); err != nil {
		t.Skipf("no shell: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	resizer, ok := any(s.conn).(interface{ Resize(cols, rows int) error })
	if !ok {
		t.Fatal("the PTY connection does not take the view's size")
	}
	if err := resizer.Resize(52, 20); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	payload, _ := json.Marshal(map[string]string{"command": probe})
	out, failed := s.Run(t.Context(), string(payload))
	if failed || !strings.Contains(out, "52") {
		t.Fatalf("shell width after resize: failed=%v out=%q", failed, out)
	}
}
