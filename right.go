package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/code"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	lmd "github.com/lobehub/lobe-mygo/pkg/markdown"
	"github.com/lobehub/lobe-mygo/pkg/nav"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	cimui "mygo-harness/internal/ui"
	"mygo-harness/internal/tools"
)

// sideTab is one page in the right sidebar: a terminal, a file, a web page,
// a subagent record, or a start page.
type sideTab struct {
	id             int
	kind           string // terminal | markdown | text | image | browser | record | guide
	title          string
	body           string
	path           string
	url            string
	urls           []string
	urlAt          int
	addressUnknown bool
	inputBlocked   bool
	md             *markdown.Options // markdown preview, images relative to path
	shell          *tools.TerminalSession
	status         string
	phaseGen       int
	page           *mygo.WebView
	mdView         int // 0 preview, 1 source
	img            ui.ImageSource
	imgW, imgH     int
	size           int64
	draft          string
	dirty          bool
	diffs          []*uiMsg // diff tab: the turn's edit tool calls
}

// terminalCleanup is a shell that stayed alive after its tab closed.
type terminalCleanup struct {
	title   string
	message string
	shell   *tools.TerminalSession
}

func (a *app) terminalCleanupNotices(c *ui.Context) {
	items := append([]terminalCleanup(nil), a.terminalCleanups...)
	for i := range items {
		index := i
		item := items[index]
		ui.Row(c.Key("cleanup"+strconv.Itoa(index))).Padding(8, 10, 0, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				feedback.Alert(c, "终端「"+item.title+"」未能结束："+item.message, feedback.AlertProps{Type: feedback.Warning})
			})
			if action.Button(c, "重试", action.ButtonProps{Size: theme.Small}).Clicked() {
				if item.shell != nil {
					if err := item.shell.Close(); err != nil {
						if index < len(a.terminalCleanups) {
							a.terminalCleanups[index].message = err.Error()
						}
						return
					}
				}
				if index < len(a.terminalCleanups) {
					a.terminalCleanups = append(a.terminalCleanups[:index], a.terminalCleanups[index+1:]...)
				}
			}
		})
	}
}

func (a *app) rightRail(c *ui.Context) {
	if !a.rightOpen {
		return
	}
	tk := theme.TokensOf(c)
	ui.Row(c).Width(a.rightSpan() + 6).Shrink(0).FillHeight().Children(func() {
		grip := ui.Column(c).Width(6).FillHeight().AlignItems(ui.Center).Cursor(ui.CursorResizeEW).Label("调整右侧栏宽度")
		dx, _, ok := grip.Dragged()
		if grip.Hovered() || ok {
			grip.Children(func() {
				ui.Box(c).Width(2).FillHeight().Background(tk.BorderSecondary)
			})
		}
		if ok {
			w := a.rightSpan() - dx
			if w < 280 {
				w = 280
			}
			if w > 720 {
				w = 720
			}
			a.rightWidth = w
		}
		ui.Column(c).Width(a.rightSpan()).FillHeight().Padding(8, 8, 8, 2).Children(func() {
			ui.Column(c).Grow(1).MinHeight(0).Radius(tk.BorderRadiusLG).Border(1, tk.BorderSecondary).
				Background(tk.BgContainer).Clip().Children(func() {
				a.terminalCleanupNotices(c)
				if a.rightNote != "" {
					ui.Column(c).Padding(8, 10, 0, 10).Children(func() {
						feedback.Alert(c, a.rightNote, feedback.AlertProps{Type: feedback.Warning})
					})
				}
				a.rightPane(c, 0, a.rightSpan()-12)
			})
		})
	})
}

// paneSlots returns the right sidebar's tabs, active index and 开始 flag.
// The sidebar has a single pane; pane is always 0.
func (a *app) paneSlots(pane int) (*[]sideTab, *int, *bool) {
	return &a.rightTabs, &a.rightIndex, &a.rightGuide
}

func rtTabIcon(tab sideTab) *ui.SVG {
	switch tab.kind {
	case "terminal":
		return lucide.SquareTerminal()
	case "browser":
		return lucide.Globe()
	case "markdown":
		return lucide.FileText()
	case "image":
		return lucide.FileImage()
	case "record":
		return lucide.ScrollText()
	case "guide":
		return lucide.Compass()
	case "files":
		return lucide.FolderOpen()
	case "diff":
		return lucide.FileDiff()
	case "text":
		if rtCodeLanguage(tab.path) != "" {
			return lucide.FileCode()
		}
		return lucide.FileText()
	default:
		return lucide.File()
	}
}

func (a *app) rightPaneHeader(c *ui.Context, pane int) {
	tk := theme.TokensOf(c)
	tabs, index, guide := a.paneSlots(pane)
	choose := func(sel int) {
		a.rightActive = pane
		if sel <= 0 || sel > len(*tabs) {
			*guide = true
			return
		}
		*index = sel - 1
		*guide = false
	}
	head := ui.Row(c.Key(pane)).Height(48).Shrink(0).PaddingX(10).Gap(4).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary)
	head.Children(func() {
		sel := 0
		if !*guide && *index >= 0 && *index < len(*tabs) {
			sel = *index + 1
		}
		shown := sel
		closing := -1
		ui.ScrollHorizontal(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
			strip := ui.TabsBase(c, &sel, len(*tabs)+1)
			strip.List.Row().AlignItems(ui.Center).AlignSelf(ui.Start).Padding(3).Gap(4).
				Radius(tk.BorderRadiusLG).Background(tk.BgLayout)
			strip.List.Children(func() {
				for i := 0; i <= len(*tabs); i++ {
					title, icon := "开始", lucide.Compass()
					if i > 0 {
						title, icon = (*tabs)[i-1].title, rtTabIcon((*tabs)[i-1])
					}
					if rtTab(c, strip.Tab(i), tk, title, icon, i == sel, i > 0) {
						closing = i - 1
					}
				}
			})
		})
		switch {
		case closing >= 0:
			a.rightActive = pane
			a.closeTab(closing)
		case sel != shown:
			choose(sel)
		}
		if action.ActionIcon(c, lucide.Plus(), action.ActionIconProps{Size: theme.Small, Title: "新标签页"}).Clicked() {
			a.rightActive = pane
			*tabs = append(*tabs, sideTab{id: len(*tabs) + 1, kind: "guide", title: "开始"})
			*index = len(*tabs) - 1
			*guide = false
		}
	})
}

