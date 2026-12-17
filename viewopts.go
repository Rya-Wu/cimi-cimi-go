package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

const (
	sessionWatermarkBase    = 5
	sessionWatermarkAutoMax = 50
)

func (a *app) groupMode() string {
	switch a.cfg.GroupBy {
	case "workspace-tree", "flat":
		return a.cfg.GroupBy
	default:
		return "workspace"
	}
}

func (a *app) orderMode() string {
	if a.cfg.OrderBy == "manual" {
		return "manual"
	}
	return "updated"
}

func (a *app) archiveMode() string {
	switch a.cfg.ArchivedFilter {
	case "show", "only":
		return a.cfg.ArchivedFilter
	default:
		return "default"
	}
}

func (a *app) orderKey(ws string) string {
	if ws == "未分组" || ws == "flat" {
		return ws
	}
	return wsKey(ws)
}

func (a *app) setGroupMode(mode string) {
	a.cfg.GroupBy = mode
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) setArchiveMode(mode string) {
	a.cfg.ArchivedFilter = mode
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) setOrderMode(mode string) {
	if mode == a.orderMode() {
		return
	}
	if mode == "manual" {
		a.adoptManualOrder()
	} else {
		a.cfg.SessionOrder = nil
	}
	a.cfg.OrderBy = mode
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) adoptManualOrder() {
	all := append([]*SessionMeta(nil), a.store.List()...)
	sortSessions(all, func(i, j int) bool { return newerMeta(all[i], all[j]) })
	by := map[string][]string{}
	var keys []string
	flat := make([]string, 0, len(all))
	for _, m := range all {
		flat = append(flat, m.ID)
		key := "未分组"
		if !a.workspaceHidden(m.Workspace) {
			if k := a.orderKey(normalizeWS(m.Workspace)); k != "" {
				key = k
			}
		}
		if _, ok := by[key]; !ok {
			keys = append(keys, key)
		}
		by[key] = append(by[key], m.ID)
	}
	a.cfg.SessionOrder = map[string][]string{"__flat_session_order__": flat}
	for _, key := range keys {
		a.cfg.SessionOrder[key] = by[key]
	}
}

func (a *app) presentGroups(out []wsGroup) []wsGroup {
	if a.archiveMode() == "only" {
		kept := out[:0]
		for _, g := range out {
			if len(g.items) > 0 {
				kept = append(kept, g)
			}
		}
		out = kept
	}
	if a.groupMode() == "flat" {
		var all []*SessionMeta
		for _, g := range out {
			all = append(all, g.items...)
		}
		if len(all) == 0 {
			return nil
		}
		return []wsGroup{{workspace: "flat", items: a.orderSessions("__flat_session_order__", all)}}
	}
	for i := range out {
		out[i].items = a.orderSessions(a.orderKey(out[i].workspace), out[i].items)
	}
	return out
}

func (a *app) orderSessions(key string, items []*SessionMeta) []*SessionMeta {
	if len(items) == 0 {
		return items
	}
	out := append([]*SessionMeta(nil), items...)
	if a.orderMode() == "manual" {
		rank := map[string]int{}
		if a.cfg.SessionOrder != nil {
			for i, id := range a.cfg.SessionOrder[key] {
				rank[id] = i
			}
		}
		sortSessions(out, func(i, j int) bool {
			ri, oki := rank[out[i].ID]
			rj, okj := rank[out[j].ID]
			if oki && okj && ri != rj {
				return ri < rj
			}
			if oki != okj {
				return !oki
			}
			return newerMeta(out[i], out[j])
		})
	} else {
		sortSessions(out, func(i, j int) bool { return newerMeta(out[i], out[j]) })
	}
	lead := make([]*SessionMeta, 0, len(out))
	rest := make([]*SessionMeta, 0, len(out))
	for _, m := range out {
		if m.Pinned && !m.Archived {
			lead = append(lead, m)
		} else {
			rest = append(rest, m)
		}
	}
	return append(lead, rest...)
}

