package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"mygo-harness/internal/llm"
)

func TestMemoryMarkdownKeepsUserNotes(t *testing.T) {
	dir := t.TempDir()
	path := userMemoryPath(dir)
	doc := memoryFile{Bullets: []memoryBullet{{Kind: "habit", Text: "用中文回复"}}, Notes: "我自己加的一段说明"}
	if err := saveMemoryFile(path, "用户记忆", "", doc); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "## 习惯") || !strings.Contains(string(body), "- 用中文回复") || !strings.Contains(string(body), "我自己加的一段说明") {
		t.Fatalf("markdown:\n%s", body)
	}
	got := loadMemoryFile(path)
	if len(got.Bullets) != 1 || got.Bullets[0].Text != "用中文回复" || !strings.Contains(got.Notes, "我自己加的一段说明") {
		t.Fatalf("parsed %+v", got)
	}
	msg, err := rememberBullet(path, "用户记忆", "", "machine", "这台机器用 pwsh", []string{"profile", "habit", "machine"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "pwsh") {
		t.Fatal(msg)
	}
	got = loadMemoryFile(path)
	if len(got.Bullets) != 2 || !strings.Contains(got.Notes, "我自己加的一段说明") {
		t.Fatalf("rewrite dropped notes: %+v", got)
	}
	if _, err := rememberBullet(path, "用户记忆", "", "habit", "api_key=sk-abcdefghij1234567890", []string{"habit"}); err == nil {
		t.Fatal("secret was stored")
	}
}

func TestShouldDreamSkipsGreeting(t *testing.T) {
	if shouldDream([]llm.Message{{Role: "user", Content: "你好"}, {Role: "assistant", Content: "在"}}) {
		t.Fatal("greeting dreamed")
	}
	if !shouldDream([]llm.Message{{Role: "user", Content: "记住我用中文"}, {Role: "assistant", Content: "好"}}) {
		t.Fatal("remember skipped")
	}
	if !shouldDream([]llm.Message{
		{Role: "user", Content: "跑一下测试"},
		{Role: "assistant", ToolCalls: []llm.ToolCall{{ID: "c1"}}},
		{Role: "tool", ToolCallID: "c1", Content: "ok"},
	}) {
		t.Fatal("tool turn skipped")
	}
}

func TestApplyDreamOpsWritesMarkdown(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	err := applyDreamOps(dir, ws, dreamOps{
		User:      []dreamOp{{Op: "add", Kind: "habit", Text: "提交说明用中文"}},
		Workspace: []dreamOp{{Op: "add", Kind: "project", Text: "测试命令是 go test ./..."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	user, err := os.ReadFile(userMemoryPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(user), "## 习惯") || !strings.Contains(string(user), "- 提交说明用中文") {
		t.Fatalf("user file:\n%s", user)
	}
	proj, err := os.ReadFile(workspaceMemoryPath(dir, ws))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(proj), "工作区：") || !strings.Contains(string(proj), "- 测试命令是 go test ./...") {
		t.Fatalf("workspace file:\n%s", proj)
	}
}

func TestStartDreamDoesNotBlockTheTurn(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.Header().Set("Content-Type", "text/event-stream")
		raw, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"delta": map[string]any{"content": `{"user":[{"op":"add","kind":"habit","text":"用中文回复"}],"workspace":[]}`}}},
		})
		_, _ = io.WriteString(w, "data: "+string(raw)+"\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	a := newTestApp(t)
	a.dreamOn = true
	a.cfg.BaseURL = srv.URL
	a.cfg.APIKey = "sk-test"
	a.cfg.Model = "deepseek-chat"
	begin := time.Now()
	a.startDream(a.cfg.WorkDir, []llm.Message{{Role: "user", Content: "记住我用中文"}})
	if time.Since(begin) > 200*time.Millisecond {
		t.Fatalf("startDream blocked for %s", time.Since(begin))
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("dream did not start")
	}
	close(release)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		body, err := os.ReadFile(userMemoryPath(a.dataDir))
		if err == nil && strings.Contains(string(body), "用中文回复") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("dream did not write user.md")
}

func TestMemoryPromptLoadsExistingFile(t *testing.T) {
	a := newTestApp(t)
	if _, err := rememberBullet(userMemoryPath(a.dataDir), "用户记忆", "", "habit", "用中文回复", []string{"habit"}); err != nil {
		t.Fatal(err)
	}
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "mem")
	if err != nil {
		t.Fatal(err)
	}
	prompt := a.newAgentFor(ses).SystemPrompt
	if !strings.Contains(prompt, "用中文回复") || !strings.Contains(prompt, userMemoryPath(a.dataDir)) {
		t.Fatalf("prompt missing memory:\n%s", prompt)
	}
	out, failed := a.memoryTool("memory_list", `{"scope":"user"}`)
	if failed || !strings.Contains(out, "用中文回复") {
		t.Fatalf("list %q failed=%v", out, failed)
	}
}