// rtTab styles one header tab as Lobe's rounded tabs do. A closable tab shows
// its close icon while chosen or hovered; rtTab reports a click on it.
func rtTab(c *ui.Context, tab ui.Element, tk *theme.Tokens, title string, icon *ui.SVG, chosen, closable bool) bool {
	tab.Row().Height(26).PaddingX(10).Gap(6).AlignItems(ui.Center).Radius(tk.BorderRadius).
		FontSize(12).FontWeight(500).Shrink(0).Cursor(ui.CursorPointer)
	hovered := tab.Hovered()
	switch {
	case chosen:
		tab.TextColor(tk.Text).Background(tk.BgElevated)
		tk.Elevate(tab, theme.BoxShadowTertiary)
	case hovered:
		tab.TextColor(tk.Text)
	default:
		tab.TextColor(tk.TextSecondary)
	}
	closed := false
	tab.Children(func() {
		ui.Icon(c, icon).FontSize(14)
		ui.Text(c, title).SingleLine()
		if !closable {
			return
		}
		if chosen || hovered {
			closed = action.ActionIcon(c, lucide.X(), action.ActionIconProps{GlyphSize: 10, BlockSize: 16, Title: "关闭「" + title + "」"}).Clicked()
		} else {
			ui.Box(c).Size(16, 16)
		}
	})
	return closed
}

// closeTab removes tab i, ending its terminal first. A shell that will not end
// stays listed in the cleanup notice so the user can retry.
func (a *app) closeTab(i int) {
	tabs, _, _ := a.paneSlots(a.rightActive)
	if i < 0 || i >= len(*tabs) {
		return
	}
	tab := &(*tabs)[i]
	if tab.shell != nil {
		if err := tab.shell.Close(); err != nil {
			a.terminalCleanups = append(a.terminalCleanups, terminalCleanup{
				title: tab.title, message: err.Error(), shell: tab.shell,
			})
		}
		tab.shell = nil
	}
	a.closeRightTab(i)
}

func (a *app) rightPane(c *ui.Context, pane int, width float32) {
	tabs, index, guide := a.paneSlots(pane)
	ui.Column(c.Key("pane" + strconv.Itoa(pane))).Width(width).FillHeight().MinWidth(0).Children(func() {
		a.rightPaneHeader(c, pane)
		if *guide || len(*tabs) == 0 || *index < 0 || *index >= len(*tabs) {
			a.rightGuideView(c, pane)
			return
		}
		tab := &(*tabs)[*index]
		switch tab.kind {
		case "terminal":
			a.rightTerminal(c, pane, tab)
		case "markdown":
			a.rightMarkdown(c, tab)
		case "browser":
			a.rightBrowser(c, pane, *index)
		case "record":
			a.rightRecord(c, tab)
		case "text":
			a.rightText(c, tab)
		case "diff":
			a.rightDiff(c, tab)
		case "image":
			a.rightImage(c, tab, width)
		case "files":
			ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				ui.Column(c).Padding(8, 12, 12, 12).Gap(8).Children(func() {
					a.rightFiles(c, pane)
					if a.errText != "" {
						feedback.Alert(c, a.errText, feedback.AlertProps{Type: feedback.Error})
					}
				})
			})
		case "guide":
			a.rightGuideView(c, pane)
		}
	})
}

func (a *app) rightSpan() float32 {
	if a.rightWidth < 280 {
		return 360
	}
	if a.rightWidth > 720 {
		return 720
	}
	return a.rightWidth
}

func (a *app) workspaceDir() string {
	if a.ses != nil && strings.TrimSpace(a.ses.Meta.Workspace) != "" {
		return a.ses.Meta.Workspace
	}
	if strings.TrimSpace(a.cfg.WorkDir) != "" {
		return a.cfg.WorkDir
	}
	dir, _ := os.Getwd()
	return dir
}

// rtGuideCard is one start-page entry: an outlined card that runs its action when clicked.
// trailing sits after the title, such as the shell menu toggle; chord is the effective shortcut.
func rtGuideCard(c *ui.Context, icon *ui.SVG, color ui.Color, title, desc, chord string, trailing func()) bool {
	card := layout.Block(c.Key(title), layout.BlockProps{Variant: layout.BlockOutlined, Clickable: true}).
		FillWidth().Padding(16, 20).Label(title)
	card.Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			display.Icon(c, icon, display.IconProps{Size: display.IconMiddle}).TextColor(color).Shrink(0)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					display.Text(c, title, display.TextProps{FontSize: 15, Rows: 1})
					if trailing != nil {
						trailing()
					}
				})
				display.Text(c, desc, display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
			})
			if chord != "" {
				display.Hotkey(c, chord, display.HotkeyProps{Variant: display.HotkeyBorderless, Size: theme.Small})
			}
		})
	})
	return card.Clicked()
}

func (a *app) toggleShellMenu() {
	a.shellMenu = !a.shellMenu
	a.shellLoading = a.shellMenu
	a.shellChoices = nil
	a.shellLoadErr = ""
}

func (a *app) rightGuideView(c *ui.Context, pane int) {
	tk := theme.TokensOf(c)
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Padding(32, 24).Gap(16).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			display.Icon(c, lucide.Compass(), display.IconProps{}).FontSize(48).TextColor(tk.TextQuaternary).Margin(0, 0, 16, 0)
			ui.Column(c).FillWidth().MaxWidth(400).Gap(16).Children(func() {
				if rtGuideCard(c, lucide.FolderOpen(), tk.Gold, "工作区文件", "浏览会话工作区的文件", a.chordFor("workspace-files"), nil) {
					a.rightActive = pane
					a.openFilesTab()
				}
				if rtGuideCard(c, lucide.Terminal(), tk.Blue, "新建终端", "在会话工作区运行命令", a.chordFor("new-terminal"), func() {
					if action.ActionIcon(c, lucide.ChevronDown(), action.ActionIconProps{Size: theme.Small, Title: "选择 Shell"}).Clicked() {
						a.toggleShellMenu()
					}
				}) {
					a.rightActive = pane
					a.shellMenu = false
					a.openTerminalTab(tools.ShellChoice{})
				}
				if a.shellMenu {
					ui.Scroll(c).MaxHeight(240).Children(func() {
						layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(8).Gap(6).Children(func() {
							a.rtShellChoices(c, pane)
						})
					})
				}
				if rtGuideCard(c, lucide.Globe(), tk.Blue, "浏览器", "浏览网页", a.chordFor("new-browser"), nil) {
					a.rightActive = pane
					a.openBlankBrowserTab()
				}
				if a.lastBrowserURL != "" {
					a.rtLastBrowser(c, pane)
				}
				if a.errText != "" {
					feedback.Alert(c, a.errText, feedback.AlertProps{Type: feedback.Error})
				}
			})
		})
	})
}

func (a *app) rtLastBrowser(c *ui.Context, pane int) {
	layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(10, 12).Gap(4).Children(func() {
		display.Text(c, "上次打开", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		title := a.lastBrowserTitle
		if title == "" {
			title = "网页"
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				display.Text(c, title, display.TextProps{Rows: 1})
				display.Text(c, a.lastBrowserURL, display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
			})
			if action.Button(c, "恢复页面", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.rightActive = pane
				a.openBrowserTab(a.lastBrowserURL)
			}
		})
	})
}

