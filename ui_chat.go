package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/code"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lmd "github.com/lobehub/lobe-mygo/pkg/markdown"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"mygo-harness/internal/agent"
)

// chatColumnWidth is the widest the timeline column and its cards grow.
const chatColumnWidth = 760

// ---- chat view (对话 / 轨迹 tabs over one shell) ----

func (a *app) chatShell(c *ui.Context) {
	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Children(func() {
		a.chatHeader(c)
		switch {
		case a.page == "trajectory":
			a.trajectoryView(c)
		default:
			a.releaseTrajectory()
			if a.page == "diff" {
				a.page = "chat"
			}
			a.chatTab(c)
		}
	})
	if feedback.Modal(c, &a.confirmDel, feedback.ModalProps{Title: "删除会话？", OkText: "删除", CancelText: "取消", Width: 420}, func() {
		display.Text(c, "会话的轨迹与历史将一并删除，无法恢复。", display.TextProps{Type: display.TextSecondary})
	}) {
		a.confirmDel = false
		a.deleteSession()
	}
	stopOpen := a.archiveStopOpen
	if feedback.Modal(c, &a.archiveStopOpen, feedback.ModalProps{Title: "停止并删除此会话？", OkText: "停止并删除", CancelText: "取消", Width: 460}, func() {
		ui.Column(c).Gap(8).Children(func() {
			display.Text(c, fmt.Sprintf("“%s”仍有正在进行的工作。删除会先停止这些工作，会话不会再出现在列表里。", a.archiveStopTitle), display.TextProps{Type: display.TextSecondary})
			display.Text(c, "将被停止的工作", display.TextProps{Strong: true})
			display.Text(c, "进行中的回合", display.TextProps{})
		})
	}) {
		a.archiveStopOpen = false
		a.stopAndArchive()
	} else if stopOpen && !a.archiveStopOpen {
		a.archiveStopID = ""
	}
}

// chatHeader is the 48 DIP bar over the conversation: title, preset, code
// view tabs and the right sidebar toggle.
func (a *app) chatHeader(c *ui.Context) {
	tk := theme.TokensOf(c)
	hasMsgs := len(a.msgs) > 0
	bar := ui.Row(c).Height(48).Shrink(0).PaddingX(16).Gap(10).AlignItems(ui.Center)
	if hasMsgs {
		bar.BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary)
	}
	bar.Children(func() {
		if a.ses != nil && hasMsgs {
			display.Text(c, sessionDisplayTitle(a.ses.Meta.Title), display.TextProps{Strong: true, Rows: 1}).MaxWidth(280)
		}
		if hasMsgs {
			if a.codeView {
				a.chatPageTabs(c)
			} else {
				a.chatDialogTabs(c)
			}
			a.sessionModeLabel(c)
		}
		a.subagentTrigger(c)
		ui.Spacer(c)
		icon, title := lucide.PanelRight(), "打开右侧边栏"
		if a.rightOpen {
			icon, title = lucide.PanelRightClose(), "收起右侧边栏"
		}
		if action.ActionIcon(c, icon, action.ActionIconProps{GlyphSize: 16, Title: title}).Clicked() {
			if a.rightOpen {
				a.rightOpen = false
			} else {
				a.rightOpen = true
				a.rightGuide = true
			}
		}
	})
}

var chatPages = []string{"chat", "trajectory"}

// chatDialogTabs is the harness-style 对话 / 轨迹 switch.
func (a *app) chatDialogTabs(c *ui.Context) {
	pages := []string{"chat", "trajectory"}
	current := 0
	if a.page == "trajectory" {
		current = 1
	}
	picked := current
	action.Segmented(c, &picked, []string{"对话", "轨迹"}, action.SegmentedProps{Size: theme.Small})
	if picked != current {
		a.page = pages[picked]
		if a.page == "chat" {
			a.focusComposer = 2
		} else {
			a.loadTrajectory()
		}
	}
}

// chatPageTabs matches chatDialogTabs; the former 改动 tab was removed.
func (a *app) chatPageTabs(c *ui.Context) {
	a.chatDialogTabs(c)
}

// timelineMsgs is the conversation list. Subagent runs stay in msgs for the
// header catalog and are not repeated as timeline rows.
func (a *app) timelineMsgs() []*uiMsg {
	out := make([]*uiMsg, 0, len(a.msgs))
	for _, m := range a.msgs {
		if m.parent != 0 {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (a *app) hasSubagents() bool {
	for _, m := range a.msgs {
		if m.role == "subagent" {
			return true
		}
	}
	return false
}

func (a *app) subagentCounts() (total, running int) {
	for _, m := range a.msgs {
		if m.role != "subagent" {
			continue
		}
		total++
		if !m.done {
			running++
		}
	}
	return total, running
}

func subagentLabel(m *uiMsg) string {
	if strings.TrimSpace(m.desc) == "" {
		return "子智能体"
	}
	return m.desc
}

// subagentTrigger is the header catalog button: visible text is the direct
// child count, and the accessible name switches to the running count while
// any child is still running.
func (a *app) subagentTrigger(c *ui.Context) {
	total, running := a.subagentCounts()
	if total == 0 {
		return
	}
	visible := fmt.Sprintf("%d 个子智能体", total)
	name := visible
	if running > 0 {
		name = fmt.Sprintf("%d 个子智能体，正在运行", running)
	}
	btn := action.Button(c, visible, action.ButtonProps{Variant: action.Text, Size: theme.Small}).Label(name)
	wasOpen := a.subagentMenu
	overlay.Popover(c, btn, &a.subagentMenu, overlay.PopoverProps{Placement: overlay.Bottom}, func() { a.subagentCatalog(c) })
	if wasOpen && !a.subagentMenu {
		a.subagentFocus = 0
	}
}

func (a *app) subagentCatalog(c *ui.Context) {
	ui.Column(c).MinWidth(300).MaxWidth(420).Gap(8).Children(func() {
		display.Text(c, "子智能体会话", display.TextProps{Strong: true, FontSize: 12})
		if a.subagentFocus != 0 {
			var focused *uiMsg
			for _, m := range a.msgs {
				if m.role == "subagent" && m.id == a.subagentFocus {
					focused = m
					break
				}
			}
			if focused == nil {
				a.subagentFocus = 0
			} else {
				if action.Button(c, "返回", action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
					a.subagentFocus = 0
				}
				display.Text(c, "一次性子智能体记录", display.TextProps{Strong: true, FontSize: 12})
				display.Text(c, "一次性任务不支持后续消息，可在这里查看完整执行记录。", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				if focused.text != "" {
					ui.Scroll(c).MaxHeight(320).Children(func() {
						display.Text(c, focused.text, display.TextProps{FontSize: 12}).Selectable()
					})
				}
				return
			}
		}
		for _, m := range a.msgs {
			if m.role != "subagent" {
				continue
			}
			row := m
			label := subagentLabel(row)
			activity, status := "已完成", feedback.BadgeSuccess
			if !row.done {
				activity, status = "正在运行", feedback.BadgeProcessing
			}
			layout.Block(c.Key(row.id), layout.BlockProps{Variant: layout.BlockOutlined}).Padding(8, 12).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					display.AgentAvatar(c, display.AgentAvatarProps{Seed: label, Size: 28, Animated: !row.done})
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
						if display.Text(c, label, display.TextProps{Strong: true, Rows: 1}).Clicked() {
							a.subagentFocus = row.id
						}
						display.Text(c, "一次性 · "+activity, display.TextProps{Type: display.TextSecondary, FontSize: 12})
					})
					feedback.Badge(c, feedback.BadgeProps{Status: status}, nil)
					if action.Button(c, "查看", action.ButtonProps{Size: theme.Small}).Label("在侧边栏打开 " + label).Clicked() {
						a.openSubagentAside(row)
						a.subagentMenu = false
						a.subagentFocus = 0
					}
				})
			})
		}
	})
}

