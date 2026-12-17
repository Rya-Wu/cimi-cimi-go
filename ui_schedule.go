package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"mygo-harness/internal/agent"
	"mygo-harness/internal/llm"
)

// schedBGJob is a due reminder that still needs an agent turn after the
// user event was written (other session, or foreground busy).
type schedBGJob struct {
	sessionID   string
	text        string
	scheduleID  string
	deliveredAt string
}

var schedWeekdayLabels = []string{"一", "二", "三", "四", "五", "六", "日"}

func (a *app) openSchedulePage() {
	a.selectedID = "page:schedule"
	a.page = "schedule"
	a.schedSelected = ""
	a.schedDetailTab = 0
	a.schedConfirmDel = false
	a.schedCreateOpen = false
	a.schedEditingID = ""
	a.schedCreateErr = ""
}

func (a *app) newScheduleTask() {
	a.resetScheduleCreateForm()
	a.schedEditingID = ""
	a.schedCreateOpen = true
}

func (a *app) resetScheduleCreateForm() {
	a.schedCreateErr = ""
	a.schedNewTitle = ""
	a.schedNewPrompt = ""
	a.schedNewKind = 0
	a.schedNewAt = time.Now().Add(24 * time.Hour).Truncate(time.Minute).Format("2006-01-02 15:04")
	a.schedNewTime = "09:00"
	a.schedNewEvery = "60"
	a.schedNewEveryUnit = 0
	a.schedNewWeekdays = [7]bool{true, false, false, false, false, false, false}
	a.schedNewSession = a.defaultScheduleSessionID()
}

func clockHHMM(clock string) string {
	clock = strings.TrimSpace(clock)
	if clock == "" {
		return "09:00"
	}
	parts := strings.Split(clock, ":")
	if len(parts) >= 2 {
		return parts[0] + ":" + parts[1]
	}
	return clock
}

// openScheduleEdit prefills the shared create/edit modal from an active task.
func (a *app) openScheduleEdit(t ScheduleTask) {
	a.schedCreateErr = ""
	a.schedEditingID = t.ID
	a.schedNewTitle = t.Title
	a.schedNewPrompt = t.Prompt
	a.schedNewSession = t.SessionID
	a.schedNewAt = time.Now().Add(24 * time.Hour).Truncate(time.Minute).Format("2006-01-02 15:04")
	a.schedNewTime = "09:00"
	a.schedNewEvery = "60"
	a.schedNewEveryUnit = 0
	a.schedNewWeekdays = [7]bool{}
	switch t.Kind {
	case "daily":
		a.schedNewKind = 1
		a.schedNewTime = clockHHMM(t.Time)
	case "workdays":
		a.schedNewKind = 2
		a.schedNewTime = clockHHMM(t.Time)
	case "weekly":
		a.schedNewKind = 3
		a.schedNewTime = clockHHMM(t.Time)
		for _, d := range t.Weekdays {
			if d >= 1 && d <= 7 {
				a.schedNewWeekdays[d-1] = true
			}
		}
	case "every":
		a.schedNewKind = 4
		sec := t.EverySeconds
		switch {
		case sec >= 86400 && sec%86400 == 0:
			a.schedNewEvery = strconv.Itoa(sec / 86400)
			a.schedNewEveryUnit = 2
		case sec >= 3600 && sec%3600 == 0:
			a.schedNewEvery = strconv.Itoa(sec / 3600)
			a.schedNewEveryUnit = 1
		default:
			mins := sec / 60
			if mins < 1 {
				mins = 1
			}
			a.schedNewEvery = strconv.Itoa(mins)
			a.schedNewEveryUnit = 0
		}
	default:
		a.schedNewKind = 0
		if parsed, err := time.Parse(time.RFC3339, t.ScheduledAt); err == nil {
			a.schedNewAt = parsed.In(time.Local).Format("2006-01-02 15:04")
		}
	}
	a.schedCreateOpen = true
}

func (a *app) defaultScheduleSessionID() string {
	if a.ses != nil && !a.ses.Meta.Archived && !strings.HasPrefix(a.selectedID, "page:") {
		return a.ses.Meta.ID
	}
	for _, m := range a.store.List() {
		if !m.Archived {
			return m.ID
		}
	}
	return ""
}

