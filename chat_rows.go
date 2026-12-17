package main

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	cimui "mygo-harness/internal/ui"
)

// chatRow is one timeline list row: a message, or the folded steps of a
// finished turn.
type chatRow struct {
	key any
	msg *uiMsg
	// steps are the reasoning, tool and todo messages that led to a finished
	// turn's answer; stepsID is the first step's id.
	steps   []*uiMsg
	stepsID int
	// final marks the turn's answer, which carries the footer; last marks
	// the answer of the newest turn. live marks a process row still running.
	// hideReasoning keeps the answer's thinking inside the elapsed fold.
	final, last, live, hideReasoning bool
	// edits are the turn's completed write_file / edit_file / web_fetch(path) calls.
	edits []*uiMsg
	// presents are files explicitly saved this turn (successful web_fetch with path).
	presents []*uiMsg
	// made are files a shell or run_code wrote during the turn.
	made []string
}

// chatRowKey keeps list-item reveal state inside one session. Message ids
// restart at 1 in every session, so a bare id would replay another session's stream.
func (a *app) chatRowKey(id int) string {
	sid := ""
	if a.ses != nil {
		sid = a.ses.Meta.ID
	}
	return sid + ":" + strconv.Itoa(id)
}

// chatRows splits the timeline into turns at user messages. While a turn is
// running, progress sentences stay between one-line tool groups. After it
// finishes normally, only the last reply stays outside; earlier sentences,
// tool calls, and that reply's thinking fold under 用时. A stopped turn stays
// open. Empty assistant messages are dropped.
// It runs once per frame and is linear in the message count.
func (a *app) chatRows() []chatRow {
	msgs := a.msgs
	rows := make([]chatRow, 0, len(msgs))
	for i := 0; i < len(msgs); {
		if msgs[i].role == "user" {
			rows = append(rows, chatRow{key: a.chatRowKey(msgs[i].id), msg: msgs[i]})
			i++
			continue
		}
		j := i
		for j < len(msgs) && msgs[j].role != "user" {
			j++
		}
		lastTurn := j == len(msgs)
		rows = a.turnRows(rows, msgs[i:j], lastTurn)
		i = j
	}
	return rows
}

func emptyAssistant(m *uiMsg) bool {
	return m.role == "assistant" && m.done && !m.stopped && strings.TrimSpace(m.text) == "" && m.reasoning == ""
}

func turnToolWrites(m *uiMsg) bool {
	if m == nil || m.tool == nil || m.tool.running || m.tool.failed {
		return false
	}
	switch m.tool.name {
	case "write_file", "edit_file":
		return true
	case "web_fetch":
		_, path, _ := toolSummary(m.tool)
		return strings.TrimSpace(path) != "" && !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://")
	}
	return false
}

func turnToolPresent(m *uiMsg) bool {
	if m == nil || m.tool == nil || m.tool.running || m.tool.failed || m.tool.name != "web_fetch" {
		return false
	}
	_, path, _ := toolSummary(m.tool)
	return strings.TrimSpace(path) != "" && !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://")
}

func processStep(m *uiMsg) bool {
	if m == nil || emptyAssistant(m) || m.role == "todo" {
		return false
	}
	if m.role == "subagent" {
		return true
	}
	if m.role == "tool" && m.parent != 0 {
		return false
	}
	if m.role == "assistant" && strings.TrimSpace(m.text) == "" && !m.stopped {
		return true
	}
	return m.role == "tool" || m.role == "todo"
}

func (a *app) turnRows(rows []chatRow, body []*uiMsg, lastTurn bool) []chatRow {
	var edits, presents []*uiMsg
	var made []string
	for _, m := range body {
		if m.role == "tool" && turnToolWrites(m) {
			edits = append(edits, m)
		}
		if m.role == "tool" && turnToolPresent(m) {
			presents = append(presents, m)
		}
		if m.role == "tool" && m.tool != nil && !m.tool.failed {
			made = append(made, shellMadePaths(m.tool)...)
		}
	}
	var pending []*uiMsg
	flush := func(answer *uiMsg, live bool) {
		if len(pending) > 0 {
			rows = append(rows, chatRow{
				key: a.chatRowKey(pending[0].id) + ":steps", steps: append([]*uiMsg(nil), pending...),
				stepsID: pending[0].id, live: live,
			})
			pending = nil
		}
		if answer != nil {
			rows = append(rows, chatRow{key: a.chatRowKey(answer.id), msg: answer})
		}
	}
	running := lastTurn && a.busy
	// Fold only after the turn stops. A progress sentence is also assistant
	// text, and folding it while tools are still coming produces a new fold
	// on every batch.
	if !running {
		if folded, ok := completedTurnRows(body, lastTurn, edits, presents, made); ok {
			return append(rows, folded...)
		}
	}
	var lastAnswer *uiMsg
	for _, m := range body {
		if m.role == "assistant" && (strings.TrimSpace(m.text) != "" || m.stopped) {
			flush(m, running)
			lastAnswer = m
			continue
		}
		if processStep(m) {
			pending = append(pending, m)
		}
	}
	flush(nil, running)
	if lastAnswer != nil {
		for i := range rows {
			if rows[i].msg == lastAnswer {
				rows[i].final = true
				rows[i].last = lastTurn
				rows[i].edits = edits
				rows[i].presents = presents
				rows[i].made = made
			}
		}
	}
	return rows
}

