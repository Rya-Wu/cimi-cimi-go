package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	cimui "mygo-harness/internal/ui"
)

// ---- settings view ----

// settingsView is the headless/test fallback that renders the settings
// cards in the main area. Production opens settingsBody in a child window.
func (a *app) settingsView(c *ui.Context) {
	a.settingsBody(c)
}

// openSettings shows the settings child window (a real OS window that
// stays on top of the main one), or focuses the existing one. Headless
// runs (tests) have no window host and fall back to the main area.
func (a *app) openPlugins() {
	if strings.HasPrefix(a.selectedID, "page:") {
		a.selectedID = ""
	}
	a.page = "plugins"
}

func (a *app) openSettings() {
	a.page = "settings"
	a.selectedID = ""
	a.setSection = "账号"
}

// settingsWindowView is the content of the settings dialog. The dialog
// draws its own close button over the top-right corner, so the header
// leaves that corner empty.
func (a *app) settingsWindowView(c *ui.Context) {
	applyHarnessSelection(a.theme)
	c.SetTheme(a.theme)
	a.dispatchShortcuts(c)
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Padding(0, 44, 10, 4).Children(func() {
			display.Text(c, "设置", display.TextProps{Heading: 4})
			ui.Spacer(c)
			if action.Button(c, "打开配置文件", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.revealConfig()
			}
		})
		a.settingsBody(c)
	})
}

// settingsSections is the left nav of the settings window, mirroring the
// original app's sections.
var settingsSections = []display.ListItem{
	{Key: "账号", Label: "账号", Icon: lucide.CircleUser()},
	{Key: "通用设置", Label: "通用设置", Icon: lucide.Settings()},
	{Key: "模型", Label: "模型", Icon: lucide.Bot()},
	{Key: "桌宠", Label: "桌宠", Icon: lucide.Cat()},
	{Key: "内置插件", Label: "内置插件", Icon: lucide.Puzzle()},
	{Key: "技能", Label: "技能", Icon: lucide.Wrench()},
	{Key: "MCP", Label: "MCP", Icon: lucide.Server()},
	{Key: "记忆", Label: "记忆", Icon: lucide.Brain()},
	{Key: "Agent 预设", Label: "Agent 预设", Icon: lucide.ListTodo()},
}

// settingsBody is the settings window content: left nav + right panel.
func (a *app) settingsBody(c *ui.Context) {
	if a.setSection == "" || a.setSection == "账号与余额" {
		a.setSection = "账号"
	}
	ui.Row(c).Grow(1).Basis(0).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(188).Shrink(0).Padding(4, 8, 4, 0).Children(func() {
			if k := display.List(c, display.ListProps{Compact: true, Active: a.setSection, Items: settingsSections}); k != "" {
				a.setSection = k
			}
		})
		layout.Divider(c, layout.DividerProps{Vertical: true}).Height(0).AlignSelf(ui.Stretch)
		ui.List(c, &a.setList, 1, func(i int) {
			ui.Column(c).FillWidth().Padding(6, 8, 16, 24).Gap(12).Children(func() {
				switch a.setSection {
				case "通用设置":
					a.secGeneral(c)
				case "模型":
					a.secModel(c)
				case "桌宠":
					a.secPet(c)
				case "内置插件":
					a.secPlugins(c)
				case "技能":
					a.secSkills(c)
				case "MCP":
					a.secMCP(c)
				case "记忆":
					a.secMemory(c)
				case "Agent 预设":
					a.secPresets(c)
				default:
					a.secAccount(c)
				}
			})
		}).Grow(1).Basis(0)
	})
}

func (a *app) settingsPlaceholder(c *ui.Context, text string) {
	display.Empty(c, display.EmptyProps{Icon: lucide.Settings(), Description: text})
}

// setTitle is a section heading above a settings group.
func setTitle(c *ui.Context, title string) ui.Element {
	return display.Text(c, title, display.TextProps{Strong: true})
}