// chatCentered lays body out in the timeline column, centered and at most
// chatColumnWidth wide.
func chatCentered(c *ui.Context, body func()) ui.Element {
	return ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(chatColumnWidth).MaxWidthPercent(100).Children(body)
	})
}

// chatTab is the 对话 tab: timeline, approval card and the inline composer.
func (a *app) chatTab(c *ui.Context) {
	if a.hasOlder {
		first, last := a.list.Visible()
		if first == 0 && last >= 0 && !a.list.AtEnd() {
			if !a.pagedFromTop {
				a.loadOlderTurns()
			}
		} else if first > 0 {
			a.pagedFromTop = false
		}
	}
	shown := a.chatRows()
	a.list.Key = func(i int) any {
		if i >= 0 && i < len(shown) {
			return shown[i].key
		}
		return i
	}
	a.list.FollowEnd = true
	a.list.FollowAnimation = &ui.Smooth
	if !a.busy && a.pagedFromTop && a.list.AtEnd() {
		if first, _ := a.list.Visible(); first > 0 {
			a.releaseOlderChat()
			shown = a.chatRows()
		}
	}
	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Children(func() {
		if a.hasOlder {
			label := "加载更早"
			if a.loadingOlder {
				label = "加载中…"
			}
			ui.Row(c).Justify(ui.Center).Padding(6, 0, 0, 0).Children(func() {
				if action.Button(c, label, action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() && !a.loadingOlder {
					a.loadOlderTurns()
					shown = a.chatRows()
				}
			})
		}
		var transcript ui.Element
		var transcriptBuilt bool
		if len(shown) == 0 && !a.hasSubagents() {
			ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Padding(24).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				if a.ses == nil {
					a.welcome(c)
				} else {
					a.sessionReady(c)
				}
			})
		} else {
			transcript = ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				ui.List(c, &a.list, len(shown), func(i int) {
					chatCentered(c, func() { a.chatRowView(c, &shown[i]) })
				}).Grow(1).Basis(0).MinHeight(0).Padding(28, 28, 12, 28).Gap(28)
			})
			transcriptBuilt = true
		}
		if a.errText != "" || a.draftHasFailedFile() {
			ui.Box(c).Padding(4, 24).Children(func() {
				chatCentered(c, func() {
					ui.Column(c).Gap(8).Children(func() {
						if a.errText != "" {
							feedback.Alert(c, a.errText, feedback.AlertProps{Type: feedback.Error, Selectable: true})
						}
						ui.Row(c).Gap(8).Wrap().Justify(ui.End).Children(func() {
							for _, f := range a.pendingFiles {
								file := f
								if !file.Failed {
									continue
								}
								if action.Button(c.Key(file.Name), "重试上传 "+file.Name, action.ButtonProps{Size: theme.Small}).Clicked() {
									a.retryAttachment(file.Name)
								}
							}
						})
					})
				})
			})
		}
		if a.fullConfirm {
			a.fullAccessConfirm(c)
		}
		a.feedbackNotice(c)
		a.feedbackDialog(c)
		a.goalBar(c)
		a.todoDock(c)
		a.queueDock(c)
		a.composer(c)
		if a.railScrollTop {
			a.railScrollTop = false
			for i := range shown {
				if shown[i].msg != nil && shown[i].msg.role == "user" {
					a.list.ScrollTo(i, ui.Start)
					break
				}
			}
		}
		if transcriptBuilt {
			a.turnRail(c, transcript, shown)
		}
	})
}

func presetLabels(all []Preset) []string {
	var out []string
	for _, p := range all {
		out = append(out, p.Label)
	}
	return out
}

func labelToPreset(all []Preset, label string) *Preset {
	for i := range all {
		if all[i].Label == label || all[i].ID == label {
			return &all[i]
		}
	}
	return &all[0]
}

func todoProgress(items []agent.TodoItem) string {
	done, active := 0, 0
	for _, it := range items {
		switch it.Status {
		case "completed":
			done++
		case "in_progress":
			active++
		}
	}
	pending := len(items) - done - active
	var parts []string
	if done > 0 {
		parts = append(parts, fmt.Sprintf("%d 已完成", done))
	}
	if active > 0 {
		parts = append(parts, fmt.Sprintf("%d 进行中", active))
	}
	if pending > 0 {
		parts = append(parts, fmt.Sprintf("%d 待处理", pending))
	}
	return strings.Join(parts, " · ")
}

func todoPlanLine(args string) (summary, extra string) {
	var body struct {
		Todos []struct {
			Content any    `json:"content"`
			Status  string `json:"status"`
		} `json:"todos"`
	}
	if json.Unmarshal([]byte(args), &body) != nil || len(body.Todos) == 0 {
		return "", ""
	}
	done := 0
	var active []any
	for _, it := range body.Todos {
		if it.Status == "completed" {
			done++
		}
		if it.Status == "in_progress" {
			active = append(active, it.Content)
		}
	}
	summary = fmt.Sprintf("%d/%d 已完成", done, len(body.Todos))
	text, named := activeContent(active)
	if !named {
		return summary, ""
	}
	summary += " · " + text
	if len(active) > 1 {
		extra = fmt.Sprintf("+%d", len(active)-1)
	}
	return summary, extra
}

func activeContent(active []any) (string, bool) {
	if len(active) == 0 {
		return "", false
	}
	text, ok := active[0].(string)
	if !ok || strings.TrimSpace(text) == "" {
		return "", false
	}
	return text, true
}

func bashExitCode(result string) (int, bool) {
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

func bashOutputEmpty(result string) bool {
	return strings.TrimSpace(bashOutputBody(result)) == ""
}

func bashOutputBody(result string) string {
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

func bashOutputLines(body string) []string {
	if body == "" {
		return nil
	}
	if strings.HasSuffix(body, "\n") {
		body = body[:len(body)-1]
	}
	return strings.Split(body, "\n")
}

func bashCommand(args string) string {
	var body struct {
		Command string `json:"command"`
	}
	if json.Unmarshal([]byte(args), &body) != nil {
		return ""
	}
	return strings.TrimSpace(body.Command)
}

const chatReadMaxLines = 8

type readLine struct {
	number int
	text   string
}

func readArgPath(args string) string {
	var body struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(args), &body) != nil {
		return ""
	}
	return body.Path
}

func readLang(path string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	return ext
}

func parseReadLine(line string) (int, string, bool) {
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

func parseEmptyRead(result string) (int, bool) {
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

func parseReadCard(result string) (lines []readLine, total int, ok bool) {
	text := strings.TrimRight(result, "\r\n")
	if strings.HasPrefix(strings.TrimSpace(text), "error:") {
		return nil, 0, false
	}
	if total, empty := parseEmptyRead(text); empty {
		return nil, total, true
	}
	truncated := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "…[") {
			truncated = true
			continue
		}
		if strings.TrimSpace(line) == "" && len(lines) == 0 {
			continue
		}
		n, body, parsed := parseReadLine(line)
		if !parsed {
			return nil, 0, false
		}
		lines = append(lines, readLine{number: n, text: body})
	}
	if len(lines) == 0 {
		return lines, 0, true
	}
	total = lines[len(lines)-1].number
	if truncated {
		total = len(lines)
	}
	return lines, total, true
}

func readCopyText(lines []readLine) string {
	parts := make([]string, len(lines))
	for i, line := range lines {
		parts[i] = line.text
	}
	return strings.Join(parts, "\n")
}

func bashHeadTail(total, maxLines int, expanded bool) (hidden, head, tail int, capped bool) {
	hidden = total - maxLines
	head = (maxLines + 1) / 2
	tail = maxLines - head
	capped = hidden > 0 && !expanded
	return hidden, head, tail, capped
}

// chatCode shows tool output in a filled Highlighter. Copy stays off so a
// surrounding call block can put one button in the block's corner.
func chatCode(c *ui.Context, src, lang string, wrap bool) ui.Element {
	return chatCodeVariant(c, src, lang, wrap, code.Filled)
}

func chatCodeEmbedded(c *ui.Context, src, lang string, wrap bool) ui.Element {
	return chatCodeVariant(c, src, lang, wrap, code.Borderless)
}

func chatCodeVariant(c *ui.Context, src, lang string, wrap bool, variant code.Variant) ui.Element {
	return code.Highlighter(c, src, code.HighlighterProps{Language: lang, Variant: variant, NoCopy: true, HideLanguage: true, Wrap: wrap})
}

// chatCaption is the small secondary label over a block of a card.
func chatCaption(c *ui.Context, s string) ui.Element {
	return display.Text(c, s, display.TextProps{Type: display.TextSecondary, FontSize: 12})
}

// chatSmallButton is the Text-variant small button the cards use for their
// actions.
func chatSmallButton(c *ui.Context, label string) ui.Element {
	return action.Button(c, label, action.ButtonProps{Variant: action.Text, Size: theme.Small})
}

func commandBrief(raw string) string {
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
		return ellipsis(raw, 36)
	}
}