// completedTurnRows folds everything before the last reply into one process
// row. Call it only after the turn has finished. It declines when that reply
// is not the tail, the turn was stopped, or there is no reply yet.
func completedTurnRows(body []*uiMsg, lastTurn bool, edits, presents []*uiMsg, made []string) ([]chatRow, bool) {
	answer := tailReply(body)
	if answer == nil {
		return nil, false
	}
	var steps []*uiMsg
	for _, m := range body {
		if m == nil || m == answer {
			continue
		}
		if m.role == "assistant" && strings.TrimSpace(m.text) == "" && m.reasoning == "" {
			continue
		}
		if m.role == "assistant" || m.role == "tool" || m.role == "subagent" {
			steps = append(steps, m)
		}
	}
	var rows []chatRow
	if len(steps) > 0 || strings.TrimSpace(answer.reasoning) != "" {
		if strings.TrimSpace(answer.reasoning) != "" {
			steps = append(steps, &uiMsg{
				id: answer.id + 1_000_000, role: "assistant", reasoning: answer.reasoning, done: true, at: answer.at,
			})
		}
		rows = append(rows, chatRow{
			key: "steps:" + strconv.Itoa(steps[0].id), steps: steps, stepsID: steps[0].id,
		})
	}
	rows = append(rows, chatRow{
		key: "answer:" + strconv.Itoa(answer.id), msg: answer, final: true, last: lastTurn,
		hideReasoning: strings.TrimSpace(answer.reasoning) != "",
		edits:         edits, presents: presents, made: made,
	})
	return rows, true
}

// tailReply is the last assistant text in the turn. Tools and subagent rows
// that land after that text, including a verification pass, stay in the
// process fold. Empty placeholders do not count. A stopped reply keeps the
// turn open.
func tailReply(body []*uiMsg) *uiMsg {
	var answer *uiMsg
	for i := len(body) - 1; i >= 0; i-- {
		m := body[i]
		if m == nil {
			continue
		}
		if m.role == "tool" || m.role == "subagent" || m.role == "todo" {
			continue
		}
		if m.role == "assistant" && m.stopped {
			return nil
		}
		if m.role == "assistant" && strings.TrimSpace(m.text) == "" && m.reasoning == "" {
			continue
		}
		if m.role == "assistant" && strings.TrimSpace(m.text) != "" {
			answer = m
			break
		}
		return nil
	}
	return answer
}

// stepsLabel is the locked summary after answer text arrives.
func stepsLabel(steps []*uiMsg) string {
	tools, cmds, files := 0, 0, 0
	seen := map[string]bool{}
	for _, m := range steps {
		if m.tool == nil {
			continue
		}
		tools++
		if m.tool.name == "bash" || m.tool.name == "pwsh" {
			cmds++
		}
		if m.tool.name == "write_file" || m.tool.name == "edit_file" {
			_, path, _ := toolSummary(m.tool)
			path = strings.TrimSpace(path)
			if path != "" && !seen[path] {
				seen[path] = true
				files++
			}
		}
	}
	var parts []string
	if tools > 0 {
		parts = append(parts, fmt.Sprintf("%d 次工具调用", tools))
	}
	if cmds > 0 {
		parts = append(parts, fmt.Sprintf("%d 次命令", cmds))
	}
	if files > 0 {
		parts = append(parts, fmt.Sprintf("%d 个文件修改", files))
	}
	if len(parts) == 0 {
		return "已处理"
	}
	return strings.Join(parts, " · ")
}

// stepsElapsed is the collapsed header once a turn's answer has started:
// the span from the first recorded step to the last.
func stepsElapsed(steps []*uiMsg) string {
	var start, end time.Time
	for _, m := range steps {
		if m == nil || m.at.IsZero() {
			continue
		}
		if start.IsZero() || m.at.Before(start) {
			start = m.at
		}
		if end.IsZero() || m.at.After(end) {
			end = m.at
		}
	}
	if start.IsZero() {
		return ""
	}
	d := end.Sub(start)
	if d < time.Second {
		d = time.Second
	}
	return "用时 " + formatElapsed(d)
}

func formatElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	h := int(d / time.Hour)
	m := int(d/time.Minute) % 60
	s := int(d/time.Second) % 60
	switch {
	case h > 0:
		return fmt.Sprintf("%d小时%d分", h, m)
	case m > 0:
		return fmt.Sprintf("%d分%d秒", m, s)
	default:
		return fmt.Sprintf("%d秒", s)
	}
}

func liveActivity(steps []*uiMsg) string {
	if len(steps) == 0 {
		return "思考中"
	}
	m := steps[len(steps)-1]
	if m.role == "assistant" {
		line := strings.TrimSpace(m.reasoning)
		if i := strings.IndexAny(line, "\r\n"); i >= 0 {
			line = line[:i]
		}
		if line == "" {
			line = "…"
		}
		return "思考中  " + cimui.Ellipsis(line, 72)
	}
	if m.tool != nil && (m.tool.name == "bash" || m.tool.name == "pwsh") {
		cmd := ""
		var args struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal([]byte(m.tool.args), &args)
		cmd = strings.TrimSpace(args.Command)
		if cmd == "" {
			cmd = "…"
		}
		return "运行命令  " + cimui.Ellipsis(cmd, 72)
	}
	if m.tool != nil {
		title, summary, _ := toolSummary(m.tool)
		if summary != "" {
			return title + "  " + cimui.Ellipsis(summary, 72)
		}
		return title
	}
	return "思考中"
}

// chatRowView draws one row. Message actions stay laid out but transparent
// until the pointer is over the row.
func (a *app) chatRowView(c *ui.Context, row *chatRow) {
	box := ui.Column(c).FillWidth()
	hovered := box.Hovered()
	box.Children(func() {
		switch {
		case row.steps != nil:
			a.chatSteps(c, row)
		case row.msg.role == "user":
			a.chatUserMessage(c, row.msg, hovered)
		case row.msg.role == "assistant":
			a.chatAssistantMessage(c, row.msg, row, hovered)
		default:
			a.message(c, row.msg)
		}
	})
}

// chatSteps is the folded process of a finished turn. Expanded, each step
// keeps its own collapsible card, so detail opens level by level.
func (a *app) chatSteps(c *ui.Context, row *chatRow) {
	tk := theme.TokensOf(c)
	if a.stepsOpen == nil {
		a.stepsOpen = map[int]bool{}
	}
	if !row.live {
		if a.stepsLocked == nil {
			a.stepsLocked = map[int]bool{}
		}
		if !a.stepsLocked[row.stepsID] {
			a.stepsLocked[row.stepsID] = true
			a.stepsOpen[row.stepsID] = false
			// Leave each call collapsed. An open body from the live turn
			// otherwise paints over the headers and the click never lands.
			for _, m := range row.steps {
				if m.tool != nil {
					m.tool.open = false
				}
				m.todoOpen = false
			}
		}
	}
	open := a.stepsOpen[row.stepsID]
	label := stepsLabel(row.steps)
	if !row.live {
		if elapsed := stepsElapsed(row.steps); elapsed != "" {
			label = elapsed
		}
	}
	if row.live {
		label = liveActivity(row.steps)
	}
	ui.Column(c).Gap(14).Children(func() {
		head := ui.Row(c).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label)
		head.Children(func() {
			display.Icon(c, lucide.ListChecks(), display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
			display.Text(c, label, display.TextProps{Type: display.TextSecondary, FontSize: 13, Rows: 1})
			chevron := lucide.ChevronRight()
			if open {
				chevron = lucide.ChevronDown()
			}
			display.Icon(c, chevron, display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
		})
		if head.Clicked() {
			a.stepsOpen[row.stepsID] = !open
		}
		if !open {
			return
		}
		sc := a.stepsScroller(row.stepsID)
		if row.live && sc.MaxY > 0 && sc.Y >= sc.MaxY-1 {
			sc.Y = math.MaxFloat32
		}
		ui.Scroll(c).MaxHeight(360).TrackScroll(sc).Children(func() {
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				for _, m := range row.steps {
					a.message(c.Key(m.id), m)
				}
			})
		})
	})
}

func (a *app) stepsScroller(id int) *ui.ScrollState {
	if a.stepsScroll == nil {
		a.stepsScroll = map[int]*ui.ScrollState{}
	}
	s := a.stepsScroll[id]
	if s == nil {
		s = &ui.ScrollState{}
		a.stepsScroll[id] = s
	}
	return s
}

