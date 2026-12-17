package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// ---- sidebar ----

type wsGroup struct {
	workspace string
	items     []*SessionMeta
}

const searchQueryMaxCodeUnits = 500

// sanitizeSearchQuery drops NUL and keeps the session.search wire limit:
// 500 UTF-16 code units, without cutting a surrogate pair in half.
func sanitizeSearchQuery(value string) string {
	value = strings.ReplaceAll(value, "\x00", "")
	units := 0
	end := 0
	for _, r := range value {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		if units+n > searchQueryMaxCodeUnits {
			break
		}
		units += n
		end += utf8.RuneLen(r)
	}
	return value[:end]
}

const searchResultLimit = 20

type searchHit struct {
	meta      *SessionMeta
	workspace string
	snippet   string
}

func (a *app) archiveVisible(m *SessionMeta) bool {
	switch a.archiveMode() {
	case "only":
		return m.Archived
	case "show":
		return true
	default:
		return !m.Archived
	}
}

// searchHits matches session titles and workspace labels first, then history
// excerpts. More than searchResultLimit rows ask the user to narrow the query.
func (a *app) searchHits() (hits []searchHit, hasMore bool) {
	q := strings.ToLower(strings.TrimSpace(a.query))
	if q == "" {
		return nil, false
	}
	arch := a.archiveMode()
	if a.searchCacheOK && a.searchCacheQ == q && a.searchCacheArch == arch {
		return a.searchCacheHits, a.searchCacheMore
	}
	var local, content []searchHit
	for _, m := range a.store.List() {
		if !a.archiveVisible(m) {
			continue
		}
		label := "未分组"
		if strings.TrimSpace(m.Workspace) != "" {
			label = a.workspaceLabel(m.Workspace)
		}
		localHit := strings.Contains(strings.ToLower(m.Title), q) ||
			strings.Contains(strings.ToLower(label), q)
		hit := searchHit{meta: m, workspace: label}
		if localHit {
			local = append(local, hit)
			continue
		}
		if snippet := a.store.messageSnippet(m.ID, q); snippet != "" {
			hit.snippet = snippet
			content = append(content, hit)
		}
	}
	all := append(local, content...)
	more := false
	if len(all) > searchResultLimit {
		all = all[:searchResultLimit]
		more = true
	}
	a.searchCacheQ, a.searchCacheArch, a.searchCacheHits, a.searchCacheMore, a.searchCacheOK = q, arch, all, more, true
	return all, more
}

