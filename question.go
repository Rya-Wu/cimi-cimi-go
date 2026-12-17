package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

var recommendedSuffix = regexp.MustCompile(`(?i)\s*(?:\((?:recommended|推荐)\)|（(?:recommended|推荐)）)\s*$`)

type askOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

type askItem struct {
	ID       string      `json:"id"`
	Question string      `json:"question"`
	Header   string      `json:"header"`
	Detail   string      `json:"detail"`
	Options  []askOption `json:"options"`
	Multi    bool        `json:"multi_select"`
}

type askAnswer struct {
	ID       string   `json:"id"`
	Selected []string `json:"selected"`
	Custom   string   `json:"custom,omitempty"`
}

type questionResult struct {
	text   string
	failed bool
}

type questionAsk struct {
	items     []askItem
	index     int
	saved     []askAnswer
	picked    map[string]bool
	custom    string
	err       string
	minimized bool
	ch        chan questionResult
}

func parseQuestion(args string) (*questionAsk, error) {
	var body struct {
		Questions []askItem `json:"questions"`
	}
	if err := json.Unmarshal([]byte(args), &body); err != nil {
		return nil, err
	}
	q := &questionAsk{items: body.Questions, picked: map[string]bool{}}
	q.applyRecommended()
	return q, nil
}

func recommendedDisplay(label string) (string, bool) {
	if !recommendedSuffix.MatchString(label) {
		return label, false
	}
	return strings.TrimSpace(recommendedSuffix.ReplaceAllString(label, "")), true
}

func optionLetter(i int) string {
	if i < 0 {
		return "?"
	}
	if i < 26 {
		return string(rune('A' + i))
	}
	return strconv.Itoa(i + 1)
}

func (q *questionAsk) applyRecommended() {
	if q.index < 0 || q.index >= len(q.items) || q.index < len(q.saved) {
		return
	}
	item := q.items[q.index]
	if len(item.Options) == 0 {
		return
	}
	if _, recommended := recommendedDisplay(item.Options[0].Label); recommended {
		q.picked = map[string]bool{item.Options[0].Label: true}
	}
}

func (q *questionAsk) commit(skip bool) bool {
	item := q.items[q.index]
	var selected []string
	if !skip {
		for _, opt := range item.Options {
			if q.picked[opt.Label] {
				selected = append(selected, opt.Label)
			}
		}
		if len(selected) == 0 && strings.TrimSpace(q.custom) == "" {
			q.err = "请选择一个选项或填写自定义答案。"
			return false
		}
	}
	if selected == nil {
		selected = []string{}
	}
	ans := askAnswer{ID: item.ID, Selected: selected}
	if !skip {
		if custom := strings.TrimSpace(q.custom); custom != "" {
			ans.Custom = custom
		}
	}
	if q.index < len(q.saved) {
		q.saved[q.index] = ans
	} else {
		q.saved = append(q.saved, ans)
	}
	q.err = ""
	return true
}

func (q *questionAsk) show(index int) {
	q.index = index
	q.picked = map[string]bool{}
	q.custom = ""
	q.err = ""
	if index >= len(q.saved) {
		q.applyRecommended()
		return
	}
	ans := q.saved[index]
	for _, label := range ans.Selected {
		q.picked[label] = true
	}
	q.custom = ans.Custom
}

// stashCurrent writes the open card's draft into saved without advancing.
func (q *questionAsk) stashCurrent() {
	if q.index < 0 || q.index >= len(q.items) {
		return
	}
	item := q.items[q.index]
	var selected []string
	for _, opt := range item.Options {
		if q.picked[opt.Label] {
			selected = append(selected, opt.Label)
		}
	}
	if selected == nil {
		selected = []string{}
	}
	ans := askAnswer{ID: item.ID, Selected: selected}
	if custom := strings.TrimSpace(q.custom); custom != "" {
		ans.Custom = custom
	}
	for len(q.saved) < q.index {
		prev := q.items[len(q.saved)]
		q.saved = append(q.saved, askAnswer{ID: prev.ID, Selected: []string{}})
	}
	if q.index < len(q.saved) {
		q.saved[q.index] = ans
		return
	}
	q.saved = append(q.saved, ans)
}

func (q *questionAsk) finish() questionResult {
	body, err := json.Marshal(map[string]any{"answers": q.saved})
	if err != nil {
		return questionResult{text: "error: " + err.Error(), failed: true}
	}
	return questionResult{text: string(body), failed: false}
}

