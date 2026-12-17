package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/code"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Trajectory page (v4): toolbar + stack bar, left icon/tint list (no role-name
// tags, single-line rows), right detail drawer with 概述/预览/原始内容/来源.

var trajDetailTabs = []string{"overview", "preview", "raw", "source"}

var trajDetailTabLabels = []string{"概述", "预览", "原始内容", "来源"}

func (a *app) loadTrajectory() {
	if a.ses == nil {
		a.releaseTrajectory()
		return
	}
	page, start, hasMore := a.ses.pageTail(1)
	if start > 0 && !hasMore {
		page = append(a.ses.eventsRange(0, start), page...)
		start = 0
	}
	a.traj = page
	a.trajStart = start
	a.trajEnd = start + len(page)
	a.trajHasOlder = hasMore
	a.trajSession = a.ses.Meta.ID
	a.trajSel = -1
	a.trajScroll.Y = math.MaxFloat32
	if a.trajDetailTab == "" {
		a.trajDetailTab = "overview"
	}
}

func (a *app) loadOlderTrajectory() {
	if a.ses == nil || !a.trajHasOlder {
		return
	}
	page, start, hasMore := a.ses.pageBefore(a.trajStart, 1)
	if len(page) == 0 {
		a.trajHasOlder = false
		return
	}
	if a.trajSel >= 0 {
		a.trajSel += len(page)
	}
	a.traj = append(page, a.traj...)
	a.trajStart = start
	a.trajHasOlder = hasMore
}

func (a *app) releaseTrajectory() {
	a.traj = nil
	a.trajSession = ""
	a.trajStart = 0
	a.trajEnd = 0
	a.trajHasOlder = false
	a.trajSel = -1
	a.trajScroll = ui.ScrollState{}
}

func chatKindColor(kind string) display.TagColor {
	switch kind {
	case "user":
		return display.TagBlue
	case "assistant":
		return display.TagGeekblue
	case "tool", "tool_start":
		return display.TagSuccess
	case "error", "stopped":
		return display.TagError
	case "approval":
		return display.TagWarning
	case "todo":
		return display.TagGeekblue
	case "subagent":
		return display.TagPurple
	default:
		return display.TagGray
	}
}

// trajKindLabel is used in the detail header only — never on list rows.
func trajKindLabel(kind string) string {
	switch kind {
	case "user":
		return "用户"
	case "assistant":
		return "模型"
	case "tool", "tool_start":
		return "工具"
	case "session":
		return "系统"
	case "note", "compact":
		return "上下文"
	case "todo":
		return "待办"
	case "subagent":
		return "子代理"
	case "approval":
		return "批准"
	case "error":
		return "错误"
	case "stopped":
		return "取消"
	default:
		return kind
	}
}

func trajShapeLabel(kind string) string {
	switch kind {
	case "tool", "tool_start":
		return "调用"
	case "session":
		return "提示词"
	case "note", "compact":
		return "消息"
	default:
		return "消息"
	}
}

func eventSummary(ev Event) string {
	switch ev.Kind {
	case "user":
		s, _ := ev.Data["text"].(string)
		return ellipsis(s, 120)
	case "assistant":
		if mm, ok := ev.Data["message"].(map[string]any); ok {
			s, _ := mm["Content"].(string)
			if s == "" {
				s, _ = mm["content"].(string)
			}
			return ellipsis(s, 120)
		}
		return "(模型回复)"
	case "tool_start":
		name, _ := ev.Data["name"].(string)
		return name
	case "tool":
		name, _ := ev.Data["name"].(string)
		r, _ := ev.Data["result"].(string)
		if name == "" {
			return ellipsis(r, 100)
		}
		return name + " → " + ellipsis(r, 80)
	case "todo":
		return "任务清单更新"
	case "subagent":
		d, _ := ev.Data["description"].(string)
		return "子代理：" + d
	case "approval":
		tl, _ := ev.Data["tool"].(string)
		d, _ := ev.Data["decision"].(float64)
		dec := "拒绝"
		if d == 1 {
			dec = "允许"
		}
		if d == 2 {
			dec = "总是允许"
		}
		return tl + " · " + dec
	case "error":
		s, _ := ev.Data["text"].(string)
		return ellipsis(s, 120)
	case "stopped":
		return "用户已取消"
	case "compact":
		return "历史已压缩"
	case "session":
		m, _ := ev.Data["mode"].(string)
		if m == "" {
			return "初始系统提示词"
		}
		return "会话 · 模式 " + m
	case "note":
		s, _ := ev.Data["text"].(string)
		return ellipsis(s, 120)
	}
	return ""
}