// setBlock is one outlined settings group; separate its rows with setDivider.
// setBlock is an outlined group on the modal's elevated surface; the
// Outlined variant's container fill would read as a dark hole in dark mode.
func setBlock(c *ui.Context, fn func()) ui.Element {
	return layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Background(theme.TokensOf(c).BgElevated).Children(fn)
}

func setDivider(c *ui.Context) {
	layout.Divider(c, layout.DividerProps{})
}

// setRow is one settings row: title and description on the left, the
// control on the right.
func setRow(c *ui.Context, title, desc string, control func()) ui.Element {
	return ui.Row(c).Gap(16).AlignItems(ui.Center).Padding(12, 16).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			display.Text(c, title, display.TextProps{})
			if desc != "" {
				display.Text(c, desc, display.TextProps{Type: display.TextSecondary, FontSize: 12})
			}
		})
		if control != nil {
			control()
		}
	})
}

// setSwitchRow is a setRow whose whole row toggles *on.
func setSwitchRow(c *ui.Context, title, desc string, on *bool) {
	row := layout.Block(c, layout.BlockProps{Variant: layout.BlockBorderless, Clickable: true})
	row.Children(func() {
		setRow(c, title, desc, func() {
			choice.Switch(c, on, choice.SwitchProps{}).Label(title)
		})
	})
	if row.Clicked() {
		*on = !*on
	}
}

// setHotkey shows a chord as key caps, or the empty-binding text.
func setHotkey(c *ui.Context, chord string) {
	if chord == "" {
		display.Text(c, chordText(chord), display.TextProps{Type: display.TextSecondary, FontSize: 12})
		return
	}
	display.Hotkey(c, chord, display.HotkeyProps{})
}

// ---- 账号 ----

func (a *app) secAccount(c *ui.Context) {
	signedIn := strings.TrimSpace(a.cfg.APIKey) != ""
	setTitle(c, "账号")
	setBlock(c, func() {
		if !signedIn {
			setRow(c, "尚未登录", "当前未登录 DeepSeek Harness 账号", func() {
				if action.Button(c, "添加 API Key", action.ButtonProps{Size: theme.Small}).Clicked() {
					a.setSection = "模型"
				}
			})
			setDivider(c)
			ui.Row(c).Padding(10, 16).Children(func() {
				display.Text(c, "登录 DeepSeek Harness 账号获取专属 API Key", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			})
			return
		}
		setRow(c, "已登录 Cimi", a.maskedKey(), nil)
	})
}

// ---- MCP ----

func (a *app) secMCP(c *ui.Context) {
	setTitle(c, "已接入的 MCP")
	display.Text(c, "配置文件："+mcpConfigPath(a.dataDir), display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
	display.Text(c, "会话和这份配置都在 .cmh/cimi-go 下。这里也会读 .cmh/mcp.json，以及当前工作区的 mcp.json。", display.TextProps{Type: display.TextSecondary, FontSize: 12})
	names := a.mcpServerNames()
	if len(names) == 0 {
		setBlock(c, func() {
			display.Empty(c, display.EmptyProps{
				Icon:        lucide.Server(),
				Title:       "还没有 MCP 服务器",
				Description: "填写名称和启动命令，接入外部工具",
			})
		})
	} else {
		setBlock(c, func() {
			for i, name := range names {
				if i > 0 {
					setDivider(c.Key(i))
				}
				n := name
				cfg := a.allMCPServers()[n]
				statusLabel, statusErr := a.mcp.serverStatus(n)
				ui.Row(c.Key("mcp-"+n)).Gap(12).AlignItems(ui.Start).Padding(12, 16).Children(func() {
					display.Icon(c, lucide.Server(), display.IconProps{}).Margin(2, 0, 0, 0)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							display.Text(c, n, display.TextProps{Strong: true})
							label := statusLabel
							tag := display.TagProps{Size: theme.Small}
							if label == "已连接" {
								tag.Color = display.TagSuccess
							} else if label == "错误" {
								tag.Color = display.TagError
							}
							display.Tag(c, label, tag)
						})
						cmd := strings.TrimSpace(cfg.Command + " " + strings.Join(cfg.Args, " "))
						if cmd != "" {
							display.Text(c, cmd, display.TextProps{Type: display.TextSecondary, FontSize: 12, Code: true, Rows: 1})
						}
						if statusErr != "" {
							display.Text(c, "最近错误："+cimui.Ellipsis(statusErr, 90), display.TextProps{Type: display.TextDanger, FontSize: 12, Rows: 1})
						}
					})
					label := "删除"
					if a.confirmRemoveMCP == n {
						label = "再次确认"
					}
					if action.Button(c, label, action.ButtonProps{Size: theme.Small}).Clicked() {
						a.removeMCPServerUI(n)
					}
				})
			}
		})
	}
	setTitle(c, "添加服务器")
	setBlock(c, func() {
		ui.Column(c).Gap(10).Padding(12, 16).Children(func() {
			a.mcpAddRow(c)
		})
	})
}

