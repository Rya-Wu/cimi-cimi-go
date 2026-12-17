package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"mygo-harness/internal/llm"
	"mygo-harness/internal/tools"
)

func TestRunPTCCode(t *testing.T) {
	dir := t.TempDir()
	out, failed := runPTCCode(context.Background(), `
		const list = bash("echo one&& echo two&& echo three");
		const files = glob("**/*");
		write_file("notes.txt", "written from PTC");
		const content = read_file("notes.txt");
		return list.trim() + "|" + content.trim() + "|" + files.length;
	`, dir, func(rawName, argsJSON string) (string, bool) {
		tl := tools.ByName(strings.TrimSuffix(rawName, "_raw"))
		if tl == nil {
			return "unknown tool", true
		}
		return tl.Run(context.Background(), argsJSON, dir)
	})
	if failed {
		t.Fatalf("runPTCCode failed: %s", out)
	}
	if !strings.Contains(out, "one") || !strings.Contains(out, "two") || !strings.Contains(out, "three") || !strings.Contains(out, "written from PTC") {
		t.Errorf("unexpected output: %q", out)
	}
}

func TestRunPTCWebFetchSavesPath(t *testing.T) {
	dir := t.TempDir()
	out, failed := runPTCCode(context.Background(), `return web_fetch("https://example.invalid/cat", "cat.jpg");`, dir,
		func(rawName, argsJSON string) (string, bool) {
			if !strings.Contains(rawName, "web_fetch") {
				return "unexpected " + rawName, true
			}
			if !strings.Contains(argsJSON, "cat.jpg") {
				return "missing path: " + argsJSON, true
			}
			return `已保存 cat.jpg（HTTP 200，12 字节，image/jpeg）`, false
		})
	if failed || !strings.Contains(out, "已保存 cat.jpg") {
		t.Fatalf("failed=%v out=%q", failed, out)
	}
}

func TestRunPTCAllowsSingleBash(t *testing.T) {
	called := false
	out, failed := runPTCCode(context.Background(), `return bash("echo one");`, t.TempDir(),
		func(string, string) (string, bool) {
			called = true
			return "ran", false
		})
	if failed || !called || out != "ran" {
		t.Fatalf("failed=%v called=%v out=%q", failed, called, out)
	}
}

func TestRunPTCAllowsBashLoop(t *testing.T) {
	n := 0
	out, failed := runPTCCode(context.Background(), `
		var cmds = ["a", "b", "c"];
		var acc = "";
		for (var i = 0; i < cmds.length; i++) { acc += bash(cmds[i]); }
		return acc;
	`, t.TempDir(), func(string, string) (string, bool) {
		n++
		return "x", false
	})
	if failed || n != 3 || out != "xxx" {
		t.Fatalf("failed=%v n=%d out=%q", failed, n, out)
	}
}

func TestRunCodeEmitsInnerSteps(t *testing.T) {
	dir := t.TempDir()
	ag := &Agent{WorkDir: dir}
	code := "write_file(\"a.txt\", \"hi\"); return bash(\"echo ok\");"
	raw, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	var call llm.ToolCall
	call.Function.Name = "run_code"
	call.Function.Arguments = string(raw)
	out, failed := ag.runCode(context.Background(), call, Callbacks{
		OnPTCStep: func(name, _, _ string, _ bool) { steps = append(steps, name) },
	})
	if failed {
		t.Fatal(out)
	}
	if len(steps) != 2 || steps[0] != "write_file" || steps[1] != "bash" {
		t.Fatalf("steps=%v out=%s", steps, out)
	}
	if !strings.Contains(out, "ok") {
		t.Fatalf("out=%s", out)
	}
}

func TestRunPTCRejectsAwait(t *testing.T) {
	out, failed := runPTCCode(context.Background(), `return await bash("echo hi");`, t.TempDir(),
		func(string, string) (string, bool) { return "hi", false })
	if !failed || !strings.Contains(out, "await") || !strings.Contains(out, "同步") {
		t.Fatalf("await hint: failed=%v out=%q", failed, out)
	}
}

func TestRunPTCTimeoutGuardCompiles(t *testing.T) {
	// Just verify the interpreter initializes with the wrappers; a real
	// timeout test would burn 120s, so only a quick loop runs.
	out, failed := runPTCCode(context.Background(), `
		var s = 0;
		for (var i = 0; i < 1000; i++) { s += i; }
		return String(s);
	`, t.TempDir(), func(string, string) (string, bool) { return "", false })
	if failed || out != "499500" {
		t.Errorf("loop result = %q failed=%v", out, failed)
	}
}

func TestPTCToolFailureDoesNotStopTheProgram(t *testing.T) {
	n := 0
	out, failed := runPTCCode(context.Background(), `
		const a = bash("bad");
		const b = bash("ok");
		return a + "|" + b;
	`, t.TempDir(), func(name, args string) (string, bool) {
		n++
		if strings.Contains(args, "bad") {
			return "error: no", true
		}
		return "ran", false
	})
	if failed || n != 2 || !strings.Contains(out, "error: no") || !strings.Contains(out, "ran") || !strings.Contains(out, "Stay on the user's request") {
		t.Fatalf("failed=%v n=%d out=%q", failed, n, out)
	}
}

func TestPTCProgramCallsMountedMCP(t *testing.T) {
	ag := &Agent{
		PackageSpecs: []llm.ToolSpec{{
			Type:     "function",
			Function: llm.ToolDef{Name: "mcp_demo_echo", Description: "回声"},
		}},
		PackageTools: map[string]func(context.Context, string) (string, bool){
			"mcp_demo_echo": func(context.Context, string) (string, bool) { return "echoed", false },
		},
		Specs: []llm.ToolSpec{{
			Type:     "function",
			Function: llm.ToolDef{Name: "run_code", Description: "base"},
		}},
	}
	var listed bool
	for _, sp := range ag.toolSpecs() {
		if sp.Function.Name == "run_code" && strings.Contains(sp.Function.Description, "mcp_demo_echo") {
			listed = true
		}
		if sp.Function.Name == "mcp_demo_echo" {
			listed = listed && true
		}
	}
	if !listed {
		t.Fatal("run_code description did not list the mounted MCP tool")
	}
	raw, err := json.Marshal(map[string]string{"code": `return mcp("mcp_demo_echo", {who:"zz"});`})
	if err != nil {
		t.Fatal(err)
	}
	var call llm.ToolCall
	call.Function.Name = "run_code"
	call.Function.Arguments = string(raw)
	out, failed := ag.runCode(context.Background(), call, Callbacks{})
	if failed || !strings.Contains(out, "echoed") {
		t.Fatalf("mcp call failed=%v out=%q", failed, out)
	}
}
