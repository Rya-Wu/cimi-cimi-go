package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func foldTestApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "折叠")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("session", map[string]any{"mode": "标准"})
	ses.AppendEvent("user", map[string]any{"text": "修一下登录"})
	ses.AppendEvent("assistant", map[string]any{"message": map[string]any{"content": "已修复登录超时。", "reasoning": "先读代码"}})
	ses.AppendEvent("tool", map[string]any{"name": "edit_file", "result": "ok"})
	a.ses = ses
	a.loadedID = ses.Meta.ID
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "修一下登录", done: true},
		{id: 2, role: "assistant", reasoning: "先读代码", done: true},
		{id: 3, role: "tool", done: true, tool: &toolView{id: "t1", name: "read_file", args: `{"path":"auth/login.go"}`, result: "func Login() {}", open: true}},
		{id: 4, role: "tool", done: true, tool: &toolView{id: "t2", name: "edit_file",
			args: `{"path":"auth/login.go","old_string":"a\n","new_string":"b\n"}`, result: "ok", open: true}},
		{id: 5, role: "assistant", reasoning: "再总结", text: "已修复登录超时。", done: true},
	}
	return a
}

func TestFinishedTurnFoldsStepsAboveAnswer(t *testing.T) {
	a := foldTestApp(t)
	rows := a.chatRows()
	if len(rows) != 3 || rows[1].steps == nil || len(rows[1].steps) < 3 || rows[2].msg.id != 5 || !rows[2].final || !rows[2].hideReasoning || len(rows[2].edits) != 1 {
		t.Fatalf("rows=%+v", rows)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	label := "2 次工具调用 · 1 个文件修改"
	if !tt.HasText(label) || !tt.HasText("已修复登录超时。") || tt.HasText("先读代码") || tt.HasText("再总结") || tt.HasText("func Login() {}") {
		t.Fatalf("folded: %v", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("思考") || !tt.HasText("先读代码") || !tt.HasText("读取") {
		t.Fatalf("thinking sits with the tool rows: %v", tt.Texts())
	}
	steps, _ := tt.Find(label)
	answer, _ := tt.Find("已修复登录超时。")
	if steps.Y >= answer.Y {
		t.Fatalf("steps at %v, answer at %v", steps, answer)
	}
}

func TestFinishedTurnFoldsSubagentAfterAnswer(t *testing.T) {
	a := foldTestApp(t)
	a.busy = false
	when := time.Now().Add(-4 * time.Second)
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "明天天气", done: true},
		{id: 2, role: "tool", done: true, at: when, tool: &toolView{name: "pwsh", args: `{"command":"Get-Weather"}`, result: "18C", open: true}},
		{id: 3, role: "assistant", text: "上海明天晴到少云。", done: true, at: when.Add(time.Second)},
		{id: 4, role: "subagent", desc: "验证", text: "FAIL\n没有与明天天气相关的测试", done: true, todoOpen: true, at: when.Add(4 * time.Second)},
	}
	rows := a.chatRows()
	if len(rows) != 3 || rows[1].steps == nil || rows[1].live || rows[2].msg == nil || rows[2].msg.id != 3 {
		t.Fatalf("rows=%+v", rows)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("用时 4秒") || !tt.HasText("上海明天晴到少云。") || tt.HasText("没有与明天天气相关的测试") || tt.HasText("18C") {
		t.Fatalf("subagent stays inside the elapsed fold: %v", tt.Texts())
	}
	label := "用时 4秒"
	steps, _ := tt.Find(label)
	answer, _ := tt.Find("上海明天晴到少云。")
	if steps.Y >= answer.Y {
		t.Fatalf("steps at %v, answer at %v", steps, answer)
	}
}

func TestRunningTurnKeepsToolsOpen(t *testing.T) {
	a := foldTestApp(t)
	a.busy = true
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "修一下登录", done: true},
		{id: 2, role: "assistant", text: "登录超时出在读会话，接下来改超时时间。", done: true},
		{id: 3, role: "tool", done: true, tool: &toolView{id: "t1", name: "read_file", args: `{"path":"a.go"}`, result: "package a", open: true}},
		{id: 4, role: "assistant", text: "正在写结", done: false},
	}
	rows := a.chatRows()
	if len(rows) != 4 || rows[1].msg == nil || !strings.Contains(rows[1].msg.text, "接下来改超时时间") || !rows[2].live || rows[3].msg.id != 4 {
		t.Fatalf("running rows=%+v", rows)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("正在写结") || !tt.HasText("登录超时出在读会话，接下来改超时时间。") || tt.HasText("package a") {
		t.Fatalf("progress stays visible while the turn is running: %v", tt.Texts())
	}
	a.busy = false
	rows = a.chatRows()
	if rows[1].live {
		t.Fatal("finished steps stayed live")
	}
	tt = ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("用时") && !tt.HasText("1 次工具调用") {
		t.Fatalf("finished fold: %v", tt.Texts())
	}
	if tt.HasText("package a") {
		t.Fatalf("finished turn still shows the tool body: %v", tt.Texts())
	}
}

func TestStepsElapsedLabel(t *testing.T) {
	start := time.Now().Add(-90 * time.Second)
	steps := []*uiMsg{
		{at: start, role: "assistant", reasoning: "想"},
		{at: start.Add(90 * time.Second), role: "tool", tool: &toolView{name: "bash"}},
	}
	if got := stepsElapsed(steps); got != "用时 1分30秒" {
		t.Fatalf("elapsed %q", got)
	}
}

func TestOnlyLastAnswerKeepsFooter(t *testing.T) {
	a := foldTestApp(t)
	a.msgs = []*uiMsg{
		{id: 1, role: "user", text: "循环", done: true},
		{id: 2, role: "tool", done: true, tool: &toolView{name: "bash", args: `{"command":"git --version"}`, result: "git version"}},
		{id: 3, role: "assistant", text: "第 1 轮", done: true},
		{id: 4, role: "tool", done: true, tool: &toolView{name: "glob", args: `{"pattern":"*.json"}`, result: "a.json"}},
		{id: 5, role: "assistant", text: "第 2 轮", done: true},
		{id: 6, role: "assistant", text: "第 3 轮", done: true},
	}
	rows := a.chatRows()
	var finals []string
	for _, row := range rows {
		if row.msg != nil && row.msg.role == "assistant" && row.final {
			finals = append(finals, row.msg.text)
		}
	}
	if len(finals) != 1 || finals[0] != "第 3 轮" {
		t.Fatalf("footer answers: %v", finals)
	}
}

func TestTurnEditsOpenRightPreview(t *testing.T) {
	a := foldTestApp(t)
	login := filepath.Join(a.cfg.WorkDir, "auth", "login.go")
	if err := os.MkdirAll(filepath.Dir(login), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(login, []byte("package auth\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if err := tt.Click("在侧边栏查看本轮改动"); err != nil {
		t.Fatalf("%v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	tabs, index, _ := a.paneSlots(0)
	if !a.rightOpen || *index < 0 || (*tabs)[*index].kind != "text" {
		t.Fatalf("right open=%v tabs=%+v", a.rightOpen, *tabs)
	}
}

func TestLiveThinkingIsOneLine(t *testing.T) {
	a := foldTestApp(t)
	a.busy = true
	a.msgs = append(a.msgs[:1], &uiMsg{id: 2, role: "assistant", reasoning: "正在推敲方案"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("思考中") || !tt.HasText("正在推敲方案") {
		t.Fatalf("live line: %v", tt.Texts())
	}
}

func TestTrajectoryButtonWithoutCodeView(t *testing.T) {
	a := foldTestApp(t)
	a.codeView = false
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("轨迹"); err != nil {
		t.Fatalf("%v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if a.page != "trajectory" || !tt.HasText("时长") || !tt.HasText("轮次") || !tt.HasText("标准模式") {
		t.Fatalf("page=%q texts=%v", a.page, tt.Texts())
	}
	if tt.HasText("轨迹为空") {
		t.Fatalf("trajectory empty with session events: traj=%d texts=%v", len(a.traj), tt.Texts())
	}
	if tt.HasText("刷新") {
		t.Fatalf("refresh button still shown: %v", tt.Texts())
	}
	if err := tt.Click("对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page != "chat" {
		t.Fatalf("page=%q", a.page)
	}
}
