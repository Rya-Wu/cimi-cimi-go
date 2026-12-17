package main

import (
	"context"
	"time"

	"mygo-harness/internal/agent"
)

// liveRun is a session turn that keeps running after the UI navigated away.
type liveRun struct {
	ses            *Session
	msgs           []*uiMsg
	nextID         int
	eventStart     int
	hasOlder       bool
	ag             *agent.Agent
	cancel         context.CancelFunc
	busy           bool
	status         string
	errText        string
	pending        *pendingApproval
	asking         *questionAsk
	planReview     bool
	planText       string
	planWait       chan planDecision
	approvalToolID string
	toolNames      map[string]string
	sendQueue      []queuedMessage
	input          string
	pendingFiles   []pendingAttachment
	metrics        turnMetrics
	turn           *liveTurn
}

// liveTurn tracks the in-flight assistant bubble while a run streams.
type liveTurn struct {
	cur    *uiMsg
	closed bool
}

// sessionBusy reports whether id has an active foreground or parked turn.
func (a *app) sessionBusy(id string) bool {
	if id == "" {
		return false
	}
	if a.ses != nil && a.ses.Meta.ID == id && a.busy {
		return true
	}
	if lr := a.liveRuns[id]; lr != nil && lr.busy {
		return true
	}
	return false
}

// parkForeground stores the current running session so the UI can open another.
// It does not cancel the agent; callbacks keep writing into the parked slot.
func (a *app) parkForeground() {
	if a.ses == nil {
		return
	}
	id := a.ses.Meta.ID
	if !a.busy && a.ag == nil && a.cancel == nil {
		return
	}
	if a.liveRuns == nil {
		a.liveRuns = map[string]*liveRun{}
	}
	names := a.toolNames
	if names == nil {
		names = map[string]string{}
	}
	a.liveRuns[id] = &liveRun{
		ses:            a.ses,
		msgs:           a.msgs,
		nextID:         a.nextID,
		eventStart:     a.eventStart,
		hasOlder:       a.hasOlder,
		ag:             a.ag,
		cancel:         a.cancel,
		busy:           a.busy,
		status:         a.status,
		errText:        a.errText,
		pending:        a.pending,
		asking:         a.asking,
		planReview:     a.planReview,
		planText:       a.planText,
		planWait:       a.planWait,
		approvalToolID: a.approvalToolID,
		toolNames:      names,
		sendQueue:      append([]queuedMessage(nil), a.sendQueue...),
		input:          a.input,
		pendingFiles:   append([]pendingAttachment(nil), a.pendingFiles...),
		metrics:        a.metrics,
		turn:           a.liveTurn,
	}
	a.ag = nil
	a.cancel = nil
	a.busy = false
	a.status = ""
	a.errText = ""
	a.pending = nil
	a.asking = nil
	a.planReview = false
	a.planText = ""
	a.planWait = nil
	a.approvalToolID = ""
	a.toolNames = map[string]string{}
	a.sendQueue = nil
	a.input = ""
	a.pendingFiles = nil
	a.liveTurn = nil
	a.msgs = nil
	a.nextID = 0
	a.eventStart = 0
	a.hasOlder = false
	a.ses = nil
	a.loadedID = ""
}

// restoreLiveRun reattaches a parked run when the user opens that session again.
func (a *app) restoreLiveRun(id string) bool {
	lr := a.liveRuns[id]
	if lr == nil {
		return false
	}
	delete(a.liveRuns, id)
	a.ses = lr.ses
	a.msgs = lr.msgs
	a.nextID = lr.nextID
	a.eventStart = lr.eventStart
	a.hasOlder = lr.hasOlder
	a.ag = lr.ag
	a.cancel = lr.cancel
	a.busy = lr.busy
	a.status = lr.status
	a.errText = lr.errText
	a.pending = lr.pending
	a.asking = lr.asking
	a.planReview = lr.planReview
	a.planText = lr.planText
	a.planWait = lr.planWait
	a.approvalToolID = lr.approvalToolID
	a.toolNames = lr.toolNames
	if a.toolNames == nil {
		a.toolNames = map[string]string{}
	}
	a.sendQueue = lr.sendQueue
	a.input = lr.input
	a.pendingFiles = lr.pendingFiles
	a.liveTurn = lr.turn
	a.loadedID = id
	a.metrics = a.metricsView(id)
	a.selectedID = id
	return true
}

// bindRun returns mutable handles for the session that owns runID, whether it
// is the foreground UI or a parked liveRun.
func (a *app) bindRun(runID string) (msgs *[]*uiMsg, nextID *int, turn **liveTurn, setBusy func(bool), setStatus func(string), setErr func(string), foreground bool, ok bool) {
	if a.loadedID == runID {
		return &a.msgs, &a.nextID, &a.liveTurn,
			func(v bool) { a.busy = v },
			func(s string) { a.status = s },
			func(s string) { a.errText = s },
			true, true
	}
	if lr := a.liveRuns[runID]; lr != nil {
		return &lr.msgs, &lr.nextID, &lr.turn,
			func(v bool) { lr.busy = v },
			func(s string) { lr.status = s },
			func(s string) { lr.errText = s },
			false, true
	}
	return nil, nil, nil, nil, nil, nil, false, false
}

func stepTurn(msgs *[]*uiMsg, nextID *int, turn **liveTurn) *uiMsg {
	if turn == nil {
		return nil
	}
	t := *turn
	if t == nil {
		t = &liveTurn{}
		*turn = t
	}
	if t.closed || t.cur == nil {
		*nextID++
		t.cur = &uiMsg{id: *nextID, role: "assistant", at: time.Now()}
		*msgs = append(*msgs, t.cur)
		t.closed = false
	}
	return t.cur
}

func closeTurn(msgs *[]*uiMsg, turn **liveTurn) {
	if turn == nil || *turn == nil || (*turn).closed {
		return
	}
	t := *turn
	t.closed = true
	cur := t.cur
	if cur == nil {
		return
	}
	cur.done = true
	if cur.text == "" && cur.reasoning == "" {
		for i := len(*msgs) - 1; i >= 0; i-- {
			if (*msgs)[i] == cur {
				*msgs = append((*msgs)[:i], (*msgs)[i+1:]...)
				break
			}
		}
	}
}