func newerMeta(a, b *SessionMeta) bool {
	if at, bt := activityAt(a), activityAt(b); !at.Equal(bt) {
		return at.After(bt)
	}
	return a.ID < b.ID
}

func activityAt(m *SessionMeta) time.Time {
	if m == nil {
		return time.Time{}
	}
	if !m.LastUserAt.IsZero() {
		return m.LastUserAt
	}
	return m.UpdatedAt
}

// bumpSession moves id to the front of its workspace list so a new or just-used
// conversation is the first row, including when the list is in manual order.
func (a *app) bumpSession(id, workspace string) {
	if a.cfg.SessionOrder == nil || id == "" {
		return
	}
	keys := []string{a.orderKey(normalizeWS(workspace))}
	if a.groupMode() == "flat" {
		keys = []string{"__flat_session_order__"}
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		ids := a.cfg.SessionOrder[key]
		next := make([]string, 0, len(ids)+1)
		next = append(next, id)
		for _, cur := range ids {
			if cur != id {
				next = append(next, cur)
			}
		}
		a.cfg.SessionOrder[key] = next
	}
	_ = saveConfig(a.cfg, a.cfgPath)
}

func sortSessions(items []*SessionMeta, less func(i, j int) bool) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && less(j, j-1); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

func folderPath(path string) string {
	return strings.TrimRight(strings.ReplaceAll(path, "\\", "/"), "/")
}

func owningParentFolder(path string, parents []string) string {
	child := folderPath(path)
	owner := ""
	length := -1
	for _, parent := range parents {
		root := folderPath(parent)
		if len(root) > length && child != root && strings.HasPrefix(child, root+"/") {
			owner = parent
			length = len(root)
		}
	}
	return owner
}

func (a *app) workspaceParent(path string, groups []wsGroup) string {
	if path == "未分组" || path == "flat" || path == "" {
		return ""
	}
	paths := make([]string, 0, len(groups))
	for _, g := range groups {
		if g.workspace != "未分组" && g.workspace != "flat" {
			paths = append(paths, g.workspace)
		}
	}
	return owningParentFolder(path, paths)
}