func (a *app) rtShellChoices(c *ui.Context, pane int) {
	switch {
	case a.shellLoading:
		if noteShellMenu != nil {
			noteShellMenu("正在读取 Shell…")
		}
		display.Text(c, "正在读取 Shell…", display.TextProps{Type: display.TextSecondary, FontSize: 12})
	case a.shellLoadErr != "":
		feedback.Alert(c, "终端错误："+a.shellLoadErr, feedback.AlertProps{Type: feedback.Error})
		ui.Row(c).Children(func() {
			if action.Button(c, "重试", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.shellLoadErr = ""
				a.shellChoices = nil
				a.shellLoading = true
			}
		})
	case len(a.shellChoices) == 0:
		display.Text(c, "没有可用的 Shell", display.TextProps{Type: display.TextSecondary, FontSize: 12})
	default:
		items := make([]display.ListItem, len(a.shellChoices))
		for i, sh := range a.shellChoices {
			items[i] = display.ListItem{Key: strconv.Itoa(i), Label: sh.Name, Description: sh.Path, Icon: lucide.SquareTerminal()}
		}
		if k := display.List(c, display.ListProps{Compact: true, Variant: display.ListFilled, Items: items}); k != "" {
			if i, err := strconv.Atoi(k); err == nil && i < len(a.shellChoices) {
				a.rightActive = pane
				a.shellMenu = false
				a.shellLoading = false
				a.openTerminalTab(a.shellChoices[i])
			}
		}
	}
}

func rtFileIcon(name string, dir bool) *ui.SVG {
	switch {
	case dir:
		return lucide.Folder()
	case cimui.ImageMime(strings.ToLower(filepath.Ext(name))) != "":
		return lucide.FileImage()
	case strings.HasSuffix(strings.ToLower(name), ".md"):
		return lucide.FileText()
	case rtCodeLanguage(name) != "":
		return lucide.FileCode()
	default:
		return lucide.File()
	}
}

func (a *app) rightFiles(c *ui.Context, pane int) {
	root := a.workspaceDir()
	if strings.TrimSpace(root) == "" {
		feedback.Alert(c, "这个会话没有工作区目录。", feedback.AlertProps{Type: feedback.Warning})
		return
	}
	full, rel, outside := a.filesLocation()
	if outside {
		feedback.Alert(c, "这个目录在工作区之外，侧栏不会读取它。", feedback.AlertProps{Type: feedback.Warning})
		return
	}
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		if action.ActionIcon(c, lucide.House(), action.ActionIconProps{Size: theme.Small, Title: "工作区文件根"}).Clicked() {
			a.rightFilesDir = ""
		}
		crumbs := []nav.BreadcrumbItem{{Title: "工作区"}}
		if rel != "" && rel != "." {
			crumbs[0].OnClick = func() { a.rightFilesDir = "" }
			parts := strings.Split(rel, "/")
			for i, part := range parts {
				item := nav.BreadcrumbItem{Title: part}
				if i < len(parts)-1 {
					dir := strings.Join(parts[:i+1], "/")
					item.OnClick = func() { a.rightFilesDir = dir }
				}
				crumbs = append(crumbs, item)
			}
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).FontSize(12).Children(func() {
			nav.Breadcrumb(c, nav.BreadcrumbProps{Items: crumbs})
		})
		if action.ActionIcon(c, lucide.RefreshCw(), action.ActionIconProps{Size: theme.Small, Title: "重新读取"}).Clicked() {
			a.rightFilesDir = rel
		}
	})
	entries, err := os.ReadDir(full)
	if err != nil {
		if os.IsNotExist(err) {
			feedback.Alert(c, "这个目录不在了。可能已被移动或删除。", feedback.AlertProps{Type: feedback.Warning})
			return
		}
		info, statErr := os.Stat(full)
		if statErr == nil && !info.IsDir() {
			feedback.Alert(c, "这不是一个目录。", feedback.AlertProps{Type: feedback.Warning})
			return
		}
		feedback.Alert(c, "读取失败："+err.Error(), feedback.AlertProps{Type: feedback.Warning})
		return
	}
	if len(entries) == 0 {
		display.Text(c, "空目录", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
	})
	if len(entries) > 200 {
		display.Text(c, "条目太多，只显示了一部分。", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		entries = entries[:200]
	}
	items := make([]display.ListItem, len(entries))
	for i, e := range entries {
		label := e.Name()
		if e.IsDir() {
			label += "/"
		}
		items[i] = display.ListItem{Key: label, Label: label, Icon: rtFileIcon(e.Name(), e.IsDir())}
	}
	picked := display.List(c, display.ListProps{Compact: true, Items: items})
	if picked == "" {
		return
	}
	name := strings.TrimSuffix(picked, "/")
	target := name
	if rel != "" && rel != "." {
		target = rel + "/" + name
	}
	if strings.HasSuffix(picked, "/") {
		a.rightFilesDir = target
		return
	}
	a.rightActive = pane
	if strings.HasSuffix(strings.ToLower(name), ".md") {
		a.openMarkdownTab(target)
	} else {
		a.openTextTab(target)
	}
}

func (a *app) filesLocation() (full, rel string, outside bool) {
	root := filepath.Clean(a.workspaceDir())
	full = filepath.Clean(filepath.Join(root, filepath.FromSlash(a.rightFilesDir)))
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return full, "", true
	}
	return full, filepath.ToSlash(rel), false
}

func (a *app) openTextTab(rel string) {
	full := rel
	if !filepath.IsAbs(full) {
		full = filepath.Join(a.workspaceDir(), filepath.FromSlash(rel))
	}
	root := filepath.Clean(a.workspaceDir())
	if relPath, err := filepath.Rel(root, filepath.Clean(full)); err != nil || relPath == ".." || strings.HasPrefix(relPath, ".."+string(filepath.Separator)) {
		a.errText = "这个目录在工作区之外，侧栏不会读取它。"
		return
	}
	info, err := os.Stat(full)
	if err != nil {
		a.errText = "无法打开文件: " + err.Error()
		return
	}
	if info.IsDir() {
		if relPath, err := filepath.Rel(root, filepath.Clean(full)); err == nil {
			a.rightFilesDir = filepath.ToSlash(relPath)
		}
		return
	}
	if !info.Mode().IsRegular() {
		a.errText = "这不是文件或目录，没法打开。"
		return
	}
	b, err := os.ReadFile(full)
	if err != nil {
		a.errText = "无法打开文件: " + err.Error()
		return
	}
	a.errText = ""
	tab := sideTab{kind: "text", title: filepath.Base(full), body: string(b), draft: string(b), path: full, size: info.Size()}
	if mime := cimui.ImageMime(strings.ToLower(filepath.Ext(full))); mime != "" {
		tab.kind, tab.body = "image", ""
		if cfg, err := decodeImageConfig(b, mime); err == nil {
			tab.imgW, tab.imgH = cfg.Width, cfg.Height
		}
		if src, err := ui.DecodeImage(b); err == nil {
			tab.img = src
		}
	}
	tabs, index, guide := a.paneSlots(a.rightActive)
	tab.id = len(*tabs) + 1
	*tabs = append(*tabs, tab)
	*index = len(*tabs) - 1
	*guide = false
}

