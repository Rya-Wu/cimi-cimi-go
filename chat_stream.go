package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// Litext-like reveal: character units, ~180 ms catch-up, ~420 ms fade
// (LTXFadeInAnimator defaults ≈ 0.4s with staggered opacity).
var chatStreamReveal = markdown.Reveal{
	Unit:    markdown.ByCharacter,
	CatchUp: 180 * time.Millisecond,
	Fade:    420 * time.Millisecond,
}

// liveAnswer is the assistant bubble still being written in the foreground session.
func (a *app) liveAnswer(m *uiMsg) bool {
	return a.busy && a.liveTurn != nil && a.liveTurn.cur == m && !m.done && !m.stopped
}

// chatAnswerMarkdown renders the assistant reply with no surrounding card:
// plain Chat typography on the pane background, streaming with staggered
// fade-in while the model writes, then View in the same place so the
// remaining fade finishes.
func (a *app) chatAnswerMarkdown(c *ui.Context, m *uiMsg) ui.Element {
	o := a.chatStreamOptions(c)
	src := m.text
	// Only the reply still being written reveals. A finished or reopened
	// message shows in one frame, even if this list slot previously streamed.
	if m.done || m.stopped || !a.liveAnswer(m) {
		settled := *o
		instant := markdown.Reveal{Unit: markdown.AtOnce, Fade: -1}
		settled.Reveal = &instant
		return markdown.View(c.Key("settled"), src, &settled)
	}
	return markdown.Stream(c.Key("live"), src, o)
}

func (a *app) chatStreamOptions(c *ui.Context) *markdown.Options {
	tk := theme.TokensOf(c)
	key := chatMDKey{dark: tk.Dark}
	v := ui.Local(c.Root(), "chat-md-opts", func() chatMDCache { return chatMDCache{} })
	if !v.set || v.key != key {
		v.opts.Theme = chatMarkdownTheme(tk)
		v.key, v.set = key, true
	}
	o := &v.opts
	if o.Reveal == nil {
		r := chatStreamReveal
		o.Reveal = &r
	}
	*o.Reveal = chatStreamReveal
	o.OnLink = a.chatOpenLink
	o.LoadImage = a.chatImageLoader()
	o.CodeBlock = a.md.CodeBlock
	return o
}

type chatMDKey struct{ dark bool }

type chatMDCache struct {
	opts markdown.Options
	key  chatMDKey
	set  bool
}

func chatMarkdownTheme(tk *theme.Tokens) *markdown.Theme {
	// 14 DIP body. Paragraphs and lists keep a full em between them so a
	// long reply does not read as one dense block.
	th := &markdown.Theme{
		FontSize:         14,
		CodeFont:         "monospace",
		LineHeight:       1.75,
		Text:             tk.Text,
		Muted:            tk.TextSecondary,
		Link:             tk.InfoText,
		Strong:           tk.Text,
		StrongWeight:     600,
		Code:             tk.Text,
		CodeBackground:   tk.FillSecondary,
		CodeSize:         0.875,
		BlockSpacing:     1,
		ItemSpacing:      0.6,
		QuoteBar:         tk.Border,
		QuoteText:        tk.TextSecondary,
		QuoteBarWidth:    4,
		Alerts:           [5]ui.Color{tk.Info, tk.Success, tk.Purple, tk.Warning, tk.Error},
		Rule:             tk.Border,
		TableBorder:      tk.BorderSecondary,
		TableHeader:      tk.FillQuaternary,
		TableCellPadding: [2]float32{1, 0.75},
		Checkbox:         tk.Primary,
	}
	grow := [6]float32{1.5, 1, 0.5, 0.25, 0, 0}
	headerMultiple := float32(0.25)
	for i := range th.Headings {
		size := 1 + grow[i]*headerMultiple
		room := max(headerMultiple*0.4*size, 1)
		th.Headings[i] = markdown.HeadingStyle{Size: size, Weight: 700, Color: tk.Text, Top: room, Bottom: room}
	}
	return th
}
