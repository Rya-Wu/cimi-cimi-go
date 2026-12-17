package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// railMark is one user question on the turn rail. An unloaded mark is an
// older turn that is not in the resident window yet.
type railMark struct {
	unloaded bool
	row      int
	prompt   string
	response string
}

const (
	railPitch   float32 = 10
	railTick    float32 = 20
	railMaxBand float32 = 420
	railMinHost float32 = 900
)

// loadedRailMarks is one mark per user row. The response is the last
// assistant sentence of that turn.
func loadedRailMarks(rows []chatRow) []railMark {
	var out []railMark
	for i, row := range rows {
		if row.msg == nil || row.msg.role != "user" {
			continue
		}
		out = append(out, railMark{
			row:      i,
			prompt:   firstReasoningLine(row.msg.text),
			response: turnAnswer(rows, i),
		})
	}
	return out
}

func turnAnswer(rows []chatRow, userAt int) string {
	var text string
	for i := userAt + 1; i < len(rows); i++ {
		m := rows[i].msg
		if m != nil && m.role == "user" {
			break
		}
		if m != nil && m.role == "assistant" {
			if line := firstReasoningLine(m.text); line != "" {
				text = line
			}
		}
	}
	return text
}

// activeRail is the mark that owns the top of the viewport. A list that
// has not been laid out (last < first) keeps the newest loaded turn.
func activeRail(marks []railMark, first, last int) int {
	active, visible := -1, -1
	for i, m := range marks {
		if m.unloaded {
			continue
		}
		if visible < 0 && m.row <= last {
			visible = i
		}
		if m.row <= first {
			active = i
		}
	}
	if last < first {
		for i := len(marks) - 1; i >= 0; i-- {
			if !marks[i].unloaded {
				return i
			}
		}
		return -1
	}
	if active < 0 {
		return visible
	}
	return active
}

func (a *app) olderRailMarks() []railMark {
	if a == nil || a.ses == nil || !a.hasOlder {
		return nil
	}
	id := a.ses.Meta.ID
	if a.railOlderID == id && a.railOlderAt == a.eventStart {
		return a.railOlder
	}
	var out []railMark
	var cur *railMark
	flush := func() {
		if cur == nil {
			return
		}
		out = append(out, *cur)
		cur = nil
	}
	for _, ev := range a.ses.eventsRange(0, a.eventStart) {
		switch ev.Kind {
		case "user":
			flush()
			text, _ := ev.Data["text"].(string)
			cur = &railMark{unloaded: true, row: -1, prompt: firstReasoningLine(text)}
		case "assistant":
			if cur == nil {
				continue
			}
			if line := firstReasoningLine(assistantEventText(ev)); line != "" {
				cur.response = line
			}
		}
	}
	flush()
	a.railOlder, a.railOlderID, a.railOlderAt = out, id, a.eventStart
	return out
}

func assistantEventText(ev Event) string {
	msg, ok := ev.Data["message"].(map[string]any)
	if !ok {
		return ""
	}
	text, _ := msg["content"].(string)
	return text
}

// openOlderTurn loads history until the unloaded mark at index is resident,
// then the next frame scrolls that question to the top.
func (a *app) openOlderTurn(index int) {
	need := len(a.olderRailMarks()) - index
	if need < 1 {
		need = 1
	}
	if need > 40 {
		need = 40
	}
	for i := 0; i < need; i++ {
		if !a.loadOlderTurns() {
			break
		}
	}
	a.railScrollTop = true
}