func sbNote(c *ui.Context, text string) ui.Element {
	return display.Text(c, text, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Padding(4, 8)
}

func (a *app) searchResultList(c *ui.Context) {
	ui.Row(c).Padding(0, 0, 0, 4).AlignItems(ui.Center).Children(func() {
		display.Text(c, "搜索结果", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		ui.Spacer(c)
		if action.Button(c, "清除", action.ButtonProps{Variant: action.Text, Size: theme.Small}).Label("清除搜索").Clicked() {
			a.query = ""
			a.searchOpen = false
		}
	})
	hits, more := a.searchHits()
	if len(hits) == 0 {
		sbNote(c, "无匹配会话")
		return
	}
	for _, hit := range hits {
		a.searchResultRow(c, hit)
	}
	if more {
		sbNote(c, "仅显示前 20 条结果，请缩小搜索范围。")
	}
}

func (a *app) searchResultRow(c *ui.Context, hit searchHit) {
	m := hit.meta
	title := sessionDisplayTitle(m.Title)
	desc := hit.workspace
	if hit.snippet != "" {
		desc += " · " + hit.snippet
	}
	ui.Column(c.Key(m.ID)).Gap(2).Children(func() {
		picked := display.List(c, display.ListProps{Compact: true, Active: a.selectedID, Items: []display.ListItem{{
			Key:         m.ID,
			Label:       title,
			Description: desc,
			Avatar:      func() { ui.Icon(c, lucide.MessageSquare()).FontSize(16).Label("搜索结果 " + title) },
		}}})
		if picked != "" {
			if m.Archived {
				a.errText = "已归档对话暂时无法查看，请取消归档后查看"
				return
			}
			a.errText = ""
			a.selectedID = m.ID
			a.page = "chat"
			a.focusComposer = 2
		}
		if m.Archived {
			ui.Row(c).Gap(6).Padding(0, 8, 4, 36).AlignItems(ui.Center).Children(func() {
				display.Tag(c, "已归档", display.TagProps{Size: theme.Small}).Label("会话已归档标记")
				if action.Button(c, "取消归档", action.ButtonProps{Size: theme.Small}).Label("搜索取消归档 " + m.Title).Clicked() {
					a.mutateSession(m.ID, func(s *Session) { s.Meta.Archived = false })
					if a.archiveUndoID == m.ID {
						a.archiveUndoID = ""
						a.errText = ""
					}
				}
			})
		}
	})
}

func (a *app) visibleSessions() []*SessionMeta {
	// store.List is cached; do not re-implement a parallel list here.
	q := strings.TrimSpace(a.query)
	var all []*SessionMeta
	if q == "" {
		all = a.store.List()
	} else {
		all = a.store.ListFiltered(q)
	}
	var out []*SessionMeta
	for _, m := range all {
		if a.archiveVisible(m) {
			out = append(out, m)
		}
	}
	return out
}

func (a *app) wsOpenFor(ws string) *bool {
	if p, ok := a.wsOpen[ws]; ok {
		return p
	}
	v := true
	a.wsOpen[ws] = &v
	return &v
}

func shortWS(ws string) string {
	return filepath.Base(filepath.Clean(ws))
}

func (a *app) sidebar(c *ui.Context) ui.Element {
	side := ui.Column(c).Width(a.sideSpan()).FillHeight().Shrink(0).Padding(10, 8).Gap(10)
	side.Children(func() {
		ui.Row(c).Padding(2, 4).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if action.ActionIcon(c, lucide.Plus(), action.ActionIconProps{GlyphSize: 16, Title: "新会话"}).Clicked() {
				a.newSession()
			}
		})
		a.sbSearch(c)
		switch display.List(c, display.ListProps{Compact: true, Active: a.selectedID, Items: []display.ListItem{
			{Key: "new", Label: "新会话", Icon: lucide.Plus()},
			{Key: "page:plugins", Label: "插件", Icon: lucide.Puzzle()},
			{Key: "page:schedule", Label: "定时任务", Icon: lucide.Clock()},
		}}) {
		case "new":
			a.newSession()
		case "page:plugins":
			a.selectedID = "page:plugins"
			a.page = "plugins"
		case "page:schedule":
			a.openSchedulePage()
		}
		ui.Row(c).Padding(0, 0, 0, 4).Gap(2).AlignItems(ui.Center).Children(func() {
			display.Text(c, "工作区", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			ui.Spacer(c)
			view := action.ActionIcon(c, lucide.ListFilter(), action.ActionIconProps{Size: theme.Small, Title: "视图选项", Active: a.viewMenu})
			overlay.Popover(c, view, &a.viewMenu, overlay.PopoverProps{Placement: overlay.Bottom}, func() { a.viewOptionsMenu(c) })
			if action.ActionIcon(c, lucide.FolderPlus(), action.ActionIconProps{Size: theme.Small, Title: "添加工作区"}).Clicked() {
				a.pickAndAddWorkspace()
			}
		})
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).Gap(10).Children(func() { a.sbSessions(c) })
		})
		if display.List(c, display.ListProps{Compact: true, Items: []display.ListItem{
			{Key: "settings", Label: "设置", Icon: lucide.Settings()},
		}}) == "settings" {
			a.openSettings()
		}
	})
	return side
}

func (a *app) sbSearch(c *ui.Context) {
	before := a.query
	search := field.SearchBar(c, &a.query, field.SearchBarProps{
		Placeholder: "搜索会话与轨迹…",
		ShortKey:    strings.ToLower(a.chordFor("search-sessions")),
		Variant:     field.InputFilled,
	}).Label("搜索会话")
	if a.focusSearch > 0 {
		search.Focus()
		a.focusSearch--
	}
	if before != "" && a.query == "" {
		a.searchOpen = false
	}
}