// rtCodeLanguage names the highlighter language of a source file, or "" for plain text.
func rtCodeLanguage(path string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	switch ext {
	case "go", "ts", "tsx", "js", "jsx", "mjs", "cjs", "py", "rs", "c", "h", "cc", "cpp", "hpp", "cs", "java", "kt",
		"swift", "rb", "php", "lua", "sql", "json", "yaml", "yml", "toml", "xml", "html", "css", "scss",
		"sh", "bash", "zsh", "ps1", "bat", "diff", "md":
		return ext
	}
	return ""
}

// rtWorkspacePath is path relative to the workspace, prefixed with the workspace folder name,
// or "" when path is outside it.
func (a *app) rtWorkspacePath(path string) string {
	if path == "" {
		return ""
	}
	root := filepath.Clean(a.workspaceDir())
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return filepath.Base(root) + "/" + filepath.ToSlash(rel)
}

// rtPathRow shows a file tab's location, its view switch and the open-externally action.
func (a *app) rtPathRow(c *ui.Context, tab *sideTab, extra func()) {
	ui.Row(c).Shrink(0).Padding(8, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		var crumbs []nav.BreadcrumbItem
		if rel := a.rtWorkspacePath(tab.path); rel != "" {
			for _, part := range strings.Split(rel, "/") {
				crumbs = append(crumbs, nav.BreadcrumbItem{Title: part})
			}
		} else if tab.path != "" {
			crumbs = []nav.BreadcrumbItem{{Title: filepath.Base(filepath.Dir(tab.path))}, {Title: filepath.Base(tab.path)}}
		} else {
			crumbs = []nav.BreadcrumbItem{{Title: tab.title}}
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
			nav.Breadcrumb(c, nav.BreadcrumbProps{Items: crumbs})
		})
		if extra != nil {
			extra()
		}
		if tab.path != "" && action.ActionIcon(c, lucide.FolderOpen(), action.ActionIconProps{Size: theme.Small, Title: "在文件资源管理器中打开"}).Clicked() {
			revealInExplorer(tab.path)
		}
		if tab.path != "" && action.ActionIcon(c, lucide.ExternalLink(), action.ActionIconProps{Size: theme.Small, Title: "用系统程序打开"}).Clicked() {
			openExternal(tab.path)
		}
	})
}

func (a *app) rightText(c *ui.Context, tab *sideTab) {
	if tab.draft == "" {
		tab.draft = tab.body
	}
	if tab.draft != tab.body {
		tab.dirty = true
	}
	a.rtPathRow(c, tab, func() {
		label := "保存"
		if !tab.dirty {
			label = "已保存"
		}
		btn := action.Button(c, label, action.ButtonProps{Size: theme.Small})
		if !tab.dirty {
			btn.Disabled(true)
		}
		if btn.Clicked() && tab.path != "" && tab.dirty {
			if err := os.WriteFile(tab.path, []byte(tab.draft), 0o644); err != nil {
				a.errText = "无法保存文件: " + err.Error()
				return
			}
			tab.body = tab.draft
			tab.dirty = false
			if info, err := os.Stat(tab.path); err == nil {
				tab.size = info.Size()
			}
		}
	})
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Padding(0, 12, 12, 12).Children(func() {
		field.TextArea(c, &tab.draft, field.TextAreaProps{MinRows: 18, MaxRows: 40}).Grow(1)
	})
}

// refreshTextTab reloads an open text tab after a tool writes that file.
// A tab the user is editing is left alone.
func (a *app) refreshTextTab(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(a.workspaceDir(), filepath.FromSlash(path))
	}
	full = filepath.Clean(full)
	b, err := os.ReadFile(full)
	if err != nil {
		return
	}
	for i := range a.rightTabs {
		tab := &a.rightTabs[i]
		if tab.kind != "text" || filepath.Clean(tab.path) != full || tab.dirty {
			continue
		}
		tab.body = string(b)
		tab.draft = tab.body
		tab.size = int64(len(b))
	}
}

func (a *app) rightImage(c *ui.Context, tab *sideTab, width float32) {
	a.rtPathRow(c, tab, nil)
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).Padding(0, 12, 12, 12).Children(func() {
			w := max(width-24, 40)
			h := w * 0.625
			if tab.imgW > 0 && tab.imgH > 0 {
				h = w * float32(tab.imgH) / float32(tab.imgW)
			}
			display.Image(c, tab.img, display.ImageProps{
				Width: w, Height: h, Variant: display.ImageFilled, Contain: true, Failed: tab.img == nil, Alt: tab.title,
			})
			ui.Row(c).Padding(8, 0).Gap(8).Children(func() {
				if tab.imgW > 0 && tab.imgH > 0 {
					display.Tag(c, fmt.Sprintf("%d × %d", tab.imgW, tab.imgH), display.TagProps{Size: theme.Small})
				}
				display.Tag(c, strings.ToUpper(strings.TrimPrefix(filepath.Ext(tab.path), "."))+" · "+fileSizeText(tab.size), display.TagProps{Size: theme.Small})
			})
		})
	})
}

const maxTerminals = 8

// maxTerminalInputBytes is the harness terminal input budget, in UTF-8 bytes.
const maxTerminalInputBytes = 64 * 1024

func (a *app) terminalCount() int {
	n := 0
	for _, tab := range a.rightTabs {
		if tab.kind == "terminal" {
			n++
		}
	}
	return n
}

func (a *app) newSidebarTerminal(choice tools.ShellChoice) *tools.TerminalSession {
	sh := tools.NewTerminalSession(a.workspaceDir())
	if choice.Path != "" {
		sh.Use(choice.Path, choice.Kind)
	}
	sh.SetOnOutput(func() {
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Update(func() {})
		}
	})
	return sh
}

func (a *app) openTerminalTab(choice tools.ShellChoice) {
	if a.terminalCount() >= maxTerminals {
		a.errText = "终端数量已达上限，请关闭不用的终端后重试。已退出的终端也计入数量。"
		return
	}
	dir := a.workspaceDir()
	sh := a.newSidebarTerminal(choice)
	title := "终端"
	if choice.Name != "" {
		title = choice.Name
	}
	a.placeTab(sideTab{
		kind: "terminal", title: title,
		body:     "工作目录 " + dir + "\n",
		shell:    sh,
		status:   "正在读取终端环境…",
		phaseGen: a.viewGen,
	})
}

