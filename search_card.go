package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

const chatSearchMaxLines = 8

type searchMatch struct {
	lineNumber int
	line       string
}

type searchFile struct {
	path    string
	matches []searchMatch
}

type searchRow struct {
	kind       string
	path       string
	count      int
	fileIndex  int
	collapsed  bool
	lineNumber int
	line       string
}

func parseGrepLine(line string) (path string, n int, text string, ok bool) {
	i := strings.LastIndex(line, ": ")
	if i < 0 {
		return "", 0, "", false
	}
	left, text := line[:i], line[i+2:]
	j := strings.LastIndex(left, ":")
	if j < 0 {
		return "", 0, "", false
	}
	n, err := strconv.Atoi(left[j+1:])
	if err != nil || n < 1 {
		return "", 0, "", false
	}
	path = left[:j]
	if path == "" {
		return "", 0, "", false
	}
	return path, n, text, true
}

func parseGrepCard(result string) (files []searchFile, total int, ok bool) {
	if strings.HasPrefix(strings.TrimSpace(result), "error:") {
		return nil, 0, false
	}
	text := strings.TrimRight(result, "\r\n")
	if text == "(no matches)" || text == "" {
		return nil, 0, true
	}
	index := map[string]int{}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "…[") {
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		path, n, body, parsed := parseGrepLine(line)
		if !parsed {
			return nil, 0, false
		}
		i, exists := index[path]
		if !exists {
			i = len(files)
			index[path] = i
			files = append(files, searchFile{path: path})
		}
		files[i].matches = append(files[i].matches, searchMatch{lineNumber: n, line: body})
	}
	for _, file := range files {
		total += len(file.matches)
	}
	return files, total, true
}

func parseGlobCard(result string) (paths []string, total int, truncated bool, ok bool) {
	if strings.HasPrefix(strings.TrimSpace(result), "error:") {
		return nil, 0, false, false
	}
	text := strings.TrimRight(result, "\r\n")
	if text == "(no matches)" || text == "" {
		return []string{}, 0, false, true
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "…[共 ") {
			n, _, cut := strings.Cut(strings.TrimPrefix(line, "…[共 "), " 个匹配")
			if !cut {
				continue
			}
			if v, err := strconv.Atoi(n); err == nil {
				total, truncated = v, true
			}
			continue
		}
		if line == "" {
			continue
		}
		paths = append(paths, line)
	}
	if !truncated {
		total = len(paths)
	}
	return paths, total, truncated, true
}

