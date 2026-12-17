package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mygo-harness/internal/llm"
)

// Session is one persisted conversation: a directory under the profiles
// root with meta.json, events.jsonl (the append-only Trajectory) and
// history.json (the resumable message list).
type Session struct {
	Meta SessionMeta `json:"-"`

	dir     string
	store   *Store // set by Store.New/Open so meta writes can drop the list cache
	marks   []eventMark
	marksOK bool
}

// eventMark is one events.jsonl line: file offset and kind, without the payload.
type eventMark struct {
	off  int64
	kind string
	at   time.Time
}

type SessionMeta struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Workspace string `json:"workspace"`
	Mode      string `json:"mode"`
	// Model is the session-level model override; empty follows the global
	// default (config.json), the original's per-session model selection.
	Model string `json:"model,omitempty"`
	// ReasoningEffort is the session reasoning level, such as low, medium, or high.
	// Empty uses the model default and sends no reasoning_effort.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	Pinned          bool   `json:"pinned,omitempty"`
	Archived        bool   `json:"archived,omitempty"`
	// Unread is set when a turn finishes while the user is not viewing the
	// session; opening the session clears it. Drives the green status dot.
	Unread    bool      `json:"unread,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// LastUserAt is the time of the newest user message. Session lists use it
	// so the conversation the user just touched stays first.
	LastUserAt time.Time `json:"last_user_at,omitempty"`
	// Source is sessionSourceCMH for a cmh mirror that has not been
	// promoted yet; empty for sessions Cimi owns (including promoted mirrors).
	Source string `json:"source,omitempty"`
	// SourceStamp identifies the cmh log version the mirror was built from.
	SourceStamp string `json:"source_stamp,omitempty"`
}

// sessionSourceCMH marks a session mirrored from the cmh sessions directory.
const sessionSourceCMH = "cmh"

// ReadOnly reports whether the session is still an unpromoted cmh mirror.
// Promote clears Source so append/rename/delete work; sync leaves those alone.
func (m *SessionMeta) ReadOnly() bool { return m.Source == sessionSourceCMH }

// Store manages the profiles root directory. Mirror, when set, is a second
// root holding read-only cmh session mirrors; List and Open cover both.
type Store struct {
	Root   string
	Mirror string

	// listCache avoids re-reading every meta.json on each UI frame. Writers
	// call invalidateList; readers use List.
	listCache []*SessionMeta
	listOK    bool
}

func newStore(root string) *Store { return &Store{Root: root} }

func (s *Store) invalidateList() {
	if s == nil {
		return
	}
	s.listOK = false
	s.listCache = nil
}

func newSessionID() string {
	return time.Now().Format("20060102-150405") + "-" + fmt.Sprintf("%04x", time.Now().UnixNano()&0xffff)
}

// New creates a session directory and writes its meta.
func (s *Store) New(workspace, mode, title string) (*Session, error) {
	ses := &Session{
		Meta: SessionMeta{
			ID:         newSessionID(),
			Title:      title,
			Workspace:  workspace,
			Mode:       mode,
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
			LastUserAt: time.Now(),
		},
		dir:   filepath.Join(s.Root, "s"),
		store: s,
	}
	ses.dir = filepath.Join(s.Root, "s", ses.Meta.ID)
	if err := os.MkdirAll(ses.dir, 0o755); err != nil {
		return nil, err
	}
	if err := ses.saveMeta(); err != nil {
		return nil, err
	}
	return ses, nil
}

// List loads every session meta from both roots, newest first. The result is
// cached until a session meta is written, created, or deleted.
func (s *Store) List() []*SessionMeta {
	if s.listOK {
		return s.listCache
	}
	out := listMetas(s.Root)
	if s.Mirror != "" {
		out = append(out, listMetas(s.Mirror)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	s.listCache, s.listOK = out, true
	return out
}

func listMetas(root string) []*SessionMeta {
	entries, err := os.ReadDir(filepath.Join(root, "s"))
	if err != nil {
		return nil
	}
	var out []*SessionMeta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, "s", e.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var m SessionMeta
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		out = append(out, &m)
	}
	return out
}

// sessionDir resolves id under the mirror root when a mirror exists there,
// otherwise under the owned root.
func (s *Store) sessionDir(id string) string {
	id = filepath.Clean("/" + id)
	if s.Mirror != "" {
		dir := filepath.Join(s.Mirror, "s", id)
		if _, err := os.Stat(filepath.Join(dir, "meta.json")); err == nil {
			return dir
		}
	}
	return filepath.Join(s.Root, "s", id)
}

// messageSnippet returns the first user or assistant text that contains q,
// trimmed to the harness search excerpt limit. q is already lowercased.
func (s *Store) messageSnippet(id, q string) string {
	if q == "" {
		return ""
	}
	f, err := os.Open(filepath.Join(s.sessionDir(id), "events.jsonl")) //nolint:gosec
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f) //nolint:gosec
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var ev Event
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if ev.Kind != "user" && ev.Kind != "assistant" {
			continue
		}
		for _, text := range snippetCandidates(ev.Data) {
			text = strings.TrimSpace(text)
			if text == "" || !strings.Contains(strings.ToLower(text), q) {
				continue
			}
			if r := []rune(text); len(r) > 240 {
				text = string(r[:240])
			}
			return text
		}
	}
	return ""
}

// snippetCandidates walks user and assistant payloads. Message content may be
// a string or a list of text parts, and the message itself may be an object.
func snippetCandidates(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case map[string]any:
		var out []string
		for _, key := range []string{"text", "content", "parts", "message"} {
			if child, ok := x[key]; ok {
				out = append(out, snippetCandidates(child)...)
			}
		}
		return out
	case []any:
		var out []string
		for _, item := range x {
			out = append(out, snippetCandidates(item)...)
		}
		return out
	default:
		return nil
	}
}

// Search filters sessions by query against title, workspace and trajectory
// content (files are capped so the scan stays quick).
func (s *Store) ListFiltered(query string) []*SessionMeta {
	all := s.List()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return all
	}
	var out []*SessionMeta
	for _, m := range all {
		if strings.Contains(strings.ToLower(m.Title), q) || strings.Contains(strings.ToLower(m.Workspace), q) || strings.Contains(strings.ToLower(m.Mode), q) {
			out = append(out, m)
			continue
		}
		if f, err := os.Open(filepath.Join(s.sessionDir(m.ID), "events.jsonl")); err == nil { //nolint:gosec
			sc := bufio.NewScanner(f) //nolint:gosec
			sc.Buffer(make([]byte, 64*1024), 1024*1024)
			hits := false
			for i := 0; i < 4000 && sc.Scan(); i++ {
				if strings.Contains(strings.ToLower(sc.Text()), q) {
					hits = true
					break
				}
			}
			f.Close()
			if hits {
				out = append(out, m)
			}
		}
	}
	return out
}

// Open loads a session directory.
func (s *Store) Open(id string) (*Session, error) {
	dir := s.sessionDir(id)
	meta := filepath.Join(dir, "meta.json")
	b, err := os.ReadFile(meta) //nolint:gosec
	if err != nil {
		return nil, err
	}
	ses := &Session{dir: dir, store: s}
	if err := json.Unmarshal(b, &ses.Meta); err != nil {
		return nil, err
	}
	return ses, nil
}

func (s *Session) saveMeta() error {
	if s.Meta.ReadOnly() {
		return nil
	}
	s.Meta.UpdatedAt = time.Now()
	b, err := json.MarshalIndent(&s.Meta, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, "meta.json"), b, 0o644); err != nil {
		return err
	}
	if s.store != nil {
		s.store.invalidateList()
	}
	return nil
}

// Retitle renames the session and bumps its update time.
func (s *Session) Retitle(title string) {
	s.Meta.Title = title
	_ = s.saveMeta()
}

// Touch marks the session as recently active.
func (s *Session) Touch() { _ = s.saveMeta() }

// Delete removes the session directory. An unpromoted cmh mirror may return
// on the next sync if the cmh log is still present.
func (s *Session) Delete() error {
	err := os.RemoveAll(s.dir)
	if s.store != nil {
		s.store.invalidateList()
	}
	return err
}

// Fork copies the whole session into a new one titled "(fork)".
func (s *Store) Fork(src *Session) (*Session, error) {
	return s.Copy(src, src.Meta.Title+" (fork)")
}

// Copy duplicates src's Trajectory and history into a new owned session.
func (s *Store) Copy(src *Session, title string) (*Session, error) {
	dst, err := s.New(src.Meta.Workspace, src.Meta.Mode, title)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"events.jsonl", "history.json"} {
		if b, err := os.ReadFile(filepath.Join(src.dir, name)); err == nil { //nolint:gosec
			_ = os.WriteFile(filepath.Join(dst.dir, name), b, 0o644)
		}
	}
	return dst, nil
}

// Promote turns an unpromoted cmh mirror into an owned session in place
// (same id and directory). Sync skips metas whose Source is no longer cmh,
// so later cmh log changes do not rebuild over the continuation.
func (s *Store) Promote(src *Session) (*Session, error) {
	if src == nil || !src.Meta.ReadOnly() {
		return src, nil
	}
	src.Meta.Source = ""
	src.Meta.SourceStamp = ""
	if err := src.saveMeta(); err != nil {
		return nil, err
	}
	return src, nil
}

// ---- Trajectory (events.jsonl, append-only) ----

type Event struct {
	Time time.Time      `json:"t"`
	Kind string         `json:"kind"`
	Data map[string]any `json:"data"`
}

// AppendEvent adds one line to the Trajectory log.
func (s *Session) AppendEvent(kind string, data map[string]any) {
	if s.dir == "" || s.Meta.ReadOnly() {
		return
	}
	ev := Event{Time: time.Now(), Kind: kind, Data: data}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(s.dir, "events.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
	s.marksOK = false
	s.marks = nil
	if kind == "user" {
		s.Meta.LastUserAt = ev.Time
		_ = s.saveMeta()
	}
}

// Events reads the whole Trajectory, oldest first. Chat windows use pageTail
// and pageBefore so message payloads stay on disk until the user pages them in.
func (s *Session) Events() []Event {
	return s.eventsRange(0, len(s.eventMarks()))
}

// EventCount is the number of valid events.jsonl lines.
func (s *Session) EventCount() int {
	return len(s.eventMarks())
}

func (s *Session) eventMarks() []eventMark {
	if s.marksOK {
		return s.marks
	}
	s.marks = s.scanEventMarks()
	s.marksOK = true
	return s.marks
}

func (s *Session) scanEventMarks() []eventMark {
	f, err := os.Open(filepath.Join(s.dir, "events.jsonl")) //nolint:gosec
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 256*1024)
	var out []eventMark
	var off int64
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			raw := bytes.TrimSpace(line)
			if len(raw) > 0 {
				var peek struct {
					Kind string    `json:"kind"`
					Time time.Time `json:"t"`
				}
				if json.Unmarshal(raw, &peek) == nil && peek.Kind != "" {
					out = append(out, eventMark{off: off, kind: peek.Kind, at: peek.Time})
				}
			}
			off += int64(len(line))
		}
		if err != nil {
			break
		}
	}
	return out
}

func (s *Session) eventsRange(from, to int) []Event {
	marks := s.eventMarks()
	if from < 0 {
		from = 0
	}
	if to > len(marks) {
		to = len(marks)
	}
	if from >= to {
		return nil
	}
	f, err := os.Open(filepath.Join(s.dir, "events.jsonl")) //nolint:gosec
	if err != nil {
		return nil
	}
	defer f.Close()
	out := make([]Event, 0, to-from)
	for i := from; i < to; i++ {
		if _, err := f.Seek(marks[i].off, io.SeekStart); err != nil {
			break
		}
		r := bufio.NewReader(f)
		line, err := r.ReadBytes('\n')
		if len(line) == 0 && err != nil {
			break
		}
		var ev Event
		if json.Unmarshal(bytes.TrimSpace(line), &ev) == nil {
			out = append(out, ev)
		}
	}
	return out
}

// pageTail returns the last minTurns user turns (and everything after the
// earliest of those user events), matching Harness turnWindow.minTurns without
// the 50-message floor.
func (s *Session) pageTail(minTurns int) (events []Event, start int, hasMore bool) {
	return s.pageEvents(len(s.eventMarks()), minTurns)
}

// pageBefore returns the next older page ending at before (exclusive).
func (s *Session) pageBefore(before, minTurns int) (events []Event, start int, hasMore bool) {
	if before <= 0 {
		return nil, 0, false
	}
	return s.pageEvents(before, minTurns)
}

func (s *Session) pageEvents(end, minTurns int) ([]Event, int, bool) {
	marks := s.eventMarks()
	if end < 0 || end > len(marks) {
		end = len(marks)
	}
	start, hasMore := turnWindowStart(marks, end, minTurns)
	return s.eventsRange(start, end), start, hasMore
}

// lastEventOfKind is the newest event of kind whose index is strictly before.
func (s *Session) lastEventOfKind(kind string, before int) (Event, bool) {
	marks := s.eventMarks()
	if before > len(marks) {
		before = len(marks)
	}
	for i := before - 1; i >= 0; i-- {
		if marks[i].kind != kind {
			continue
		}
		evs := s.eventsRange(i, i+1)
		if len(evs) == 1 {
			return evs[0], true
		}
		return Event{}, false
	}
	return Event{}, false
}

// turnWindowStart walks backward from end until minTurns user events, then
// cuts at that user event. hasMore is true only when an earlier user turn
// remains, so a leading session/meta event does not keep "load older" armed.
func turnWindowStart(marks []eventMark, end, minTurns int) (start int, hasMore bool) {
	if end <= 0 {
		return 0, false
	}
	if minTurns < 1 {
		minTurns = 1
	}
	if end > len(marks) {
		end = len(marks)
	}
	turns := 0
	start = 0
	for i := end - 1; i >= 0; i-- {
		if marks[i].kind != "user" {
			continue
		}
		turns++
		if turns >= minTurns {
			start = i
			break
		}
	}
	if start == 0 {
		return 0, false
	}
	for i := start - 1; i >= 0; i-- {
		if marks[i].kind == "user" {
			return start, true
		}
	}
	return start, false
}

// ---- History (history.json) ----

// SaveHistory persists the resumable message list.
func (s *Session) SaveHistory(msgs []llm.Message) {
	if s.Meta.ReadOnly() {
		return
	}
	b, err := json.MarshalIndent(msgs, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(s.dir, "history.json"), b, 0o644)
}

// LoadHistory reads back the message list.
func (s *Session) LoadHistory() []llm.Message {
	b, err := os.ReadFile(filepath.Join(s.dir, "history.json")) //nolint:gosec
	if err != nil {
		return nil
	}
	var msgs []llm.Message
	if json.Unmarshal(b, &msgs) != nil {
		return nil
	}
	return msgs
}