// placeTab shows tab in the active pane. A selected 开始 tab gives way to it;
// otherwise it opens as a new tab.
func (a *app) placeTab(tab sideTab) {
	tabs, index, guide := a.paneSlots(a.rightActive)
	if !*guide && *index >= 0 && *index < len(*tabs) && (*tabs)[*index].kind == "guide" {
		tab.id = (*tabs)[*index].id
		(*tabs)[*index] = tab
	} else {
		tab.id = len(*tabs) + 1
		*tabs = append(*tabs, tab)
		*index = len(*tabs) - 1
	}
	*guide = false
}

// openFilesTab focuses the pane's file page, opening one when it has none.
func (a *app) openFilesTab() {
	tabs, index, guide := a.paneSlots(a.rightActive)
	for i := range *tabs {
		if (*tabs)[i].kind == "files" {
			*index = i
			*guide = false
			return
		}
	}
	a.errText = ""
	a.placeTab(sideTab{kind: "files", title: "工作区文件"})
}

// openBlankBrowserTab opens a browser page with an empty address bar.
func (a *app) openBlankBrowserTab() {
	a.errText = ""
	a.placeTab(sideTab{kind: "browser", title: "网页", urlAt: -1})
}

// noteShellMenu observes the shell menu while it is being drawn.
// Tests use it to see 正在读取 Shell… before a later build lists the shells.
var noteShellMenu func(string)

// loadShellChoices lists shells for the guide menu. Tests replace it to force a discovery failure.
var loadShellChoices = func() ([]tools.ShellChoice, error) {
	return tools.AvailableShells(), nil
}

// settleShellMenu finishes a shell menu that opened on 正在读取 Shell….
func (a *app) settleShellMenu() {
	if !a.shellMenu || !a.shellLoading {
		return
	}
	choices, err := loadShellChoices()
	if err != nil {
		a.shellChoices = nil
		a.shellLoadErr = err.Error()
		a.shellLoading = false
		return
	}
	a.shellLoadErr = ""
	a.shellChoices = choices
	a.shellLoading = false
}

// noteTerminalStatus observes a terminal status while it is being drawn.
// Tests use it to see 正在启动… before a later frame in the same burst replaces it.
var noteTerminalStatus func(string)

// settleStartingTerminals finishes shells opened as 正在启动….
// The opening build draws that status; a later build shows the result.
func (a *app) settleStartingTerminals() {
	a.settleStartingPane(a.rightTabs)
}

func (a *app) settleStartingPane(tabs []sideTab) {
	for i := range tabs {
		tab := &tabs[i]
		if tab.kind != "terminal" || tab.shell == nil {
			continue
		}
		if tab.status == "正在读取终端环境…" {
			if tab.phaseGen == a.viewGen {
				continue
			}
			tab.status = "正在启动…"
			tab.phaseGen = a.viewGen
			continue
		}
		if tab.status != "正在启动…" && tab.status != "正在连接…" {
			continue
		}
		if tab.phaseGen == a.viewGen {
			continue
		}
		if err := tab.shell.EnsureStarted(); err != nil {
			tab.status = "终端错误：" + err.Error()
		} else {
			tab.status = ""
		}
	}
}

func (a *app) openMarkdownTab(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		a.errText = "先填写 Markdown 路径"
		return
	}
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(a.workspaceDir(), path)
	}
	b, err := os.ReadFile(full)
	if err != nil {
		a.errText = "无法打开 Markdown: " + err.Error()
		return
	}
	a.errText = ""
	title := filepath.Base(full)
	tabs, index, guide := a.paneSlots(a.rightActive)
	*tabs = append(*tabs, sideTab{
		id: len(*tabs) + 1, kind: "markdown", title: title, body: string(b), path: full,
	})
	*index = len(*tabs) - 1
	*guide = false
}

func (a *app) openBrowserTab(raw string) {
	raw, errText := normalizeBrowserURL(raw)
	if errText != "" {
		a.errText = errText
		return
	}
	tabs, index, guide := a.paneSlots(a.rightActive)
	*tabs = append(*tabs, sideTab{
		id: len(*tabs) + 1, kind: "browser", title: "网页",
		url: raw, urls: []string{raw}, urlAt: 0,
	})
	*index = len(*tabs) - 1
	*guide = false
	if a.loadBrowser(&(*tabs)[*index], raw) {
		a.rememberBrowser((*tabs)[*index].title, raw)
	} else {
		if page := (*tabs)[len(*tabs)-1].page; page != nil {
			page.Destroy()
		}
		*tabs = (*tabs)[:len(*tabs)-1]
		if len(*tabs) == 0 {
			*guide = true
			*index = 0
		} else if *index >= len(*tabs) {
			*index = len(*tabs) - 1
		}
	}
}

func (a *app) closeRightTab(i int) {
	tabs, index, guide := a.paneSlots(a.rightActive)
	if i < 0 || i >= len(*tabs) {
		return
	}
	tab := (*tabs)[i]
	if tab.kind == "browser" && strings.TrimSpace(tab.url) != "" {
		a.rememberBrowser(tab.title, tab.url)
	}
	if tab.shell != nil {
		tab.shell.Close()
	}
	if tab.page != nil {
		tab.page.Destroy()
	}
	*tabs = append((*tabs)[:i], (*tabs)[i+1:]...)
	if len(*tabs) == 0 {
		*guide = true
		*index = 0
		return
	}
	if i < *index {
		*index--
	}
	if *index >= len(*tabs) {
		*index = len(*tabs) - 1
	}
}

func limitUTF16(value string, max int) string {
	units := 0
	end := 0
	for _, r := range value {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		if units+n > max {
			break
		}
		units += n
		end += utf8.RuneLen(r)
	}
	return value[:end]
}

func (a *app) commitTerminalRename(tab *sideTab) {
	next := strings.TrimSpace(limitUTF16(a.termRenameText, 120))
	if next != "" && next != tab.title {
		tab.title = next
	}
	a.termRenameID = 0
}

func (a *app) terminalRenameField(c *ui.Context, tab *sideTab) {
	a.termRenameText = limitUTF16(a.termRenameText, 120)
	ui.Column(c).Width(160).Shrink(0).Children(func() {
		in := field.Input(c, &a.termRenameText, field.InputProps{Size: theme.Small}).Label("终端名称").AutoFocus().OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyEscape:
				a.termRenameID = 0
				return true
			case ui.KeyEnter:
				a.termRenameText = k.Text()
				a.commitTerminalRename(tab)
				return true
			default:
				return false
			}
		})
		if in.Submitted() {
			a.commitTerminalRename(tab)
		}
	})
}

