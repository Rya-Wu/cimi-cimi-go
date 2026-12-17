package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"mygo-harness/internal/llm"
)

// turnMetrics is one session's composer-bar stats.
// promptTokens is the latest call's prompt size (context ring).
// completion, cache, ttft, and decode are sums across the session.
type turnMetrics struct {
	promptTokens     int
	promptSum        int
	completionTokens int
	cacheHitTokens   int
	calls            int
	ttftN            int
	ttft             time.Duration
	decode           time.Duration
	have             bool
}

// sessionStats is the persisted per-session accumulator.
type sessionStats struct {
	Calls          int           `json:"calls"`
	PromptLatest   int           `json:"prompt_latest"`
	PromptSum      int           `json:"prompt_sum"`
	CompletionSum  int           `json:"completion_sum"`
	CompletionRate int           `json:"completion_rate"`
	CacheHitSum    int           `json:"cache_hit_sum"`
	TTFT           time.Duration `json:"ttft"`
	TTFTN          int           `json:"ttft_n"`
	Decode         time.Duration `json:"decode"`
}

func modelContextTokens(model string) int {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "v4"), strings.Contains(m, "flash"), strings.Contains(m, "1m"):
		return 1_000_000
	default:
		return 128_000
	}
}

func (m turnMetrics) contextPercent(model string) (int, bool) {
	if !m.have || m.promptTokens <= 0 {
		return 0, false
	}
	capTokens := modelContextTokens(model)
	if capTokens <= 0 {
		return 0, false
	}
	pct := int(math.Round(float64(m.promptTokens) * 100 / float64(capTokens)))
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct, true
}

func (m turnMetrics) ttftText() (string, bool) {
	if !m.have || m.ttft <= 0 {
		return "", false
	}
	n := m.ttftN
	if n <= 0 {
		n = 1
	}
	sec := m.ttft.Seconds() / float64(n)
	if sec < 10 {
		return fmt.Sprintf("%.1fs", sec), true
	}
	return fmt.Sprintf("%.0fs", sec), true
}

func (m turnMetrics) tokPerSecText() (string, bool) {
	if !m.have || m.completionTokens <= 0 || m.decode <= 0 {
		return "", false
	}
	rate := float64(m.completionTokens) / m.decode.Seconds()
	if rate < 1 {
		return fmt.Sprintf("%.1ftok/s", rate), true
	}
	return fmt.Sprintf("%.0ftok/s", rate), true
}

func (m turnMetrics) cacheText() (string, bool) {
	base := m.promptSum
	if base <= 0 {
		base = m.promptTokens
	}
	if !m.have || base <= 0 {
		return "", false
	}
	pct := int(math.Round(float64(m.cacheHitTokens) * 100 / float64(base)))
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return fmt.Sprintf("%d%%", pct), true
}

func contextRingSVG(percent int) *ui.SVG {
	const circ = 34.55751918948772 // 2π·5.5
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := circ * float64(percent) / 100
	gap := circ - filled
	if filled < 0.01 {
		filled, gap = 0.01, circ
	}
	raw := fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 14 14" fill="none">`+
			`<circle cx="7" cy="7" r="5.5" stroke="currentColor" stroke-opacity="0.22" stroke-width="2"/>`+
			`<circle cx="7" cy="7" r="5.5" stroke="currentColor" stroke-width="2" stroke-linecap="round" `+
			`stroke-dasharray="%.4f %.4f" transform="rotate(-90 7 7)"/>`+
			`</svg>`, filled, gap)
	return ui.MustParseSVG([]byte(raw))
}

func (s *sessionStats) add(u llm.Usage) {
	s.Calls++
	s.PromptLatest = u.PromptTokens
	s.PromptSum += u.PromptTokens
	s.CompletionSum += u.CompletionTokens
	s.CacheHitSum += u.PromptCacheHitTokens
	if u.TTFT > 0 {
		s.TTFT += u.TTFT
		s.TTFTN++
	}
	if u.Decode > 0 {
		s.Decode += u.Decode
		s.CompletionRate += u.CompletionTokens
	}
}