func (a *app) maskedKey() string {
	k := strings.TrimSpace(a.cfg.APIKey)
	if k == "" {
		return "未配置"
	}
	if len(k) < 6 {
		return strings.Repeat("•", len(k))
	}
	if len(k) <= 11 {
		return k[:3] + "…" + k[len(k)-2:]
	}
	return k[:7] + "…" + k[len(k)-4:]
}

func (a *app) secMemory(c *ui.Context) {
	setTitle(c, "记忆")
	display.Text(c, "用户记忆、习惯和这台机器的事实写在 Markdown 里，换一个会话也会读。做梦在每轮结束后后台整理，不占用当前回复。", display.TextProps{Type: display.TextSecondary, FontSize: 12})
	ws := ""
	if a.ses != nil {
		ws = a.ses.Meta.Workspace
	}
	a.memoryFileBlock(c, "用户", userMemoryPath(a.dataDir), "")
	if ws != "" {
		a.memoryFileBlock(c, "当前工作区", workspaceMemoryPath(a.dataDir, ws), ws)
	}
}

func (a *app) memoryFileBlock(c *ui.Context, label, path, workspace string) {
	setBlock(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(10, 16).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
				display.Text(c, label, display.TextProps{Strong: true})
				display.Text(c, path, display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
			})
			if action.Button(c, "打开", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.revealPath(path)
			}
		})
		doc := readMemoryFile(path)
		if len(doc.Bullets) == 0 {
			setDivider(c)
			ui.Row(c).Padding(10, 16).Children(func() {
				display.Text(c, "还没有条目", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			})
			return
		}
		for i, item := range doc.Bullets {
			setDivider(c.Key(i))
			bullet := item
			ui.Row(c.Key("mem-"+label+bullet.Kind+bullet.Text)).Gap(8).AlignItems(ui.Center).Padding(8, 16).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					display.Text(c, memoryHeading(bullet.Kind), display.TextProps{Type: display.TextSecondary, FontSize: 12})
					display.Text(c, bullet.Text, display.TextProps{})
				})
				if action.Button(c, "删除", action.ButtonProps{Size: theme.Small}).Clicked() {
					title := "用户记忆"
					if workspace != "" {
						title = "工作区记忆"
					}
					_, _ = forgetBullet(path, title, workspace, bullet.Kind, bullet.Text)
				}
			})
		}
	})
}

func (a *app) revealPath(path string) {
	if _, err := os.Stat(path); err != nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, []byte("# 记忆\n\n"+memoryIntro+"\n"), 0o644)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", "/select,", path)
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	hideConsole(cmd)
	_ = cmd.Start()
}

func (a *app) revealConfig() {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", "/select,", a.cfgPath)
	case "darwin":
		cmd = exec.Command("open", "-R", a.cfgPath)
	default:
		cmd = exec.Command("xdg-open", a.cfgPath)
	}
	hideConsole(cmd)
	_ = cmd.Start()
}

// ---- 通用设置 / 模型 ----

