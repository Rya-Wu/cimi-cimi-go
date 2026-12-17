package main

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	cimui "mygo-harness/internal/ui"
)

const (
	chatDiffMaxLines  = 9
	maxDiffEditLength = 256
	diffContextLines  = 3
)

type diffOp struct {
	kind byte
	text string
}

type diffRow struct {
	kind string
	text string
}

func contentLines(text string) []string {
	if text == "" {
		return nil
	}
	if strings.HasSuffix(text, "\n") {
		text = text[:len(text)-1]
	}
	return strings.Split(text, "\n")
}

func parseDiffArgs(tool *toolView) (path string, old *string, neu string, ok bool) {
	if tool == nil || (tool.name != "write_file" && tool.name != "edit_file") {
		return "", nil, "", false
	}
	var body struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		Old     string `json:"old_string"`
		New     string `json:"new_string"`
	}
	if json.Unmarshal([]byte(tool.args), &body) != nil || strings.TrimSpace(body.Path) == "" {
		return "", nil, "", false
	}
	path = body.Path
	switch tool.name {
	case "write_file":
		return path, nil, body.Content, true
	case "edit_file":
		if body.Old != "" {
			old = &body.Old
		}
		return path, old, body.New, true
	default:
		return "", nil, "", false
	}
}

func myersOps(a, b []string) []diffOp {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil
	}
	max := n + m
	offset := max
	v := make([]int, 2*max+1)
	trace := make([][]int, 0, 8)
	found := false
	for d := 0; d <= max; d++ {
		if d > maxDiffEditLength {
			return nil
		}
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[k-1+offset] < v[k+1+offset] {
				x = v[k+1+offset]
			} else {
				x = v[k-1+offset] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[k+offset] = x
			if x >= n && y >= m {
				found = true
				break
			}
		}
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)
		if found {
			return backtrackOps(a, b, trace, offset)
		}
	}
	return nil
}

