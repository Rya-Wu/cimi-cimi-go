package agent

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/dop251/goja"

	"mygo-harness/internal/llm"
)

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

// RunCodeSpec is the PTC mode's single tool: run a program that calls the
// tools as functions.
func RunCodeSpec() llm.ToolSpec {
	return llm.ToolSpec{
		Type: "function",
		Function: llm.ToolDef{
			Name: "run_code",
			Description: "Run one synchronous JavaScript program that calls the tools as plain functions — " +
				"bash(cmd, description), pwsh(cmd, description), read_file(path, offset?, limit?, description?), write_file(path, content), glob(pattern, root?), " +
				"grep(pattern, path?, include?), web_fetch(url, path?), web_search(query), and mcp(name, args). " +
				"mcp calls a mounted MCP tool by its full name (mcp_server_tool). The set is not fixed: names mounted for this request are appended below. " +
				"description is required: a short active-voice summary of the program, 5 to 10 words, shown in the UI. " +
				"Pass the same kind of description to bash and read_file. " +
				"Put every command this task needs in this one program. Each bash/read_file/write_file runs immediately and does not start a new model round. " +
				"Write const a = bash(\"cmd1\", \"List the workspace\"); const b = bash(\"cmd2\", \"Run the tests\"); return a + b; or loop over bash(). " +
				"Do not use await, async, Promise, or import. Tools return strings immediately. " +
				"To download images or binaries use web_fetch(url, \"file.jpg\"), not bash curl (Windows curl often fails TLS). " +
				"After saving an image, include Markdown ![name](file.jpg) in the returned answer so the chat shows it. " +
				"Return the final answer string.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"description": map[string]any{
						"type":        "string",
						"description": "Short active-voice summary of what this program does, 5-10 words, shown in the UI.",
					},
					"code": map[string]any{
						"type":        "string",
						"description": "Synchronous JavaScript; runs inside a function. Use return. Never use await/async.",
					},
				},
				"required": []string{"description", "code"},
			},
		},
	}
}

var ptcToolNames = []string{"bash", "read_file", "write_file", "glob", "grep", "web_fetch", "web_search"}

// ptcWrapJS defines the positional-friendly wrappers over the raw
// JSON-schema bindings; shared by PTC mode and package tool scripts.
var ptcWrapJS = `
function bash(cmd, description) {
  var a = {command: String(cmd)};
  if (description) a.description = String(description);
  return bash_raw(a);
}
function pwsh(cmd, description) { return bash(cmd, description); }
function read_file(path, offset_line, limit, description) {
  var a = {path: String(path)};
  if (offset_line !== undefined && offset_line !== null) a.offset_line = offset_line;
  if (limit !== undefined && limit !== null) a.limit = limit;
  if (description) a.description = String(description);
  return read_file_raw(a);
}
function write_file(path, content) { return write_file_raw({path: String(path), content: String(content)}); }
function glob(pattern, root) { var a = {pattern: String(pattern)}; if (root) a.path = String(root); return glob_raw(a); }
function grep(pattern, path, include) {
  var a = {pattern: String(pattern)};
  if (path) a.path = String(path);
  if (include) a.include = String(include);
  return grep_raw(a);
}
function web_fetch(url, path) {
  var a = {url: String(url)};
  if (path !== undefined && path !== null && path !== "") a.path = String(path);
  return web_fetch_raw(a);
}
function web_search(query) { return web_search_raw({query: String(query)}); }
function mcp(name, args) {
  return mcp_raw({name: String(name), arguments: args || {}});
}
`