func eventPreviewBody(ev Event) string {
	switch ev.Kind {
	case "user", "error", "note":
		s, _ := ev.Data["text"].(string)
		return s
	case "assistant":
		if mm, ok := ev.Data["message"].(map[string]any); ok {
			s, _ := mm["Content"].(string)
			if s == "" {
				s, _ = mm["content"].(string)
			}
			return s
		}
	case "tool":
		name, _ := ev.Data["name"].(string)
		args, _ := ev.Data["args"].(string)
		r, _ := ev.Data["result"].(string)
		var b strings.Builder
		if name != "" {
			fmt.Fprintf(&b, "%s\n", name)
		}
		if args != "" {
			fmt.Fprintf(&b, "参数:\n%s\n", args)
		}
		if r != "" {
			fmt.Fprintf(&b, "结果:\n%s", r)
		}
		return b.String()
	case "tool_start":
		name, _ := ev.Data["name"].(string)
		args, _ := ev.Data["args"].(string)
		return strings.TrimSpace(name + "\n" + args)
	case "session":
		return "初始系统提示词"
	}
	raw, _ := json.MarshalIndent(ev.Data, "", "  ")
	return string(raw)
}

func eventSourceLabel(ev Event) string {
	if s, ok := ev.Data["source"].(string); ok && s != "" {
		return s
	}
	switch ev.Kind {
	case "session":
		return "session"
	case "note", "compact":
		return "context"
	case "tool", "tool_start":
		name, _ := ev.Data["name"].(string)
		if name != "" {
			return name
		}
		return "tool"
	default:
		return ev.Kind
	}
}

func ellipsis(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > n {
		r := []rune(s)
		return string(r[:n]) + "…"
	}
	return s
}

type trajStats struct {
	duration           time.Duration
	rounds, calls      int
	input, model, tool int
}

func trajStatsFromMarks(ses *Session) trajStats {
	var st trajStats
	if ses == nil {
		return st
	}
	marks := ses.eventMarks()
	if len(marks) == 0 {
		return st
	}
	st.duration = marks[len(marks)-1].at.Sub(marks[0].at)
	if st.duration < 0 {
		st.duration = 0
	}
	for _, m := range marks {
		switch m.kind {
		case "user":
			st.rounds++
			st.input++
		case "assistant":
			st.model++
		case "tool", "tool_start":
			st.calls++
			st.tool++
		case "session", "note", "compact":
			st.input++
		}
	}
	return st
}

func computeTrajStats(evs []Event) trajStats {
	var st trajStats
	if len(evs) == 0 {
		return st
	}
	st.duration = evs[len(evs)-1].Time.Sub(evs[0].Time)
	if st.duration < 0 {
		st.duration = 0
	}
	for _, ev := range evs {
		switch ev.Kind {
		case "user":
			st.rounds++
			st.input++
		case "assistant":
			st.model++
		case "tool", "tool_start":
			st.calls++
			st.tool++
		case "session", "note", "compact":
			st.input++
		}
	}
	return st
}