func (a *app) sbSessions(c *ui.Context) {
	a.dragDown = false
	a.wsDragDown = false
	a.wsDragClaimed = false
	if strings.TrimSpace(a.query) != "" {
		a.searchResultList(c)
		a.finishSessionDrag()
		a.finishWorkspaceDrag()
		return
	}
	groups := a.workspaceGroups()
	roots := 0
	for _, g := range groups {
		if a.groupMode() == "workspace-tree" && a.workspaceParent(g.workspace, groups) != "" {
			continue
		}
		a.workspaceSection(c, g, groups)
		roots++
	}
	a.finishSessionDrag()
	a.finishWorkspaceDrag()
	if roots > 0 {
		return
	}
	if a.archiveMode() == "only" {
		sbNote(c, "暂无已归档会话")
		if action.Button(c, "查看其他会话", action.ButtonProps{Variant: action.Link, Size: theme.Small}).Margin(0, 8).AlignSelf(ui.Start).Clicked() {
			a.setArchiveMode("default")
		}
	} else {
		sbNote(c, "无匹配会话")
	}
}

func (a *app) sidebarGrip(c *ui.Context, side ui.Element) {
	ui.Overlay(c, func() {
		grip := ui.Box(c).Width(8).FillHeight().Cursor(ui.CursorResizeEW)
		grip.AttachTo(side, ui.AnchorRight, ui.AnchorCenter)
		if dx, _, ok := grip.Dragged(); ok && dx != 0 {
			a.sideWidth = a.sideSpan() + dx
		}
	})
}

func (a *app) requestSessionRename(id, title string) {
	a.renameID = id
	a.renameText = title
	a.renameOpen = true
}

func (a *app) sessionDialogs(c *ui.Context) {
	if a.renameID == "" {
		return
	}
	var in ui.Element
	ok := feedback.Modal(c, &a.renameOpen, feedback.ModalProps{Title: "重命名会话", Width: 360, OkText: "重命名", CancelText: "取消"}, func() {
		in = field.Input(c, &a.renameText, field.InputProps{}).Label("会话名称").AutoFocus()
	})
	name := strings.TrimSpace(a.renameText)
	switch {
	case name != "" && (ok || in.Submitted()):
		a.mutateSession(a.renameID, func(s *Session) { s.Meta.Title = name })
		a.renameOpen = false
	case ok:
		in.Focus()
	}
	if !a.renameOpen {
		a.renameID = ""
	}
}