func (a *app) bashOutputCard(c *ui.Context, m *uiMsg) {
	if m == nil || m.tool == nil {
		return
	}
	if m.tool.running && bashOutputEmpty(m.tool.result) {
		return
	}
	output := ""
	if !bashOutputEmpty(m.tool.result) {
		output = bashOutputBody(m.tool.result)
	}
	a.commandDetail(c, m, toolInvocation(m.tool), output)
}

// commandDetail is the expanded bash / run_code card: one command line with
// copy on the right, and a fixed-height scrolling output.
func (a *app) commandDetail(c *ui.Context, m *uiMsg, command, output string) {
	full := strings.TrimSpace(command)
	line := strings.Join(strings.Fields(strings.ReplaceAll(full, "\n", " ")), " ")
	if line == "" {
		line = "（无命令）"
	}
	tk := theme.TokensOf(c)
	ui.Column(c).Gap(6).FillWidth().Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			display.Text(c, line, display.TextProps{FontSize: 12, Rows: 1, Code: true}).Grow(1).MinWidth(0)
			icon := lucide.Copy()
			title := "复制命令"
			if a.copiedTool == m.id {
				icon = lucide.Check()
				title = "已复制"
			}
			if action.ActionIcon(c, icon, action.ActionIconProps{Size: theme.Small, Title: title}).Clicked() {
				a.writeClipboard(full)
				a.copiedTool = m.id
				feedback.ShowToast(c, feedback.ToastProps{ID: "tool-copy", Title: "已复制到剪贴板", Type: feedback.ToastSuccess})
			}
		})
		ui.Column(c).Height(1).FillWidth().Background(tk.BorderSecondary)
		ui.Scroll(c).MaxHeight(224).FillWidth().Children(func() {
			if strings.TrimSpace(output) == "" {
				chatCaption(c, "无输出")
				return
			}
			chatCodeEmbedded(c, output, "", true)
		})
	})
}

// chatOpenPath opens a workspace file from a card in the right sidebar.
func (a *app) chatOpenPath(path string) {
	a.rightOpen = true
	if strings.HasSuffix(strings.ToLower(path), ".md") {
		a.openMarkdownTab(path)
	} else {
		a.openTextTab(path)
	}
}

func (a *app) readOutputCard(c *ui.Context, m *uiMsg) bool {
	if m == nil || m.tool == nil || m.tool.running || m.tool.failed {
		return false
	}
	lines, total, ok := parseReadCard(m.tool.result)
	if !ok {
		return false
	}
	path := readArgPath(m.tool.args)
	lang := readLang(path)
	hidden := len(lines) - chatReadMaxLines
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		if path != "" {
			if action.Button(c, path, action.ButtonProps{Variant: action.Link, Size: theme.Small}).Clicked() {
				a.chatOpenPath(path)
			}
		}
		if lang != "" {
			display.Tag(c, lang, display.TagProps{Size: theme.Small})
		} else {
			display.Tag(c, "代码块", display.TagProps{Size: theme.Small})
		}
		if len(lines) < total {
			chatCaption(c, "显示 "+strconv.Itoa(len(lines))+" / "+strconv.Itoa(total)+" 行")
		}
		ui.Spacer(c)
		if hidden > 0 && m.tool.outputOpen {
			if chatSmallButton(c, "收起").Label("收起内容").Clicked() {
				m.tool.outputOpen = false
			}
		}
	})
	if len(lines) == 0 {
		a.callBlock(c, m, toolInvocation(m.tool), func() {
			chatCodeEmbedded(c, toolInvocation(m.tool), lang, true)
		})
		return true
	}
	hidden, head, tail, capped := bashHeadTail(len(lines), chatReadMaxLines, m.tool.outputOpen)
	shown := readCopyText(lines)
	if capped {
		shown = readCopyText(lines[:head])
	}
	a.callBlock(c, m, toolCopyText(m.tool, readCopyText(lines)), func() {
		chatCodeEmbedded(c.Key("head"), joinCall(toolInvocation(m.tool), shown), lang, true)
		if capped {
			rest := "… 其余 " + strconv.Itoa(hidden) + " 行"
			if chatSmallButton(c, rest).Label("展开其余 " + strconv.Itoa(hidden) + " 行").Clicked() {
				m.tool.outputOpen = true
			}
			chatCodeEmbedded(c.Key("tail"), readCopyText(lines[len(lines)-tail:]), lang, true)
		}
	})
	return true
}

