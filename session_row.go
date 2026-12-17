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

// relativeTimeParts matches the Harness row clock: under a minute is 刚刚,
// then minutes, hours, days, 30-day months, and 365-day years. The hover
// form adds 前 except for 刚刚. A future timestamp stays in the now bucket.
func relativeTimeParts(at, now time.Time) (compact, hover string) {
	diff := now.Sub(at)
	if diff < 0 {
		diff = 0
	}
	const (
		minute = time.Minute
		hour   = time.Hour
		day    = 24 * time.Hour
	)
	var n int
	var unit string
	switch {
	case diff < minute:
		return "刚刚", "刚刚"
	case diff < hour:
		n, unit = int(diff/minute), "分钟"
	case diff < day:
		n, unit = int(diff/hour), "小时"
	case diff < 30*day:
		n, unit = int(diff/day), "天"
	case diff < 365*day:
		n, unit = int(diff/(30*day)), "个月"
	default:
		n, unit = int(diff/(365*day)), "年"
	}
	compact = fmt.Sprintf("%d%s", n, unit)
	return compact, compact + "前"
}

func sessionCompactStatus(visible string) bool {
	switch visible {
	case "待审批", "计划待审", "待回答":
		return true
	default:
		return false
	}
}

// sessionTrailing is the row's right-hand time. Pending approval, plan
// review, and a question replace that time on the open session; the tooltip
// keeps the hover clock and the live status lines.
func (a *app) sessionTrailing(m *SessionMeta) (visible, tip string) {
	compact, hover := relativeTimeParts(m.UpdatedAt, time.Now())
	lines := []string{hover}
	current := a.ses != nil && a.ses.Meta.ID == m.ID
	if current && !m.Archived {
		switch {
		case a.pending != nil:
			visible = "待审批"
			lines = append(lines, "等待审批")
		case a.planReview:
			visible = "计划待审"
			lines = append(lines, "计划待审")
		case a.asking != nil:
			visible = "待回答"
			lines = append(lines, "等待回答")
		case a.busy:
			visible = compact
			lines = append(lines, "进行中")
		default:
			visible = compact
		}
		if _, running := a.subagentCounts(); running > 0 {
			lines = append(lines, fmt.Sprintf("%d 个子智能体运行中", running))
		}
	} else {
		visible = compact
		if a.sessionBusy(m.ID) {
			lines = append(lines, "进行中")
		}
	}
	if m.Archived {
		lines = append(lines, "已归档")
	}
	return visible, strings.Join(lines, "\n")
}

func sessionDisplayTitle(title string) string {
	if strings.TrimSpace(title) == "" {
		return "未命名"
	}
	return title
}

func (a *app) menuOpen(id string) *bool {
	if a.rowMenu == nil {
		a.rowMenu = map[string]*bool{}
	}
	p, ok := a.rowMenu[id]
	if !ok {
		v := false
		p = &v
		a.rowMenu[id] = p
	}
	return p
}

func (a *app) mutateSession(id string, fn func(*Session)) {
	ses, err := a.store.Open(id)
	if err != nil {
		a.errText = err.Error()
		return
	}
	if ses.Meta.ReadOnly() {
		if ses, err = a.store.Promote(ses); err != nil {
			a.errText = "无法续聊同步会话: " + err.Error()
			return
		}
		if a.ses != nil && a.ses.Meta.ID == id {
			a.ses = ses
		}
	}
	fn(ses)
	ses.Touch()
	if a.ses != nil && a.ses.Meta.ID == id {
		a.ses.Meta.Title = ses.Meta.Title
		a.ses.Meta.Pinned = ses.Meta.Pinned
		a.ses.Meta.Archived = ses.Meta.Archived
	}
	a.refreshSessions()
}

// sbSessionDrag is the value a session row drags onto another row of the
// same section to reorder it.
type sbSessionDrag struct {
	id, key string
	pinned  bool
}

// sbDoubleClick is the longest gap between two clicks on a row that renames it.
const sbDoubleClick = 500 * time.Millisecond