// turnRail draws DSH's turn rail on the right edge of the transcript.
func (a *app) turnRail(c *ui.Context, host ui.Element, rows []chatRow) {
	loaded := loadedRailMarks(rows)
	marks := append(append([]railMark{}, a.olderRailMarks()...), loaded...)
	if len(marks) < 2 {
		return
	}
	band := host.Bounds()
	if band.W > 0 && band.W < railMinHost {
		return
	}
	maxH := band.H - 64
	if band.H <= 0 || maxH > railMaxBand {
		maxH = railMaxBand
	}
	if maxH < railPitch*2 {
		maxH = railPitch * 2
	}
	first, last := a.list.Visible()
	active := activeRail(marks, first, last)
	tk := theme.TokensOf(c)
	rest := ui.RGBA(0, 0, 0, 0.16)
	if tk.Dark {
		rest = ui.RGBA(255, 255, 255, 0.2)
	}
	hover := -1
	var hits []ui.Element
	ui.Overlay(c, func() {
		frame := ui.Column(c).Width(28)
		frame.AttachTo(host, ui.AnchorRight, ui.AnchorRight).Margin(0, 12, 0, 0)
		frame.Children(func() {
			ui.Scroll(c).MaxHeight(maxH).Scrollbars(false).TrackScroll(&a.railScroll).Children(func() {
				ui.Column(c).Width(28).Children(func() {
					for i, mark := range marks {
						i, mark := i, mark
						on := i == active
						hot := i == a.railHot
						width := railTick * 0.6
						color := rest
						opacity := float32(1)
						switch {
						case on:
							width = railTick
							color = tk.Text
						case hot:
							width = railTick * 0.9
							color = tk.TextTertiary
						case mark.unloaded:
							width = railTick * 0.4
							opacity = 0.6
						}
						hit := ui.Row(c).Height(railPitch).FillWidth().Justify(ui.End).AlignItems(ui.Center).
							Cursor(ui.CursorPointer).Label(fmt.Sprintf("回合 %d", i+1))
						hit.Children(func() {
							ui.Box(c).Width(width).Height(2).Radius(2).Opacity(opacity).Background(color)
						})
						hits = append(hits, hit)
						if hit.Hovered() {
							hover = i
						}
						if hit.Clicked() {
							if mark.unloaded {
								a.openOlderTurn(i)
							} else {
								a.list.ScrollTo(mark.row, ui.Start)
							}
						}
					}
				})
			})
			if hover < 0 || hover >= len(hits) {
				return
			}
			mark := marks[hover]
			prompt := mark.prompt
			if prompt == "" {
				prompt = "更早的问题"
			}
			card := ui.Column(c).Width(280).Padding(10, 12).Gap(4).Radius(16).
				Background(tk.BgContainer).
				Shadow(0, 0, 0, 0.5, ui.RGBA(0, 0, 0, 0.12)).
				Shadow(0, 3, 8, 0, ui.RGBA(0, 0, 0, 0.03)).
				Shadow(0, 0, 16, 0, ui.RGBA(0, 0, 0, 0.02))
			card.AttachTo(hits[hover], ui.AnchorLeft, ui.AnchorRight).Margin(0, 10, 0, 0)
			card.Children(func() {
				display.Text(c, prompt, display.TextProps{Strong: true, FontSize: 13, Rows: 1})
				if mark.response != "" {
					display.Text(c, mark.response, display.TextProps{FontSize: 12, Rows: 3}).TextColor(tk.TextQuaternary)
				}
			})
		})
	})
	a.railHot = hover
	a.followRail(active, maxH, float32(len(marks))*railPitch, hover >= 0)
}

// followRail keeps the active mark inside the rail while the pointer is
// elsewhere. A mark already in view stays put.
func (a *app) followRail(active int, view, content float32, pointerInside bool) {
	if pointerInside || active < 0 || content <= view {
		return
	}
	if a.railScroll.Scrolling() {
		return
	}
	top := a.railScroll.Y
	markTop := float32(active) * railPitch
	if markTop >= top && markTop+railPitch <= top+view {
		return
	}
	dest := markTop + railPitch/2 - view/2
	if dest < 0 {
		dest = 0
	}
	maxY := content - view
	if dest > maxY {
		dest = maxY
	}
	a.railScroll.ScrollTo(0, dest, ui.Smooth)
}