func toolTitle(name string) string {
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

func toolSummary(tool *toolView) (title, summary, stat string) {
	if tool == nil {
		return "", "", ""
	}
	title = toolTitle(tool.name)
	var body struct {
		Path        string `json:"path"`
		Content     string `json:"content"`
		Old         string `json:"old_string"`
		New         string `json:"new_string"`
		Command     string `json:"command"`
		Code        string `json:"code"`
		Description string `json:"description"`
		Pattern     string `json:"pattern"`
		Query       string `json:"query"`
		URL         string `json:"url"`
	}
	if json.Unmarshal([]byte(tool.args), &body) != nil {
		return title, "", ""
	}
	switch {
	case strings.TrimSpace(body.Description) != "" && (tool.name == "bash" || tool.name == "pwsh" || tool.name == "run_code" || tool.name == "read_file"):
		summary = strings.TrimSpace(body.Description)
	case body.Path != "":
		summary = body.Path
	case body.Code != "":
		summary = commandBrief(body.Code)
	case body.Command != "":
		summary = commandBrief(body.Command)
	case body.Pattern != "":
		summary = body.Pattern
	case body.Query != "":
		summary = body.Query
	case body.URL != "":
		summary = body.URL
	}
	if tool.name == "todo" {
		summary, stat = todoPlanLine(tool.args)
	}
	if tool.running || tool.name != "write_file" && tool.name != "edit_file" {
		return title, summary, stat
	}
	_, old, neu, ok := parseDiffArgs(tool)
	if !ok {
		return title, summary, stat
	}
	added, removed := diffTotals(old, neu)
	return title, summary, fmt.Sprintf("+%d -%d", added, removed)
}

// chatToolLine is a tool card's title: what ran, on what, and how it went.
func chatToolLine(tool *toolView) string {
	title, summary, stat := toolSummary(tool)
	line := title
	if summary != "" {
		line += "  " + summary
	}
	if stat != "" {
		line += "  " + stat
	}
	if (tool.name == "bash" || tool.name == "pwsh") && !tool.running {
		if code, ok := bashExitCode(tool.result); ok && code != 0 {
			line += "  退出码 " + strconv.Itoa(code)
		} else if tool.failed {
			line += "  未正常退出"
		}
	}
	switch {
	case tool.running && (tool.name == "bash" || tool.name == "pwsh"):
		line += "  · 运行中"
	case tool.running:
		line += "  · 运行中…"
	case tool.failed:
		line += "  · 失败"
	}
	return line
}

// chatToolCard is one tool call as a prose expand row (no outlined card).
func chatToolCard(c *ui.Context, title string, open *bool, body func()) {
	tk := theme.TokensOf(c)
	ui.Column(c).Gap(8).Children(func() {
		head := ui.Row(c).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(title)
		head.Children(func() {
			chevron := lucide.ChevronRight()
			if *open {
				chevron = lucide.ChevronDown()
			}
			display.Icon(c, chevron, display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
			display.Text(c, title, display.TextProps{Type: display.TextSecondary, FontSize: 13})
		})
		if head.Clicked() {
			*open = !*open
		}
		if *open {
			ui.Column(c).Gap(8).Padding(0, 0, 0, 18).Selectable().Children(body)
		}
	})
}

func (a *app) sessionReady(c *ui.Context) {
	a.welcome(c)
}

// sessionModeLabel is the harness-style read-only agent-preset name to the
// right of 对话 / 轨迹. Composition is fixed when the session starts.
func (a *app) sessionModeLabel(c *ui.Context) {
	p := a.currentPreset()
	label := p.Label
	if label == "" {
		label = "标准模式"
	}
	tk := theme.TokensOf(c)
	ui.Row(c).Gap(4).AlignItems(ui.Center).Padding(0, 2, 0, 0).
		Height(22).Radius(tk.BorderRadiusSM).Background(tk.FillTertiary).
		Label("本任务的 Agent 预设，在任务开始时确定").Children(func() {
		display.Icon(c, lucide.Bot(), display.IconProps{Size: display.IconSmall}).
			TextColor(tk.TextTertiary).Shrink(0)
		display.Text(c, label, display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1}).
			MaxWidth(180)
	})
}

// choosePreset updates only the default for subsequent new sessions.
func (a *app) choosePreset(id string) {
	a.cfg.Mode = id
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) turnDiffView(c *ui.Context) {
	turn, files := a.latestTurnFiles()
	ui.Scroll(c).Grow(1).Basis(0).Children(func() {
		ui.Column(c).Padding(16, 24).Gap(10).Children(func() {
			n := turn
			if n == 0 {
				n = 1
			}
			display.Text(c, fmt.Sprintf("第 %d 轮改动", n), display.TextProps{Strong: true})
			if len(files) == 0 {
				display.Empty(c, display.EmptyProps{Icon: lucide.FilePen(), Title: "本轮没有文件改动"})
				return
			}
			items := make([]display.ListItem, len(files))
			for i, file := range files {
				items[i] = display.ListItem{Key: strconv.Itoa(i), Label: file, Icon: lucide.FileText()}
			}
			display.List(c, display.ListProps{Variant: display.ListOutlined, Items: items})
		})
	})
}

func (a *app) latestTurnFiles() (int, []string) {
	turn := 0
	var current []string
	for _, m := range a.msgs {
		if m.role == "user" {
			turn++
			current = nil
			continue
		}
		if m.role != "tool" || m.tool == nil {
			continue
		}
		if m.tool.name != "write_file" && m.tool.name != "edit_file" {
			continue
		}
		_, path, stat := toolSummary(m.tool)
		line := path
		if stat != "" {
			line = path + "  " + stat
		}
		current = append(current, line)
	}
	if turn == 0 {
		return 0, nil
	}
	return turn, current
}

func (a *app) welcome(c *ui.Context) {
	ui.Column(c).MaxWidth(560).Gap(12).AlignItems(ui.Center).Children(func() {
		avatar := display.AvatarProps{Size: 72}
		if brandIcon != nil {
			avatar.Image = brandIcon
		}
		display.Avatar(c, "Cimi", avatar).Margin(0, 0, 4, 0)
		display.Text(c, "Cimi Harness", display.TextProps{Heading: 1}).TextAlign(ui.Center)
		display.Text(c, "Everyone, AI Native", display.TextProps{Type: display.TextSecondary, FontSize: 15}).TextAlign(ui.Center)
		if strings.TrimSpace(a.cfg.APIKey) == "" {
			feedback.Alert(c, "尚未配置 API Key — 到「设置」填写，或设 DEEPSEEK_API_KEY 环境变量", feedback.AlertProps{Type: feedback.Warning})
		}
	})
}

func (img *sentImage) decode() {
	if img.bmp != nil || img.failed {
		return
	}
	if len(img.data) == 0 {
		img.failed = true
		return
	}
	bmp, err := ui.DecodeBitmap(img.data)
	if err != nil {
		img.failed = true
		return
	}
	img.bmp = bmp
}

func (a *app) sentImageChip(c *ui.Context, img *sentImage) {
	img.decode()
	if img.failed {
		if action.Button(c, "图片加载失败，点击重试", action.ButtonProps{Size: theme.Small}).Clicked() {
			img.failed = false
			img.decode()
		}
		return
	}
	ui.Column(c).Gap(4).AlignItems(ui.End).Children(func() {
		if img.bmp != nil {
			display.Image(c, img.bmp, display.ImageProps{Size: 64, Variant: display.ImageOutlined, NoPreview: true, Alt: "图片"}).Label("图片")
		}
		if chatSmallButton(c, "查看原图").Label(img.name + "，点击查看原图").Clicked() {
			img.open = true
		}
		if img.open {
			display.Text(c, "原图预览", display.TextProps{Strong: true, FontSize: 12})
			if img.bmp != nil {
				display.Image(c, img.bmp, display.ImageProps{Size: 240, Contain: true, Variant: display.ImageFilled, NoPreview: true, Alt: "原图"}).Label("原图")
			}
			if chatSmallButton(c, "关闭原图预览").Clicked() {
				img.open = false
			}
		}
	})
}

func (a *app) message(c *ui.Context, m *uiMsg) {
	switch m.role {
	case "user":
		a.chatUserMessage(c, m, true)
	case "tool":
		if m.tool.name == "ask_user_question" && a.questionReply(c, m) {
			break
		}
		chatToolCard(c, chatToolLine(m.tool), &m.tool.open, func() { a.chatToolBody(c, m) })
	case "todo":
		return
	case "subagent":
		a.chatSubagentCard(c, m)
	default: // assistant
		a.chatAssistantMessage(c, m, nil, false)
	}
}

// hoverActions lays actions out and hides them until the row is hovered, so
// rows do not shift when they appear.
func hoverActions(c *ui.Context, hovered bool, body func()) {
	row := ui.Row(c).Gap(2).AlignItems(ui.Center)
	if !hovered {
		row.Opacity(0)
	}
	row.Children(body)
}

func (a *app) hoverClock(c *ui.Context, at time.Time, hovered bool, prefix string) {
	clock := messageClock(at)
	if clock == "" {
		return
	}
	text := display.Text(c, clock, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Label(prefix + clock)
	if !hovered {
		text.Opacity(0)
	}
}

func messageClock(at time.Time) string {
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

func (a *app) chatUserMessage(c *ui.Context, m *uiMsg, hovered bool) {
	if !hovered {
		a.clearCopied(m.id)
	}
	ui.Column(c).Gap(6).AlignItems(ui.End).FillWidth().Children(func() {
		if len(m.files) > 0 || len(m.images) > 0 {
			ui.Row(c).Gap(8).Wrap().Justify(ui.End).AlignItems(ui.End).Children(func() {
				shown := map[string]bool{}
				for i := range m.images {
					img := &m.images[i]
					shown[img.name] = true
					a.sentImageChip(c.Key(i), img)
				}
				for _, name := range m.files {
					if shown[name] {
						continue
					}
					display.Tag(c.Key(name), name, display.TagProps{Icon: lucide.Paperclip(), Size: theme.Large})
				}
			})
		}
		bubble := layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(10, 14).MaxWidthPercent(80)
		if a.schedHighlightID != 0 && m.id == a.schedHighlightID {
			bubble.Background(theme.TokensOf(c).FillTertiary)
		}
		bubble.Children(func() {
			display.Text(c, m.text, display.TextProps{}).Selectable()
		})
		ui.Row(c).Gap(4).FillWidth().Justify(ui.End).AlignItems(ui.Center).Children(func() {
			a.hoverClock(c, m.at, hovered, "发送时间 ")
			a.copyButton(c, m, hovered)
		})
	})
}

// toolInvocation is the full call: the shell command, the program, or the
// tool name with its arguments. It is not shortened.
func toolInvocation(tool *toolView) string {
	if tool == nil {
		return ""
	}
	var body struct {
		Path    string `json:"path"`
		Command string `json:"command"`
		Pattern string `json:"pattern"`
		Query   string `json:"query"`
		URL     string `json:"url"`
		Code    string `json:"code"`
		Include string `json:"include"`
		Offset  int    `json:"offset_line"`
		Limit   int    `json:"limit"`
	}
	if json.Unmarshal([]byte(tool.args), &body) != nil {
		if strings.TrimSpace(tool.args) == "" {
			return toolTitle(tool.name)
		}
		return toolTitle(tool.name) + "\n" + tool.args
	}
	if cmd := strings.TrimSpace(body.Command); cmd != "" {
		return cmd
	}
	if code := strings.TrimSpace(body.Code); code != "" {
		return code
	}
	parts := []string{}
	if tool.name != "" {
		parts = append(parts, tool.name)
	}
	for _, v := range []string{body.Path, body.Pattern, body.Include, body.Query, body.URL} {
		if strings.TrimSpace(v) != "" {
			parts = append(parts, strings.TrimSpace(v))
		}
	}
	if body.Offset > 0 {
		parts = append(parts, "offset "+strconv.Itoa(body.Offset))
	}
	if body.Limit > 0 {
		parts = append(parts, "limit "+strconv.Itoa(body.Limit))
	}
	if len(parts) == 0 {
		return toolTitle(tool.name)
	}
	return strings.Join(parts, " ")
}

func joinCall(invocation, body string) string {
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

func toolCopyText(tool *toolView, result string) string {
	return joinCall(toolInvocation(tool), result)
}

// callBlock is one filled code block: the call and its result, with the copy
// button in the block's top-right corner.
func (a *app) callBlock(c *ui.Context, m *uiMsg, copyText string, body func()) {
	if m == nil || m.tool == nil {
		body()
		return
	}
	tk := theme.TokensOf(c)
	box := ui.Column(c).FillWidth().Radius(tk.BorderRadius).Clip().Background(tk.FillQuaternary)
	box.Children(func() {
		ui.Scroll(c).MaxHeight(224).FillWidth().Children(body)
		icon := lucide.Copy()
		title := "复制调用"
		if a.copiedTool == m.id {
			icon = lucide.Check()
			title = "已复制"
		}
		ui.Row(c).Absolute().Top(6).Right(6).Children(func() {
			if action.ActionIcon(c, icon, action.ActionIconProps{Size: theme.Small, Title: title}).Clicked() {
				a.writeClipboard(copyText)
				a.copiedTool = m.id
				feedback.ShowToast(c, feedback.ToastProps{ID: "tool-copy", Title: "已复制到剪贴板", Type: feedback.ToastSuccess})
			}
		})
	})
}

func (a *app) chatToolBody(c *ui.Context, m *uiMsg) {
	switch m.tool.name {
	case "read_file":
		if !a.readOutputCard(c, m) {
			a.chatToolResult(c, m)
		}
		return
	case "grep", "glob":
		if !a.searchOutputCard(c, m) {
			a.chatToolResult(c, m)
		}
		return
	case "write_file", "edit_file":
		if !a.diffOutputCard(c, m) {
			a.chatToolResult(c, m)
		}
		return
	case "web_search", "web_fetch":
		if !a.webOutputCard(c, m) {
			a.chatToolResult(c, m)
		}
		return
	case "bash", "pwsh":
		a.bashOutputCard(c, m)
		return
	case "run_code":
		a.commandDetail(c, m, toolInvocation(m.tool), m.tool.result)
		return
	}
	a.chatToolResult(c, m)
}

// chatToolResult shows a raw tool result: failures as a selectable error
// Alert, anything else as plain code.
func (a *app) chatToolResult(c *ui.Context, m *uiMsg) {
	if m.tool.result == "" && toolInvocation(m.tool) == "" {
		return
	}
	a.callBlock(c, m, toolCopyText(m.tool, m.tool.result), func() {
		chatCodeEmbedded(c.Key("result"), toolCopyText(m.tool, m.tool.result), "", true)
	})
}

func (a *app) chatSubagentCard(c *ui.Context, m *uiMsg) {
	tk := theme.TokensOf(c)
	title := strings.TrimSpace(m.desc)
	if title == "" {
		title = "子代理"
	}
	var kids []*uiMsg
	var current string
	for _, row := range a.msgs {
		if row.parent != m.id || row.tool == nil {
			continue
		}
		kids = append(kids, row)
		if row.tool.running {
			current = chatToolLine(row.tool)
		}
	}
	if current == "" && !m.done {
		current = "正在工作"
	}
	ui.Column(c).Gap(6).Children(func() {
		head := ui.Row(c).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("子代理 " + title)
		head.Children(func() {
			chevron := lucide.ChevronRight()
			if m.todoOpen {
				chevron = lucide.ChevronDown()
			}
			display.Icon(c, chevron, display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
			display.Text(c, "子代理  "+title, display.TextProps{Type: display.TextSecondary, FontSize: 13, Rows: 1}).Grow(1)
			if current != "" {
				display.Text(c, current, display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
			} else if m.done {
				display.Text(c, "已完成", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			}
		})
		if head.Clicked() {
			m.todoOpen = !m.todoOpen
		}
		if !m.todoOpen {
			return
		}
		ui.Column(c).Gap(4).Padding(0, 0, 0, 16).Children(func() {
			for _, kid := range kids {
				chatToolCard(c.Key(kid.id), chatToolLine(kid.tool), &kid.tool.open, func() { a.chatToolBody(c, kid) })
			}
			if strings.TrimSpace(m.text) != "" {
				display.Text(c, m.text, display.TextProps{FontSize: 12}).Selectable()
			}
		})
	})
}

func (a *app) latestTodos() []agent.TodoItem {
	for i := len(a.msgs) - 1; i >= 0; i-- {
		if a.msgs[i].role == "todo" && len(a.msgs[i].todos) > 0 {
			return a.msgs[i].todos
		}
	}
	return nil
}

// todoDock stays directly above the composer for the whole turn.
func (a *app) todoDock(c *ui.Context) {
	items := a.latestTodos()
	if len(items) == 0 {
		return
	}
	cmpCentered(c, 0, 8, func() {
		layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(8, 12).Gap(6).Children(func() {
			head := ui.Row(c).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("任务")
			head.Children(func() {
				display.Icon(c, lucide.ListTodo(), display.IconProps{Size: display.IconSmall})
				display.Text(c, "任务", display.TextProps{Strong: true, FontSize: 13})
				ui.Spacer(c)
				display.Text(c, todoProgress(items), display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
			})
			if head.Clicked() {
				a.todoDockOpen = !a.todoDockOpen
			}
			if !a.todoDockOpen {
				return
			}
			for i, it := range items {
				item := it
				state := "待处理"
				if item.Status == "completed" {
					state = "已完成"
				} else if item.Status == "in_progress" {
					state = "进行中"
				}
				display.Text(c.Key(i), state+"  "+item.Content, display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
			}
		})
	})
}

// chatAssistantMessage draws one step's reply. row is nil for a step inside
// a folded or running turn; only the turn's answer row carries the footer.
func (a *app) chatAssistantMessage(c *ui.Context, m *uiMsg, row *chatRow, hovered bool) {
	// Frameless answer: no Block / bubble around the prose — only the
	// streaming markdown on the pane, matching Litext-style chat replies.
	ui.Column(c).Gap(16).Background(ui.Transparent).Children(func() {
		thinking := !m.done && m.text == ""
		if (m.reasoning != "" || thinking) && (row == nil || !row.hideReasoning) {
			a.chatReasoning(c, m, thinking)
		}
		if m.text != "" {
			a.chatAnswerMarkdown(c, m)
		}
		if row != nil && row.final {
			a.chatTurnImages(c, m.text, row.presents)
		}
		if m.stopped {
			chatCaption(c, "用户已取消")
		}
		revealed := m.done || m.stopped
		// Only the turn's last finished body carries the clock and actions.
		// Intermediate paragraphs stay bare, and a turn that is still running
		// does not show them yet.
		showFooter := row != nil && row.final && revealed && !(a.busy && row.last)
		if showFooter {
			a.turnFooter(c, m, row, hovered)
		}
	})
}

// writeClipboard copies text when a real window is running. Headless tests
// have no clipboard loop, and WriteText would wait for it forever.
func (a *app) writeClipboard(text string) {
	if a.win == nil {
		return
	}
	go func() {
		defer func() { _ = recover() }()
		mygo.Clipboard.WriteText(text)
	}()
}

// chatCopyMessage copies a message's text and confirms it with a toast.
func (a *app) chatCopyMessage(c *ui.Context, m *uiMsg) {
	a.writeClipboard(m.text)
	a.copiedMsg = m.id
	feedback.ShowToast(c, feedback.ToastProps{ID: "chat-copy", Title: "已复制到剪贴板", Type: feedback.ToastSuccess})
}

// chatCopyItem is the copy action of a message: its label turns to 复制成功
// once the message is copied.
func (a *app) chatCopyItem(m *uiMsg) action.ActionGroupItem {
	if a.copiedMsg == m.id {
		return action.ActionGroupItem{Key: "copy", Icon: lucide.Check(), Label: "复制成功"}
	}
	return action.ActionGroupItem{Key: "copy", Icon: lucide.Copy(), Label: "复制"}
}

func (a *app) clearCopied(id int) {
	if a.copiedMsg == id {
		a.copiedMsg = 0
	}
}

func (a *app) copyButton(c *ui.Context, m *uiMsg, hovered bool) {
	it := a.chatCopyItem(m)
	btn := action.ActionIcon(c, it.Icon, action.ActionIconProps{Size: theme.Small, Title: it.Label})
	if !hovered {
		btn.Opacity(0)
	}
	if btn.Clicked() {
		a.chatCopyMessage(c, m)
	}
}

// chatOpenLink routes Markdown links: http(s) → browser tab, workspace path → preview.
func (a *app) chatOpenLink(url string) {
	url = strings.TrimSpace(url)
	if url == "" {
		return
	}
	if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
		a.openWebLink(url)
		return
	}
	if strings.HasPrefix(url, "file:") || strings.HasPrefix(url, "javascript:") {
		return
	}
	a.chatOpenPath(url)
}

func fileChangeCounts(file fileChange) string {
	if file.binary {
		return "二进制"
	}
	return fmt.Sprintf("+%d -%d", file.added, file.removed)
}

func turnChangeTotals(changes []fileChange) (added, removed int, anyBinary bool) {
	for _, f := range changes {
		if f.binary {
			anyBinary = true
			continue
		}
		added += f.added
		removed += f.removed
	}
	return added, removed, anyBinary
}

func (a *app) turnChangedFilesCard(c *ui.Context, m *uiMsg, row *chatRow, changes []fileChange) {
	if len(changes) == 0 {
		return
	}
	tk := theme.TokensOf(c)
	added, removed, _ := turnChangeTotals(changes)
	title := fmt.Sprintf("已编辑 %d 个文件", len(changes))
	if len(changes) == 1 {
		title = "已编辑 " + filepath.Base(changes[0].path)
	}
	layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(0).Gap(0).Children(func() {
		head := ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(10, 12).Cursor(ui.CursorPointer).
			Label("在侧边栏查看本轮改动")
		head.Background(tk.FillTertiary)
		head.Children(func() {
			ui.Column(c).Width(36).Height(36).Radius(10).Border(1, tk.BorderSecondary).
				Justify(ui.Center).AlignItems(ui.Center).Shrink(0).Background(tk.BgContainer).Children(func() {
				display.Icon(c, lucide.FilePen(), display.IconProps{Size: display.IconSmall}).TextColor(tk.TextSecondary)
			})
			ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
				display.Text(c, title, display.TextProps{Strong: true, FontSize: 13, Rows: 1})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if changes[0].binary && len(changes) == 1 {
						display.Text(c, "二进制", display.TextProps{Type: display.TextSecondary, FontSize: 11})
					} else {
						display.Text(c, fmt.Sprintf("+%d", added), display.TextProps{FontSize: 11}).TextColor(tk.Success)
						display.Text(c, fmt.Sprintf("-%d", removed), display.TextProps{FontSize: 11}).TextColor(tk.Error)
					}
					display.Text(c, "在侧边栏预览", display.TextProps{Type: display.TextSecondary, FontSize: 11})
				})
			})
		})
		if head.Clicked() {
			if len(changes) == 1 {
				a.chatOpenPath(changes[0].path)
			} else if len(row.edits) > 0 {
				a.openTurnDiff(row.edits)
			}
		}
		if len(changes) == 1 {
			return
		}
		rows := changes
		if len(changes) > 4 && !m.changesOpen {
			rows = changes[:4]
		}
		ui.Column(c).Children(func() {
			for i, file := range rows {
				idx := i
				fc := file
				rowEl := ui.Row(c.Key(fc.path)).Gap(10).AlignItems(ui.Center).Padding(7, 14).
					Cursor(ui.CursorPointer).Label("在侧边栏预览 " + fc.path)
				rowEl.Children(func() {
					display.Text(c, fc.path, display.TextProps{FontSize: 12, Rows: 1}).Grow(1).MinWidth(0)
					display.Text(c, fileChangeCounts(fc), display.TextProps{Type: display.TextSecondary, FontSize: 11}).Shrink(0)
				})
				if rowEl.Clicked() {
					if idx < len(row.edits) {
						a.chatOpenPath(fc.path)
					}
				}
			}
		})
		if len(changes) > 4 {
			fold := "全部 " + strconv.Itoa(len(changes)) + " 个文件"
			if m.changesOpen {
				fold = "收起"
			}
			if action.Button(c, fold, action.ButtonProps{Variant: action.Text, Size: theme.Small}).
				Label(fold).Clicked() {
				m.changesOpen = !m.changesOpen
			}
		}
	})
}

func presentFileMeta(path string) string {
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(path)), ".")
	if mime := imageMime(strings.ToLower(filepath.Ext(path))); mime != "" {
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

func markdownMentionsPath(text, path string) bool {
	if path == "" || text == "" {
		return false
	}
	base := filepath.Base(path)
	slash := filepath.ToSlash(path)
	return strings.Contains(text, "]("+slash+")") || strings.Contains(text, "]("+path+")") ||
		strings.Contains(text, "]("+base+")") || strings.Contains(text, "!["+base)
}

// chatTurnImages shows workspace images saved this turn when the reply did not
// already embed them via Markdown — so users see the picture in-chat.
func (a *app) chatTurnImages(c *ui.Context, text string, presents []*uiMsg) {
	paths := turnPresentPaths(presents)
	ui.Column(c).Gap(8).Children(func() {
		for _, path := range paths {
			if imageMime(strings.ToLower(filepath.Ext(path))) == "" {
				continue
			}
			if markdownMentionsPath(text, path) {
				continue
			}
			a.chatWorkspaceImage(c.Key("turn-img:"+path), path, 320)
		}
	})
}

func (a *app) turnPresentedFilesCard(c *ui.Context, presents []string) {
	if len(presents) == 0 {
		return
	}
	tk := theme.TokensOf(c)
	ui.Column(c).Gap(6).Children(func() {
		for _, path := range presents {
			p := path
			card := ui.Row(c.Key("present:"+p)).Gap(10).AlignItems(ui.Center).Padding(10, 12).
				Radius(tk.BorderRadiusLG).Border(1, tk.BorderSecondary).Background(tk.BgContainer).
				Cursor(ui.CursorPointer).Label("在侧边栏预览 " + p)
			card.Children(func() {
				if imageMime(strings.ToLower(filepath.Ext(p))) != "" {
					ui.Column(c).Width(48).Height(48).Radius(10).Clip().Shrink(0).Children(func() {
						a.chatWorkspaceImage(c, p, 48)
					})
				} else {
					ui.Column(c).Width(36).Height(36).Radius(10).Border(1, tk.BorderSecondary).
						Justify(ui.Center).AlignItems(ui.Center).Shrink(0).Background(tk.FillTertiary).Children(func() {
						display.Icon(c, lucide.File(), display.IconProps{Size: display.IconSmall}).TextColor(tk.TextSecondary)
					})
				}
				ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
					display.Text(c, filepath.Base(p), display.TextProps{Strong: true, FontSize: 13, Rows: 1})
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						display.Text(c, presentFileMeta(p), display.TextProps{Type: display.TextSecondary, FontSize: 11})
						display.Text(c, "在侧边栏预览", display.TextProps{Type: display.TextSecondary, FontSize: 11})
					})
				})
			})
			if card.Clicked() {
				a.chatOpenPath(p)
			}
		}
	})
}