func (s *sessionStats) view() turnMetrics {
	if s == nil || s.Calls == 0 {
		return turnMetrics{}
	}
	comp := s.CompletionRate
	if comp == 0 {
		comp = s.CompletionSum
	}
	return turnMetrics{
		promptTokens:     s.PromptLatest,
		promptSum:        s.PromptSum,
		completionTokens: comp,
		cacheHitTokens:   s.CacheHitSum,
		calls:            s.Calls,
		ttftN:            s.TTFTN,
		ttft:             s.TTFT,
		decode:           s.Decode,
		have:             true,
	}
}

func (a *app) metricsView(id string) turnMetrics {
	if id == "" {
		return turnMetrics{}
	}
	if a.sessionMetrics != nil {
		if s := a.sessionMetrics[id]; s != nil {
			return s.view()
		}
	}
	loaded := a.readSessionStats(id)
	if loaded.Calls == 0 {
		return turnMetrics{}
	}
	if a.sessionMetrics == nil {
		a.sessionMetrics = map[string]*sessionStats{}
	}
	s := loaded
	a.sessionMetrics[id] = &s
	return s.view()
}

func (a *app) addSessionUsage(id string, u llm.Usage) {
	if a.sessionMetrics == nil {
		a.sessionMetrics = map[string]*sessionStats{}
	}
	s := a.sessionMetrics[id]
	if s == nil {
		loaded := a.readSessionStats(id)
		s = &loaded
		a.sessionMetrics[id] = s
	}
	s.add(u)
	if id == "" || a.loadedID == id {
		a.metrics = s.view()
	}
	if id != "" {
		a.writeSessionStats(id, s)
	}
}

func (a *app) sessionStatsPath(id string) string {
	if a.store == nil || id == "" {
		return ""
	}
	return filepath.Join(a.store.Root, "s", id, "metrics.json")
}

func (a *app) readSessionStats(id string) sessionStats {
	path := a.sessionStatsPath(id)
	if path == "" {
		return sessionStats{}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return sessionStats{}
	}
	var s sessionStats
	if json.Unmarshal(b, &s) != nil {
		return sessionStats{}
	}
	return s
}

func (a *app) writeSessionStats(id string, s *sessionStats) {
	path := a.sessionStatsPath(id)
	if path == "" || s == nil {
		return
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	_ = os.WriteFile(path, append(b, '\n'), 0o644)
}

func (a *app) applyCallStats(u llm.Usage) {
	id := ""
	if a.ses != nil {
		id = a.ses.Meta.ID
	}
	a.addSessionUsage(id, u)
}

// cmpTurnMetrics draws context ring / TTFT / tok/s / cache% left of the model picker.
func (a *app) cmpTurnMetrics(c *ui.Context) {
	m := a.metrics
	if !m.have {
		return
	}
	tk := theme.TokensOf(c)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if pct, ok := m.contextPercent(a.effectiveModel()); ok {
			ring := ui.Icon(c, contextRingSVG(pct)).FontSize(14).Label(fmt.Sprintf("上下文已用 %d%%", pct))
			overlay.Tooltip(c, ring, fmt.Sprintf("上下文已用 %d%%", pct), overlay.TooltipProps{})
		}
		if s, ok := m.tokPerSecText(); ok {
			display.Text(c, s, display.TextProps{Type: display.TextSecondary, FontSize: 12}).
				TextColor(tk.TextTertiary).Label("输出速率 " + s)
		}
		if s, ok := m.ttftText(); ok {
			display.Text(c, "首帧平均延时："+s, display.TextProps{Type: display.TextSecondary, FontSize: 12}).
				TextColor(tk.TextTertiary).Label("首帧平均延时 " + s)
		}
		if s, ok := m.cacheText(); ok {
			display.Text(c, "缓存命中："+s, display.TextProps{Type: display.TextSecondary, FontSize: 12}).
				TextColor(tk.TextTertiary).Label("缓存命中 " + s)
		}
	})
}
