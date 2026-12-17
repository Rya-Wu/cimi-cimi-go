package main

import (
	"testing"
)

func TestParkAndRestoreLiveRun(t *testing.T) {
	a := newTestApp(t)
	a.newSession()
	if a.ses == nil {
		t.Fatal("no session")
	}
	id := a.ses.Meta.ID
	a.busy = true
	a.status = "思考中…"
	a.cancel = func() {}
	a.nextID = 3
	a.msgs = []*uiMsg{{id: 1, role: "user", text: "hi", done: true}, {id: 2, role: "assistant", text: "…"}}
	a.liveTurn = &liveTurn{cur: a.msgs[1]}

	a.parkForeground()
	if a.busy || a.ses != nil || a.liveRuns[id] == nil || !a.liveRuns[id].busy {
		t.Fatalf("park failed: busy=%v ses=%v lr=%#v", a.busy, a.ses, a.liveRuns[id])
	}

	a.newSession()
	if a.ses == nil || a.ses.Meta.ID == id {
		t.Fatal("new session should differ from parked")
	}
	if a.busy {
		t.Fatal("new session idle")
	}

	a.loadSession(id)
	if a.loadedID != id || !a.busy || a.status != "思考中…" || len(a.msgs) != 2 {
		t.Fatalf("restore: loaded=%s busy=%v status=%q msgs=%d", a.loadedID, a.busy, a.status, len(a.msgs))
	}
	if a.liveRuns[id] != nil {
		t.Fatal("restored run should leave the map")
	}
}

func TestLoadSessionWhileBusySwitches(t *testing.T) {
	a := newTestApp(t)
	a.newSession()
	first := a.ses.Meta.ID
	a.busy = true
	a.cancel = func() {}
	a.newSession()
	second := a.ses.Meta.ID
	if first == second {
		t.Fatal("expected two sessions")
	}
	a.loadSession(first)
	if a.loadedID != first || !a.busy {
		t.Fatalf("switch back: loaded=%s busy=%v", a.loadedID, a.busy)
	}
	a.loadSession(second)
	if a.loadedID != second || a.busy {
		t.Fatalf("idle second: loaded=%s busy=%v", a.loadedID, a.busy)
	}
}