func (a *app) viewOptionsMenu(c *ui.Context) {
	group := func(title, active string, items []display.ListItem, pick func(string)) {
		display.Text(c, title, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Padding(4, 8, 2)
		if key := display.List(c.Key(title), display.ListProps{Compact: true, Active: active, Items: items}); key != "" {
			pick(key)
			a.viewMenu = false
		}
	}
	ui.Column(c).Width(232).Gap(2).Children(func() {
		group("分组方式", a.groupMode(), []display.ListItem{
			{Key: "workspace", Label: "按工作区", Icon: lucide.Folder()},
			{Key: "workspace-tree", Label: "按工作区树", Icon: lucide.FolderTree()},
			{Key: "flat", Label: "单列表", Icon: lucide.List()},
		}, a.setGroupMode)
		group("排序方式", a.orderMode(), []display.ListItem{
			{Key: "manual", Label: "手动排序", Icon: lucide.GripVertical()},
			{Key: "updated", Label: "最近更新", Icon: lucide.Clock()},
		}, a.setOrderMode)
		group("筛选会话", a.archiveMode(), []display.ListItem{
			{Key: "default", Label: "隐藏已归档", Icon: lucide.EyeOff()},
			{Key: "show", Label: "全部对话（显示已归档）", Icon: lucide.Eye()},
			{Key: "only", Label: "仅显示已归档", Icon: lucide.Archive()},
		}, a.setArchiveMode)
	})
}

// sbIndent lines session rows up under their workspace title, past the chevron.
const sbIndent = 22

func (a *app) workspaceSection(c *ui.Context, g wsGroup, groups []wsGroup) {
	tk := theme.TokensOf(c)
	open := a.wsOpenFor(g.workspace)
	title := a.workspaceLabel(g.workspace)
	if g.workspace == "flat" {
		title = "会话"
	}
	section := ui.Column(c.Key("ws:" + g.workspace)).Gap(2)
	section.Children(func() {
		real := g.workspace != "未分组" && g.workspace != "flat"
		headerRow := ui.Row(c).AlignItems(ui.Center).Gap(2)
		headerRow.Children(func() {
			header := action.StyleButton(c, ui.ButtonBase(c), "", action.ButtonProps{Variant: action.Text}).
				Grow(1).MinWidth(0).Justify(ui.Start).PaddingX(6).FontWeight(400).TextColor(tk.Text).
				Label("工作区标题 " + title)
			header.Children(func() {
				turn := float32(0)
				if *open {
					turn = 90
				}
				ui.Icon(c, lucide.ChevronRight()).FontSize(14).TextColor(tk.TextDescription).Shrink(0).Rotate(turn)
				display.Text(c, title, display.TextProps{Rows: 1})
			})
			if real {
				overlay.Tooltip(c, header, a.workspaceHover(g.workspace, a.workspaceLabel(g.workspace)), overlay.TooltipProps{Placement: overlay.Right})
				header.Drag(wsHeaderDrag{path: g.workspace})
				dx, dy, pressed := header.Dragged()
				if header.Dragging() || (pressed && (dx != 0 || dy != 0 || samePath(a.wsDragID, g.workspace))) {
					if !samePath(a.wsDragID, g.workspace) {
						a.wsDragID = g.workspace
						a.wsDragOver = ""
						a.wsDragMoved = false
					}
					if header.Dragging() || dx != 0 || dy != 0 {
						a.wsDragMoved = true
					}
					a.wsDragDown = true
				}
			}
			if header.Clicked() && !a.wsDragMoved {
				*open = !*open
			}
			if real {
				a.sbWorkspaceActions(c, headerRow, g.workspace, open)
			}
		})
		if !*open {
			a.trackWorkspaceDrop(section, g.workspace)
			return
		}
		ui.Column(c).Gap(4).Padding(0, 0, 0, sbIndent).Children(func() {
			key := a.orderKey(g.workspace)
			items := g.items
			if g.workspace == "flat" {
				key = "__flat_session_order__"
			} else {
				items = a.visibleSessionRows(key, g.items)
			}
			for _, m := range items {
				a.sessionRow(c, m, key)
			}
			if g.workspace != "flat" {
				a.sessionOverflow(c, key, g.items)
			}
			if len(g.items) == 0 {
				sbNote(c, "暂无会话")
			}
			if a.groupMode() == "workspace-tree" {
				for _, child := range groups {
					if a.workspaceParent(child.workspace, groups) == g.workspace {
						a.workspaceSection(c, child, groups)
					}
				}
			}
		})
		a.trackWorkspaceDrop(section, g.workspace)
	})
}

// sbWorkspaceActions builds a workspace header's new-session and menu
// controls. They stay laid out while transparent so their labels remain
// reachable from the keyboard and assistive technology.
func (a *app) sbWorkspaceActions(c *ui.Context, headerRow ui.Element, ws string, open *bool) {
	name := a.workspaceLabel(ws)
	flag := a.menuOpen("ws:" + ws)
	_, _, over := headerRow.PointerPosition()
	tools := ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0)
	if !over && !*flag {
		tools.Opacity(0)
	}
	tools.Children(func() {
		if action.ActionIcon(c.Key("new"), lucide.Plus(), action.ActionIconProps{Size: theme.Small, Title: fmt.Sprintf("在“%s”中新建会话", name)}).Clicked() {
			*open = true
			a.newSessionIn(ws)
		}
		switch overlay.DropdownMenu(c.Key("menu"), flag, overlay.DropdownMenuProps{Items: []overlay.MenuItem{
			{Key: "rename", Label: "重命名", Icon: lucide.PenLine()},
			{Key: "delete", Label: "删除工作区", Icon: lucide.Trash2(), Danger: true},
		}}, func(t ui.Element) {
			action.StyleActionIcon(c, t, lucide.Ellipsis(), action.ActionIconProps{Size: theme.Small, Active: *flag}).
				Label("工作区菜单 " + name)
		}) {
		case "rename":
			if !a.renameWSOpen {
				a.renameWS = ws
				a.renameWSText = name
				a.renameWSOpen = true
			}
		case "delete":
			if !a.deleteWSOpen {
				a.deleteWS = ws
				a.deleteWSOpen = true
			}
		}
	})
}

