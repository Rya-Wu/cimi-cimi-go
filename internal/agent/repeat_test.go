package agent

import "testing"

func TestRepeatNudgesIdenticalLoopWithoutStopping(t *testing.T) {
	a := &Agent{originUser: "写一首诗"}
	var reminded bool
	for i := 1; i <= 8; i++ {
		remind := a.noteRepeat("bash", `{"command":"ls"}`)
		if i == 3 || i == 5 {
			if remind == "" {
				t.Fatalf("step %d remind=%q", i, remind)
			}
			reminded = true
		}
		if i == 8 && remind != "" {
			t.Fatalf("step 8 still injects a stop: %q", remind)
		}
	}
	if !reminded {
		t.Fatal("missing nudge")
	}
	if remind := a.noteRepeat("read_file", `{"path":"a.go"}`); remind != "" {
		t.Fatal("a different tool should reset the identical streak")
	}
}

func TestRepeatNudgesSameToolDriftWithoutStopping(t *testing.T) {
	a := &Agent{originUser: "只改登录"}
	var nudged bool
	for i := 1; i <= 12; i++ {
		remind := a.noteRepeat("glob", `{"pattern":"`+string(rune('a'+i))+`"}`)
		if i == 6 {
			if remind == "" {
				t.Fatal("step 6 missing nudge")
			}
			nudged = true
		}
		if i == 12 && remind != "" {
			t.Fatalf("step 12 still injects a stop: %q", remind)
		}
	}
	if !nudged {
		t.Fatal("missing drift nudge")
	}
}