func formatTrajDuration(d time.Duration) string {
	if d <= 0 {
		return "0 毫秒"
	}
	if d < time.Second {
		return fmt.Sprintf("%d 毫秒", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%d秒", int(d.Seconds()))
	}
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	if m < 60 {
		return fmt.Sprintf("%d分%d秒", m, s)
	}
	return fmt.Sprintf("%d时%d分", m/60, m%60)
}

func (a *app) filteredTraj() []int {
	q := strings.ToLower(strings.TrimSpace(a.trajQuery))
	out := make([]int, 0, len(a.traj))
	for i, ev := range a.traj {
		if q == "" {
			out = append(out, i)
			continue
		}
		sum := strings.ToLower(eventSummary(ev) + " " + ev.Kind)
		raw, _ := json.Marshal(ev.Data)
		if strings.Contains(sum, q) || strings.Contains(strings.ToLower(string(raw)), q) {
			out = append(out, i)
		}
	}
	// Newest events first (latest turn at the top).
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func trajIcon(kind string) *ui.SVG {
	switch kind {
	case "user":
		return lucide.User()
	case "assistant":
		return lucide.Sparkles()
	case "tool", "tool_start":
		return lucide.Wrench()
	case "session":
		return lucide.Settings()
	case "note", "compact":
		return lucide.Layers()
	case "error", "stopped":
		return lucide.CircleAlert()
	case "todo":
		return lucide.ListTodo()
	case "subagent":
		return lucide.Bot()
	case "approval":
		return lucide.ShieldCheck()
	default:
		return lucide.Info()
	}
}

func trajIconColor(tk *theme.Tokens, kind string) ui.Color {
	switch kind {
	case "user":
		return tk.Info
	case "assistant":
		return tk.Purple
	case "tool", "tool_start":
		return tk.Success
	case "error", "stopped":
		return tk.Error
	case "note", "compact", "todo":
		return tk.Success
	default:
		return tk.TextTertiary
	}
}

func trajRowTint(kind string) ui.Color {
	switch kind {
	case "user":
		return ui.RGBA(22, 119, 255, 0.06)
	case "assistant":
		return ui.RGBA(114, 46, 209, 0.06)
	case "tool", "tool_start":
		return ui.RGBA(82, 196, 26, 0.07)
	case "note", "compact":
		return ui.RGBA(19, 194, 194, 0.07)
	case "error", "stopped":
		return ui.RGBA(255, 77, 79, 0.06)
	case "session":
		return ui.RGBA(0, 0, 0, 0.03)
	default:
		return ui.RGBA(0, 0, 0, 0.02)
	}
}

func (a *app) trajectoryView(c *ui.Context) {
	tk := theme.TokensOf(c)
	if a.ses != nil {
		if a.trajSession != a.ses.Meta.ID || a.traj == nil {
			a.loadTrajectory()
		} else if n := a.ses.EventCount(); n > a.trajEnd {
			a.traj = append(a.traj, a.ses.eventsRange(a.trajEnd, n)...)
			a.trajEnd = n
		}
		if a.trajHasOlder && a.trajScroll.MaxY > 24 && a.trajScroll.Y <= 1 {
			a.loadOlderTrajectory()
		}
	}
	stats := trajStatsFromMarks(a.ses)
	idx := a.filteredTraj()
	if a.trajSel >= 0 {
		keep := false
		for _, i := range idx {
			if i == a.trajSel {
				keep = true
				break
			}
		}
		if !keep {
			a.trajSel = -1
		}
	}
	turnOf := map[int]int{}
	turn := 0
	for i, ev := range a.traj {
		if ev.Kind == "user" {
			turn++
			turnOf[i] = turn
		}
	}
	ui.Column(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Padding(10, 16).BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				display.Icon(c, lucide.Clock(), display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
				display.Text(c, "时长 "+formatTrajDuration(stats.duration), display.TextProps{Type: display.TextSecondary, FontSize: 12})
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				display.Icon(c, lucide.RotateCw(), display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
				display.Text(c, fmt.Sprintf("轮次 %d", stats.rounds), display.TextProps{Type: display.TextSecondary, FontSize: 12})
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				display.Icon(c, lucide.Wrench(), display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
				display.Text(c, fmt.Sprintf("调用 %d", stats.calls), display.TextProps{Type: display.TextSecondary, FontSize: 12})
			})
			ui.Spacer(c)
			field.SearchBar(c, &a.trajQuery, field.SearchBarProps{
				Placeholder: "搜索",
				Variant:     field.InputFilled,
			}).Width(200).Label("搜索轨迹")
		})
		a.trajStackBar(c, stats)
		ui.Row(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.trajListPane(c, idx, turnOf)
			if a.trajSel >= 0 && a.trajSel < len(a.traj) {
				ui.Column(c).Width(1).FillHeight().Background(tk.BorderSecondary).Shrink(0)
				a.trajDetailPane(c, turnOf)
			}
		})
	})
}