// setOverviewShortcuts are the commands listed on 通用设置.
var setOverviewShortcuts = []string{"new-session", "search-sessions", "open-settings", "new-terminal"}

func (a *app) secGeneral(c *ui.Context) {
	if a.shortcutEdit {
		a.shortcutEditor(c)
		return
	}
	setTitle(c, "外观")
	setBlock(c, func() {
		setRow(c, "主题", "雾白", nil)
		setDivider(c)
		setSwitchRow(c, "显示代码工作视图", "开启后，显示轨迹、本轮代码差异，以及设置里完整的 Agent 预设列表", &a.codeView)
	})
	if a.codeView != a.cfg.CodeView {
		a.cfg.CodeView = a.codeView
		if !a.codeView && a.page == "diff" {
			a.page = "chat"
		}
		_ = saveConfig(a.cfg, a.cfgPath)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		setTitle(c, "快捷键")
		display.Text(c, "查看和编辑当前可用的快捷键和输入操作", display.TextProps{Type: display.TextSecondary, FontSize: 12})
	})
	setBlock(c, func() {
		if a.shortcutRef {
			a.shortcutReference(c)
			return
		}
		for i, id := range setOverviewShortcuts {
			cmd, _ := shortcutByID(id)
			if i > 0 {
				setDivider(c)
			}
			setRow(c.Key(id), cmd.label, "", func() { setHotkey(c, a.chordFor(id)) })
		}
	})
	display.Text(c, "当前版本：0.2.2", display.TextProps{Type: display.TextSecondary, FontSize: 12})
}

// setFieldLabel is the small caption above a form field.
func setFieldLabel(c *ui.Context, text string) {
	display.Text(c, text, display.TextProps{FontSize: 13})
}

func (a *app) secModel(c *ui.Context) {
	a.persistSettingsIfChanged()
	setTitle(c, "DeepSeek")
	setBlock(c, func() {
		display.Text(c, "填入各提供商的 API 密钥即可使用其模型。", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		setFieldLabel(c, "API 密钥")
		field.InputPassword(c, &a.fKey, field.InputProps{Placeholder: "输入 API 密钥"}).Label("API Key 输入框")
		if strings.TrimSpace(a.fKey) == "" {
			feedback.Alert(c, "API 密钥缺失", feedback.AlertProps{Type: feedback.Warning})
		} else {
			feedback.Alert(c, "API 密钥已配置", feedback.AlertProps{Type: feedback.Success})
		}
		setFieldLabel(c, "API 地址")
		field.Input(c, &a.fURL, field.InputProps{Placeholder: "https://api.deepseek.com"}).Label("Base URL 输入框")
	}).Padding(16).Gap(8)

	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		setTitle(c, "模型目录")
		display.Text(c, a.catalogStatus(), display.TextProps{Type: display.TextSecondary, FontSize: 12})
		ui.Spacer(c)
		if a.cfg.CatalogCustomized {
			if action.Button(c, "恢复默认模型", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.catalog = defaultCatalog()
				a.catalogErr = ""
				a.syncCatalog()
			}
		}
	})
	layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(10, 12).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			field.Input(c, &a.catalogAddID, field.InputProps{Size: theme.Small, Placeholder: "模型 ID"}).Label("新模型 ID")
			field.Input(c, &a.catalogAddName, field.InputProps{Size: theme.Small, Placeholder: "显示名称（留空时使用模型 ID）"}).Label("新模型显示名称")
			if action.Button(c, "添加模型", action.ButtonProps{Variant: action.Primary, Size: theme.Small}).Clicked() {
				a.addCatalogModel()
			}
		})
		if a.catalogErr != "" {
			display.Text(c, a.catalogErr, display.TextProps{Type: display.TextDanger, FontSize: 12})
		}
	})
	if len(a.catalog) == 0 {
		display.Empty(c, display.EmptyProps{Icon: lucide.Bot(), Description: "模型选择器中将不显示任何模型；目录外 ID 仍可直接发送。"})
	} else {
		setBlock(c, func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(8, 12, 4, 16).Children(func() {
				display.Text(c, "模型 ID", display.TextProps{Type: display.TextSecondary, FontSize: 11}).Grow(1).Basis(0)
				display.Text(c, "显示名称", display.TextProps{Type: display.TextSecondary, FontSize: 11}).Width(200)
				ui.Box(c).Width(24)
			})
			removed := ""
			for i := range a.catalog {
				row := &a.catalog[i]
				setDivider(c.Key("div-" + row.ID))
				if a.setCatalogRow(c.Key("model-"+row.ID), row) {
					removed = row.ID
				}
			}
			if removed != "" {
				kept := make([]CatalogModel, 0, len(a.catalog))
				for _, m := range a.catalog {
					if m.ID != removed {
						kept = append(kept, m)
					}
				}
				a.catalog = kept
				a.catalogErr = ""
			}
		})
	}
	a.syncCatalog()
}

