package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/code"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// markdownBody renders finished Markdown with the chat's options; see
// markdownBodyWith.
func (a *app) markdownBody(c *ui.Context, src string) {
	a.markdownBodyWith(c, src, &a.md)
}

// markdownBodyWith renders finished Markdown with md and, when the source
// defines referenced footnotes, a 脚注 section after the body.
func (a *app) markdownBodyWith(c *ui.Context, src string, md *markdown.Options) {
	body, notes := splitFootnotes(src)
	markdown.View(c, body, md)
	if len(notes) == 0 {
		return
	}
	layout.Divider(c, layout.DividerProps{})
	display.Text(c, "脚注", display.TextProps{Strong: true, FontSize: 13})
	for i, note := range notes {
		display.Text(c.Key(i), strconv.Itoa(i+1)+". "+note, display.TextProps{Type: display.TextSecondary, FontSize: 12})
	}
}

// splitFootnotes pulls referenced footnote definitions out of src so the
// body renderer does not draw a second list.
func splitFootnotes(src string) (string, []string) {
	lines := strings.Split(src, "\n")
	type note struct {
		id, text string
	}
	var notes []note
	body := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		id, rest, ok := footnoteDef(lines[i])
		if !ok {
			body = append(body, lines[i])
			continue
		}
		var b strings.Builder
		b.WriteString(rest)
		for i+1 < len(lines) {
			next := lines[i+1]
			if strings.TrimSpace(next) == "" || (!strings.HasPrefix(next, " ") && !strings.HasPrefix(next, "\t")) {
				break
			}
			i++
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(strings.TrimSpace(next))
		}
		notes = append(notes, note{id: id, text: b.String()})
	}
	joined := strings.Join(body, "\n")
	shown := make([]string, 0, len(notes))
	for _, n := range notes {
		if strings.Contains(joined, "[^"+n.id+"]") {
			shown = append(shown, n.text)
		}
	}
	return joined, shown
}

func footnoteDef(line string) (id, rest string, ok bool) {
	if !strings.HasPrefix(line, "[^") {
		return "", "", false
	}
	end := strings.Index(line, "]:")
	if end <= 2 {
		return "", "", false
	}
	id = line[2:end]
	if id == "" || strings.ContainsAny(id, " []") {
		return "", "", false
	}
	return id, strings.TrimSpace(line[end+2:]), true
}

// maxMarkdownImageBytes caps one image a Markdown preview reads or downloads.
const maxMarkdownImageBytes = 20 << 20

// fileMarkdownOptions returns the options of a Markdown file preview: the
// chat's code blocks, and images loaded relative to dir, from data: URIs,
// or over http(s). Each preview owns its options, since loaded images are
// cached by their address as written.
func (a *app) fileMarkdownOptions(dir string) *markdown.Options {
	a.useMarkdownCodeBlocks()
	return &markdown.Options{CodeBlock: a.md.CodeBlock, LoadImage: markdownImageLoader(dir)}
}

// markdownImageLoader loads Markdown images from data: URIs, over http(s),
// or from paths relative to dir.
func markdownImageLoader(dir string) func(url string) (ui.ImageSource, error) {
	local := markdown.FileImages(dir)
	return func(url string) (ui.ImageSource, error) {
		switch {
		case strings.HasPrefix(url, "data:"):
			return decodeDataImage(url)
		case strings.HasPrefix(url, "http://"), strings.HasPrefix(url, "https://"):
			return fetchImage(url)
		default:
			if p, err := neturl.PathUnescape(url); err == nil {
				url = p
			}
			return local(url)
		}
	}
}

// chatImageLoader is the loader of the open session's replies, kept while
// the session's workspace stays the same.
func (a *app) chatImageLoader() func(url string) (ui.ImageSource, error) {
	dir := a.cfg.WorkDir
	if a.ses != nil && a.ses.Meta.Workspace != "" {
		dir = a.ses.Meta.Workspace
	}
	if a.chatImages == nil || a.chatImagesDir != dir {
		a.chatImages, a.chatImagesDir = markdownImageLoader(dir), dir
	}
	return a.chatImages
}

func decodeImageBytes(data []byte, svg bool) (ui.ImageSource, error) {
	if svg {
		return ui.ParseSVG(data)
	}
	return ui.DecodeBitmap(data)
}

// decodeDataImage decodes a base64 data: URI image.
func decodeDataImage(uri string) (ui.ImageSource, error) {
	meta, payload, ok := strings.Cut(strings.TrimPrefix(uri, "data:"), ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return nil, fmt.Errorf("unsupported data URI")
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, err
	}
	return decodeImageBytes(data, strings.HasPrefix(meta, "image/svg"))
}

// fetchImage downloads an http(s) image of at most maxMarkdownImageBytes.
func fetchImage(url string) (ui.ImageSource, error) {
	client := http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("image %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMarkdownImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxMarkdownImageBytes {
		return nil, fmt.Errorf("image %s exceeds %d bytes", url, maxMarkdownImageBytes)
	}
	svg := strings.Contains(resp.Header.Get("Content-Type"), "svg") || strings.HasSuffix(strings.ToLower(strings.SplitN(url, "?", 2)[0]), ".svg")
	return decodeImageBytes(data, svg)
}

func (a *app) useMarkdownCodeBlocks() {
	if a.md.CodeBlock != nil {
		return
	}
	a.md.CodeBlock = func(c *ui.Context, b *markdown.CodeBlockView) {
		layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(4).Gap(2).Children(func() {
			ui.Row(c).Gap(6).PaddingX(8).AlignItems(ui.Center).Children(func() {
				display.Text(c, "代码块", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				if b.Language != "" {
					display.Tag(c, b.Language, display.TagProps{Size: theme.Small})
				}
				ui.Spacer(c)
				action.CopyButton(c, b.Code(), action.CopyButtonProps{Size: theme.Small})
			})
			code.Highlighter(c, b.Code(), code.HighlighterProps{Language: b.Language, Variant: code.Borderless, NoCopy: true, HideLanguage: true})
		})
	}
}