func (a *app) answerFiles(text string, have []fileChange) []fileChange {
	root := a.cfg.WorkDir
	if a.ses != nil && a.ses.Meta.Workspace != "" {
		root = a.ses.Meta.Workspace
	}
	if root == "" {
		return have
	}
	text = strings.NewReplacer("－", "-", "—", "-", "–", "-", "‑", "-").Replace(text)
	seen := map[string]bool{}
	for _, f := range have {
		seen[strings.ToLower(f.path)] = true
	}
	for _, name := range fileNamePattern.FindAllString(text, 24) {
		if rel, ok := a.locateDeliverable(root, "", name); ok && !seen[strings.ToLower(rel)] {
			seen[strings.ToLower(rel)] = true
			have = append(have, fileChange{path: rel})
		}
	}
	return have
}

func (a *app) madeFiles(root string, paths []string, have []fileChange) []fileChange {
	if root == "" {
		return have
	}
	seen := map[string]bool{}
	for _, f := range have {
		seen[strings.ToLower(f.path)] = true
	}
	for _, name := range paths {
		if rel, ok := a.locateDeliverable(root, "", name); ok && !seen[strings.ToLower(rel)] {
			seen[strings.ToLower(rel)] = true
			have = append(have, fileChange{path: rel})
		}
	}
	return have
}

