package main

import (
	"strings"
	"testing"
)

func TestSlashCommandRejectsAttachments(t *testing.T) {
	a := newTestApp(t)
	a.cfg.APIKey = "test"
	a.input = "/compact now"
	a.pendingFiles = []pendingAttachment{{Name: "note.txt"}}
	a.send()
	if a.errText != "/compact 不接受附件，请先移除附件" || a.input != "/compact now" || len(a.pendingFiles) != 1 {
		t.Fatalf("compact: err=%q input=%q files=%d", a.errText, a.input, len(a.pendingFiles))
	}

	a.errText = ""
	a.pendingFiles = nil
	a.input = "/help"
	a.send()
	if a.input != "" || len(a.msgs) == 0 || a.msgs[len(a.msgs)-1].text == "" {
		t.Fatalf("help still runs: input=%q msgs=%d", a.input, len(a.msgs))
	}

	a.input = "/nope"
	a.pendingFiles = []pendingAttachment{{Name: "note.txt"}}
	a.send()
	if strings.Contains(a.errText, "未知命令") || a.input != "" {
		t.Fatalf("unknown slash should send as text: err=%q input=%q", a.errText, a.input)
	}
	var sent bool
	for _, m := range a.msgs {
		if m.role == "user" && m.text == "/nope" {
			sent = true
		}
	}
	if !sent {
		t.Fatalf("user text missing: %v", a.msgs)
	}
}
