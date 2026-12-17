package main

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	cimui "mygo-harness/internal/ui"
)

type webSource struct {
	url, title, snippet, published string
}

func webArgURL(args string) string {
	var body struct {
		URL string `json:"url"`
	}
	if json.Unmarshal([]byte(args), &body) != nil {
		return ""
	}
	return strings.TrimSpace(body.URL)
}

func webSafeHTTP(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func webLinkLabel(raw, title string) string {
	if strings.TrimSpace(title) != "" {
		return title
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	return u.Hostname()
}

func parseWebSearch(result string) (sources []webSource, truncated bool, ok bool) {
	s := strings.TrimSpace(result)
	if strings.HasPrefix(s, "error:") {
		return nil, false, false
	}
	if s == "" || strings.HasPrefix(s, "(无搜索结果") {
		return nil, false, true
	}
	for _, block := range strings.Split(s, "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		lines := strings.Split(block, "\n")
		if len(lines) < 2 {
			return nil, false, false
		}
		titleLine := strings.TrimSpace(lines[0])
		dot := strings.Index(titleLine, ". ")
		if dot < 0 {
			return nil, false, false
		}
		if _, err := strconv.Atoi(titleLine[:dot]); err != nil {
			return nil, false, false
		}
		src := webSource{
			title: titleLine[dot+2:],
			url:   strings.TrimSpace(lines[1]),
		}
		if src.url == "" {
			return nil, false, false
		}
		if len(lines) > 2 {
			src.snippet = strings.TrimSpace(strings.Join(lines[2:], " "))
		}
		sources = append(sources, src)
	}
	return sources, len(sources) >= 8, true
}

func parseWebFetch(result string) (status int, truncated bool, ok bool) {
	s := strings.TrimSpace(result)
	if strings.HasPrefix(s, "error:") {
		return 0, false, false
	}
	if strings.HasPrefix(s, "已保存 ") {
		// 已保存 cat.jpg（HTTP 200，34992 字节，image/jpeg）
		rest := s
		if i := strings.Index(rest, "HTTP "); i >= 0 {
			n := rest[i+5:]
			n, _, _ = strings.Cut(n, "，")
			n, _, _ = strings.Cut(n, ",")
			n, _, _ = strings.Cut(n, "）")
			n, _, _ = strings.Cut(n, ")")
			status, err := strconv.Atoi(strings.TrimSpace(n))
			if err != nil {
				return 0, false, false
			}
			return status, false, true
		}
		return 200, false, true
	}
	if strings.HasPrefix(s, "(HTTP ") {
		rest := strings.TrimPrefix(s, "(HTTP ")
		n, _, _ := strings.Cut(rest, "，")
		n, _, _ = strings.Cut(n, ",")
		n, _, _ = strings.Cut(n, ")")
		status, err := strconv.Atoi(strings.TrimSpace(n))
		if err != nil {
			return 0, false, false
		}
		return status, false, true
	}
	if strings.HasPrefix(s, "[HTTP ") {
		rest := strings.TrimPrefix(s, "[HTTP ")
		n, _, cut := strings.Cut(rest, "]")
		if !cut {
			return 0, false, false
		}
		status, err := strconv.Atoi(strings.TrimSpace(n))
		if err != nil {
			return 0, false, false
		}
		return status, strings.Contains(s, "…[已截断]"), true
	}
	return 0, false, false
}

func webFetchSavePath(args string) string {
	var body struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(args), &body) != nil {
		return ""
	}
	return strings.TrimSpace(body.Path)
}

func (a *app) openWebLink(raw string) {
	if !webSafeHTTP(raw) {
		return
	}
	a.rightOpen = true
	a.openBrowserTab(raw)
}

func (a *app) webOutputCard(c *ui.Context, m *uiMsg) bool {
	if m == nil || m.tool == nil || m.tool.running || m.tool.failed {
		return false
	}
	switch m.tool.name {
	case "web_search":
		sources, truncated, ok := parseWebSearch(m.tool.result)
		if !ok {
			return false
		}
		if len(sources) == 0 {
			display.Empty(c, display.EmptyProps{Icon: lucide.SearchX(), Title: "未找到结果"})
			return true
		}
		items := make([]display.ListItem, len(sources))
		for i, src := range sources {
			item := src
			desc := item.snippet
			if item.published != "" {
				desc = strings.TrimSpace(desc + " · " + item.published)
			}
			row := display.ListItem{Key: strconv.Itoa(i), Label: webLinkLabel(item.url, item.title), Description: desc, Icon: lucide.Globe()}
			if webSafeHTTP(item.url) {
				row.ShowAction = true
				row.Actions = func() {
					if action.ActionIcon(c, lucide.ExternalLink(), action.ActionIconProps{Size: theme.Small, Title: "打开 " + item.url}).Clicked() {
						a.openWebLink(item.url)
					}
				}
			} else {
				row.Extra = item.url
			}
			items[i] = row
		}
		if key := display.List(c, display.ListProps{Compact: true, Items: items}); key != "" {
			if i, err := strconv.Atoi(key); err == nil {
				a.openWebLink(sources[i].url)
			}
		}
		if truncated {
			display.Text(c, "来源列表已截断", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		}
		return true
	case "web_fetch":
		status, truncated, ok := parseWebFetch(m.tool.result)
		if !ok {
			return false
		}
		savePath := webFetchSavePath(m.tool.args)
		raw := webArgURL(m.tool.args)
		if savePath != "" {
			ui.Column(c).Gap(8).Children(func() {
				a.chatWorkspaceImage(c, savePath, 280)
				label := savePath
				extra := "HTTP " + strconv.Itoa(status)
				if truncated {
					extra += " · 截断"
				}
				row := display.ListItem{Key: "path", Label: label, Icon: lucide.FileDown(), Extra: extra}
				if display.List(c, display.ListProps{Compact: true, Items: []display.ListItem{row}}) != "" {
					a.chatOpenPath(savePath)
				}
				if raw != "" && webSafeHTTP(raw) {
					src := display.ListItem{Key: "url", Label: raw, Icon: lucide.Globe()}
					if display.List(c, display.ListProps{Compact: true, Items: []display.ListItem{src}}) != "" {
						a.openWebLink(raw)
					}
				}
			})
			return true
		}
		if raw == "" {
			return false
		}
		row := display.ListItem{Key: "url", Label: raw, Icon: lucide.Globe(), Extra: "HTTP " + strconv.Itoa(status)}
		if truncated {
			row.Description = "内容已截断"
		}
		if display.List(c, display.ListProps{Compact: true, Items: []display.ListItem{row}}) != "" {
			a.openWebLink(raw)
		}
		return true
	default:
		return false
	}
}

// chatWorkspaceImage renders a workspace image inline when the path looks like an image.
func (a *app) chatWorkspaceImage(c *ui.Context, rel string, size float32) {
	rel = strings.TrimSpace(rel)
	if rel == "" || cimui.ImageMime(strings.ToLower(filepath.Ext(rel))) == "" {
		return
	}
	load := a.chatImageLoader()
	if load == nil {
		return
	}
	src, err := load(filepath.ToSlash(rel))
	if err != nil || src == nil {
		return
	}
	display.Image(c, src, display.ImageProps{
		Size: size, Contain: true, Variant: display.ImageFilled, NoPreview: true, Alt: filepath.Base(rel),
	}).Label(filepath.Base(rel))
}