// setCatalogRow is one editable model of the catalog. It reports whether the
// row's delete control was clicked; the caller removes the row once the
// catalog is no longer being iterated.
func (a *app) setCatalogRow(c *ui.Context, row *CatalogModel) (remove bool) {
	shown := strings.TrimSpace(row.Name)
	if shown == "" {
		shown = row.ID
	}
	ui.Column(c).Gap(4).Padding(6, 12, 6, 16).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				display.Icon(c, lucide.Bot(), display.IconProps{})
				ui.Column(c).MinWidth(0).Children(func() {
					display.Text(c, row.ID, display.TextProps{FontSize: 13, Rows: 1})
					display.Text(c, shown, display.TextProps{Type: display.TextSecondary, FontSize: 11, Rows: 1})
				})
			})
			field.Input(c, &row.Name, field.InputProps{Size: theme.Small, Placeholder: "留空时使用模型 ID"}).Width(180).Label("显示名称 " + row.ID)
			if action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{Size: theme.Small, Title: "删除模型 " + row.ID}).Clicked() {
				remove = true
			}
		})
	})
	return remove
}

func (a *app) addCatalogModel() {
	id := strings.TrimSpace(a.catalogAddID)
	if id == "" {
		a.catalogErr = "模型 ID 不能为空。"
		return
	}
	for _, m := range a.catalog {
		if m.ID == id {
			a.catalogErr = "模型 ID 不能重复。"
			return
		}
	}
	name := a.catalogAddName
	if name != "" && strings.TrimSpace(name) == "" {
		a.catalogErr = "显示名称不能为空。"
		return
	}
	a.catalog = append(a.catalog, CatalogModel{
		ID: id, Name: strings.TrimSpace(name),
	})
	a.catalogAddID, a.catalogAddName = "", ""
	a.catalogErr = ""
}

// ---- 内置插件（设置分区，与插件页同一清单卡渲染）----

func (a *app) secPlugins(c *ui.Context) {
	q := strings.ToLower(strings.TrimSpace(a.setPluginQuery))
	var list []Plugin
	for _, p := range builtinPlugins() {
		if q == "" || strings.Contains(strings.ToLower(p.Name+p.ID+p.Description), q) {
			list = append(list, p)
		}
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).Basis(0).Children(func() {
			field.SearchBar(c, &a.setPluginQuery, field.SearchBarProps{Placeholder: "搜索插件…", Variant: field.InputFilled})
		})
		display.Text(c, fmt.Sprintf("%d 个内置插件", len(list)), display.TextProps{Type: display.TextSecondary, FontSize: 12})
	})
	if len(list) == 0 {
		display.Empty(c, display.EmptyProps{Icon: lucide.Puzzle(), Title: "没有匹配的插件"})
	}
	ui.Column(c).Children(func() {
		for _, p := range list {
			a.builtinPluginCard(c.Key("set-plugin-"+p.ID), p)
		}
	})
}

// ---- 技能 ----