// wsHeaderDrag is the value a workspace title drags onto another title to reorder it.
type wsHeaderDrag struct {
	path string
}

func (a *app) trackWorkspaceDrop(section ui.Element, workspace string) {
	if v, ok := ui.Drop[wsHeaderDrag](section); ok && !samePath(v.path, workspace) {
		a.wsDragID = v.path
		a.wsDragMoved = true
	}
	if a.wsDragID == "" || a.wsDragClaimed {
		return
	}
	_, py, over := section.PointerPosition()
	if !over {
		return
	}
	compatible, clear := a.workspaceDropEffect(workspace)
	if compatible {
		half := "before"
		if h := section.Bounds().H; h > 0 && py >= h/2 {
			half = "after"
		}
		a.wsDragOver = workspace
		a.wsDragHalf = half
		a.wsDragClaimed = true
		return
	}
	if clear {
		a.wsDragOver = ""
		a.wsDragHalf = ""
		a.wsDragClaimed = true
	}
}

func (a *app) sessionNeedsAttention(m *SessionMeta) bool {
	if m.ID == a.selectedID {
		return true
	}
	if a.ses == nil || a.ses.Meta.ID != m.ID {
		return false
	}
	if a.busy || a.pending != nil || a.planReview || a.asking != nil {
		return true
	}
	_, running := a.subagentCounts()
	return running > 0
}

// requiredWatermark is the harness baseline: five rows, raised through the
// first fifty when the current or running session would otherwise be clipped.
func (a *app) requiredWatermark(items []*SessionMeta) int {
	required := sessionWatermarkBase
	for i, m := range items {
		index := i + 1
		if index > sessionWatermarkAutoMax {
			break
		}
		if a.sessionNeedsAttention(m) && index > required {
			required = index
		}
	}
	return required
}

func (a *app) sessionWatermark(key string, items []*SessionMeta) int {
	mark := a.requiredWatermark(items)
	if a.sessionMarks != nil && a.sessionMarks[key] > mark {
		mark = a.sessionMarks[key]
	}
	if mark > len(items) {
		mark = len(items)
	}
	return mark
}

func (a *app) visibleSessionRows(key string, items []*SessionMeta) []*SessionMeta {
	mark := a.sessionWatermark(key, items)
	if mark >= len(items) {
		return items
	}
	return items[:mark]
}

func (a *app) sessionOverflow(c *ui.Context, key string, items []*SessionMeta) {
	baseline := a.requiredWatermark(items)
	if baseline > len(items) {
		baseline = len(items)
	}
	if len(items)-baseline <= 0 {
		return
	}
	mark := a.sessionWatermark(key, items)
	hidden := len(items) - mark
	more := func(label string) ui.Element {
		return action.Button(c, label, action.ButtonProps{Variant: action.Text, Size: theme.Small}).
			AlignSelf(ui.Start).TextColor(theme.TokensOf(c).TextDescription)
	}
	if hidden == 0 {
		if more("收起").Label("收起会话 " + key).Clicked() {
			delete(a.sessionMarks, key)
		}
		return
	}
	if more(fmt.Sprintf("展开其余 %d 个会话", hidden)).Label("展开会话 " + key).Clicked() {
		next := mark + sessionWatermarkBase
		if hidden <= sessionWatermarkBase {
			next = len(items)
		}
		if a.sessionMarks == nil {
			a.sessionMarks = map[string]int{}
		}
		a.sessionMarks[key] = next
	}
}
