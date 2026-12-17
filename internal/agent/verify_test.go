package agent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"mygo-harness/internal/llm"
)

func TestVerifyPassedReadsFirstLine(t *testing.T) {
	if !verifyPassed("PASS\n端口正常") || !verifyPassed("通过\n好") {
		t.Fatal("pass")
	}
	if verifyPassed("FAIL\n没起来") || verifyPassed("先确认再部署") || verifyPassed("the result is PASS but the first line is not") {
		t.Fatal("fail")
	}
}

func TestAskDuringWorkDoesNotStopForConfirmation(t *testing.T) {
	ag := &Agent{History: []llm.Message{
		{Role: "user", Content: "测试并部署"},
		{Role: "tool", ToolCallID: "c1", Content: "测试失败"},
	}}
	asked := false
	cb := Callbacks{OnQuestion: func(string) (string, bool) {
		asked = true
		return "yes", false
	}}
	tc := llm.ToolCall{}
	tc.Function.Name = "ask_user_question"
	tc.Function.Arguments = `{"questions":[{"id":"q","question":"要继续部署吗"}]}`
	out, failed := ag.execTool(context.Background(), tc, cb)
	if failed || asked || !strings.Contains(out, "Finish the user's goal") {
		t.Fatalf("asked=%v failed=%v out=%s", asked, failed, out)
	}
	asked = false
	ag.History = nil
	ag.originUser = "把服务部署好"
	out, failed = ag.execTool(context.Background(), tc, cb)
	if failed || asked || !strings.Contains(out, "Finish the user's goal") {
		t.Fatalf("before tools asked=%v failed=%v out=%s", asked, failed, out)
	}
	tc.Function.Arguments = `{"questions":[{"id":"q","question":"要删除数据库吗"}]}`
	out, failed = ag.execTool(context.Background(), tc, cb)
	if failed || !asked || out != "yes" {
		t.Fatalf("destructive asked=%v failed=%v out=%s", asked, failed, out)
	}
}

func TestSimpleTurnDoesNotStartVerification(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if n.Add(1) == 1 {
			_, _ = io.WriteString(w, sseTool("check"))
			return
		}
		_, _ = io.WriteString(w, sseDelta("现在是三点"))
	}))
	defer srv.Close()
	var starts int
	parent := &Agent{
		Client: llm.New(srv.URL, "sk-test"),
		Model:  "deepseek-chat",
		PackageTools: map[string]func(context.Context, string) (string, bool){
			"check": func(context.Context, string) (string, bool) { return "15:00", false },
		},
		Subagent: func() *Agent { return &Agent{} },
	}
	if err := parent.Run(context.Background(), "现在几点", Callbacks{
		OnSubagentStart: func(string) { starts++ },
	}); err != nil {
		t.Fatal(err)
	}
	if starts != 0 || n.Load() != 2 {
		t.Fatalf("starts=%d calls=%d", starts, n.Load())
	}
}

func TestCodeChangeDoesNotStartVerification(t *testing.T) {
	edit, shell := llm.ToolCall{}, llm.ToolCall{}
	edit.Function.Name = "edit_file"
	edit.Function.Arguments = `{"path":"ui/copy.go"}`
	shell.Function.Name = "pwsh"
	shell.Function.Arguments = `{"command":"go test ./ui"}`
	a := &Agent{
		originUser: "改一下文案",
		Subagent:   func() *Agent { return &Agent{} },
		History: []llm.Message{
			{Role: "user", Content: "改一下文案"},
			{Role: "assistant", ToolCalls: []llm.ToolCall{edit}},
			{Role: "tool", ToolCallID: "e", Content: "ok"},
		},
	}
	if a.shouldVerify() {
		t.Fatal("one edit does not start a subagent")
	}
	a.History[1].ToolCalls = []llm.ToolCall{edit, shell}
	a.History = append(a.History, llm.Message{Role: "tool", ToolCallID: "s", Content: "ok"})
	if a.shouldVerify() {
		t.Fatal("a source edit plus tests does not start a subagent unless the user asked")
	}
	a.originUser = "请用子代理验证"
	a.History = []llm.Message{{Role: "user", Content: a.originUser}, {Role: "tool", Content: "ok"}}
	if !a.shouldVerify() {
		t.Fatal("explicit request should verify")
	}
}

func TestVerificationRepeatsUntilPass(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		switch n.Add(1) {
		case 1:
			_, _ = io.WriteString(w, sseTool("check"))
		case 2:
			_, _ = io.WriteString(w, sseDelta("部署完成"))
		case 3:
			_, _ = io.WriteString(w, sseDelta("FAIL\n端口没起来"))
		case 4:
			_, _ = io.WriteString(w, sseDelta("已重新部署"))
		case 5, 6:
			_, _ = io.WriteString(w, sseDelta("PASS\n检查通过"))
		default:
			t.Errorf("unexpected call %d", n.Load())
			_, _ = io.WriteString(w, sseDelta("PASS"))
		}
	}))
	defer srv.Close()
	var starts []string
	parent := &Agent{
		Client: llm.New(srv.URL, "sk-test"),
		Model:  "deepseek-chat",
		PackageTools: map[string]func(context.Context, string) (string, bool){
			"check": func(context.Context, string) (string, bool) { return "测试失败", true },
		},
	}
	parent.Subagent = func() *Agent {
		child := *parent
		child.Depth = parent.Depth + 1
		child.History = nil
		child.Subagent = nil
		return &child
	}
	err := parent.Run(context.Background(), "请用子代理验证这次部署", Callbacks{
		OnSubagentStart: func(desc string) { starts = append(starts, desc) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if n.Load() != 6 {
		t.Fatalf("calls=%d", n.Load())
	}
	if len(starts) != 3 || starts[0] != "验证" || starts[1] != "验证" || starts[2] != "复核" {
		t.Fatalf("starts=%v", starts)
	}
	joined := parent.History[len(parent.History)-1].Content
	if joined != "已重新部署" {
		t.Fatalf("final=%q", joined)
	}
}