// terminalConnectionLost reports a started shell whose process is gone.
// Starting, connecting, exited, failed, and closed screens keep their own copy.
func terminalConnectionLost(tab *sideTab) bool {
	if tab == nil || tab.shell == nil {
		return false
	}
	switch tab.status {
	case "正在启动…", "正在连接…", "正在读取终端环境…", "终端已关闭。", "输入缓冲区已满，请重新连接后重试。", "终端连接已结束，请重新连接。", "终端画面传输异常，请重新连接。":
		return false
	}
	if strings.HasPrefix(tab.status, "进程已退出") || strings.HasPrefix(tab.status, "终端错误") {
		return false
	}
	return !tab.shell.Connected()
}

// rtStatusTag shows a terminal's state at the end of its info row.
func rtStatusTag(c *ui.Context, tab *sideTab) {
	var label string
	var color display.TagColor
	switch {
	case tab.status == "" && tab.shell != nil && tab.shell.Connected():
		label, color = "运行中", display.TagSuccess
	case tab.status == "":
		return
	case tab.status == "连接已断开。" || terminalNeedsReconnect(tab.status):
		label, color = "已断开", display.TagError
	case strings.HasPrefix(tab.status, "终端错误"):
		label, color = "不可用", display.TagError
	case strings.HasPrefix(tab.status, "进程已退出"):
		label, color = tab.status, display.TagWarning
	case tab.status == "输入缓冲区已满，请重新连接后重试。":
		label, color = "输入已暂停", display.TagWarning
	default:
		label, color = tab.status, display.TagProcessing
	}
	display.Tag(c, label, display.TagProps{Color: color, Size: theme.Small}).Shrink(0)
}

// rtNotice is a terminal or browser message with its buttons under it.
func rtNotice(c *ui.Context, typ feedback.AlertType, title string, actions func()) {
	ui.Column(c).Shrink(0).Gap(6).Children(func() {
		feedback.Alert(c, title, feedback.AlertProps{Type: typ})
		if actions != nil {
			ui.Row(c).Gap(6).Justify(ui.End).Children(actions)
		}
	})
}

func rtSmallButton(c *ui.Context, label string) bool {
	return action.Button(c, label, action.ButtonProps{Size: theme.Small}).Clicked()
}

func (a *app) rightTerminal(c *ui.Context, pane int, tab *sideTab) {
	tk := theme.TokensOf(c)
	if terminalConnectionLost(tab) {
		tab.status = "连接已断开。"
	}
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Padding(10).Gap(10).Children(func() {
		if tab.status == "终端已关闭。" {
			display.Empty(c, display.EmptyProps{Icon: lucide.SquareTerminal(), Title: "终端已关闭。", Action: func() {
				if rtSmallButton(c, "新建终端") {
					a.rightActive = pane
					tabs, index, _ := a.paneSlots(pane)
					if *index >= 0 && *index < len(*tabs) && (*tabs)[*index].status == "终端已关闭。" {
						a.closeRightTab(*index)
					}
					a.openTerminalTab(tools.ShellChoice{})
				}
			}})
			return
		}
		ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.termRenameID == tab.id {
				a.terminalRenameField(c, tab)
			} else {
				name := display.Tag(c, tab.title, display.TagProps{Icon: lucide.SquareTerminal(), Size: theme.Small}).
					Shrink(0).Label("重命名终端「" + tab.title + "」")
				overlay.Tooltip(c, name, "双击重命名", overlay.TooltipProps{})
				if name.DoubleClicked() {
					a.termRenameID = tab.id
					a.termRenameText = tab.title
				}
			}
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				display.Text(c, a.workspaceDir(), display.TextProps{Type: display.TextSecondary, FontSize: 12, Code: true, Rows: 1})
			})
			rtStatusTag(c, tab)
		})
		if tab.shell == nil {
			rtNotice(c, feedback.Warning, "此终端已不存在，请新建终端。", func() {
				if rtSmallButton(c, "新建终端") {
					a.openTerminalTab(tools.ShellChoice{})
				}
			})
			return
		}
		if terminalNeedsReconnect(tab.status) {
			rtNotice(c, feedback.Error, "终端错误："+tab.status, func() {
				if rtSmallButton(c, "重试") {
					if tab.shell != nil {
						tab.shell.Close()
					}
					tab.shell = a.newSidebarTerminal(tools.ShellChoice{})
					tab.status = "正在连接…"
					tab.phaseGen = a.viewGen
					tab.inputBlocked = false
				}
			})
		} else if tab.status == "连接已断开。" {
			rtNotice(c, feedback.Warning, "连接已断开。", func() {
				if rtSmallButton(c, "重新连接") {
					if tab.shell != nil {
						tab.shell.Close()
					}
					tab.shell = a.newSidebarTerminal(tools.ShellChoice{})
					tab.status = "正在连接…"
					tab.phaseGen = a.viewGen
					tab.inputBlocked = false
				}
			})
		} else if tab.status != "" {
			if noteTerminalStatus != nil {
				noteTerminalStatus(tab.status)
			}
			failed := strings.HasPrefix(tab.status, "终端错误") && tab.shell != nil
			exited := strings.HasPrefix(tab.status, "进程已退出")
			switch {
			case failed:
				rtNotice(c, feedback.Error, tab.status, func() {
					if rtSmallButton(c, "重试") {
						if err := tab.shell.EnsureStarted(); err != nil {
							tab.status = "终端错误：" + err.Error()
						} else {
							tab.status = ""
						}
					}
				})
			case exited:
				rtNotice(c, feedback.Warning, tab.status, func() {
					if rtSmallButton(c, "新建终端") {
						a.openTerminalTab(tools.ShellChoice{})
					}
				})
			case tab.inputBlocked:
			default:
				if !strings.HasPrefix(tab.status, "正在") {
					feedback.Alert(c, tab.status, feedback.AlertProps{Type: feedback.Info})
				}
			}
		}
		if tab.inputBlocked {
			rtNotice(c, feedback.Warning, "输入缓冲区已满，请重新连接后重试。", func() {
				if rtSmallButton(c, "重新连接") {
					tab.inputBlocked = false
					if tab.status == "输入缓冲区已满，请重新连接后重试。" {
						tab.status = ""
					}
				}
			})
		}
		if tab.shell != nil {
			if screen := tab.shell.Screen(); screen != "" {
				tab.body = screen
			}
		}
		liveVT := tab.shell != nil && tab.shell.Emulator() != nil &&
			tab.status != "连接已断开。" && !terminalNeedsReconnect(tab.status) &&
			!strings.HasPrefix(tab.status, "终端错误") && !strings.HasPrefix(tab.status, "进程已退出") &&
			tab.status != "终端已关闭。" && tab.status != "输入缓冲区已满，请重新连接后重试。"
		if liveVT {
			ui.Column(c).Grow(1).Basis(0).MinHeight(0).Radius(tk.BorderRadius).Border(1, tk.BorderSecondary).Clip().Children(func() {
				terminal.View(c.Key(tab.id), tab.shell.Emulator()).Grow(1).AutoFocus()
			})
		} else {
			ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				if strings.TrimSpace(tab.body) != "" {
					code.Highlighter(c, tab.body, code.HighlighterProps{Language: "bash", Variant: code.Filled, Wrap: true})
				}
			})
		}
		if !liveVT && tab.status != "连接已断开。" && !terminalNeedsReconnect(tab.status) {
			ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
				var in ui.Element
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
					in = field.Input(c, &a.rightTermIn, field.InputProps{
						Variant: field.InputFilled, Prefix: lucide.ChevronRight(), Placeholder: "输入命令，回车执行",
					}).Label("终端输入")
				})
				run := action.ActionIcon(c, lucide.CornerDownLeft(), action.ActionIconProps{Title: "运行"})
				if run.Clicked() || in.Submitted() {
					a.runTerminalLine(tab)
				}
			})
		}
	})
}