// chatReasoning is one thinking row at the same level as a tool call.
// The row shows 思考 and the first line. Opening it shows the full text.
func (a *app) chatReasoning(c *ui.Context, m *uiMsg, thinking bool) {
	tk := theme.TokensOf(c)
	title := "思考"
	if thinking && strings.TrimSpace(m.reasoning) == "" {
		title = "思考中"
	}
	line := firstReasoningLine(m.reasoning)
	label := title
	if line != "" && !m.reasoningOpen {
		label += "  " + cimui.Ellipsis(line, 72)
	}
	ui.Column(c).Gap(8).Children(func() {
		head := ui.Row(c).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(title)
		head.Children(func() {
			chevron := lucide.ChevronRight()
			if m.reasoningOpen {
				chevron = lucide.ChevronDown()
			}
			display.Icon(c, chevron, display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
			display.Text(c, label, display.TextProps{Type: display.TextSecondary, FontSize: 13, Rows: 1, Shiny: thinking})
		})
		if head.Clicked() {
			m.reasoningOpen = !m.reasoningOpen
		}
		if !m.reasoningOpen {
			return
		}
		body := m.reasoning
		if body == "" {
			body = "模型尚未输出思考内容"
		}
		ui.Column(c).Padding(0, 0, 0, 18).Children(func() {
			display.Text(c, body, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Selectable()
		})
	})
}

func firstReasoningLine(text string) string {
	line := strings.TrimSpace(text)
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	return line
}

// userDeliverable reports whether a written path belongs in the turn's file
// list. Command scripts, screenshots, and JSON dumps the agent writes for
// itself stay out; the files the user asked to add or change stay in.
func userDeliverable(path string) bool {
	clean := strings.ToLower(filepath.ToSlash(strings.TrimSpace(path)))
	slashed := "/" + clean
	if strings.Contains(slashed, "/temp/") || strings.Contains(slashed, "/tmp/") || strings.Contains(clean, "appdata/local/temp") {
		return false
	}
	base := filepath.Base(clean)
	switch filepath.Ext(base) {
	case ".ps1", ".psm1", ".psd1", ".bat", ".cmd", ".jpg", ".jpeg", ".json":
		return false
	}
	name := strings.TrimSuffix(base, filepath.Ext(base))
	if name == "tmp" || name == "temp" || strings.HasPrefix(name, "tmp_") || strings.HasPrefix(name, "tmp-") || strings.HasPrefix(name, "temp_") || strings.HasPrefix(name, "temp-") || strings.Contains(name, "scratch") {
		return false
	}
	return true
}

// turnEdits converts a turn's write calls into per-file totals.
func turnEdits(edits []*uiMsg) []fileChange {
	order := []string{}
	by := map[string]*fileChange{}
	for _, m := range edits {
		_, path, stat := toolSummary(m.tool)
		path = strings.TrimSpace(path)
		if path == "" || !userDeliverable(path) {
			continue
		}
		key := strings.ToLower(filepath.Clean(path))
		fc := by[key]
		if fc == nil {
			fc = &fileChange{path: path}
			by[key] = fc
			order = append(order, key)
		}
		if m.tool != nil && m.tool.name == "web_fetch" {
			fc.binary = true
			continue
		}
		if cimui.ImageMime(strings.ToLower(filepath.Ext(path))) != "" {
			fc.binary = true
			continue
		}
		var added, removed int
		_, _ = fmt.Sscanf(stat, "+%d -%d", &added, &removed)
		fc.added += added
		fc.removed += removed
	}
	out := make([]fileChange, 0, len(order))
	for _, key := range order {
		out = append(out, *by[key])
	}
	return out
}

func turnPresentPaths(presents []*uiMsg) []string {
	out := make([]string, 0, len(presents))
	seen := map[string]bool{}
	for _, m := range presents {
		_, path, _ := toolSummary(m.tool)
		path = strings.TrimSpace(path)
		if path == "" || !userDeliverable(path) || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}

// openTurnDiff shows the diffs of edits in a right sidebar tab.
func (a *app) openTurnDiff(edits []*uiMsg) {
	if len(edits) == 0 {
		return
	}
	title := fmt.Sprintf("改动 · %d 个文件", len(edits))
	if len(edits) == 1 {
		_, path, _ := toolSummary(edits[0].tool)
		title = "改动 · " + filepath.Base(path)
	}
	a.rightOpen = true
	a.rightActive = 0
	a.placeTab(sideTab{kind: "diff", title: title, diffs: append([]*uiMsg(nil), edits...)})
}

// rightDiff renders a diff tab: one card per edited file.
func (a *app) rightDiff(c *ui.Context, tab *sideTab) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).Padding(8, 12, 12, 12).Gap(16).Children(func() {
			for _, m := range tab.diffs {
				_, path, _ := toolSummary(m.tool)
				ui.Column(c.Key(m.id)).Gap(6).Children(func() {
					display.Text(c, path, display.TextProps{Strong: true, FontSize: 12, Rows: 1})
					if !a.diffOutputCard(c, m) {
						a.chatToolResult(c, m)
					}
				})
			}
		})
	})
}