func (a *app) scheduleView(c *ui.Context) {
	if a.sched == nil {
		display.Empty(c, display.EmptyProps{Icon: lucide.Clock(), Title: "定时任务不可用"})
		return
	}
	now := time.Now()
	tasks := a.filterScheduleTasks(now)
	tk := theme.TokensOf(c)
	selected, hasSel := a.sched.Get(a.schedSelected)
	if !hasSel {
		a.schedSelected = ""
	}

	ui.Row(c).Fill().Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Children(func() {
			a.scheduleListPane(c, tasks, now, hasSel && selected.ID != "")
		})
		if hasSel {
			ui.Column(c).Width(380).Shrink(0).FillHeight().
				BorderWidth(0, 0, 0, 1).BorderColor(tk.BorderSecondary).Children(func() {
				a.scheduleDetailPane(c, selected, now)
			})
		}
	})
	a.scheduleCreateModal(c)
	if feedback.Modal(c, &a.schedConfirmDel, feedback.ModalProps{
		Title: "删除定时任务？", OkText: "删除", CancelText: "取消", Width: 420,
	}, func() {
		display.Text(c, "将停止后续投递并删除运行记录，无法恢复。原会话不会被删除。", display.TextProps{Type: display.TextSecondary})
	}) {
		a.schedConfirmDel = false
		if a.sched.Delete(a.schedSelected) {
			a.note("已删除定时任务")
			a.schedSelected = ""
		} else {
			a.errText = "删除失败：任务可能已不存在"
		}
	}
}

func (a *app) filterScheduleTasks(now time.Time) []ScheduleTask {
	_ = now
	q := strings.ToLower(strings.TrimSpace(a.schedQuery))
	var out []ScheduleTask
	for _, t := range a.sched.List() {
		switch a.schedFilter {
		case 1: // 已开启
			if t.Status != "active" {
				continue
			}
		case 2: // 已结束
			if t.Status != "inactive" {
				continue
			}
		}
		if q != "" {
			blob := strings.ToLower(t.Title + " " + t.Prompt + " " + t.SessionID + " " + t.ID)
			if !strings.Contains(blob, q) {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

func (a *app) scheduleListPane(c *ui.Context, tasks []ScheduleTask, now time.Time, hasDetails bool) {
	tk := theme.TokensOf(c)
	_ = hasDetails
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Shrink(0).Gap(10).Padding(16, 24, 12).BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				display.Text(c, "定时任务", display.TextProps{Heading: 4})
				ui.Spacer(c)
				if action.Button(c, "新建", action.ButtonProps{Variant: action.Primary, Size: theme.Small}).
					Label("新建定时任务").Clicked() {
					a.newScheduleTask()
				}
			})
			prev := a.schedFilter
			action.Segmented(c, &a.schedFilter, []string{"全部", "已开启", "已结束"}, action.SegmentedProps{Size: theme.Small})
			if a.schedFilter != prev {
				a.schedSelected = ""
			}
			field.SearchBar(c, &a.schedQuery, field.SearchBarProps{Placeholder: "搜索定时任务", Variant: field.InputFilled})
		})

		if len(tasks) == 0 {
			ui.Column(c).Grow(1).Basis(0).Padding(24).Children(func() {
				title, desc := "还没有定时任务", "点击新建手动创建，或在会话中让 Agent 创建"
				switch {
				case a.schedFilter == 2 && strings.TrimSpace(a.schedQuery) == "":
					title, desc = "没有已结束的定时任务", "已结束的一次性任务会出现在这里"
				case len(a.sched.List()) > 0:
					title, desc = "没有匹配的定时任务", "试试其他关键词或筛选条件"
				}
				display.Empty(c, display.EmptyProps{
					Icon: lucide.Clock(), Title: title, Description: desc,
				})
				if len(a.sched.List()) == 0 {
					ui.Row(c).Justify(ui.Center).Padding(12, 0).Children(func() {
						if action.Button(c, "新建定时任务", action.ButtonProps{Variant: action.Primary}).Clicked() {
							a.newScheduleTask()
						}
					})
				}
			})
			return
		}

		ui.List(c, &a.schedList, len(tasks), func(i int) {
			t := tasks[i]
			active := a.schedSelected == t.ID
			ui.Column(c.Key(t.ID)).Padding(4, 16).Children(func() {
				row := ui.Row(c).Gap(10).Padding(10, 12).AlignItems(ui.Center).
					Radius(tk.BorderRadiusLG).Cursor(ui.CursorPointer)
				if active {
					row.Background(tk.FillTertiary)
				}
				row.Children(func() {
					display.Icon(c, lucide.Clock(), display.IconProps{Size: display.IconSmall}).TextColor(tk.TextTertiary)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
						display.Text(c, t.Title, display.TextProps{Strong: true})
						display.Text(c, scheduleFrequency(t)+" · 下次计划时间："+formatNextRunShort(t.ScheduledAt, now),
							display.TextProps{Type: display.TextSecondary, FontSize: 12})
					})
					if t.Status == "active" {
						run := action.Button(c.Key("sched-run-"+t.ID), "立即执行", action.ButtonProps{Size: theme.Small})
						if run.Clicked() {
							a.runScheduleNow(t)
						}
					}
					a.scheduleRowMenu(c, t)
				})
				if row.Clicked() {
					a.schedSelected = t.ID
					a.schedDetailTab = 0
					a.schedConfirmDel = false
				}
			})
		}).Grow(1).Basis(0).Padding(4, 8, 16)
	})
}