func (a *app) secSkills(c *ui.Context) {
	setTitle(c, "已发现的技能")
	skills := a.currentSkills()
	if len(skills) == 0 {
		setBlock(c, func() {
			display.Empty(c, display.EmptyProps{
				Icon:        lucide.Wrench(),
				Title:       "未发现技能",
				Description: "与 Cimi Harness 相同：~/.cmh/skills、<工作区>/.dsh/skills、~/.agents/skills、<工作区>/.agents/skills；frontmatter 写 name / description，正文给模型（标准/创造模式可经 skill 工具加载）。",
			})
		})
		return
	}
	setBlock(c, func() {
		for i, s := range skills {
			if i > 0 {
				setDivider(c.Key(i))
			}
			ui.Row(c.Key("skill-"+s.Path)).Gap(12).AlignItems(ui.Start).Padding(12, 16).Children(func() {
				display.Icon(c, lucide.Wrench(), display.IconProps{}).Margin(2, 0, 0, 0)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						display.Text(c, s.Name, display.TextProps{Strong: true})
						if s.Source != "" && s.Source != "用户 · agents" {
							display.Tag(c, s.Source, display.TagProps{Size: theme.Small})
						}
					})
					if s.Description != "" {
						display.Text(c, cimui.Ellipsis(s.Description, 100), display.TextProps{Type: display.TextSecondary, FontSize: 12})
					}
					display.Text(c, s.Path, display.TextProps{Type: display.TextSecondary, FontSize: 11, Code: true, Rows: 1})
				})
			})
		}
	})
}

// ---- Agent 预设 ----

var epToolNames = []string{"bash", "read_file", "write_file", "edit_file", "glob", "grep", "web_fetch", "web_search", "todo", "task", "run_code"}

func (a *app) secPresets(c *ui.Context) {
	setTitle(c, "Agent 预设")
	display.Text(c, "选择 Agent 的工具和工作方式。日常任务用「标准模式」，扩展 Cimi 的能力用「创造模式」。", display.TextProps{Type: display.TextSecondary, FontSize: 12})
	a.presetGroup(c, "内置", false)
}

func (a *app) presetGroup(c *ui.Context, title string, custom bool) {
	setTitle(c, title)
	var group []Preset
	for _, p := range a.presets {
		if p.Custom == custom {
			group = append(group, p)
		}
	}
	if len(group) == 0 {
		return
	}
	ui.Column(c).Gap(10).Children(func() {
		for _, p := range group {
			a.presetRow(c.Key("preset-"+p.ID), p)
		}
	})
}

func (a *app) presetRow(c *ui.Context, p Preset) {
	current := a.cfg.Mode == p.ID
	tk := theme.TokensOf(c)
	card := ui.Column(c).Gap(8).Padding(14, 16).Radius(tk.BorderRadiusLG).Border(1, tk.BorderSecondary).Background(tk.BgContainer)
	if current {
		card.Border(1, tk.Primary)
	}
	card.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			display.Text(c, p.Label, display.TextProps{Strong: true, FontSize: 15})
			if current {
				display.Tag(c, "新任务默认", display.TagProps{Color: display.TagSuccess, Size: theme.Small})
			} else {
				display.Tag(c, "内置", display.TagProps{Size: theme.Small})
			}
			ui.Spacer(c)
			display.Text(c, p.ID, display.TextProps{Type: display.TextSecondary, FontSize: 12, Code: true})
		})
		desc := p.Description
		if strings.TrimSpace(desc) == "" {
			desc = "暂无描述。"
		}
		display.Text(c, desc, display.TextProps{Type: display.TextSecondary, FontSize: 13, Rows: 3})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			if !current {
				btn := action.Button(c, "设为新任务默认", action.ButtonProps{Size: theme.Small}).Label("设为新任务默认 " + p.Label)
				if btn.Clicked() {
					a.cfg.Mode = p.ID
					_ = saveConfig(a.cfg, a.cfgPath)
					a.dropAgent()
				}
			}
		})
	})
}

// ---- 皮肤 ----

var skinNames = []string{"跟随系统", "雾白", "深夜"}