func (a *app) workspaceDialogs(c *ui.Context) {
	if a.renameWS != "" {
		conflict := a.workspaceNameConflict(a.renameWS, a.renameWSText)
		var in ui.Element
		ok := feedback.Modal(c, &a.renameWSOpen, feedback.ModalProps{Title: "重命名工作区", Width: 360, OkText: "重命名", CancelText: "取消"}, func() {
			ui.Column(c).Gap(8).Children(func() {
				in = field.Input(c, &a.renameWSText, field.InputProps{Invalid: conflict != ""}).Label("工作区名称").AutoFocus()
				if conflict != "" {
					display.Text(c, conflict, display.TextProps{Type: display.TextDanger, FontSize: 12})
				}
			})
		})
		blocked := strings.TrimSpace(a.renameWSText) == "" || conflict != ""
		switch {
		case ok && !blocked && a.renameWorkspace(a.renameWS, a.renameWSText):
			a.renameWSOpen = false
		case ok:
			in.Focus()
		}
		if !a.renameWSOpen {
			a.renameWS = ""
		}
	}
	name := "工作区"
	if a.deleteWS != "" {
		name = a.workspaceLabel(a.deleteWS)
	}
	msg := fmt.Sprintf("将把“%s”从工作区列表中移除。文件夹与会话记录会保留，其会话将显示在“未分组”下。", name)
	confirm := false
	feedback.Modal(c, &a.deleteWSOpen, feedback.ModalProps{Title: "删除工作区", Width: 420, NoFooter: true}, func() {
		display.Text(c, msg, display.TextProps{Type: display.TextSecondary})
		ui.Row(c).Gap(8).Padding(16, 0, 0).Justify(ui.End).Children(func() {
			if action.Button(c, "取消", action.ButtonProps{}).Clicked() {
				a.deleteWSOpen = false
			}
			ok := action.Button(c, "删除工作区", action.ButtonProps{Variant: action.Primary})
			// The menu that opens this dialog takes the focus back as it
			// closes, so the confirm button claims it over the first frames
			// for Enter to confirm.
			if left := ui.Local(ok, "sbFocusFrames", func() int { return 2 }); *left > 0 {
				ok.Focus()
				*left--
			}
			confirm = ok.Clicked()
		})
	})
	if confirm && a.deleteWS != "" {
		a.removeWorkspace(a.deleteWS)
		a.deleteWSOpen = false
	}
	if !a.deleteWSOpen {
		a.deleteWS = ""
	}
	if feedback.Modal(c, &a.folderErrOpen, feedback.ModalProps{Title: "无法打开文件夹", Width: 360, OkText: "重新选择", CancelText: "取消"}, func() {
		display.Text(c, a.folderErrText, display.TextProps{Type: display.TextSecondary})
	}) {
		a.folderErrOpen = false
		a.pickAndAddWorkspace()
	}
}

func (a *app) workspaceGroups() []wsGroup {
	by := map[string][]*SessionMeta{}
	display := map[string]string{}
	var extra []string
	for _, m := range a.visibleSessions() {
		key := wsKey(m.Workspace)
		if key == "" {
			continue
		}
		if _, ok := by[key]; !ok {
			extra = append(extra, key)
			display[key] = normalizeWS(m.Workspace)
		}
		by[key] = append(by[key], m)
	}
	q := strings.ToLower(strings.TrimSpace(a.query))
	seen := map[string]bool{}
	var order []string
	consider := func(path string) {
		path = normalizeWS(path)
		key := wsKey(path)
		if key == "" || seen[key] {
			return
		}
		if q != "" && !strings.Contains(strings.ToLower(path), q) && len(by[key]) == 0 {
			return
		}
		seen[key] = true
		if _, ok := display[key]; !ok {
			display[key] = path
		}
		order = append(order, key)
	}
	for _, w := range a.cfg.Workspaces {
		consider(w)
	}
	for _, key := range extra {
		if seen[key] {
			continue
		}
		seen[key] = true
		order = append(order, key)
	}
	out := make([]wsGroup, 0, len(order)+1)
	var ungrouped []*SessionMeta
	for _, key := range order {
		path := display[key]
		if a.workspaceHidden(path) {
			ungrouped = append(ungrouped, by[key]...)
			continue
		}
		out = append(out, wsGroup{workspace: path, items: by[key]})
	}
	if len(ungrouped) > 0 {
		out = append(out, wsGroup{workspace: "未分组", items: ungrouped})
	}
	return a.presentGroups(out)
}

// pickAndAddWorkspace opens the system directory picker. A new folder is
// created there, with the picker's own new-folder control, and the chosen
// path is registered as a workspace.
func (a *app) pickAndAddWorkspace() {
	var path string
	var err error
	if a.chooseDirectory != nil {
		path, err = a.chooseDirectory()
	} else if a.win == nil {
		a.errText = "当前环境没有系统目录选择框"
		return
	} else {
		var paths []string
		paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            a.win,
			Title:             "添加工作区",
			Directory:         true,
			CreateDirectories: true,
			ButtonLabel:       "添加",
		})
		if len(paths) > 0 {
			path = paths[0]
		}
	}
	if err != nil {
		a.showFolderError(err.Error())
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	if err := a.addWorkspace(path); err != nil {
		a.showFolderError(err.Error())
	}
}

func (a *app) showFolderError(message string) {
	a.folderErrText = message
	a.folderErrOpen = true
}