// locateDeliverable resolves a path or basename written this turn to a
// workspace file the user should see.
func (a *app) locateDeliverable(root, workdir, name string) (string, bool) {
	name = strings.Trim(strings.TrimSpace(name), "`*_()[]（）\"'")
	if name == "" || strings.HasPrefix(name, "$") {
		return "", false
	}
	var cands []string
	if filepath.IsAbs(name) {
		cands = append(cands, name)
	} else {
		cands = append(cands, filepath.Join(root, filepath.FromSlash(name)))
		if workdir != "" {
			base := workdir
			if !filepath.IsAbs(base) {
				base = filepath.Join(root, base)
			}
			cands = append(cands, filepath.Join(base, filepath.FromSlash(name)))
		}
		if filepath.Base(name) == name {
			matches, _ := filepath.Glob(filepath.Join(root, "*", name))
			cands = append(cands, matches...)
		}
	}
	for _, full := range cands {
		st, err := os.Stat(full)
		if err != nil || st.IsDir() {
			continue
		}
		rel := full
		if r, err := filepath.Rel(root, full); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			rel = filepath.ToSlash(r)
		}
		if !userDeliverable(rel) {
			continue
		}
		return rel, true
	}
	return "", false
}

func shellMadePaths(tool *toolView) []string {
	if tool == nil {
		return nil
	}
	var body struct {
		Command string `json:"command"`
		Code    string `json:"code"`
	}
	if json.Unmarshal([]byte(tool.args), &body) != nil {
		return nil
	}
	text := body.Command + "\n" + body.Code
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var out []string
	for _, re := range []*regexp.Regexp{reShellWriteQuoted, reShellWritePos, reWriteFileCall} {
		for _, m := range re.FindAllStringSubmatch(text, 8) {
			if len(m) > 1 && strings.TrimSpace(m[1]) != "" {
				out = append(out, m[1])
			}
		}
	}
	for _, m := range reRedirectFile.FindAllStringSubmatch(text, 8) {
		if len(m) < 2 {
			continue
		}
		p := strings.TrimSpace(m[1])
		if p == "" || strings.EqualFold(p, "nul") || strings.EqualFold(p, "$null") {
			continue
		}
		out = append(out, p)
	}
	return out
}