func (a *app) trajListPane(c *ui.Context, idx []int, turnOf map[int]int) {
	tk := theme.TokensOf(c)
	ui.Column(c).FillWidth().FillHeight().Grow(1).Basis(0).MinWidth(0).MinHeight(0).Children(func() {
		if len(a.traj) == 0 {
			display.Empty(c, display.EmptyProps{Icon: lucide.Activity(), Title: "轨迹为空", Description: "一切模型看到的东西都会记录在这里（只增不改）"}).Margin(ui.Auto)
			return
		}
		if len(idx) == 0 {
			display.Empty(c, display.EmptyProps{Icon: lucide.Search(), Title: "无匹配事件", Description: "试试别的关键词"}).Margin(ui.Auto)
			return
		}
		ui.Scroll(c).FillWidth().Grow(1).Basis(0).MinHeight(0).Padding(8, 0, 12, 0).TrackScroll(&a.trajScroll).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				if a.trajHasOlder {
					ui.Row(c).Justify(ui.Center).Padding(4, 0).Children(func() {
						if action.Button(c, "加载更早", action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
							a.loadOlderTrajectory()
						}
					})
				}
				for _, i := range idx {
					ev := a.traj[i]
					selected := a.trajSel == i
					ui.Column(c.Key(i)).Gap(4).Children(func() {
						if n, ok := turnOf[i]; ok {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(2, 12, 0, 12).Children(func() {
								ui.Column(c).Width(7).Height(7).Radius(4).Background(tk.Error).Shrink(0)
								display.Text(c, fmt.Sprintf("第%d轮", n), display.TextProps{Strong: true, FontSize: 12})
							})
						}
						bg := trajRowTint(ev.Kind)
						if selected {
							bg = ui.RGBA(0, 0, 0, 0.06)
						}
						sum := eventSummary(ev)
						rowEl := ui.Row(c).Gap(10).AlignItems(ui.Center).Height(36).Padding(0, 12).
							Background(bg).Cursor(ui.CursorPointer).Label(sum)
						if selected {
							rowEl.BorderWidth(0, 0, 0, 3).BorderColor(tk.Info)
						}
						rowEl.Children(func() {
							display.Icon(c, trajIcon(ev.Kind), display.IconProps{Size: display.IconSmall}).
								TextColor(trajIconColor(tk, ev.Kind)).Shrink(0)
							display.Text(c, sum, display.TextProps{FontSize: 13, Rows: 1}).
								Grow(1).MinWidth(0)
						})
						if rowEl.Clicked() {
							a.trajSel = i
							if a.trajDetailTab == "" {
								a.trajDetailTab = "overview"
							}
						}
					})
				}
			})
		})
	})
}