func (a *app) sessionRow(c *ui.Context, m *SessionMeta, key string) {
	title := sessionDisplayTitle(m.Title)
	visible, tip := a.sessionTrailing(m)
	wrap := ui.Box(c.Key(m.ID)).AlignSelf(ui.Stretch)
	if !m.Archived {
		wrap.Drag(sbSessionDrag{id: m.ID, key: key, pinned: m.Pinned})
		if wrap.Dragging() {
			if a.dragID != m.ID {
				a.dragID = m.ID
				a.dragKey = key
				a.dragPinned = m.Pinned
				a.dragOver = ""
			}
			a.dragMoved = true
			a.dragDown = true
		}
	}
	if v, ok := ui.Drop[sbSessionDrag](wrap); ok {
		a.dragID, a.dragKey, a.dragPinned, a.dragMoved = v.id, v.key, v.pinned, true
		a.dragOver = ""
		if v.id != m.ID && v.key == key && v.pinned == m.Pinned {
			_, py, _ := wrap.PointerPosition()
			a.dragHalf = "before"
			if h := wrap.Bounds().H; h > 0 && py >= h/2 {
				a.dragHalf = "after"
			}
			a.dragOver = m.ID
		}
	}
	flag := a.menuOpen(m.ID)
	hovered := wrap.Hovered()
	extra := visible
	if hovered || *flag {
		extra = ""
	}
	overlay.Tooltip(c, wrap, tip, overlay.TooltipProps{Placement: overlay.Right})
	active := ""
	if m.ID == a.selectedID {
		active = m.ID
	}
	var picked string
	wrap.Children(func() {
		picked = display.List(c, display.ListProps{Compact: true, Active: active, Items: []display.ListItem{{
			Key:        m.ID,
			Label:      title,
			Extra:      extra,
			Avatar:     func() { a.sbRowLead(c, m, title, visible) },
			ShowAction: true,
			Actions:    func() { a.sbRowActions(c, m, title, hovered, flag) },
		}}})
	})
	if picked == "" {
		return
	}
	last := ui.Local(wrap, "sbClickAt", func() time.Time { return time.Time{} })
	now := c.Now()
	if !last.IsZero() && now.Sub(*last) < sbDoubleClick {
		*last = time.Time{}
		a.requestSessionRename(m.ID, m.Title)
		return
	}
	*last = now
	if m.Archived && !m.ReadOnly() {
		a.errText = "已归档对话暂时无法查看，请取消归档后查看"
		return
	}
	a.errText = ""
	a.selectedID = m.ID
	a.page = "chat"
	a.focusComposer = 2
}

// sessionStatusDot is the sidebar corner badge: blue while the open session
// is running, yellow while it waits for the user, green only when a finished
// turn is still unread. Read and idle sessions have no dot.
func (a *app) sessionStatusDot(m *SessionMeta) (color ui.Color, ok bool) {
	if m == nil || m.Archived {
		return ui.Color{}, false
	}
	current := a.ses != nil && a.ses.Meta.ID == m.ID
	if current {
		if a.pending != nil || a.planReview || a.asking != nil {
			return ui.Hex("#EAB308"), true
		}
		if a.busy {
			return ui.Hex("#3B82F6"), true
		}
	} else if lr := a.liveRuns[m.ID]; lr != nil {
		if lr.pending != nil || lr.planReview || lr.asking != nil {
			return ui.Hex("#EAB308"), true
		}
		if lr.busy {
			return ui.Hex("#3B82F6"), true
		}
	}
	if m.Unread {
		return ui.Hex("#22C55E"), true
	}
	return ui.Color{}, false
}

// setSessionUnread persists the unread badge used for the green status dot.
func (a *app) setSessionUnread(id string, unread bool) {
	if id == "" {
		return
	}
	for _, m := range a.sessions {
		if m.ID == id {
			m.Unread = unread
			break
		}
	}
	if a.ses != nil && a.ses.Meta.ID == id {
		if a.ses.Meta.Unread == unread {
			return
		}
		a.ses.Meta.Unread = unread
		_ = a.ses.saveMeta()
		return
	}
	ses, err := a.store.Open(id)
	if err != nil {
		return
	}
	if ses.Meta.Unread == unread {
		return
	}
	ses.Meta.Unread = unread
	_ = ses.saveMeta()
}

// sessionBoundToSchedule reports whether any reminder is bound to this session.
func (a *app) sessionBoundToSchedule(id string) bool {
	if a.sched == nil || id == "" {
		return false
	}
	for _, t := range a.sched.List() {
		if t.SessionID == id {
			return true
		}
	}
	return false
}

// sbRowLead is a session row's icon followed by its pinned, schedule and
// archived tags. A status dot sits at the icon's top-left.
func (a *app) sbRowLead(c *ui.Context, m *SessionMeta, title, visible string) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		icon := ui.Box(c).Size(18, 18)
		icon.Children(func() {
			ui.Icon(c, lucide.MessageSquare()).FontSize(16).Label("会话行 " + title)
			if color, ok := a.sessionStatusDot(m); ok {
				ui.Box(c).Absolute().Left(-1).Top(-1).Size(8, 8).Radius(4).
					Background(color).Border(1.5, theme.TokensOf(c).BgContainer).
					Label(sessionDotLabel(color))
			}
		})
		if m.Pinned && !m.Archived {
			display.Tag(c, "已置顶", display.TagProps{Size: theme.Small}).Label("会话已置顶标记")
		}
		if a.sessionBoundToSchedule(m.ID) {
			display.Tag(c, "定时任务", display.TagProps{Size: theme.Small, Color: display.TagProcessing}).
				Label("会话定时任务标记")
		}
		if m.Archived {
			display.Tag(c, "已归档", display.TagProps{Size: theme.Small}).Label("会话已归档标记")
		}
		_ = visible
	})
}