func (a *app) scheduleDetailPane(c *ui.Context, t ScheduleTask, now time.Time) {
	tk := theme.TokensOf(c)
	ui.Column(c).Fill().Padding(16, 16, 12).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			display.Text(c, "任务详情", display.TextProps{Strong: true})
			ui.Spacer(c)
			if action.ActionIcon(c, lucide.X(), action.ActionIconProps{Size: theme.Small, Title: "关闭详情"}).Clicked() {
				a.schedSelected = ""
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			display.Text(c, t.Title, display.TextProps{Heading: 5})
			status := "已开启"
			color := display.TagSuccess
			if t.Status != "active" {
				status = "已结束"
				color = display.TagGray
			}
			display.Tag(c, status, display.TagProps{Size: theme.Small, Color: color})
		})

		action.Segmented(c, &a.schedDetailTab, []string{"规则", "任务运行记录"}, action.SegmentedProps{Size: theme.Small})

		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				if a.schedDetailTab == 0 {
					a.scheduleRuleFields(c, t, now)
				} else {
					a.scheduleHistoryFields(c, t)
				}
			})
		})

		ui.Row(c).Gap(8).Children(func() {
			if t.Status == "active" {
				if action.Button(c, "编辑", action.ButtonProps{Size: theme.Small}).Clicked() {
					a.openScheduleEdit(t)
				}
			}
			if action.Button(c, "删除", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.schedConfirmDel = true
			}
		})
	})
	_ = tk
}