func grepCopyText(files []searchFile) string {
	parts := make([]string, 0, len(files))
	for _, file := range files {
		lines := make([]string, 0, 1+len(file.matches))
		lines = append(lines, file.path)
		for _, m := range file.matches {
			lines = append(lines, strconv.Itoa(m.lineNumber)+": "+m.line)
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

func grepRows(files []searchFile, collapsed map[int]bool) []searchRow {
	var rows []searchRow
	for i, file := range files {
		hide := collapsed[i]
		rows = append(rows, searchRow{kind: "file", path: file.path, count: len(file.matches), fileIndex: i, collapsed: hide})
		if hide {
			continue
		}
		for _, m := range file.matches {
			rows = append(rows, searchRow{kind: "match", fileIndex: i, lineNumber: m.lineNumber, line: m.line})
		}
	}
	return rows
}

func globRows(paths []string) []searchRow {
	rows := make([]searchRow, len(paths))
	for i, path := range paths {
		rows[i] = searchRow{kind: "path", path: path}
	}
	return rows
}

func searchHeadTail(rows []searchRow, maxLines int, expanded bool) (head, tail []searchRow, tailHeader *searchRow, hidden int) {
	hidden, headN, tailN, capped := bashHeadTail(len(rows), maxLines, expanded)
	if !capped {
		return rows, nil, nil, hidden
	}
	head = rows[:headN]
	natural := rows[len(rows)-tailN:]
	if len(natural) == 0 || natural[0].kind != "match" {
		return head, natural, nil, hidden
	}
	lead := natural[0]
	inHead := false
	var header searchRow
	found := false
	for _, row := range rows {
		if row.kind == "file" && row.fileIndex == lead.fileIndex {
			header = row
			found = true
			break
		}
	}
	for _, row := range head {
		if row.kind == "file" && row.fileIndex == lead.fileIndex {
			inHead = true
			break
		}
	}
	if !found || inHead {
		return head, natural, nil, hidden
	}
	return head, natural[1:], &header, hidden
}

func (a *app) searchOutputCard(c *ui.Context, m *uiMsg) bool {
	if m == nil || m.tool == nil || m.tool.running || m.tool.failed {
		return false
	}
	switch m.tool.name {
	case "grep":
		files, total, ok := parseGrepCard(m.tool.result)
		if !ok {
			return false
		}
		a.drawSearchCard(c, m, "matches", files, nil, total, false)
		return true
	case "glob":
		paths, total, truncated, ok := parseGlobCard(m.tool.result)
		if !ok {
			return false
		}
		a.drawSearchCard(c, m, "paths", nil, paths, total, truncated)
		return true
	default:
		return false
	}
}

func (a *app) drawSearchCard(c *ui.Context, m *uiMsg, kind string, files []searchFile, paths []string, total int, truncated bool) {
	if m.tool.fileCollapsed == nil {
		m.tool.fileCollapsed = map[int]bool{}
	}
	shown := len(paths)
	if kind == "matches" {
		shown = 0
		for _, file := range files {
			shown += len(file.matches)
		}
	}
	summary := ""
	if kind == "paths" {
		if truncated {
			summary = "显示 " + strconv.Itoa(shown) + " / 共 " + strconv.Itoa(total) + " 个路径"
		} else {
			summary = strconv.Itoa(shown) + " 个路径"
		}
	} else if truncated {
		summary = "显示 " + strconv.Itoa(shown) + " / 共 " + strconv.Itoa(total) + " 处匹配 · " + strconv.Itoa(len(files)) + " 个文件"
	} else {
		summary = strconv.Itoa(shown) + " 处匹配 · " + strconv.Itoa(len(files)) + " 个文件"
	}
	var rows []searchRow
	if kind == "paths" {
		rows = globRows(paths)
	} else {
		rows = grepRows(files, m.tool.fileCollapsed)
	}
	empty := len(rows) == 0
	hidden, _, _, _ := bashHeadTail(len(rows), chatSearchMaxLines, m.tool.outputOpen)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		chatCaption(c, summary)
		ui.Spacer(c)
		if hidden > 0 && m.tool.outputOpen {
			if chatSmallButton(c, "收起").Label("收起结果").Clicked() {
				m.tool.outputOpen = false
			}
		}
	})
	if empty {
		display.Empty(c, display.EmptyProps{Icon: lucide.SearchX(), Title: "无结果"})
		return
	}
	head, tail, tailHeader, hidden := searchHeadTail(rows, chatSearchMaxLines, m.tool.outputOpen)
	draw := func(key string, part []searchRow) {
		if len(part) == 0 {
			return
		}
		items := make([]display.ListItem, len(part))
		for i, row := range part {
			item := row
			id := key + ":" + strconv.Itoa(i)
			switch item.kind {
			case "path":
				items[i] = display.ListItem{Key: id, Label: item.path, Icon: lucide.FileText()}
			case "match":
				items[i] = display.ListItem{Key: id, Label: strconv.Itoa(item.lineNumber) + ": " + item.line}
			case "file":
				label, chevron := "折叠文件 "+item.path, lucide.ChevronDown()
				if item.collapsed {
					label, chevron = "展开文件 "+item.path, lucide.ChevronRight()
				}
				items[i] = display.ListItem{Key: id, Label: item.path, Icon: lucide.FileCode(), ShowAction: true, Actions: func() {
					display.Text(c, strconv.Itoa(item.count), display.TextProps{Type: display.TextSecondary, FontSize: 12})
					if action.ActionIcon(c, chevron, action.ActionIconProps{Size: theme.Small, Title: label}).Clicked() {
						m.tool.fileCollapsed[item.fileIndex] = !item.collapsed
					}
				}}
			}
		}
		picked := display.List(c.Key(key), display.ListProps{Compact: true, Items: items})
		for i, row := range part {
			if picked == key+":"+strconv.Itoa(i) && row.kind == "file" {
				m.tool.fileCollapsed[row.fileIndex] = !row.collapsed
			}
		}
	}
	draw("head", head)
	if hidden > 0 && !m.tool.outputOpen {
		rest := "… 其余 " + strconv.Itoa(hidden) + " 行"
		if chatSmallButton(c, rest).Label("展开其余 " + strconv.Itoa(hidden) + " 行结果").Clicked() {
			m.tool.outputOpen = true
		}
	}
	if tailHeader != nil {
		draw("header", []searchRow{*tailHeader})
	}
	draw("tail", tail)
}