func (a *app) secSkins(c *ui.Context) {
	setTitle(c, "主题")
	setBlock(c, func() {
		for i, name := range skinNames {
			if i > 0 {
				setDivider(c.Key(i))
			}
			setRow(c.Key("skin-"+name), name, "", func() {
				if a.cfg.Theme == name {
					display.Tag(c, "使用中", display.TagProps{Color: display.TagSuccess, Size: theme.Small, Icon: lucide.Check()})
				} else if action.Button(c, "使用", action.ButtonProps{Size: theme.Small}).Label("使用 " + name).Clicked() {
					a.applySkin(name)
				}
			})
		}
	})
	display.Text(c, "跟随系统会按 Windows 的浅色或深色应用主题切换。", display.TextProps{Type: display.TextSecondary, FontSize: 12})
}

// ---- 使用统计 ----

func (a *app) secStats(c *ui.Context) {
	if !a.statsLoaded && !a.statsLoading {
		go a.fetchStats()
	}
	setTitle(c, "本地统计")
	setBlock(c, func() {
		if a.statsLoading {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(12, 16).Children(func() {
				feedback.Spin(c, feedback.SpinProps{Size: theme.Small}, nil)
				display.Text(c, "统计中…", display.TextProps{Type: display.TextSecondary, FontSize: 13})
			})
			return
		}
		for i, kv := range [][2]string{
			{"会话总数", fmt.Sprint(a.statsSessions)},
			{"轨迹事件", fmt.Sprint(a.statsEvents)},
			{"当前模型", a.cfg.Model},
			{"当前工作区", cimui.Ellipsis(a.cfg.WorkDir, 40)},
		} {
			if i > 0 {
				setDivider(c.Key(i))
			}
			setRow(c.Key(kv[0]), kv[0], "", func() {
				display.Text(c, kv[1], display.TextProps{Strong: true, FontSize: 13})
			})
		}
	})
	display.Text(c, "Token 用量统计需要模型返回 usage 字段，当前流式接口未启用", display.TextProps{Type: display.TextSecondary, FontSize: 12})
}

// ---- balance / stats 数据 ----