func (a *app) runTerminalLine(tab *sideTab) {
	line := strings.TrimSpace(a.rightTermIn)
	if line == "" || tab.inputBlocked {
		return
	}
	if len(line) > maxTerminalInputBytes {
		a.rightTermIn = ""
		tab.inputBlocked = true
		tab.status = "输入缓冲区已满，请重新连接后重试。"
		return
	}
	a.rightTermIn = ""
	if tab.shell == nil {
		tab.shell = a.newSidebarTerminal(tools.ShellChoice{})
	}
	payload, err := json.Marshal(map[string]string{"command": line})
	if err != nil {
		tab.body += err.Error() + "\n"
		return
	}
	out, failed := tab.shell.Run(context.Background(), string(payload))
	if screen := tab.shell.Screen(); screen != "" {
		tab.body = screen
	}
	if out != "" && !strings.Contains(tab.body, out) {
		tab.body += out + "\n"
	}
	if failed && !strings.Contains(out, line) && !strings.Contains(tab.body, line) {
		tab.body += "(命令未成功)\n"
	}
	if tab.shell != nil {
		if code, ended := tab.shell.ExitStatus(); ended {
			tab.status = "进程已退出（" + code + "）"
		} else if status := terminalRunStatus(out, tab.shell.Connected()); status != "" {
			tab.status = status
		}
	}
}

func terminalNeedsReconnect(status string) bool {
	return status == "终端连接已结束，请重新连接。" || status == "终端画面传输异常，请重新连接。"
}

func terminalRunStatus(out string, connected bool) string {
	if strings.Contains(out, "会话已退出") {
		return "终端连接已结束，请重新连接。"
	}
	if strings.Contains(out, "无法接收命令") {
		return "终端画面传输异常，请重新连接。"
	}
	if !connected && !strings.Contains(out, "启动持久 bash") {
		return "终端连接已结束，请重新连接。"
	}
	return ""
}

// openSubagentAside shows a finished or running one-shot subagent record in
// the right sidebar. These runs are not separate continuable sessions.
func (a *app) openSubagentAside(m *uiMsg) {
	label := subagentLabel(m)
	a.rightOpen = true
	a.rightActive = 0
	tabs, index, guide := a.paneSlots(0)
	*guide = false
	*tabs = append(*tabs, sideTab{
		id: len(*tabs) + 1, kind: "record", title: label, body: m.text,
	})
	*index = len(*tabs) - 1
}

func (a *app) rightRecord(c *ui.Context, tab *sideTab) {
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).Padding(12).Gap(10).Children(func() {
			feedback.Alert(c, "一次性子智能体记录", feedback.AlertProps{
				Type: feedback.Secondary, Description: "一次性任务不支持后续消息，可在这里查看完整执行记录。",
			})
			if tab.body != "" {
				lmd.Markdown(c, tab.body, lmd.MarkdownProps{FontSize: 14})
			}
		})
	})
}

func (a *app) rightMarkdown(c *ui.Context, tab *sideTab) {
	a.rtPathRow(c, tab, func() {
		action.Segmented(c, &tab.mdView, []string{"预览", "源码"}, action.SegmentedProps{Size: theme.Small})
	})
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
		ui.Column(c).Padding(0, 12, 12, 12).Gap(6).Children(func() {
			if tab.mdView == 1 {
				code.Highlighter(c, tab.body, code.HighlighterProps{Language: "markdown", Variant: code.Filled, Wrap: true})
				return
			}
			body := tab.body
			if source, rest, ok := splitFrontmatter(tab.body); ok {
				body = rest
				keys, values, verbatim, empty := frontmatterFields(source)
				if verbatim {
					code.Highlighter(c, source, code.HighlighterProps{Language: "yaml", Variant: code.Filled, Wrap: true})
				} else if !empty {
					layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Padding(10, 12).Gap(4).Children(func() {
						for i := range keys {
							ui.Row(c.Key(i)).Gap(8).AlignItems(ui.Start).Children(func() {
								display.Text(c, keys[i], display.TextProps{Strong: true, FontSize: 12})
								display.Text(c, values[i], display.TextProps{FontSize: 12})
							})
						}
					})
				}
			}
			if tab.md == nil {
				tab.md = a.fileMarkdownOptions(filepath.Dir(tab.path))
			}
			a.markdownBodyWith(c, body, tab.md)
		})
	})
}

func (a *app) rightBrowser(c *ui.Context, pane, idx int) {
	tabs, _, _ := a.paneSlots(pane)
	tab := &(*tabs)[idx]
	icon := func(svg *ui.SVG, title string) bool {
		return action.ActionIcon(c, svg, action.ActionIconProps{Size: theme.Small, Title: title}).Clicked()
	}
	ui.Row(c).Shrink(0).Padding(8, 12).Gap(4).AlignItems(ui.Center).Children(func() {
		if icon(lucide.ArrowLeft(), "后退") {
			a.rightActive = pane
			a.browse(idx, -1)
		}
		if icon(lucide.ArrowRight(), "前进") {
			a.rightActive = pane
			a.browse(idx, 1)
		}
		if icon(lucide.RotateCw(), "刷新") {
			a.rightActive = pane
			a.browse(idx, 0)
		}
		var addr ui.Element
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(0, 4).Children(func() {
			addr = field.Input(c, &tab.url, field.InputProps{
				Variant: field.InputFilled, Size: theme.Small, Prefix: lucide.Globe(), Placeholder: "输入 HTTP(S) 地址",
			}).Label("网页地址")
		})
		if icon(lucide.CornerDownLeft(), "前往") || addr.Submitted() {
			a.rightActive = pane
			a.visitBrowser(idx, tab.url)
		}
		if icon(lucide.ExternalLink(), "在系统浏览器中打开") {
			openExternal(tab.url)
		}
	})
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).Padding(0, 12, 12, 12).Gap(8).Children(func() {
		if tab.addressUnknown {
			feedback.Alert(c, "URL 已变化", feedback.AlertProps{Type: feedback.Info, Description: "页面已跳转；当前载体无法读取新的 URL。"})
		}
		if tab.status != "" {
			display.Text(c, tab.status, display.TextProps{Type: display.TextSecondary, FontSize: 12})
		}
		if a.errText != "" {
			feedback.Alert(c, a.errText, feedback.AlertProps{Type: feedback.Error})
		}
		if tab.page != nil {
			ui.WebView(c, tab.page).Grow(1)
		} else if len(tab.urls) == 0 {
			ui.Column(c).Grow(1).Justify(ui.Center).Children(func() {
				display.Empty(c, display.EmptyProps{Icon: lucide.Globe(), Description: "输入 HTTP(S) 地址开始浏览"})
			})
		} else if tab.body != "" {
			ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
				display.Text(c, tab.body, display.TextProps{}).Selectable()
			})
		}
	})
}

