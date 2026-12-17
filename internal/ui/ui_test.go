package ui

import (
	"strings"
	"testing"
	"time"
)

func TestToolTitle(t *testing.T) {
	cases := map[string]string{
		"write_file":        "写入",
		"edit_file":         "编辑",
		"read_file":         "读取",
		"run_code":          "代码",
		"bash":              "运行命令",
		"pwsh":              "运行命令",
		"grep":              "搜索文件内容",
		"glob":              "查找文件",
		"web_search":        "网页搜索",
		"web_fetch":         "网页获取",
		"job_list":          "查看后台任务",
		"job_output":        "读取任务输出",
		"job_kill":          "取消后台任务",
		"create_goal":       "创建目标",
		"get_goal":          "查看目标",
		"update_goal":       "更新目标",
		"task":              "创建子智能体",
		"todo":              "更新任务清单",
		"ask_user_question": "提问",
		"exit_plan_mode":    "退出计划模式",
		"unknown_tool":      "unknown_tool",
	}
	for name, want := range cases {
		if got := ToolTitle(name); got != want {
			t.Errorf("ToolTitle(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestEllipsis(t *testing.T) {
	if got := Ellipsis("hello", 10); got != "hello" {
		t.Errorf("short string changed: %q", got)
	}
	if got := Ellipsis("hello world", 5); got != "hello…" {
		t.Errorf("clip = %q, want %q", got, "hello…")
	}
	if got := Ellipsis("a\n\nb   c", 10); got != "a b c" {
		t.Errorf("whitespace collapse = %q", got)
	}
	if got := Ellipsis("", 5); got != "" {
		t.Errorf("empty = %q", got)
	}
}

func TestImageMime(t *testing.T) {
	cases := map[string]string{
		".png":  "image/png",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".gif":  "image/gif",
		".webp": "image/webp",
		".txt":  "",
		"":      "",
	}
	for ext, want := range cases {
		if got := ImageMime(ext); got != want {
			t.Errorf("ImageMime(%q) = %q, want %q", ext, got, want)
		}
	}
}

func TestJoinCall(t *testing.T) {
	if got := JoinCall("run", "out"); got != "run\n\nout" {
		t.Errorf("JoinCall = %q", got)
	}
	if got := JoinCall("", "out"); got != "out" {
		t.Errorf("empty invocation = %q", got)
	}
	if got := JoinCall("run", "  "); got != "run" {
		t.Errorf("empty body = %q", got)
	}
}

func TestCommandBrief(t *testing.T) {
	cases := map[string]string{
		"git status":        "查看 Git 状态",
		"git diff HEAD":     "查看 Git 差异",
		"git log --oneline": "查看提交历史",
		"ls -la":            "列出目录",
		"go test ./...":     "运行测试",
		"cat README.md":     "查看文件内容",
		"mkdir build":       "创建目录",
		"rm -rf tmp":        "删除文件",
		"":                  "执行操作",
	}
	for cmd, want := range cases {
		if got := CommandBrief(cmd); got != want {
			t.Errorf("CommandBrief(%q) = %q, want %q", cmd, got, want)
		}
	}
	if got := CommandBrief("some-very-long-command-that-goes-on-and-on-forever"); !strings.HasSuffix(got, "…") {
		t.Errorf("long command not clipped: %q", got)
	}
}

func TestBashExitCode(t *testing.T) {
	if code, ok := BashExitCode("ok\n[exit] rc=0"); !ok || code != 0 {
		t.Errorf("rc=0: %d %v", code, ok)
	}
	if code, ok := BashExitCode("boom\n[exit] rc=2"); !ok || code != 2 {
		t.Errorf("rc=2: %d %v", code, ok)
	}
	if _, ok := BashExitCode("no marker"); ok {
		t.Error("expected no exit code")
	}
	if _, ok := BashExitCode("[exit] rc=abc"); ok {
		t.Error("expected parse failure")
	}
}

func TestBashOutputBodyAndEmpty(t *testing.T) {
	if got := BashOutputBody("line1\nline2\n[exit] rc=0"); got != "line1\nline2" {
		t.Errorf("body = %q", got)
	}
	if got := BashOutputBody("(no output)\n[exit] rc=0"); got != "" {
		t.Errorf("placeholder body = %q", got)
	}
	if !BashOutputEmpty("(no output)\n[exit] rc=0") {
		t.Error("expected empty")
	}
	if BashOutputEmpty("hi\n[exit] rc=0") {
		t.Error("expected non-empty")
	}
}

func TestBashOutputLines(t *testing.T) {
	lines := BashOutputLines("a\nb\n")
	if len(lines) != 2 || lines[0] != "a" || lines[1] != "b" {
		t.Errorf("lines = %#v", lines)
	}
	if got := BashOutputLines(""); got != nil {
		t.Errorf("empty lines = %#v", got)
	}
}

func TestBashCommand(t *testing.T) {
	if got := BashCommand(`{"command":"  go build ./...  "}`); got != "go build ./..." {
		t.Errorf("command = %q", got)
	}
	if got := BashCommand("not json"); got != "" {
		t.Errorf("bad json = %q", got)
	}
}

func TestParseReadLine(t *testing.T) {
	n, text, ok := ParseReadLine("12\tpackage main")
	if !ok || n != 12 || text != "package main" {
		t.Errorf("got %d %q %v", n, text, ok)
	}
	if _, _, ok := ParseReadLine("no tab"); ok {
		t.Error("expected failure without tab")
	}
	if _, _, ok := ParseReadLine("0\tzero"); ok {
		t.Error("expected failure for line 0")
	}
}

func TestParseEmptyRead(t *testing.T) {
	total, ok := ParseEmptyRead("(文件共 42 行，第 10 行之后没有内容)")
	if !ok || total != 42 {
		t.Errorf("got %d %v", total, ok)
	}
	if _, ok := ParseEmptyRead("plain text"); ok {
		t.Error("expected failure")
	}
}

func TestReadArgPath(t *testing.T) {
	if got := ReadArgPath(`{"path":"a/b.go"}`); got != "a/b.go" {
		t.Errorf("path = %q", got)
	}
	if got := ReadArgPath("{"); got != "" {
		t.Errorf("bad json = %q", got)
	}
}

func TestReadLang(t *testing.T) {
	if got := ReadLang("dir/Main.GO"); got != "go" {
		t.Errorf("lang = %q", got)
	}
	if got := ReadLang("Makefile"); got != "" {
		t.Errorf("no ext = %q", got)
	}
}

func TestMessageClock(t *testing.T) {
	if got := MessageClock(time.Time{}); got != "" {
		t.Errorf("zero time = %q", got)
	}
	now := time.Now()
	if got := MessageClock(now); len(got) != 5 {
		t.Errorf("today clock = %q", got)
	}
	old := now.AddDate(-1, 0, 0)
	if got := MessageClock(old); len(got) != 16 {
		t.Errorf("last-year clock = %q", got)
	}
}

func TestActiveContent(t *testing.T) {
	if text, ok := ActiveContent([]any{"hi", "x"}); !ok || text != "hi" {
		t.Errorf("got %q %v", text, ok)
	}
	if _, ok := ActiveContent([]any{"  "}); ok {
		t.Error("blank should be rejected")
	}
	if _, ok := ActiveContent(nil); ok {
		t.Error("nil should be rejected")
	}
	if _, ok := ActiveContent([]any{42}); ok {
		t.Error("non-string should be rejected")
	}
}

func TestPresentFileMeta(t *testing.T) {
	cases := map[string]string{
		"a/b.png":  "PNG",
		"a/b.jpg":  "JPEG",
		"a/b.jpeg": "JPEG",
		"a/b.pdf":  "PDF",
		"a/b":      "文件",
	}
	for path, want := range cases {
		if got := PresentFileMeta(path); got != want {
			t.Errorf("PresentFileMeta(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestMarkdownMentionsPath(t *testing.T) {
	if !MarkdownMentionsPath("见 ![cat](cat.jpg)", "cat.jpg") {
		t.Error("basename image embed not detected")
	}
	if !MarkdownMentionsPath("see [x](dir/a.png)", "dir/a.png") {
		t.Error("path link not detected")
	}
	if MarkdownMentionsPath("路径 cat.jpg", "cat.jpg") {
		t.Error("plain text should not count")
	}
	if MarkdownMentionsPath("", "cat.jpg") {
		t.Error("empty text should not count")
	}
}