func backtrackOps(a, b []string, trace [][]int, offset int) []diffOp {
	x, y := len(a), len(b)
	var rev []diffOp
	for d := len(trace) - 1; d >= 0; d-- {
		v := trace[d]
		k := x - y
		var prevK int
		if k == -d || k != d && v[k-1+offset] < v[k+1+offset] {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := 0
		if d > 0 {
			prevX = v[prevK+offset]
		}
		prevY := prevX - prevK
		if d == 0 {
			prevX, prevY = 0, 0
		}
		for x > prevX && y > prevY {
			rev = append(rev, diffOp{'=', a[x-1]})
			x--
			y--
		}
		if d == 0 {
			break
		}
		if x == prevX {
			rev = append(rev, diffOp{'+', b[y-1]})
			y--
		} else {
			rev = append(rev, diffOp{'-', a[x-1]})
			x--
		}
		x, y = prevX, prevY
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func fallbackOps(a, b []string) []diffOp {
	ops := make([]diffOp, 0, len(a)+len(b))
	for _, line := range a {
		ops = append(ops, diffOp{'-', line})
	}
	for _, line := range b {
		ops = append(ops, diffOp{'+', line})
	}
	return ops
}

func taggedFromOps(ops []diffOp) []diffRow {
	rows := make([]diffRow, 0, len(ops))
	for _, op := range ops {
		switch op.kind {
		case '-':
			rows = append(rows, diffRow{kind: "del", text: op.text})
		case '+':
			rows = append(rows, diffRow{kind: "add", text: op.text})
		default:
			rows = append(rows, diffRow{kind: "context", text: op.text})
		}
	}
	return rows
}

func hunkRowsFromOps(ops []diffOp, context int) []diffRow {
	if len(ops) == 0 {
		return nil
	}
	change := make([]bool, len(ops))
	any := false
	for i, op := range ops {
		if op.kind != '=' {
			change[i] = true
			any = true
		}
	}
	if !any {
		return nil
	}
	inHunk := make([]bool, len(ops))
	for i, c := range change {
		if !c {
			continue
		}
		inHunk[i] = true
		left := context
		for j := i - 1; j >= 0 && left > 0; j-- {
			if change[j] {
				break
			}
			inHunk[j] = true
			left--
		}
		right := context
		for j := i + 1; j < len(ops) && right > 0; j++ {
			if change[j] {
				break
			}
			inHunk[j] = true
			right--
		}
	}
	var rows []diffRow
	first := true
	i := 0
	for i < len(ops) {
		if !inHunk[i] {
			i++
			continue
		}
		if !first {
			rows = append(rows, diffRow{kind: "gap", text: "⋯"})
		}
		first = false
		for i < len(ops) && inHunk[i] {
			rows = append(rows, taggedFromOps([]diffOp{ops[i]})...)
			i++
		}
	}
	return rows
}

func localDiffRows(old *string, neu string) []diffRow {
	var oldLines []string
	if old != nil {
		oldLines = contentLines(*old)
	}
	newLines := contentLines(neu)
	ops := myersOps(oldLines, newLines)
	if ops == nil {
		ops = fallbackOps(oldLines, newLines)
	}
	return hunkRowsFromOps(ops, diffContextLines)
}

func buildDiffRows(path string, old *string, neu string) []diffRow {
	body := localDiffRows(old, neu)
	rows := make([]diffRow, 0, 1+len(body))
	if path != "" {
		rows = append(rows, diffRow{kind: "path", text: path})
	}
	return append(rows, body...)
}

func diffTotals(old *string, neu string) (added, removed int) {
	for _, row := range localDiffRows(old, neu) {
		switch row.kind {
		case "add":
			added++
		case "del":
			removed++
		}
	}
	return added, removed
}

func diffCopyText(rows []diffRow) string {
	parts := make([]string, len(rows))
	for i, row := range rows {
		switch row.kind {
		case "del":
			parts[i] = "- " + row.text
		case "add":
			parts[i] = "+ " + row.text
		case "context":
			parts[i] = "  " + row.text
		default:
			parts[i] = row.text
		}
	}
	return strings.Join(parts, "\n")
}

func (a *app) diffOutputCard(c *ui.Context, m *uiMsg) bool {
	if m == nil || m.tool == nil || m.tool.running || m.tool.failed {
		return false
	}
	path, old, neu, ok := parseDiffArgs(m.tool)
	if !ok {
		return false
	}
	rows := buildDiffRows(path, old, neu)
	if len(rows) == 0 {
		return false
	}
	added, removed := 0, 0
	for _, row := range rows {
		switch row.kind {
		case "add":
			added++
		case "del":
			removed++
		}
	}
	hidden, _, _, _ := bashHeadTail(len(rows), chatDiffMaxLines, m.tool.outputOpen)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		display.Tag(c, "+"+strconv.Itoa(added), display.TagProps{Color: display.TagSuccess, Size: theme.Small})
		display.Tag(c, "−"+strconv.Itoa(removed), display.TagProps{Color: display.TagError, Size: theme.Small})
		if lang := cimui.ReadLang(path); lang != "" {
			display.Tag(c, lang, display.TagProps{Size: theme.Small})
		} else {
			display.Tag(c, "代码块", display.TagProps{Size: theme.Small})
		}
		ui.Spacer(c)
		if hidden > 0 && m.tool.outputOpen {
			if chatSmallButton(c, "收起").Label("收起差异").Clicked() {
				m.tool.outputOpen = false
			}
		}
		if path != "" && chatSmallButton(c, "在右侧打开").Label(path).Clicked() {
			a.chatOpenPath(path)
		}
	})
	textOf := func(part []diffRow) string {
		lines := make([]string, 0, len(part))
		for _, row := range part {
			switch row.kind {
			case "path":
			case "del":
				lines = append(lines, "-"+row.text)
			case "add":
				lines = append(lines, "+"+row.text)
			case "gap":
				lines = append(lines, row.text)
			default:
				lines = append(lines, " "+row.text)
			}
		}
		return strings.Join(lines, "\n")
	}
	full := textOf(rows)
	a.callBlock(c, m, toolCopyText(m.tool, full), func() {
		if hidden > 0 && !m.tool.outputOpen {
			_, headN, tailN, _ := bashHeadTail(len(rows), chatDiffMaxLines, false)
			chatCodeEmbedded(c.Key("head"), cimui.JoinCall(toolInvocation(m.tool), textOf(rows[:headN])), "diff", true)
			rest := "… 其余 " + strconv.Itoa(hidden) + " 行"
			if chatSmallButton(c, rest).Label("展开其余 " + strconv.Itoa(hidden) + " 行差异").Clicked() {
				m.tool.outputOpen = true
			}
			if tail := textOf(rows[len(rows)-tailN:]); tail != "" {
				chatCodeEmbedded(c.Key("tail"), tail, "diff", true)
			}
			return
		}
		chatCodeEmbedded(c.Key("head"), cimui.JoinCall(toolInvocation(m.tool), full), "diff", true)
	})
	return true
}