var (
	reShellWriteQuoted = regexp.MustCompile(`(?i)(?:set-content|out-file|add-content|new-item|tee-object)\b[^;\n]{0,240}?(?:-literalpath|-filepath|-path)\s+['"]([^'"]+)['"]`)
	reShellWritePos    = regexp.MustCompile(`(?i)\b(?:set-content|out-file|add-content)\s+['"]([^'"]+\.[A-Za-z0-9]{1,8})['"]`)
	reRedirectFile     = regexp.MustCompile(`(?:^|[^\d>&])>>?\s*['"]?([^'"\s|;]+)`)
	reWriteFileCall    = regexp.MustCompile(`write_file\(\s*['"]([^'"]+)['"]`)
)

var fileNamePattern = regexp.MustCompile(`[\p{L}\p{N}_./\\-]{1,180}\.[A-Za-z0-9]{1,8}`)

func (a *app) turnFooter(c *ui.Context, m *uiMsg, row *chatRow, hovered bool) {
	root := ""
	if a.ses != nil && a.ses.Meta.Workspace != "" {
		root = a.ses.Meta.Workspace
	} else if a.cfg != nil {
		root = a.cfg.WorkDir
	}
	changes := a.madeFiles(root, row.made, turnEdits(row.edits))
	changes = a.answerFiles(m.text, changes)
	presents := turnPresentPaths(row.presents)
	ui.Column(c).Gap(8).Children(func() {
		a.turnChangedFilesCard(c, m, row, changes)
		a.turnPresentedFilesCard(c, presents)
		if !hovered {
			a.clearCopied(m.id)
		}
		likeLabel := "好的回答"
		if m.feedback == "positive" {
			likeLabel = "取消标记"
		}
		dislikeLabel := "有问题的回答"
		if m.feedback == "negative" {
			dislikeLabel = "取消标记"
		}
		items := []action.ActionGroupItem{
			a.chatCopyItem(m),
			{Key: "like", Icon: lucide.ThumbsUp(), Label: likeLabel},
			{Key: "dislike", Icon: lucide.ThumbsDown(), Label: dislikeLabel},
		}
		if row.last && !a.busy && strings.TrimSpace(m.text) != "" {
			items = append(items, action.ActionGroupItem{Key: "branch", Icon: lucide.GitBranch(), Label: "在新对话中分支"})
		}
		meta := ui.Row(c).Gap(8).AlignItems(ui.Center)
		if !hovered {
			meta.Opacity(0)
		}
		meta.Children(func() {
			if clock := messageClock(m.at); clock != "" {
				display.Text(c, clock, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Label("回复时间 " + clock)
			}
			switch action.ActionIconGroup(c, action.ActionIconGroupProps{Size: theme.Small, Items: items,
				Menu: []overlay.MenuItem{{Key: "feedback", Label: "提交反馈", Icon: lucide.MessageSquare()}}}) {
			case "copy":
				a.chatCopyMessage(c, m)
			case "like":
				a.rateMessage(m, "positive")
			case "dislike":
				a.rateMessage(m, "negative")
			case "branch":
				a.forkSession()
			case "feedback":
				a.chatOpenFeedback(m, m.feedback)
			}
		})
	})
}

type fileChange struct {
	path           string
	added, removed int
	binary         bool
}

func (a *app) rateMessage(m *uiMsg, rating string) {
	if m.feedback == rating {
		m.feedback = ""
		a.recordFeedback(m, "", "", "")
		return
	}
	a.chatOpenFeedback(m, rating)
}

// chatOpenFeedback opens the feedback dialog for m, submitting rating with it.
func (a *app) chatOpenFeedback(m *uiMsg, rating string) {
	a.feedbackOpen = true
	a.feedbackMsgID = m.id
	a.feedbackRating = rating
	a.feedbackCategory = ""
	a.feedbackNote = ""
	a.feedbackToast = ""
}

func (a *app) openSessionFeedback(note string) {
	a.feedbackOpen = true
	a.feedbackMsgID = 0
	a.feedbackRating = ""
	a.feedbackCategory = ""
	a.feedbackNote = note
	a.feedbackToast = ""
}

var chatFeedbackCategories = [][]string{
	{"任务结果", "指令理解与遵循", "产品功能与交互", "稳定性和速度"},
	{"资源使用与费用", "安全隐私与权限", "其他"},
}

func (a *app) feedbackDialog(c *ui.Context) {
	if feedback.Modal(c, &a.feedbackOpen, feedback.ModalProps{Title: "提交反馈", OkText: "提交", CancelText: "关闭", Width: 560}, func() {
		ui.Column(c).Gap(10).Children(func() {
			chatCaption(c, "反馈分类")
			for i, group := range chatFeedbackCategories {
				items := make([]choice.ToggleItem, len(group))
				var picked []string
				for j, name := range group {
					items[j] = choice.ToggleItem{Value: name, Label: name}
					if a.feedbackCategory == name {
						picked = []string{name}
					}
				}
				before := len(picked) > 0
				choice.ToggleGroup(c.Key(i), &picked, choice.ToggleGroupProps{Items: items, Variant: choice.ToggleOutlined})
				switch {
				case len(picked) > 0:
					a.feedbackCategory = picked[0]
				case before:
					a.feedbackCategory = ""
				}
			}
			chatCaption(c, "反馈详情")
			field.TextArea(c, &a.feedbackNote, field.TextAreaProps{Placeholder: "填写详情以帮助我们改进体验，提交内容会包括当前对话的日志", MinRows: 5, MaxRows: 5}).Label("反馈详情")
			if a.feedbackToast == "描述太长，请缩短后再提交" {
				feedback.Alert(c, a.feedbackToast, feedback.AlertProps{Type: feedback.Error})
			}
		})
	}) {
		a.submitFeedback()
	}
}

func (a *app) submitFeedback() {
	if len(a.feedbackNote) > 1024 {
		a.feedbackToast = "描述太长，请缩短后再提交"
		return
	}
	var target *uiMsg
	if a.feedbackMsgID != 0 {
		for _, m := range a.msgs {
			if m.id == a.feedbackMsgID {
				target = m
				break
			}
		}
	}
	if target != nil {
		target.feedback = a.feedbackRating
	}
	a.recordFeedback(target, a.feedbackRating, a.feedbackCategory, strings.TrimSpace(a.feedbackNote))
	a.feedbackOpen = false
	a.feedbackToast = "感谢你的反馈"
}

func (a *app) recordFeedback(m *uiMsg, rating, category, note string) {
	ordinal := 0
	if m != nil {
		n := 0
		for _, msg := range a.msgs {
			if msg.role == "assistant" && msg.done {
				n++
				if msg.id == m.id {
					ordinal = n
					break
				}
			}
		}
	}
	if a.ses != nil {
		a.ses.AppendEvent("feedback", map[string]any{
			"assistant": ordinal, "rating": rating, "category": category, "note": note,
		})
	}
}

func (a *app) feedbackNotice(c *ui.Context) {
	if a.feedbackToast == "" || a.feedbackToast == "描述太长，请缩短后再提交" {
		return
	}
	ui.Box(c).Padding(0, 24).Children(func() {
		chatCentered(c, func() {
			feedback.Alert(c, a.feedbackToast, feedback.AlertProps{Type: feedback.Success})
		})
	})
}

func (a *app) composerBlocked() bool {
	return a.pending != nil || a.planReview || a.asking != nil
}

func (a *app) composerTakeover(c *ui.Context) {
	switch {
	case a.pending != nil:
		a.approvalCard(c)
	case a.planReview:
		a.planReviewCard(c)
	case a.asking != nil:
		a.questionCard(c)
	}
}

func (a *app) approvalCard(c *ui.Context) {
	p := a.pending
	card := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(12).Gap(10).AutoFocus()
	if card.Shortcut(0, ui.KeyEnter) {
		p.ch <- agent.AllowOnce
	}
	if card.Shortcut(0, ui.KeyEscape) {
		p.ch <- agent.Deny
	}
	card.Children(func() {
		feedback.Alert(c, "等待审批", feedback.AlertProps{Type: feedback.Warning, Description: "工具 " + p.tool + " 请求越权执行"})
		chatCaption(c, "审批详情")
		ui.Scroll(c).MaxHeight(120).Children(func() {
			chatCode(c, p.args, "", true)
		})
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if action.Button(c, "拒绝", action.ButtonProps{Size: theme.Small}).Clicked() {
				p.ch <- agent.Deny
			}
			if action.Button(c, "允许一次", action.ButtonProps{Variant: action.Primary, Size: theme.Small}).Clicked() {
				p.ch <- agent.AllowOnce
			}
		})
	})
}