func normalizeBrowserURL(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "请输入地址。"
	}
	if len(raw) > 2048 {
		return "", "这个地址无效或过长。"
	}
	if !browserScheme(raw) {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return "", "这个地址无效或过长。"
	}
	if u.User != nil {
		return "", "地址不能包含用户名或密码。"
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。"
	}
	if u.Host == "" {
		return "", "这个地址无效或过长。"
	}
	return raw, ""
}

// browserScheme reports a URI scheme before the first colon. A dotted name
// such as example.com:8080 is a host and port, not a scheme.
func browserScheme(raw string) bool {
	i := strings.Index(raw, ":")
	if i <= 0 || strings.Contains(raw[:i], ".") {
		return false
	}
	for _, r := range raw[:i] {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func (a *app) visitBrowser(idx int, raw string) {
	raw, errText := normalizeBrowserURL(raw)
	if errText != "" {
		a.errText = errText
		return
	}
	tabs, _, _ := a.paneSlots(a.rightActive)
	if idx < 0 || idx >= len(*tabs) {
		return
	}
	tab := &(*tabs)[idx]
	prevAt, prevURL := tab.urlAt, tab.url
	prevURLs := append([]string{}, tab.urls...)
	tab.urls = append(tab.urls[:tab.urlAt+1], raw)
	tab.urlAt = len(tab.urls) - 1
	tab.url = raw
	if !a.loadBrowser(tab, raw) {
		tab.urls, tab.urlAt, tab.url = prevURLs, prevAt, prevURL
	}
}

func (a *app) browse(idx, delta int) {
	tabs, _, _ := a.paneSlots(a.rightActive)
	if idx < 0 || idx >= len(*tabs) {
		return
	}
	tab := &(*tabs)[idx]
	if tab.page != nil {
		switch delta {
		case -1:
			if tab.page.Page().CanGoBack() {
				tab.status = "正在打开…"
				tab.page.Page().GoBack()
			}
		case 1:
			if tab.page.Page().CanGoForward() {
				tab.status = "正在打开…"
				tab.page.Page().GoForward()
			}
		default:
			tab.status = "正在打开…"
			tab.page.Page().Reload()
		}
		return
	}
	if delta == 0 {
		if len(tab.urls) > 0 {
			a.loadBrowser(tab, tab.url)
		}
		return
	}
	next := tab.urlAt + delta
	if next < 0 || next >= len(tab.urls) {
		return
	}
	prevAt := tab.urlAt
	tab.urlAt = next
	tab.url = tab.urls[next]
	if !a.loadBrowser(tab, tab.url) {
		tab.urlAt = prevAt
		tab.url = tab.urls[prevAt]
	}
}

// loadBrowser shows raw in the tab. A real window uses a web view; headless
// tests keep the readable text. It reports whether the page was admitted.
func (a *app) loadBrowser(tab *sideTab, raw string) bool {
	if a.win != nil {
		page := a.ensureBrowserPage(tab)
		if page == nil {
			return false
		}
		tab.status = "正在打开…"
		if err := page.Page().LoadURL(raw); err != nil {
			tab.status = ""
			a.errText = "页面加载失败；请刷新重试或在系统浏览器中打开。"
			return false
		}
		a.errText = ""
		return true
	}
	body, err := fetchPage(raw)
	if err != nil {
		a.errText = "页面加载失败；请刷新重试或在系统浏览器中打开。"
		return false
	}
	tab.body = body
	tab.status = ""
	a.errText = ""
	return true
}

func (a *app) ensureBrowserPage(tab *sideTab) *mygo.WebView {
	if a.win == nil {
		return nil
	}
	if tab.page != nil && !tab.page.IsDestroyed() {
		return tab.page
	}
	page, err := a.win.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		a.errText = "页面加载失败；请刷新重试或在系统浏览器中打开。"
		return nil
	}
	page.Page().OnDidFinishLoad(func() {
		current := page.Page().URL()
		a.onMain(func() {
			a.finishBrowserLoad(page, current, false)
		})
	})
	page.Page().OnDidFailLoad(func(*mygo.LoadError) {
		a.onMain(func() {
			a.finishBrowserLoad(page, "", true)
		})
	})
	tab.page = page
	return page
}

func (a *app) finishBrowserLoad(page *mygo.WebView, current string, failed bool) {
	tabs := a.rightTabs
	for i := range tabs {
		if tabs[i].page != page {
			continue
		}
		tabs[i].status = ""
		if current != "" {
			tabs[i].url = current
			tabs[i].addressUnknown = false
			a.rememberBrowser(tabs[i].title, current)
		} else if !failed && tabs[i].url != "" {
			tabs[i].addressUnknown = true
		}
		if failed {
			a.errText = "页面加载失败；请刷新重试或在系统浏览器中打开。"
		} else {
			a.errText = ""
		}
	}
}

func (a *app) rememberBrowser(title, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	a.lastBrowserURL = raw
	title = strings.TrimSpace(title)
	if title == "" {
		title = "网页"
	}
	a.lastBrowserTitle = title
}

func fetchPage(raw string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return "", err
	}
	return readablePage(string(b)), nil
}

func readablePage(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	var b strings.Builder
	in := false
	for _, r := range s {
		if r == '<' {
			in = true
			continue
		}
		if r == '>' {
			in = false
			b.WriteByte(' ')
			continue
		}
		if !in {
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func revealInExplorer(path string) {
	path = filepath.Clean(path)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// /select,path must be one argument. Hiding the window makes Explorer
		// start and immediately show nothing.
		cmd = exec.Command("explorer.exe", "/select,"+path)
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	_ = cmd.Start()
}

func openExternal(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	hideConsole(cmd)
	_ = cmd.Start()
}