func (a *app) questionCard(c *ui.Context) {
	q := a.asking
	if q == nil || q.index < 0 || q.index >= len(q.items) {
		return
	}
	item := q.items[q.index]
	tk := theme.TokensOf(c)
	selectedBG := ui.RGBA(59, 130, 246, 0.10)
	selectedBorder := ui.RGBA(59, 130, 246, 0.28)
	letterBG := ui.Hex("#E8EAF0")

	card := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).
		Padding(16, 16, 12, 16).Gap(10).Radius(tk.BorderRadiusLG)
	card.Children(func() {
		title := questionCategory(item, q.index)
		ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
			display.Icon(c, lucide.MessageCircleQuestion(), display.IconProps{}).Margin(2, 0, 0, 0)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
				if len(q.items) > 1 {
					a.questionCategoryTabs(c, q)
				} else {
					display.Text(c, title, display.TextProps{Type: display.TextSecondary, FontSize: 11})
				}
				display.Text(c, item.Question, display.TextProps{Strong: true, FontSize: 15})
			})
			fold, chevron := "收起问题卡片", lucide.ChevronDown()
			if q.minimized {
				fold, chevron = "展开问题卡片", lucide.ChevronUp()
			}
			if action.ActionIcon(c, chevron, action.ActionIconProps{Size: theme.Small, Title: fold}).Clicked() {
				q.minimized = !q.minimized
			}
			if action.ActionIcon(c, lucide.X(), action.ActionIconProps{Size: theme.Small, Title: "放弃整组问题"}).Clicked() {
				q.ch <- questionResult{text: "the user cancelled ask_user_question", failed: true}
			}
		})
		if q.minimized {
			return
		}
		if item.Detail != "" {
			display.Text(c, item.Detail, display.TextProps{Type: display.TextSecondary, FontSize: 12})
		}

		ui.Column(c).Gap(4).Children(func() {
			for i, opt := range item.Options {
				i, opt := i, opt
				shown, recommended := recommendedDisplay(opt.Label)
				selected := q.picked[opt.Label]
				row := ui.ButtonBase(c.Key("ask-opt-" + strconv.Itoa(i))).
					Padding(8, 10).Gap(10).Radius(tk.BorderRadius).
					AlignItems(ui.Start).Cursor(ui.CursorPointer).
					Border(1, ui.Transparent)
				if selected {
					row.Background(selectedBG).Border(1, selectedBorder)
				} else if row.Hovered() {
					row.Background(tk.FillQuaternary)
				}
				row.Children(func() {
					if item.Multi {
						checked := selected
						choice.Checkbox(c.Key("ask-cb-"+strconv.Itoa(i)), &checked, "", choice.CheckboxProps{})
						if checked != selected {
							q.picked[opt.Label] = checked
							q.err = ""
						}
					} else {
						dot := ui.Box(c).Size(16, 16).Radius(8).Margin(2, 0, 0, 0).
							Border(1.5, tk.Border).AlignItems(ui.Center).Justify(ui.Center)
						if selected {
							dot.Border(1.5, ui.Hex("#3B82F6")).Background(ui.Hex("#3B82F6"))
							dot.Children(func() {
								ui.Box(c).Size(6, 6).Radius(3).Background(ui.Hex("#ffffff"))
							})
						}
					}
					badge := ui.Box(c).Size(22, 22).Radius(6).
						Background(letterBG).
						AlignItems(ui.Center).Justify(ui.Center).
						Margin(1, 0, 0, 0)
					badge.Children(func() {
						display.Text(c, optionLetter(i), display.TextProps{Strong: true, FontSize: 12})
					})
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
							display.Text(c, shown, display.TextProps{Strong: true, FontSize: 14})
							if recommended {
								display.Tag(c, "推荐", display.TagProps{Color: display.TagProcessing, Size: theme.Small})
							}
						})
						if opt.Description != "" {
							display.Text(c, opt.Description, display.TextProps{Type: display.TextSecondary, FontSize: 12})
						}
					})
				})
				if row.Clicked() {
					if item.Multi {
						q.picked[opt.Label] = !q.picked[opt.Label]
					} else {
						q.picked = map[string]bool{opt.Label: true}
					}
					q.err = ""
				}
			}
		})

		field.TextArea(c, &q.custom, field.TextAreaProps{Placeholder: "自定义其他答案…", MinRows: 1, MaxRows: 4}).Label("自定义其他答案")
		if q.err != "" {
			display.Text(c, q.err, display.TextProps{Type: display.TextDanger, FontSize: 12})
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if action.Button(c, "跳过", action.ButtonProps{Size: theme.Small}).Clicked() && q.commit(true) {
				a.advanceQuestion()
			}
			submit := "提交"
			if q.index+1 < len(q.items) {
				submit = "下一题"
			}
			if action.Button(c, submit, action.ButtonProps{Variant: action.Primary, Size: theme.Small}).Clicked() && q.commit(false) {
				a.advanceQuestion()
			}
		})
	})
}