// modeChanged persists a mode switch made from the header Select.
func (a *app) modeChanged() {
	if a.ses == nil {
		return
	}
	a.cfg.Mode = a.ses.Meta.Mode
	_ = saveConfig(a.cfg, a.cfgPath)
	a.dropAgent()
	a.refreshSessions()
}

func (a *app) planReviewCard(c *ui.Context) {
	title, description := planReviewSummary(a.planText)
	card := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(12, 16).Gap(8)
	open := ui.Local(card, "plan", func() map[string]bool { return map[string]bool{} })
	card.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			display.Icon(c, lucide.ListTodo(), display.IconProps{})
			display.Text(c, "计划待审", display.TextProps{Strong: true})
		})
		if title != "" {
			display.Text(c, title, display.TextProps{Strong: true})
		}
		if description != "" {
			display.Text(c, description, display.TextProps{Type: display.TextSecondary, FontSize: 13})
		}
		if strings.TrimSpace(a.planText) != "" {
			display.Accordion(c, *open, display.AccordionProps{Items: []display.AccordionItem{{Key: "plan", Title: "完整计划"}}}, func(string) {
				ui.Scroll(c).MaxHeight(260).Children(func() {
					lmd.Markdown(c, a.planText, lmd.MarkdownProps{Variant: lmd.Chat})
				})
			})
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if action.Button(c, "要求修改", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.finishPlan(false, "rejected")
			}
			if action.Button(c, "同意执行", action.ButtonProps{Variant: action.Primary, Size: theme.Small}).Clicked() {
				a.finishPlan(true, "")
			}
		})
	})
}

func (a *app) finishPlan(approved bool, feedback string) {
	if approved {
		a.planOn = false
	}
	a.planReview = false
	if a.ag != nil {
		a.ag.PlanMode = a.planOn
	}
	if a.planWait != nil {
		a.planWait <- planDecision{approved: approved, feedback: feedback}
		a.planWait = nil
	}
	if !approved {
		a.focusComposer = 2
	}
	a.planFeedback = ""
}
