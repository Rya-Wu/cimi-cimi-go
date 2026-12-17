// Package ui holds the pure presentation helpers shared by the Cimi Harness
// front end: tool titles, bash output shaping, read-card parsing and small
// formatting utilities. Nothing here depends on the app state.
package ui

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Ellipsis collapses whitespace and clips s to at most n runes, appending an
// ellipsis when it had to cut.
func Ellipsis(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > n {
		r := []rune(s)
		return string(r[:n]) + "…"
	}
	return s
}

// ImageMime maps a lowercase file extension (with the dot) to its MIME type,
// returning "" for anything that is not an image we can render.
func ImageMime(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	}
	return ""
}

// ToolTitle is the human label shown for a tool call.
func ToolTitle(name string) string {
	switch name {
	case "write_file":
		return "写入"
	case "edit_file":
		return "编辑"
	case "read_file":
		return "读取"
	case "run_code":
		return "代码"
	case "bash", "pwsh":
		return "运行命令"
	case "grep":
		return "搜索文件内容"
	case "glob":
		return "查找文件"
	case "web_search":
		return "网页搜索"
	case "web_fetch":
		return "网页获取"
	case "job_list":
		return "查看后台任务"
	case "job_output":
		return "读取任务输出"
	case "job_kill":
		return "取消后台任务"
	case "create_goal":
		return "创建目标"
	case "get_goal":
		return "查看目标"
	case "update_goal":
		return "更新目标"
	case "task":
		return "创建子智能体"
	case "todo":
		return "更新任务清单"
	case "ask_user_question":
		return "提问"
	case "exit_plan_mode":
		return "退出计划模式"
	default:
		return name
	}
}

// JoinCall stacks a tool invocation and its result into one copyable block.
func JoinCall(invocation, body string) string {
	invocation = strings.TrimSpace(invocation)
	body = strings.TrimSpace(body)
	if invocation == "" {
		return body
	}
	if body == "" {
		return invocation
	}
	return invocation + "\n\n" + body
}

// CommandBrief is the short summary line shown for a shell command.
func CommandBrief(raw string) string {
	raw = strings.TrimSpace(raw)
	if i := strings.IndexAny(raw, "\r\n"); i >= 0 {
		raw = strings.TrimSpace(raw[:i])
	}
	low := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(low, "git status"):
		return "查看 Git 状态"
	case strings.HasPrefix(low, "git diff"), strings.HasPrefix(low, "git show"):
		return "查看 Git 差异"
	case strings.HasPrefix(low, "git log"):
		return "查看提交历史"
	case strings.HasPrefix(low, "ls"), strings.HasPrefix(low, "dir"):
		return "列出目录"
	case strings.Contains(low, "go test"), strings.Contains(low, "npm test"), strings.Contains(low, "pnpm test"):
		return "运行测试"
	case strings.HasPrefix(low, "cat "), strings.HasPrefix(low, "type "):
		return "查看文件内容"
	case strings.HasPrefix(low, "mkdir"), strings.HasPrefix(low, "md "):
		return "创建目录"
	case strings.HasPrefix(low, "rm "), strings.HasPrefix(low, "del "):
		return "删除文件"
	case raw == "":
		return "执行操作"
	default:
		return Ellipsis(raw, 36)
	}
}

// BashExitCode pulls the trailing "[exit] rc=N" marker out of a shell result.
func BashExitCode(result string) (int, bool) {
	const mark = "[exit] rc="
	i := strings.LastIndex(result, mark)
	if i < 0 {
		return 0, false
	}
	rest := result[i+len(mark):]
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(rest[:end])
	if err != nil {
		return 0, false
	}
	return n, true
}

// BashOutputEmpty reports whether a shell result carries no visible output.
func BashOutputEmpty(result string) bool {
	return strings.TrimSpace(BashOutputBody(result)) == ""
}

// BashOutputBody strips the exit marker and the "(no output)" placeholder.
func BashOutputBody(result string) string {
	text := result
	if i := strings.LastIndex(text, "[exit] rc="); i >= 0 {
		text = text[:i]
	}
	text = strings.TrimRight(text, "\r\n")
	if strings.TrimSpace(text) == "(no output)" {
		return ""
	}
	return text
}

// BashOutputLines splits a shell output body into lines.
func BashOutputLines(body string) []string {
	if body == "" {
		return nil
	}
	if strings.HasSuffix(body, "\n") {
		body = body[:len(body)-1]
	}
	return strings.Split(body, "\n")
}

// BashCommand reads the command field out of a bash tool's JSON arguments.
func BashCommand(args string) string {
	var body struct {
		Command string `json:"command"`
	}
	if json.Unmarshal([]byte(args), &body) != nil {
		return ""
	}
	return strings.TrimSpace(body.Command)
}

// ParseReadLine splits one "12\tcontent" line of a read_file result.
func ParseReadLine(line string) (int, string, bool) {
	tab := strings.IndexByte(line, '\t')
	if tab < 0 {
		return 0, "", false
	}
	n, err := strconv.Atoi(strings.TrimSpace(line[:tab]))
	if err != nil || n < 1 {
		return 0, "", false
	}
	return n, line[tab+1:], true
}

// ParseEmptyRead reads the "(文件共 N 行，第 M 行之后没有内容)" placeholder and
// returns the file's total line count.
func ParseEmptyRead(result string) (int, bool) {
	s := strings.TrimSpace(result)
	if !strings.HasPrefix(s, "(文件共 ") || !strings.Contains(s, " 行，第 ") || !strings.HasSuffix(s, " 行之后没有内容)") {
		return 0, false
	}
	n, _, ok := strings.Cut(strings.TrimPrefix(s, "(文件共 "), " 行，第 ")
	if !ok {
		return 0, false
	}
	total, err := strconv.Atoi(n)
	if err != nil || total < 0 {
		return 0, false
	}
	return total, true
}

// ReadArgPath reads the path field out of a read_file tool's JSON arguments.
func ReadArgPath(args string) string {
	var body struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(args), &body) != nil {
		return ""
	}
	return body.Path
}

// ReadLang is the code-block language hint for a file path.
func ReadLang(path string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	return ext
}

// MessageClock formats a message timestamp relative to today.
func MessageClock(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	now := time.Now()
	clock := at.Format("15:04")
	if at.Year() == now.Year() && at.YearDay() == now.YearDay() {
		return clock
	}
	if at.Year() == now.Year() {
		return at.Format("01-02") + " " + clock
	}
	return at.Format("2006-01-02") + " " + clock
}

// ActiveContent picks the first non-empty string out of an active-content list.
func ActiveContent(active []any) (string, bool) {
	if len(active) == 0 {
		return "", false
	}
	text, ok := active[0].(string)
	if !ok || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

// PresentFileMeta is the badge text for a presented file (image type or ext).
func PresentFileMeta(path string) string {
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(path)), ".")
	if mime := ImageMime(strings.ToLower(filepath.Ext(path))); mime != "" {
		if ext == "JPG" {
			ext = "JPEG"
		}
		return ext
	}
	if ext == "" {
		return "文件"
	}
	return ext
}

// MarkdownMentionsPath reports whether text already links or embeds path.
func MarkdownMentionsPath(text, path string) bool {
	if path == "" || text == "" {
		return false
	}
	base := filepath.Base(path)
	slash := filepath.ToSlash(path)
	return strings.Contains(text, "]("+slash+")") || strings.Contains(text, "]("+path+")") ||
		strings.Contains(text, "]("+base+")") || strings.Contains(text, "!["+base)
}
