package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/klauspost/compress/zstd"
)

const cmhTestSession = "session-0b9e7c1a-1111-4222-8333-944455556666"

// writeCMHLog writes lines as one zstd frame per line, like cmh appends.
func writeCMHLog(t *testing.T, path string, lines ...string) {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	var out []byte
	for _, l := range lines {
		out = enc.EncodeAll([]byte(l+"\n"), out)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

func jsonLine(t *testing.T, v map[string]any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// cmhFixture builds a cmh home with credentials, one workspace, a finished
// session in it, a delegated child session and one session without a v4 log.
func cmhFixture(t *testing.T) (home, ws, logPath string) {
	t.Helper()
	home = filepath.Join(t.TempDir(), ".cmh")
	ws = normalizeWS(t.TempDir())
	creds := "version: 1\n# managed by cmh\nrefs:\n  DEEPSEEK_API_KEY: sk-cmh\n  OTHER_KEY: keep-me\nrecords: {}\n"
	if err := os.MkdirAll(filepath.Join(home, "storages"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, cmhCredentialsFile), []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
	wsDoc := map[string]any{
		"unit": map[string]any{"name": "workspace", "version": 2},
		"global": map[string]any{
			"initialized": true, "workspaceIds": []string{"w1"},
			"archivedSessionIds": []string{}, "pinnedSessionIds": []string{cmhTestSession},
			"defaultWorkspaceId": "w1",
		},
		"tables": map[string]any{"workspaces": map[string]any{"w1": map[string]any{
			"path": ws, "title": "我的项目", "sessionIds": []string{cmhTestSession},
			"createdAt": "2026-09-29T05:43:20.463Z", "updatedAt": "2026-10-26T02:24:11.951Z",
		}}},
	}
	b, _ := json.Marshal(wsDoc)
	if err := os.WriteFile(filepath.Join(home, "storages", "workspace.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	group := filepath.Join(home, "sessions", "--fixture--")
	start := time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC).UnixMilli()
	logPath = filepath.Join(group, cmhTestSession, "session.v4.jsonl.zstd")
	call := `{"command":"ls"}`
	writeCMHLog(t, logPath,
		jsonLine(t, map[string]any{"type": "session", "version": 4, "id": cmhTestSession, "createdAt": start, "cwd": ws, "isSeeded": false, "delegationDepth": 0}),
		jsonLine(t, map[string]any{"type": "permission/preset", "seq": 0, "time": start, "data": map[string]any{"preset": "workspace-write"}}),
		jsonLine(t, map[string]any{"type": "user/message", "seq": 1, "time": start + 500, "surfaceOp": "append",
			"data": map[string]any{"role": "user", "id": "r1", "source": map[string]any{"kind": "skill-catalog"}, "content": []any{map[string]any{"type": "text", "text": "<system-reminder>skills</system-reminder>"}}}}),
		jsonLine(t, map[string]any{"type": "user/message", "seq": 1, "time": start + 1000, "surfaceOp": "append",
			"data": map[string]any{"role": "user", "id": "u1", "source": map[string]any{"kind": "user"}, "content": []any{map[string]any{"type": "text", "text": "列出文件"}}}}),
		jsonLine(t, map[string]any{"type": "assistant/message", "seq": 2, "time": start + 2000, "surfaceOp": "append",
			"data": map[string]any{"turn": 1, "step": 1, "message": map[string]any{"role": "assistant", "id": "a1", "content": []any{
				map[string]any{"type": "reasoning", "text": "先看目录"},
				map[string]any{"type": "text", "text": "我来看看"},
				map[string]any{"type": "tool-call", "id": "c1", "name": "bash", "arguments": call},
			}}}}),
		jsonLine(t, map[string]any{"type": "tool/call", "seq": 3, "time": start + 2100, "data": map[string]any{"callId": "c1", "name": "bash", "arguments": call}}),
		jsonLine(t, map[string]any{"type": "tool/result", "seq": 4, "time": start + 2200, "surfaceOp": "append",
			"data": map[string]any{"message": map[string]any{"role": "tool", "id": "t1", "toolCallId": "c1", "content": []any{map[string]any{"type": "text", "text": "a.txt"}}}}}),
		jsonLine(t, map[string]any{"type": "assistant/message", "seq": 5, "time": start + 3000, "surfaceOp": "append",
			"data": map[string]any{"turn": 1, "step": 2, "message": map[string]any{"role": "assistant", "id": "a2", "content": []any{map[string]any{"type": "text", "text": "目录里有 a.txt"}}}}}),
		jsonLine(t, map[string]any{"type": "session/title", "seq": 6, "time": start + 3100, "data": map[string]any{"title": "列出文件夹"}}),
		jsonLine(t, map[string]any{"type": "turn/end", "seq": 7, "time": start + 3200, "data": map[string]any{"turn": 1, "reason": map[string]any{"kind": "completed"}}}),
	)
	writeCMHLog(t, filepath.Join(group, "session-child", "session.v4.jsonl.zstd"),
		jsonLine(t, map[string]any{"type": "session", "version": 4, "id": "session-child", "createdAt": start, "cwd": ws, "delegationDepth": 1}),
		jsonLine(t, map[string]any{"type": "user/message", "seq": 0, "time": start, "surfaceOp": "append",
			"data": map[string]any{"role": "user", "id": "u9", "source": map[string]any{"kind": "user"}, "content": []any{map[string]any{"type": "text", "text": "子任务"}}}}))
	writeCMHLog(t, filepath.Join(group, "session-empty", "session.v4.jsonl.zstd"),
		jsonLine(t, map[string]any{"type": "session", "version": 4, "id": "session-empty", "createdAt": start, "cwd": ws, "delegationDepth": 0}),
		jsonLine(t, map[string]any{"type": "permission/preset", "seq": 0, "time": start, "data": map[string]any{"preset": "workspace-write"}}))
	if err := os.MkdirAll(filepath.Join(group, "session-future", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	return home, ws, logPath
}

func newCMHTestApp(t *testing.T, home string) *app {
	t.Helper()
	cmhHomeOverride = home
	t.Cleanup(func() { cmhHomeOverride = "" })
	dataDirOverride = t.TempDir()
	defaultWorkspaceOverride = filepath.Join(t.TempDir(), "default-workspace")
	t.Cleanup(func() { dataDirOverride = ""; defaultWorkspaceOverride = "" })
	return newApp()
}

func findMeta(a *app, id string) *SessionMeta {
	for _, m := range a.sessions {
		if m.ID == id {
			return m
		}
	}
	return nil
}

func TestCMHImportClearsLegacySourceBadge(t *testing.T) {
	home, _, _ := cmhFixture(t)
	a := newCMHTestApp(t, home)
	dir := filepath.Join(a.store.Mirror, "s", cmhTestSession)
	if err := writeJSON(filepath.Join(dir, "meta.json"), &SessionMeta{
		ID: cmhTestSession, Title: "列出文件夹", Source: sessionSourceCMH, SourceStamp: "old",
	}); err != nil {
		t.Fatal(err)
	}
	syncCMHSessions(home, a.store.Mirror, a.cfg.Mode, cmhState{pinned: map[string]bool{cmhTestSession: true}})
	a.refreshSessions()
	m := findMeta(a, cmhTestSession)
	if m == nil || m.ReadOnly() || m.Source != "" {
		t.Fatalf("legacy Source not cleared: %+v", m)
	}
	a.errText = ""
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	exact := map[string]bool{}
	for _, s := range tt.Texts() {
		exact[s] = true
	}
	if exact["cmh"] || exact["cmh 只读会话标记"] {
		t.Fatalf("session list still shows cmh badge: %v", tt.Texts())
	}
}

func TestCMHSharedHomeMirrorsSessions(t *testing.T) {
	home, ws, _ := cmhFixture(t)
	a := newCMHTestApp(t, home)

	if a.cfg.APIKey != "sk-cmh" {
		t.Fatalf("api key = %q, want the cmh credential", a.cfg.APIKey)
	}
	listed := false
	for _, w := range a.cfg.Workspaces {
		listed = listed || samePath(w, ws)
	}
	if !listed || a.workspaceLabel(ws) != "我的项目" {
		t.Fatalf("cmh workspace not imported: %v label=%q", a.cfg.Workspaces, a.workspaceLabel(ws))
	}
	if !strings.Contains(a.errText, "有 1 个 cmh 会话无法读取") {
		t.Fatalf("unreadable session not reported: %q", a.errText)
	}
	m := findMeta(a, cmhTestSession)
	if m == nil || m.ReadOnly() || m.Source != "" || m.Title != "列出文件夹" || !m.Pinned || !samePath(m.Workspace, ws) {
		t.Fatalf("import meta = %+v", m)
	}
	if findMeta(a, "session-child") != nil || findMeta(a, "session-empty") != nil {
		t.Fatal("delegated or empty session listed")
	}

	a.selectedID = cmhTestSession
	a.loadSession(cmhTestSession)
	var got []string
	for _, msg := range a.msgs {
		switch {
		case msg.tool != nil:
			got = append(got, "tool:"+msg.tool.name+"="+msg.tool.result)
		default:
			got = append(got, msg.role+":"+msg.text)
		}
	}
	want := []string{"user:列出文件", "assistant:我来看看", "tool:bash=a.txt", "assistant:目录里有 a.txt"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("chat = %v, want %v", got, want)
	}
	hist := a.ses.LoadHistory()
	if len(hist) != 4 || len(hist[1].ToolCalls) != 1 || hist[1].ToolCalls[0].ID != "c1" || hist[2].ToolCallID != "c1" {
		t.Fatalf("history = %+v", hist)
	}
}

func TestCMHImportKeptWhenLogRemoved(t *testing.T) {
	home, _, logPath := cmhFixture(t)
	a := newCMHTestApp(t, home)
	if findMeta(a, cmhTestSession) == nil {
		t.Fatal("import missing")
	}
	if err := os.RemoveAll(filepath.Dir(logPath)); err != nil {
		t.Fatal(err)
	}
	syncCMHSessions(home, a.store.Mirror, a.cfg.Mode, cmhState{})
	a.refreshSessions()
	// Owned imports stay so a continued chat is not wiped when cmh deletes the log.
	if findMeta(a, cmhTestSession) == nil {
		t.Fatal("owned import was pruned after cmh log removal")
	}
}

func TestCMHSessionContinuesInPlace(t *testing.T) {
	home, _, logPath := cmhFixture(t)
	before, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"好的"}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	a := newCMHTestApp(t, home)
	a.cfg.BaseURL = srv.URL
	a.selectedID = cmhTestSession
	a.loadSession(cmhTestSession)
	if a.ses.Meta.ReadOnly() || a.ses.Meta.ID != cmhTestSession {
		t.Fatalf("load should promote in place: %+v", a.ses.Meta)
	}

	a.input = "继续"
	a.send()
	waitFor(t, func() bool { return !a.busy }, "send never finished")

	if a.ses.Meta.ReadOnly() || a.ses.Meta.ID != cmhTestSession || a.ses.Meta.Title != "列出文件夹" {
		t.Fatalf("continued in %+v, want same promoted id", a.ses.Meta)
	}
	mu.Lock()
	first := ""
	for _, b := range bodies {
		if strings.Contains(b, "继续") {
			first = b
			break
		}
	}
	mu.Unlock()
	if !strings.Contains(first, "列出文件") || !strings.Contains(first, `"tool_call_id":"c1"`) || strings.Contains(first, "system-reminder") {
		t.Fatalf("request history from cmh: %s", first)
	}
	after, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("cmh session log changed")
	}
	var sawContinue bool
	for _, ev := range a.ses.Events() {
		if ev.Kind == "user" && ev.Data["text"] == "继续" {
			sawContinue = true
		}
	}
	if !sawContinue {
		t.Fatal("new turn missing from promoted session")
	}
	syncCMHSessions(home, a.store.Mirror, a.cfg.Mode, cmhState{})
	again, err := a.store.Open(cmhTestSession)
	if err != nil {
		t.Fatal(err)
	}
	if again.Meta.ReadOnly() {
		t.Fatal("sync rebuilt over the promoted session")
	}
}

func TestCMHSessionEditsAndDelete(t *testing.T) {
	home, _, _ := cmhFixture(t)
	a := newCMHTestApp(t, home)
	a.errText = ""
	a.mutateSession(cmhTestSession, func(s *Session) { s.Meta.Title = "改名" })
	m := findMeta(a, cmhTestSession)
	if a.errText != "" || m == nil || m.Title != "改名" || m.ReadOnly() {
		t.Fatalf("rename: err=%q meta=%+v", a.errText, m)
	}
	a.selectedID = cmhTestSession
	a.loadSession(cmhTestSession)
	a.errText = ""
	a.deleteSession()
	if a.errText != "" || findMeta(a, cmhTestSession) != nil {
		t.Fatalf("delete: err=%q still listed=%v", a.errText, findMeta(a, cmhTestSession) != nil)
	}
}

func TestWriteCMHAPIKeyKeepsOtherEntries(t *testing.T) {
	home, _, _ := cmhFixture(t)
	if err := writeCMHAPIKey(home, "sk-new"); err != nil {
		t.Fatal(err)
	}
	if k, err := readCMHAPIKey(home); err != nil || k != "sk-new" {
		t.Fatalf("read back %q %v", k, err)
	}
	b, _ := os.ReadFile(filepath.Join(home, cmhCredentialsFile))
	for _, want := range []string{"version: 1", "OTHER_KEY: keep-me", "records:", "managed by cmh"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("lost %q:\n%s", want, b)
		}
	}
	if _, err := os.Stat(filepath.Join(home, cmhCredentialsFile+".lock")); !os.IsNotExist(err) {
		t.Fatalf("lock left behind: %v", err)
	}
	if err := writeCMHAPIKey(home, ""); err != nil {
		t.Fatal(err)
	}
	if k, _ := readCMHAPIKey(home); k != "" {
		t.Fatalf("key not removed: %q", k)
	}
}

func TestWriteCMHAPIKeyCreatesDocument(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".cmh")
	if err := writeCMHAPIKey(home, "sk-first"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(home, cmhCredentialsFile))
	if !strings.HasPrefix(string(b), "version: 1\nrefs:\n") {
		t.Fatalf("document:\n%s", b)
	}
	if k, _ := readCMHAPIKey(home); k != "sk-first" {
		t.Fatalf("read back %q", k)
	}
}

func TestWriteCMHAPIKeyRefusesFlatLayout(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, cmhCredentialsFile), []byte("DEEPSEEK_API_KEY: sk-old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeCMHAPIKey(home, "sk-new"); err == nil || !strings.Contains(err.Error(), "旧版格式") {
		t.Fatalf("err = %v", err)
	}
}

func TestCMHLockClearsDeadHolder(t *testing.T) {
	home, _, _ := cmhFixture(t)
	lock := filepath.Join(home, cmhCredentialsFile+".lock")
	if err := os.WriteFile(lock, []byte("2147483646\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeCMHAPIKey(home, "sk-after-stale"); err != nil {
		t.Fatalf("stale lock not cleared: %v", err)
	}
	if err := os.WriteFile(lock, []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(lock) })
	if err := writeCMHAPIKey(home, "sk-blocked"); err == nil || !strings.Contains(err.Error(), "正被其他程序写入") {
		t.Fatalf("live lock err = %v", err)
	}
	if k, _ := readCMHAPIKey(home); k != "sk-after-stale" {
		t.Fatalf("write went through a held lock: %q", k)
	}
}

func TestCopyTreeSkipsWindowState(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "cimi-go")
	for name, body := range map[string]string{"config.json": "{}", "window-state.json": "{}", filepath.Join("profiles", "s", "x", "meta.json"): "{}"} {
		p := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyTree(src, dst, map[string]bool{"window-state.json": true}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"config.json": true, "window-state.json": false, filepath.Join("profiles", "s", "x", "meta.json"): true} {
		if _, err := os.Stat(filepath.Join(dst, name)); (err == nil) != want {
			t.Fatalf("%s copied=%v want %v", name, err == nil, want)
		}
	}
}