func (a *app) scheduleRuleFields(c *ui.Context, t ScheduleTask, now time.Time) {
	fieldBlock := func(label, value string) {
		ui.Column(c).Gap(4).Children(func() {
			display.Text(c, label, display.TextProps{Type: display.TextSecondary, FontSize: 12})
			display.Text(c, value, display.TextProps{})
		})
	}
	fieldBlock("定时任务内容", t.Prompt)
	fieldBlock("提醒频率", scheduleFrequency(t))
	fieldBlock("下次计划时间", formatNextRun(t.ScheduledAt, now))

	ui.Column(c).Gap(4).Children(func() {
		display.Text(c, "关联会话", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		label := t.SessionID
		meta := a.findSessionMeta(t.SessionID)
		disabled := meta == nil || meta.Archived
		if meta != nil {
			label = sessionDisplayTitle(meta.Title)
		}
		btn := action.Button(c, label, action.ButtonProps{Variant: action.Link, Size: theme.Small})
		if disabled {
			btn.Disabled(true)
		}
		if btn.Clicked() && meta != nil && !meta.Archived {
			a.selectedID = meta.ID
			a.page = "chat"
			a.focusComposer = 2
		}
		if meta == nil {
			display.Text(c, "原会话当前不可用", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		} else if meta.Archived {
			display.Text(c, "原会话已归档", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		}
	})
}

func (a *app) scheduleRowMenu(c *ui.Context, t ScheduleTask) {
	flag := a.menuOpen("sched:" + t.ID)
	items := []overlay.MenuItem{}
	if t.Status == "active" {
		items = append(items, overlay.MenuItem{Key: "edit", Label: "编辑", Icon: lucide.PenLine()})
	}
	items = append(items, overlay.MenuItem{Key: "delete", Label: "删除", Icon: lucide.Trash2()})
	switch overlay.DropdownMenu(c.Key("sched-menu-"+t.ID), flag, overlay.DropdownMenuProps{Items: items}, func(el ui.Element) {
		action.StyleActionIcon(c, el, lucide.EllipsisVertical(), action.ActionIconProps{
			Size: theme.Small, Active: *flag,
		}).Label("任务菜单 " + t.Title)
	}) {
	case "edit":
		a.schedSelected = t.ID
		a.openScheduleEdit(t)
	case "delete":
		a.schedSelected = t.ID
		a.schedConfirmDel = true
	}
}

func (a *app) scheduleHistoryFields(c *ui.Context, t ScheduleTask) {
	if len(t.History) == 0 {
		display.Empty(c, display.EmptyProps{
			Icon: lucide.Clock(), Title: "暂无任务运行记录",
			Description: "投递成功后会出现在这里",
		})
		return
	}
	tk := theme.TokensOf(c)
	for i, h := range t.History {
		rec := h
		row := ui.Column(c.Key(fmt.Sprintf("%d-%s", i, rec.DeliveredAt))).Gap(2).Padding(8, 10).
			Radius(tk.BorderRadiusLG).Cursor(ui.CursorPointer)
		row.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				display.Icon(c, lucide.Clock(), display.IconProps{Size: display.IconSmall})
				when := rec.DeliveredAt
				if parsed, err := time.Parse(time.RFC3339, rec.DeliveredAt); err == nil {
					when = parsed.In(time.Local).Format("2006-01-02 15:04:05")
				}
				display.Text(c, when, display.TextProps{FontSize: 12})
			})
			if strings.TrimSpace(rec.Prompt) != "" {
				display.Text(c, rec.Prompt, display.TextProps{Type: display.TextSecondary, FontSize: 12})
			}
		})
		if row.Clicked() {
			a.jumpToScheduleDelivery(t, rec)
		}
	}
}

func scheduleDeliveryNeedle(title, prompt string) string {
	prompt = strings.TrimSpace(prompt)
	title = strings.TrimSpace(title)
	if title != "" {
		return "【定时任务：" + title + "】\n" + prompt
	}
	return prompt
}

// jumpToScheduleDelivery opens the bound Session and scrolls to that delivery's user message.
func (a *app) jumpToScheduleDelivery(t ScheduleTask, rec ScheduleDelivery) {
	meta := a.findSessionMeta(t.SessionID)
	if meta == nil {
		a.errText = "原会话当前不可用"
		return
	}
	if meta.Archived {
		a.errText = "原会话已归档，请取消归档后再查看"
		return
	}
	a.schedJump = &scheduleJumpTarget{
		sessionID:   t.SessionID,
		scheduleID:  t.ID,
		deliveredAt: rec.DeliveredAt,
		needle:      scheduleDeliveryNeedle(t.Title, rec.Prompt),
	}
	a.selectedID = t.SessionID
	a.page = "chat"
	if a.loadedID != t.SessionID {
		a.loadSession(t.SessionID)
	}
	a.applyScheduleJump()
}

func (a *app) msgMatchesScheduleJump(m *uiMsg, j *scheduleJumpTarget) bool {
	if m == nil || m.role != "user" || j == nil {
		return false
	}
	if j.scheduleID != "" && m.scheduleID == j.scheduleID {
		if j.deliveredAt == "" || m.scheduleDeliveredAt == "" || m.scheduleDeliveredAt == j.deliveredAt {
			return true
		}
	}
	if j.needle != "" && (m.text == j.needle || strings.Contains(m.text, j.needle)) {
		return true
	}
	return false
}