func questionCategory(item askItem, index int) string {
	if h := strings.TrimSpace(item.Header); h != "" {
		return h
	}
	return "问题 " + strconv.Itoa(index+1)
}

func (a *app) questionCategoryTabs(c *ui.Context, q *questionAsk) {
	tk := theme.TokensOf(c)
	ui.Row(c).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
		for i := range q.items {
			i := i
			label := questionCategory(q.items[i], i)
			chip := ui.ButtonBase(c.Key("ask-cat-" + strconv.Itoa(i))).
				Height(24).PaddingX(10).Radius(tk.BorderRadius).
				FontSize(12).Cursor(ui.CursorPointer)
			fg := tk.TextSecondary
			if i == q.index {
				fg = tk.Text
				chip.Background(ui.RGBA(59, 130, 246, 0.14))
			} else if chip.Hovered() {
				chip.Background(tk.FillQuaternary)
			}
			chip.TextColor(fg)
			chip.Children(func() {
				ui.Text(c, label).SingleLine()
			})
			if chip.Clicked() && i != q.index {
				q.stashCurrent()
				q.show(i)
			}
		}
	})
}

func (a *app) questionReply(c *ui.Context, m *uiMsg) bool {
	if m.tool == nil || m.tool.result == "" {
		return false
	}
	var result struct {
		Answers []askAnswer `json:"answers"`
	}
	if json.Unmarshal([]byte(m.tool.result), &result) != nil || result.Answers == nil {
		return false
	}
	q, err := parseQuestion(m.tool.args)
	if err != nil {
		return false
	}
	var values []string
	for _, item := range q.items {
		values = append(values, replyValues(result.Answers, item.ID)...)
	}
	summary := strings.Join(values, ", ")
	if summary == "" {
		summary = "已跳过"
	}
	layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(10, 14).Gap(6).Children(func() {
		label, chevron := "展开问题详情", lucide.ChevronRight()
		if m.tool.open {
			label, chevron = "收起问题详情", lucide.ChevronDown()
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			display.Icon(c, lucide.MessageCircleQuestion(), display.IconProps{Size: display.IconSmall})
			display.Text(c, "回答先前等待中的问题", display.TextProps{FontSize: 13}).Grow(1)
			if action.ActionIcon(c, chevron, action.ActionIconProps{Size: theme.Small, Title: label}).Clicked() {
				m.tool.open = !m.tool.open
			}
		})
		if !m.tool.open {
			display.Text(c, summary, display.TextProps{Type: display.TextSecondary, FontSize: 12})
			return
		}
		for i, item := range q.items {
			question := item
			ui.Column(c.Key(i)).Gap(2).Children(func() {
				if question.Header != "" && question.Header != question.Question {
					display.Text(c, question.Header, display.TextProps{Type: display.TextSecondary, FontSize: 11})
				}
				display.Text(c, question.Question, display.TextProps{FontSize: 13})
				answered := replyValues(result.Answers, question.ID)
				line := "已跳过"
				if len(answered) > 0 {
					line = "回答：" + strings.Join(answered, ", ")
				}
				display.Text(c, line, display.TextProps{FontSize: 12})
			})
		}
	})
	return true
}

func replyValues(answers []askAnswer, id string) []string {
	for _, ans := range answers {
		if ans.ID != id {
			continue
		}
		var out []string
		out = append(out, ans.Selected...)
		if custom := strings.TrimSpace(ans.Custom); custom != "" {
			out = append(out, custom)
		}
		return out
	}
	return nil
}

func replyClipboard(items []askItem, answers []askAnswer) string {
	var blocks []string
	for _, item := range items {
		heading := item.Question
		if item.Header != "" && item.Header != item.Question {
			heading = item.Header + " — " + item.Question
		}
		values := replyValues(answers, item.ID)
		line := "已跳过"
		if len(values) > 0 {
			line = "回答：" + strings.Join(values, ", ")
		}
		blocks = append(blocks, heading+"\n"+line)
	}
	return strings.Join(blocks, "\n\n")
}

func (a *app) advanceQuestion() {
	q := a.asking
	if q.index+1 >= len(q.items) {
		q.ch <- q.finish()
		return
	}
	q.show(q.index + 1)
}