func (a *app) fetchBalance() {
	if a.balLoading {
		return
	}
	key := strings.TrimSpace(a.cfg.APIKey)
	if key == "" {
		a.applyBalance("", "", "", "", "尚未配置 API Key")
		return
	}
	a.balLoading = true
	a.balErr = ""
	go func() {
		req, err := http.NewRequest("GET", strings.TrimRight(a.cfg.BaseURL, "/")+"/user/balance", nil)
		if err != nil {
			a.applyBalance("", "", "", "", err.Error())
			return
		}
		req.Header.Set("Authorization", "Bearer "+key)
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			a.applyBalance("", "", "", "", err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			a.applyBalance("", "", "", "", fmt.Sprintf("API 返回 %d: %s", resp.StatusCode, cimui.Ellipsis(string(b), 120)))
			return
		}
		var out struct {
			BalanceInformation struct {
				TotalBalance    string `json:"total_balance"`
				GrantedBalance  string `json:"granted_balance"`
				ToppedUpBalance string `json:"topped_up_balance"`
				Currency        string `json:"currency"`
			} `json:"balance_information"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			a.applyBalance("", "", "", "", "解析响应失败: "+err.Error())
			return
		}
		bi := out.BalanceInformation
		a.applyBalance(bi.TotalBalance, bi.ToppedUpBalance, bi.GrantedBalance, bi.Currency, "")
	}()
}

func (a *app) applyBalance(total, topped, granted, currency, errText string) {
	fn := func() {
		a.balLoading = false
		a.balFetched = true
		a.balErr = errText
		a.balTotal, a.balTopped, a.balGranted, a.balCurrency = total, topped, granted, currency
	}
	a.onSettingsWin(fn)
}

func (a *app) fetchStats() {
	if a.statsLoading {
		return
	}
	a.statsLoading = true
	go func() {
		sessions := a.store.List()
		events := 0
		for _, m := range sessions {
			if ses, err := a.store.Open(m.ID); err == nil {
				events += ses.EventCount()
			}
		}
		fn := func() {
			a.statsLoading = false
			a.statsLoaded = true
			a.statsSessions, a.statsEvents = len(sessions), events
		}
		a.onSettingsWin(fn)
	}()
}

// onSettingsWin runs fn on the settings window's UI pass (or inline in
// headless runs).
func (a *app) onSettingsWin(fn func()) {
	if a.settingsWin != nil && !a.settingsWin.IsDestroyed() {
		a.settingsWin.Update(fn)
		return
	}
	fn()
}

func (a *app) applySkin(name string) {
	_ = name
	a.cfg.Theme = "雾白"
	_ = saveConfig(a.cfg, a.cfgPath)
	a.theme = dshTheme(name)
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Update(func() {
			syncNativeAppearance(name)
		})
	}
	a.onSettingsWin(func() {})
}

var epToolState = map[string]*bool{}

func (a *app) epToolOn(name string) *bool {
	if b, ok := epToolState[name]; ok {
		return b
	}
	v := a.enabledTool(name)
	epToolState[name] = &v
	return &v
}

func (a *app) saveCustomPreset() {
	label := strings.TrimSpace(a.epLabel)
	if label == "" {
		a.errText = "模式名称不能为空"
		return
	}
	var chosen []string
	for _, n := range epToolNames {
		if b := epToolState[n]; b != nil && *b {
			chosen = append(chosen, n)
		}
	}
	if len(chosen) == 0 {
		a.errText = "至少选择一个工具"
		return
	}
	var customs []Preset
	for _, p := range a.presets {
		if p.Custom {
			customs = append(customs, p)
		}
	}
	customs = append(customs, Preset{
		ID:           "custom-" + fmt.Sprintf("%d", time.Now().Unix()),
		Label:        label,
		Description:  "自定义模式 · " + strings.Join(chosen, ", "),
		Tools:        chosen,
		SystemPrompt: a.epPrompt,
		Custom:       true,
	})
	if err := saveCustomPresets(a.dataDir, customs); err != nil {
		a.errText = "保存失败: " + err.Error()
		return
	}
	a.presets = loadPresets(a.dataDir)
	a.epOpen = false
	a.epLabel = ""
	a.epPrompt = ""
	a.errText = ""
	a.note("新模式「" + label + "」已保存，可在会话头部的模式选择器里切换。")
}

func (a *app) persistSettingsIfChanged() {
	key := strings.TrimSpace(a.fKey)
	url := strings.TrimSpace(a.fURL)
	if key == a.cfg.APIKey && url == a.cfg.BaseURL && a.fModel == a.cfg.Model {
		return
	}
	a.saveSettings()
}

func (a *app) saveSettings() {
	a.cfg.APIKey = strings.TrimSpace(a.fKey)
	a.cfg.BaseURL = strings.TrimSpace(a.fURL)
	a.cfg.Model = a.fModel
	a.cfg.WorkDir = strings.TrimSpace(a.fWorkDir)
	if info, err := os.Stat(a.cfg.WorkDir); err == nil && info.IsDir() {
		a.registerWorkspace(a.cfg.WorkDir)
	}
	a.cfg.AutoApprove = a.autoApprove
	if err := saveConfig(a.cfg, a.cfgPath); err != nil {
		a.errText = "保存失败: " + err.Error()
		return
	}
	if a.cmhHome != "" {
		if cur, err := readCMHAPIKey(a.cmhHome); err != nil || cur != a.cfg.APIKey {
			if err == nil {
				err = writeCMHAPIKey(a.cmhHome, a.cfg.APIKey)
			}
			if err != nil {
				a.errText = "已保存到 Cimi，但未能同步到 cmh 凭据: " + err.Error()
				return
			}
		}
	}
	a.errText = ""
	a.savedAt = time.Now()
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Update(func() {}) // 让主窗口立即反映模型/工作区变化
	}
}