func (a *app) applyScheduleJump() {
	if a.schedJump == nil || a.ses == nil || a.ses.Meta.ID != a.schedJump.sessionID {
		return
	}
	j := a.schedJump
	found := false
	for _, m := range a.msgs {
		if a.msgMatchesScheduleJump(m, j) {
			found = true
			break
		}
	}
	if !found {
		// Widen beyond the chat window so older deliveries remain reachable.
		a.msgs = nil
		a.nextID = 0
		a.list = ui.ListState{}
		a.hasOlder = false
		a.eventStart = 0
		for _, ev := range a.ses.Events() {
			a.applyEvent(&a.msgs, ev)
		}
	}
	rows := a.chatRows()
	for i, r := range rows {
		if r.msg != nil && a.msgMatchesScheduleJump(r.msg, j) {
			a.list.FollowEnd = false
			a.list.ScrollTo(i, ui.Center)
			a.schedHighlightID = r.msg.id
			a.schedJump = nil
			a.note("已定位到该次投递")
			return
		}
	}
	a.schedJump = nil
	a.errText = "未找到该次投递对应的会话消息"
}

func (a *app) scheduleCreateModal(c *ui.Context) {
	title, okText := "新建定时任务", "创建"
	if a.schedEditingID != "" {
		title, okText = "编辑定时任务", "保存"
	}
	ok := feedback.Modal(c, &a.schedCreateOpen, feedback.ModalProps{
		Title: title, OkText: okText, CancelText: "取消", Width: 520,
	}, func() {
		ui.Column(c).Gap(12).Children(func() {
			if a.schedCreateErr != "" {
				feedback.Alert(c, a.schedCreateErr, feedback.AlertProps{Type: feedback.Error})
			}
			ui.Column(c).Gap(4).Children(func() {
				display.Text(c, "任务名称", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				field.Input(c, &a.schedNewTitle, field.InputProps{Placeholder: "例如：每早检查构建状态"})
			})
			ui.Column(c).Gap(4).Children(func() {
				display.Text(c, "定时任务内容", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				field.TextArea(c, &a.schedNewPrompt, field.TextAreaProps{
					Placeholder: "到期时投递到关联会话的内容", MinRows: 3, MaxRows: 6,
				})
			})
			ui.Column(c).Gap(4).Children(func() {
				display.Text(c, "提醒频率", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				action.Segmented(c, &a.schedNewKind, []string{"一次性", "每天", "工作日", "每周", "固定间隔"}, action.SegmentedProps{Size: theme.Small})
			})
			switch a.schedNewKind {
			case 0:
				ui.Column(c).Gap(4).Children(func() {
					display.Text(c, "执行时间", display.TextProps{Type: display.TextSecondary, FontSize: 12})
					field.Input(c, &a.schedNewAt, field.InputProps{Placeholder: "2026-11-24 09:00"})
				})
			case 1:
				ui.Column(c).Gap(4).Children(func() {
					display.Text(c, "每天时间", display.TextProps{Type: display.TextSecondary, FontSize: 12})
					field.Input(c, &a.schedNewTime, field.InputProps{Placeholder: "09:00"})
				})
			case 2:
				ui.Column(c).Gap(4).Children(func() {
					display.Text(c, "工作日时间", display.TextProps{Type: display.TextSecondary, FontSize: 12})
					field.Input(c, &a.schedNewTime, field.InputProps{Placeholder: "09:00"})
				})
				display.Text(c, "周一至周五自动触发", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			case 3:
				ui.Column(c).Gap(4).Children(func() {
					display.Text(c, "每周时间", display.TextProps{Type: display.TextSecondary, FontSize: 12})
					field.Input(c, &a.schedNewTime, field.InputProps{Placeholder: "18:00"})
				})
				ui.Column(c).Gap(4).Children(func() {
					display.Text(c, "星期", display.TextProps{Type: display.TextSecondary, FontSize: 12})
					ui.Row(c).Gap(8).Wrap().Children(func() {
						for i, label := range schedWeekdayLabels {
							choice.Checkbox(c.Key(i), &a.schedNewWeekdays[i], "周"+label, choice.CheckboxProps{})
						}
					})
				})
			default:
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
						display.Text(c, "间隔", display.TextProps{Type: display.TextSecondary, FontSize: 12})
						field.Input(c, &a.schedNewEvery, field.InputProps{Placeholder: "60"})
					})
					ui.Column(c).Gap(4).Children(func() {
						display.Text(c, "单位", display.TextProps{Type: display.TextSecondary, FontSize: 12})
						action.Segmented(c, &a.schedNewEveryUnit, []string{"分钟", "小时", "天"}, action.SegmentedProps{Size: theme.Small})
					})
				})
			}
			ui.Column(c).Gap(4).Children(func() {
				display.Text(c, "关联会话", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				opts := a.scheduleSessionOptions(a.schedNewSession)
				if len(opts) == 0 {
					display.Text(c, "尚无可用会话，创建时会自动新建一个", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				} else {
					field.Select(c, &a.schedNewSession, field.SelectProps{
						Placeholder: "选择关联会话",
						Options:     opts,
						Size:        theme.Small,
					})
				}
			})
		})
	})
	if !ok {
		if !a.schedCreateOpen {
			a.schedEditingID = ""
			a.schedCreateErr = ""
		}
		return
	}
	task, err := a.submitScheduleCreate()
	if err != nil {
		a.schedCreateErr = err.Error()
		a.schedCreateOpen = true
		return
	}
	editing := a.schedEditingID != ""
	a.schedCreateOpen = false
	a.schedCreateErr = ""
	a.schedEditingID = ""
	a.schedSelected = task.ID
	a.schedDetailTab = 0
	if editing {
		a.note("已更新定时任务：" + task.Title)
	} else {
		a.note("已创建定时任务：" + task.Title)
	}
}

func (a *app) scheduleSessionOptions(current string) []field.SelectOption {
	var opts []field.SelectOption
	seen := map[string]bool{}
	add := func(m *SessionMeta) {
		if m == nil || seen[m.ID] {
			return
		}
		seen[m.ID] = true
		label := sessionDisplayTitle(m.Title)
		if m.Archived {
			label += "（已归档）"
		}
		opts = append(opts, field.SelectOption{Value: m.ID, Label: label})
	}
	if current != "" {
		add(a.findSessionMeta(current))
	}
	for _, m := range a.store.List() {
		if m.Archived {
			continue
		}
		add(m)
	}
	return opts
}

func (a *app) submitScheduleCreate() (ScheduleTask, error) {
	prompt := strings.TrimSpace(a.schedNewPrompt)
	if prompt == "" {
		return ScheduleTask{}, fmt.Errorf("请填写定时任务内容")
	}
	sessionID := strings.TrimSpace(a.schedNewSession)
	if sessionID == "" {
		id, err := a.ensureScheduleSession()
		if err != nil {
			return ScheduleTask{}, err
		}
		sessionID = id
	} else if a.findSessionMeta(sessionID) == nil {
		return ScheduleTask{}, fmt.Errorf("关联会话不存在或已不可用")
	}

	kind, opts, err := a.scheduleCreateOptsFromForm()
	if err != nil {
		return ScheduleTask{}, err
	}
	if a.schedEditingID != "" {
		return a.sched.Update(a.schedEditingID, sessionID, a.schedNewTitle, prompt, kind, opts)
	}
	return a.sched.Create(sessionID, a.schedNewTitle, prompt, kind, opts)
}

func (a *app) ensureScheduleSession() (string, error) {
	ws := a.currentWorkspace()
	if ws == "" {
		return "", fmt.Errorf("请先选择工作区")
	}
	ses, err := a.store.New(ws, a.cfg.Mode, "定时任务")
	if err != nil {
		return "", fmt.Errorf("创建关联会话失败: %w", err)
	}
	ses.AppendEvent("session", map[string]any{"mode": ses.Meta.Mode, "workspace": ses.Meta.Workspace})
	a.refreshSessions()
	return ses.Meta.ID, nil
}

func (a *app) scheduleCreateOptsFromForm() (string, scheduleCreateOpts, error) {
	zone := systemZone()
	switch a.schedNewKind {
	case 0:
		at := strings.TrimSpace(a.schedNewAt)
		if at == "" {
			return "", scheduleCreateOpts{}, fmt.Errorf("请填写执行时间")
		}
		return "at", scheduleCreateOpts{At: at, TimeZone: zone}, nil
	case 1:
		clock := strings.TrimSpace(a.schedNewTime)
		if clock == "" {
			return "", scheduleCreateOpts{}, fmt.Errorf("请填写每天时间")
		}
		return "daily", scheduleCreateOpts{Time: clock, TimeZone: zone}, nil
	case 2:
		clock := strings.TrimSpace(a.schedNewTime)
		if clock == "" {
			return "", scheduleCreateOpts{}, fmt.Errorf("请填写工作日时间")
		}
		return "workdays", scheduleCreateOpts{Time: clock, TimeZone: zone}, nil
	case 3:
		clock := strings.TrimSpace(a.schedNewTime)
		if clock == "" {
			return "", scheduleCreateOpts{}, fmt.Errorf("请填写每周时间")
		}
		var days []int
		for i, on := range a.schedNewWeekdays {
			if on {
				days = append(days, i+1)
			}
		}
		if len(days) == 0 {
			return "", scheduleCreateOpts{}, fmt.Errorf("请至少选择一个星期")
		}
		return "weekly", scheduleCreateOpts{Time: clock, TimeZone: zone, Weekdays: days}, nil
	default:
		n, err := strconv.Atoi(strings.TrimSpace(a.schedNewEvery))
		if err != nil || n < 1 {
			return "", scheduleCreateOpts{}, fmt.Errorf("间隔必须是正整数")
		}
		sec := n * 60
		switch a.schedNewEveryUnit {
		case 1:
			sec = n * 3600
		case 2:
			sec = n * 86400
		}
		if sec < 60 {
			return "", scheduleCreateOpts{}, fmt.Errorf("固定间隔至少 1 分钟")
		}
		return "every", scheduleCreateOpts{EverySeconds: sec}, nil
	}
}

func (a *app) findSessionMeta(id string) *SessionMeta {
	for _, m := range a.store.List() {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// deliverDueSchedules writes due reminders into their Sessions. Safe to call
// from the UI frame; skips work while a turn is busy for the current Session.
func (a *app) deliverDueSchedules() {
	if a.sched == nil {
		return
	}
	now := time.Now().UTC()
	for _, t := range a.sched.List() {
		if t.Status != "active" {
			continue
		}
		at, err := time.Parse(time.RFC3339, t.ScheduledAt)
		if err != nil || at.After(now) {
			continue
		}
		if a.busy && a.ses != nil && a.ses.Meta.ID == t.SessionID {
			continue
		}
		a.deliverOneSchedule(t, at)
	}
}

func (a *app) runScheduleNow(t ScheduleTask) {
	if t.Status != "active" {
		return
	}
	if a.busy && a.ses != nil && a.ses.Meta.ID == t.SessionID {
		a.errText = "当前会话正在运行，请稍后再立即执行"
		return
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		a.errText = "尚未设置 API Key，请到「设置」填写"
		a.selectedID = "page:settings"
		return
	}
	a.deliverOneSchedule(t, time.Now().UTC())
}

func (a *app) deliverOneSchedule(t ScheduleTask, occurrence time.Time) {
	text := scheduleDeliveryNeedle(t.Title, t.Prompt)
	// Current idle session: send() owns the user event / agent turn.
	if a.ses != nil && a.ses.Meta.ID == t.SessionID && !a.busy {
		_, deliveredAt, ok := a.sched.markDelivered(t.ID, occurrence, t.Prompt)
		if !ok {
			return
		}
		a.pendingSchedID = t.ID
		a.pendingSchedAt = deliveredAt
		a.input = text
		a.petTrigger("schedule_due")
		a.send()
		return
	}
	ses, err := a.store.Open(t.SessionID)
	if err != nil {
		return
	}
	if ses.Meta.ReadOnly() {
		if promoted, perr := a.store.Promote(ses); perr == nil {
			ses = promoted
		} else {
			return
		}
	}
	_, deliveredAt, ok := a.sched.markDelivered(t.ID, occurrence, t.Prompt)
	if !ok {
		return
	}
	// Persist the user event for the timeline; RunMessage appends history.
	ses.AppendEvent("user", map[string]any{
		"text": text, "schedule_id": t.ID, "schedule_delivered_at": deliveredAt,
	})
	a.setSessionUnread(t.SessionID, true)
	a.petTrigger("schedule_due")
	a.refreshSessions()
	a.enqueueScheduleAgent(ses.Meta.ID, text, t.ID, deliveredAt)
}

func (a *app) enqueueScheduleAgent(sessionID, text, scheduleID, deliveredAt string) {
	job := schedBGJob{sessionID: sessionID, text: text, scheduleID: scheduleID, deliveredAt: deliveredAt}
	if a.busy || a.schedBGRunning {
		a.schedBGQueue = append(a.schedBGQueue, job)
		return
	}
	a.startScheduleAgent(job)
}

func (a *app) drainScheduleAgentQueue() {
	if a.busy || a.schedBGRunning || len(a.schedBGQueue) == 0 {
		return
	}
	job := a.schedBGQueue[0]
	a.schedBGQueue = a.schedBGQueue[1:]
	a.startScheduleAgent(job)
}

func (a *app) startScheduleAgent(job schedBGJob) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return
	}
	ses, err := a.store.Open(job.sessionID)
	if err != nil {
		return
	}
	if ses.Meta.ReadOnly() {
		if promoted, perr := a.store.Promote(ses); perr == nil {
			ses = promoted
		} else {
			return
		}
	}
	// If the user has since focused this session and it is idle, prefer send().
	if a.ses != nil && a.ses.Meta.ID == ses.Meta.ID && !a.busy {
		a.pendingSchedID = job.scheduleID
		a.pendingSchedAt = job.deliveredAt
		a.input = job.text
		a.send()
		return
	}
	a.schedBGRunning = true
	ag := a.newAgentFor(ses)
	ctx, cancel := context.WithCancel(context.Background())
	p := a.pump
	if p == nil {
		p = newPump(a.win)
		a.pump = p
	}
	toolNames := map[string]string{}
	cbs := agent.Callbacks{
		OnToolStart: func(id, name, args string) {
			toolNames[id] = name
			ses.AppendEvent("tool_start", map[string]any{"id": id, "name": name, "args": args})
		},
		OnToolEnd: func(id, result string, failed bool) {
			ses.AppendEvent("tool", map[string]any{"id": id, "name": toolNames[id], "result": result, "failed": failed})
		},
		OnApproval: func(toolName, args string) agent.Decision {
			return a.decideApproval(ses, toolName, args, func() agent.Decision {
				// Background schedule cannot open the approval card; allow writes
				// unless the preset is read-only (decideApproval already denied).
				return agent.AllowOnce
			})
		},
		OnQuestion: func(string) (string, bool) {
			return `{"answers":[]}`, false
		},
		OnPlanReview: func(string) (bool, string) {
			return false, "定时任务在后台运行，无法审阅计划"
		},
		OnTodo: func(items []agent.TodoItem) {
			b, _ := json.Marshal(items)
			var raw []map[string]any
			_ = json.Unmarshal(b, &raw)
			ses.AppendEvent("todo", map[string]any{"items": raw})
		},
		OnSubagentEnd: func(desc, output string) {
			ses.AppendEvent("subagent", map[string]any{"description": desc, "output": output})
		},
		OnAssistantMessage: func(m llm.Message) {
			b, _ := json.Marshal(m)
			var raw map[string]any
			_ = json.Unmarshal(b, &raw)
			ses.AppendEvent("assistant", map[string]any{"message": raw})
		},
		OnCompacted: func(summary string) {
			p.add(func() { a.publishCompact(ses.Meta.ID, ses, ag, summary) })
		},
		OnDone: func(err error) {
			cancel()
			p.add(func() {
				a.schedBGRunning = false
				if ag != nil {
					ses.SaveHistory(ag.History)
					if ag.Shell != nil {
						ag.Shell.Close()
					}
				}
				ses.Touch()
				a.setSessionUnread(ses.Meta.ID, true)
				if err != nil && !isCanceled(err) {
					ses.AppendEvent("error", map[string]any{"text": err.Error()})
					a.petTrigger("error")
				} else if err == nil {
					a.petTrigger("task_done")
				}
				// If the user is viewing this session, reload the timeline.
				if a.ses != nil && a.ses.Meta.ID == ses.Meta.ID && !a.busy {
					a.loadSession(ses.Meta.ID)
				}
				a.refreshSessions()
				a.drainScheduleAgentQueue()
			})
		},
	}
	go ag.RunMessage(ctx, llm.Message{Role: "user", Content: job.text}, cbs)
}