// runPTCCode executes the model's JavaScript in a fresh interpreter with
// the tools bound as plain functions, PTC style: many tool operations in
// one round trip. An explicit return (the code runs inside a function)
// or the last expression's value becomes the result.
func runPTCCode(ctx context.Context, code, cwd string, call func(name, argsJSON string) (string, bool)) (string, bool) {
	if msg := ptcAsyncHint(code); msg != "" {
		return msg, true
	}
	vm := goja.New()
	anyFailed := false

	bind := func(name string) func(goja.FunctionCall) goja.Value {
		raw := name + "_raw"
		return func(fc goja.FunctionCall) goja.Value {
			out, failed := call(raw, toJSONValue(vm, fc.Arguments))
			if failed {
				anyFailed = true
				if !strings.HasPrefix(strings.TrimSpace(out), "error:") {
					out = name + " 失败: " + out
				}
				return vm.ToValue(out)
			}
			return vm.ToValue(out)
		}
	}
	for _, name := range ptcToolNames {
		_ = vm.Set(name+"_raw", bind(name))
	}
	_ = vm.Set("mcp_raw", bind("mcp"))

	// Positional-friendly wrappers over the raw JSON-schema bindings.
	if _, err := vm.RunString(ptcWrapJS); err != nil {
		return "error: 初始化 PTC 环境失败: " + err.Error(), true
	}

	// Cancel with the call context only; no fixed wall-clock PTC ceiling.
	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			vm.Interrupt("已停止")
		case <-stopWatch:
		}
	}()
	defer close(stopWatch)

	src := "(function(){\n" + code + "\n})()"
	v, err := vm.RunString(src)
	if err != nil {
		if _, interrupted := err.(*goja.InterruptedError); interrupted {
			if ctx.Err() != nil {
				return "[canceled]", true
			}
			return "error: PTC 已中断", true
		}
		msg := err.Error()
		if strings.Contains(msg, "Unexpected identifier") || strings.Contains(strings.ToLower(msg), "await") {
			return "error: run_code 只支持同步 JavaScript，不能使用 await/async/Promise。" +
				"请写成：return bash(\"...\"); 而不是 return await bash(\"...\");", true
		}
		return "error: " + msg, true
	}
	out := ""
	if v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
		export := v.Export()
		if s, ok := export.(string); ok {
			out = s
		} else if b, merr := jsonMarshal(export); merr == nil {
			out = string(b)
		} else {
			out = v.String()
		}
	}
	if strings.TrimSpace(out) == "" {
		out = "(程序执行完毕，无返回值；请让 run_code 显式 return 结果)"
	}
	if len(out) > 32*1024 {
		out = out[:32*1024] + "…[已截断]"
	}
	if anyFailed {
		out += "\n\n" + toolFailureHint("")
	}
	return out, false
}

// ptcBatchHint rejects a program that would run one shell command and return.
// PTC exists to run many tool calls inside one program. A for/while/forEach
// loop is a batch even when bash( appears once in the source.
func ptcBatchHint(code string) string {
	if ptcHasLoop(code) || !ptcLoneBash(code) {
		return ""
	}
	return "error: PTC 必须在同一次 run_code 里批量执行命令，不能只调用一次 bash。" +
		"把本轮需要的命令都写进这一个程序，例如 const a = bash(\"cmd1\"); const b = bash(\"cmd2\"); return a + \"\\n\" + b; " +
		"也可以 for 循环调用 bash。不要再单独发起只含一条命令的 run_code。"
}

func ptcHasLoop(code string) bool {
	for _, s := range []string{"for ", "for(", "while ", "while(", "forEach", ".map(", ".reduce("} {
		if strings.Contains(code, s) {
			return true
		}
	}
	return false
}

func ptcLoneBash(code string) bool {
	n := strings.Count(code, "bash(") + strings.Count(code, "bash (")
	if n != 1 {
		return false
	}
	for _, name := range []string{"read_file", "write_file", "glob(", "grep(", "web_fetch", "web_search"} {
		if strings.Contains(code, name) {
			return false
		}
	}
	return true
}

// ptcAsyncHint rejects await/async in run_code. goja has no Promise await,
// so these fail with an opaque SyntaxError; name the rule up front instead.
func ptcAsyncHint(code string) string {
	lower := strings.ToLower(code)
	switch {
	case strings.Contains(lower, "await "), strings.Contains(lower, "await("),
		strings.Contains(lower, "async "), strings.Contains(lower, "async("),
		strings.Contains(lower, "new promise"), strings.Contains(lower, "promise."):
		return "error: run_code 只支持同步 JavaScript，不能使用 await/async/Promise。" +
			"工具函数（bash、read_file、web_fetch 等）会立刻返回字符串。" +
			"正确写法：return bash(\"echo hi\"); 错误写法：return await bash(\"echo hi\");"
	default:
		return ""
	}
}

// toJSONValue serializes goja call arguments into the JSON string the Go
// tools expect (one object argument).
func toJSONValue(vm *goja.Runtime, args []goja.Value) string {
	if len(args) == 0 {
		return "{}"
	}
	jsonObj := vm.Get("JSON").ToObject(vm)
	fn, ok := goja.AssertFunction(jsonObj.Get("stringify"))
	if !ok {
		return "{}"
	}
	v, err := fn(goja.Undefined(), args[0])
	if err != nil {
		return "{}"
	}
	return v.String()
}