func (a *app) trajDetailPane(c *ui.Context, turnOf map[int]int) {
	ev := a.traj[a.trajSel]
	turn := 0
	for i := 0; i <= a.trajSel; i++ {
		if n, ok := turnOf[i]; ok {
			turn = n
		}
	}
	if turn == 0 {
		turn = 1
	}
	ui.Column(c).Width(420).MaxWidth(480).FillHeight().Shrink(0).Padding(12, 14).Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			display.Tag(c, trajKindLabel(ev.Kind), display.TagProps{Color: chatKindColor(ev.Kind), Size: theme.Small})
			display.Tag(c, fmt.Sprintf("第 %d 轮", turn), display.TagProps{Size: theme.Small})
			display.Tag(c, trajShapeLabel(ev.Kind), display.TagProps{Size: theme.Small})
			ui.Spacer(c)
			if action.ActionIcon(c, lucide.X(), action.ActionIconProps{Size: theme.Small, Title: "关闭详情"}).Clicked() {
				a.trajSel = -1
			}
		})
		current := 0
		for i, id := range trajDetailTabs {
			if a.trajDetailTab == id {
				current = i
			}
		}
		picked := current
		action.Segmented(c, &picked, trajDetailTabLabels, action.SegmentedProps{Size: theme.Small})
		if picked != current {
			a.trajDetailTab = trajDetailTabs[picked]
		}
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).Gap(12).Padding(4, 0).Children(func() {
				switch a.trajDetailTab {
				case "preview":
					body := eventPreviewBody(ev)
					if body == "" {
						body = "（无预览内容）"
					}
					display.Text(c, body, display.TextProps{FontSize: 13}).Selectable()
				case "raw":
					raw, _ := json.MarshalIndent(ev, "", "  ")
					code.Highlighter(c, string(raw), code.HighlighterProps{Language: "json", Variant: code.Filled, Wrap: true, FontSize: 11})
				case "source":
					display.Text(c, "来源", display.TextProps{Type: display.TextSecondary, FontSize: 12})
					display.Text(c, eventSourceLabel(ev), display.TextProps{FontSize: 13}).Selectable()
					display.Text(c, "类型", display.TextProps{Type: display.TextSecondary, FontSize: 12})
					display.Text(c, ev.Kind, display.TextProps{FontSize: 13})
				default: // overview
					a.trajOverview(c, ev)
				}
			})
		})
	})
}

func (a *app) trajOverview(c *ui.Context, ev Event) {
	tk := theme.TokensOf(c)
	meta := func(k, v string) {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			display.Text(c, k, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Width(48)
			display.Text(c, v, display.TextProps{FontSize: 13}).Grow(1).MinWidth(0)
		})
	}
	meta("来源", eventSourceLabel(ev))
	status := "已完成"
	if ev.Kind == "error" {
		status = "失败"
	}
	if ev.Kind == "stopped" {
		status = "已取消"
	}
	meta("状态", status)
	meta("时长", "0 毫秒")
	meta("时间", ev.Time.Format("15:04:05.000"))
	ui.Column(c).Gap(6).Padding(8, 0, 0, 0).Children(func() {
		display.Text(c, "预览", display.TextProps{Strong: true, FontSize: 13}).TextColor(tk.TextSecondary)
		body := eventPreviewBody(ev)
		if body == "" {
			body = eventSummary(ev)
		}
		display.Text(c, body, display.TextProps{FontSize: 13, Rows: 16}).Selectable()
	})
}

func (a *app) trajStackBar(c *ui.Context, st trajStats) {
	tk := theme.TokensOf(c)
	seg := func(label string, n int, color ui.Color) {
		g := float32(n)
		if g < 1 {
			g = 0.15
		}
		ui.Column(c).Grow(g).Basis(0).MinWidth(0).Height(28).Radius(4).Background(color).
			Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			display.Text(c, label, display.TextProps{FontSize: 11, Strong: true}).TextColor(tk.TextLightSolid)
		})
	}
	ui.Row(c).Gap(4).Padding(8, 16, 4, 16).Children(func() {
		seg("输入", st.input, tk.TextTertiary)
		seg("模型", st.model, tk.Info)
		seg("工具", st.tool, tk.Success)
	})
}