func sessionDotLabel(color ui.Color) string {
	switch color {
	case ui.Hex("#3B82F6"):
		return "会话状态 运行中"
	case ui.Hex("#EAB308"):
		return "会话状态 等待输入"
	default:
		return "会话状态 已结束"
	}
}

// sbRowActions builds a session row's hover controls. The menu trigger stays
// laid out while transparent so its label remains reachable; it has no
// tooltip of its own, leaving the row's time tooltip to show over it.
func (a *app) sbRowActions(c *ui.Context, m *SessionMeta, title string, hovered bool, flag *bool) {
	tools := ui.Row(c).Gap(2).AlignItems(ui.Center)
	if !hovered && !*flag {
		tools.Opacity(0)
	}
	tools.Children(func() {
		pin, pinIcon := "置顶会话", lucide.Pin()
		if m.Pinned {
			pin, pinIcon = "取消置顶", lucide.PinOff()
		}
		arch, archIcon := "归档会话", lucide.Archive()
		if m.Archived {
			arch, archIcon = "取消归档", lucide.ArchiveRestore()
		}
		switch overlay.DropdownMenu(c.Key("menu"), flag, overlay.DropdownMenuProps{Items: []overlay.MenuItem{
			{Key: "pin", Label: pin, Icon: pinIcon},
			{Key: "rename", Label: "重命名", Icon: lucide.PenLine()},
			{Key: "fork", Label: "分叉会话", Icon: lucide.GitFork()},
			{Key: "archive", Label: arch, Icon: archIcon},
			{Divider: true},
			{Key: "copy-id", Label: "复制 Session ID", Icon: lucide.Copy()},
		}}, func(t ui.Element) {
			action.StyleActionIcon(c, t, lucide.Ellipsis(), action.ActionIconProps{Size: theme.Small, Active: *flag}).
				Label("会话菜单 " + title)
		}) {
		case "pin":
			pinned := !m.Pinned
			a.mutateSession(m.ID, func(s *Session) { s.Meta.Pinned = pinned })
		case "rename":
			a.requestSessionRename(m.ID, m.Title)
		case "fork":
			ses, err := a.store.Open(m.ID)
			if err != nil {
				a.errText = "无法分叉会话，请重试"
			} else {
				a.ses = ses
				a.forkSession()
			}
		case "archive":
			a.archiveSession(m)
		case "copy-id":
			a.copiedID = m.ID
			a.errText = "Session ID 已复制"
			a.writeClipboard(m.ID)
		}
	})
}

func (a *app) finishSessionDrag() {
	if a.dragID == "" || a.dragDown {
		return
	}
	if a.dragMoved && a.dragOver != "" && a.dragOver != a.dragID && !a.dragIsNoop() {
		a.moveSession(a.dragKey, a.dragID, a.dragOver, a.dragHalf)
	}
	a.dragID = ""
	a.dragOver = ""
	a.dragMoved = false
}

func (a *app) dragIsNoop() bool {
	var section []string
	for _, g := range a.workspaceGroups() {
		key := a.orderKey(g.workspace)
		if g.workspace == "flat" {
			key = "__flat_session_order__"
		}
		if key != a.dragKey {
			continue
		}
		for _, m := range g.items {
			if m.Pinned == a.dragPinned {
				section = append(section, m.ID)
			}
		}
	}
	sourceIndex := -1
	for i, id := range section {
		if id == a.dragID {
			sourceIndex = i
		}
	}
	if sourceIndex < 0 {
		return true
	}
	without := make([]string, 0, len(section))
	for _, id := range section {
		if id != a.dragID {
			without = append(without, id)
		}
	}
	at := -1
	for i, id := range without {
		if id == a.dragOver {
			at = i
			break
		}
	}
	if at < 0 {
		return true
	}
	if a.dragHalf == "after" {
		at++
	}
	return at == sourceIndex
}

func (a *app) moveSession(key, source, target, half string) {
	if source == "" || target == "" || source == target {
		return
	}
	if a.orderMode() != "manual" {
		a.adoptManualOrder()
		a.cfg.OrderBy = "manual"
	}
	order := append([]string(nil), a.cfg.SessionOrder[key]...)
	next := make([]string, 0, len(order))
	for _, id := range order {
		if id != source {
			next = append(next, id)
		}
	}
	at := -1
	for i, id := range next {
		if id == target {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	if half == "after" {
		at++
	}
	out := make([]string, 0, len(next)+1)
	out = append(out, next[:at]...)
	out = append(out, source)
	out = append(out, next[at:]...)
	if a.cfg.SessionOrder == nil {
		a.cfg.SessionOrder = map[string][]string{}
	}
	a.cfg.SessionOrder[key] = out
	a.cfg.OrderBy = "manual"
	_ = saveConfig(a.cfg, a.cfgPath)
}
