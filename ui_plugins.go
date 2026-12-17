package main

import (
	"fmt"
	"os"
	"sort"
	"strings"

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

// ---- plugins view ----

var pluginToggles = map[string]*bool{}

func (a *app) pluginOn(name string) *bool {
	if b, ok := pluginToggles[name]; ok {
		return b
	}
	v := a.enabledTool(name)
	pluginToggles[name] = &v
	return &v
}

// ---- plugins view（REQ-004 三段式：内置清单卡 / 实验插件 / 已安装包）----

type renderFn func(c *ui.Context)

func (a *app) pluginsView(c *ui.Context) {
	marketOn := a.experimentalOn("custom_plugin_markets")
	if !marketOn {
		a.pluginTab = "installed"
	}
	onDiscover := marketOn && a.pluginTab == "discover"
	var rows []renderFn
	if onDiscover {
		rows = append(rows, a.discoverRows()...)
	} else {
		rows = append(rows, a.installedPluginRows()...)
	}

	tk := theme.TokensOf(c)
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).Shrink(0).Gap(10).Padding(16, 24, 12).BorderWidth(0, 0, 1, 0).BorderColor(tk.BorderSecondary).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					display.Text(c, "插件", display.TextProps{Heading: 4})
					display.Text(c, "安装、启用和配置插件", display.TextProps{Type: display.TextSecondary, FontSize: 12})
				})
				if marketOn {
					tab := 0
					if onDiscover {
						tab = 1
					}
					prev := tab
					action.Segmented(c, &tab, []string{"已安装", "发现"}, action.SegmentedProps{Size: theme.Small})
					if tab != prev {
						a.pluginTab = map[int]string{0: "installed", 1: "discover"}[tab]
					}
				}
				if action.Button(c, "插件说明", action.ButtonProps{Size: theme.Small}).Clicked() {
					a.pluginInfo = !a.pluginInfo
				}
			})
			if a.pluginInfo {
				feedback.Alert(c, "在这里配置官方插件，安装和管理其他插件。内置插件列表及运行状态可在「设置 → 内置插件」中查看", feedback.AlertProps{Type: feedback.Info})
			}
			if a.pluginHMR != "" {
				kind := feedback.Info
				if strings.HasPrefix(a.pluginHMR, "已热加载") {
					kind = feedback.Success
				} else if strings.HasPrefix(a.pluginHMR, "需要重启") {
					kind = feedback.Warning
				}
				feedback.Alert(c, a.pluginHMR, feedback.AlertProps{Type: kind})
			}
		})
		ui.List(c, &a.pluginList, len(rows), func(i int) {
			rows[i](c)
		}).Grow(1).Basis(0).Padding(4, 24, 16)
	})
}

// installedPluginRows is the 已安装 tab: built-ins, experiments, packages, and MCP.
func (a *app) installedPluginRows() []renderFn {
	var rows []renderFn
	var builtin []Plugin
	q := strings.ToLower(strings.TrimSpace(a.pluginQuery))
	for _, p := range builtinPlugins() {
		if q == "" || strings.Contains(strings.ToLower(p.Name+p.ID+p.Description), q) {
			builtin = append(builtin, p)
		}
	}
	rows = append(rows, a.sectionHeader(fmt.Sprintf("内置插件配置 · %d", len(builtin))))
	rows = append(rows, func(c *ui.Context) {
		ui.Column(c).Padding(4, 0).Children(func() {
			field.SearchBar(c, &a.pluginQuery, field.SearchBarProps{Placeholder: "搜索插件…", Variant: field.InputFilled})
		})
	})
	for _, p := range builtin {
		plugin := p
		rows = append(rows, func(c *ui.Context) { a.builtinPluginCard(c, plugin) })
	}

	rows = append(rows, a.sectionHeader("实验性插件"))
	rows = append(rows, func(c *ui.Context) {
		a.experimentalCard(c, "持久终端",
			"Keep shell processes alive across tool calls——所有含 bash 的模式都用持久 shell（原版同名实验插件）",
			"persistent_terminals")
	})
	rows = append(rows, func(c *ui.Context) {
		a.experimentalCard(c, "自定义插件市场",
			"在插件页增加插件市场段：浏览并安装来自自定义索引的插件包（原版 Custom plugin markets）",
			"custom_plugin_markets")
	})

	// 段 3：已安装插件包
	rows = append(rows, a.sectionHeader(fmt.Sprintf("已安装插件 · %d", len(a.pkgCache))))
	rows = append(rows, a.installRow)
	for _, pkg := range a.pkgCache {
		p := pkg
		rows = append(rows, func(c *ui.Context) { a.packageCard(c, p) })
	}

	return rows
}

// discoverRows is the 发现 tab: browse and install from market indexes.
func (a *app) discoverRows() []renderFn {
	indexes := loadMarketIndexes(a.dataDir)
	rows := []renderFn{a.sectionHeader(fmt.Sprintf("插件市场 · %d 索引 · %d 条目", len(indexes), len(a.marketEntries)))}
	rows = append(rows, a.marketAddRow)
	for _, idx := range indexes {
		src := idx
		rows = append(rows, func(c *ui.Context) { a.marketIndexRow(c, src) })
	}
	rows = append(rows, a.marketStatusRow)
	for _, e := range a.marketEntries {
		entry := e
		rows = append(rows, func(c *ui.Context) { a.marketEntryCard(c, entry) })
	}
	return rows
}

func (a *app) sectionHeader(text string) renderFn {
	return func(c *ui.Context) {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(16, 0, 6).Children(func() {
			display.Text(c, text, display.TextProps{Strong: true})
		})
	}
}

// plgCard renders one outlined plugin card. Clicking the head toggles *open
// when open is non-nil; trail stays outside the clickable head so its
// controls receive their own clicks.
func plgCard(c *ui.Context, open *bool, head, trail, detail func()) {
	ui.Column(c).Padding(4, 0).Children(func() {
		layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 12, 4, 4).Children(func() {
				hb := layout.Block(c, layout.BlockProps{Variant: layout.BlockBorderless, Clickable: open != nil}).Grow(1).Basis(0).MinWidth(0)
				hb.Children(func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Padding(8).Children(func() {
						head()
						if open != nil {
							chev := lucide.ChevronRight()
							if *open {
								chev = lucide.ChevronDown()
							}
							display.Icon(c, chev, display.IconProps{Size: display.IconSmall})
						}
					})
				})
				if open != nil && hb.Clicked() {
					*open = !*open
				}
				if trail != nil {
					trail()
				}
			})
			if open != nil && *open && detail != nil {
				layout.Divider(c, layout.DividerProps{})
				ui.Column(c).Gap(8).Padding(12, 16).Children(detail)
			}
		})
	})
}

// plgIcon is the square glyph tile at the start of a plugin card.
func plgIcon(c *ui.Context, svg *ui.SVG) {
	layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Width(36).Height(36).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		display.Icon(c, svg, display.IconProps{Size: display.IconMiddle})
	})
}

// plgTitle is the name, inline tags and secondary description of a card head.
func plgTitle(c *ui.Context, name, desc string, tags func()) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			display.Text(c, name, display.TextProps{Strong: true})
			if tags != nil {
				tags()
			}
		})
		if desc != "" {
			display.Text(c, desc, display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
		}
	})
}

func plgCategoryIcon(category string) *ui.SVG {
	switch category {
	case "终端":
		return lucide.SquareTerminal()
	case "文件":
		return lucide.FileText()
	case "搜索":
		return lucide.Search()
	case "子代理":
		return lucide.Bot()
	case "循环":
		return lucide.ListTodo()
	case "系统":
		return lucide.Settings()
	}
	return lucide.Puzzle()
}

func plgSmallTag(c *ui.Context, label string) {
	display.Tag(c, label, display.TagProps{Size: theme.Small})
}

// pluginBadge renders the Enabled/Disabled status tag of a plugin card.
func pluginBadge(c *ui.Context, on bool) {
	if on {
		display.Tag(c, "已启用", display.TagProps{Color: display.TagSuccess, Size: theme.Small})
		return
	}
	display.Tag(c, "已停用", display.TagProps{Size: theme.Small})
}

// plgSwitch is a switch whose change runs apply with the new value.
func plgSwitch(c *ui.Context, label string, on bool, apply func(bool)) {
	v := on
	choice.Switch(c, &v, choice.SwitchProps{}).Label(label)
	if v != on {
		apply(v)
	}
}

// builtinPluginCard is one built-in plugin list card: name + state badge,
// description, expandable detail with version/source/tools and the switch.
func (a *app) builtinPluginCard(c *ui.Context, p Plugin) {
	open := a.boolRef(a.pluginOpen, p.ID)
	on := a.enabledTool(p.ID)
	plgCard(c, open, func() {
		plgIcon(c, plgCategoryIcon(p.Category))
		plgTitle(c, p.Name, cimui.Ellipsis(p.Description, 100), nil)
	}, func() {
		pluginBadge(c, on)
		plgSwitch(c, "启用 "+p.Name, on, func(v bool) { a.setEnabled(p.ID, v) })
	}, func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			plgSmallTag(c, "v"+p.Version)
			plgSmallTag(c, p.Source)
			plgSmallTag(c, p.Category)
			plgSmallTag(c, p.ID)
		})
		display.Text(c, "挂载工具："+strings.Join(p.Tools, ", "), display.TextProps{Type: display.TextSecondary, FontSize: 12})
		if len(p.Tools) == 0 {
			display.Text(c, "贡献：系统提示词注入（无工具）", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		}
		// Shell 设置卡（REQ-007）：对齐原版 View Shell 的两个字段
		if p.ID == "bash" {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				display.Text(c, "命令超时 (ms)", display.TextProps{FontSize: 12})
				ui.Box(c).Width(120).Children(func() {
					field.Input(c, &a.fShellTimeout, field.InputProps{Size: theme.Small})
				})
				display.Text(c, "输出上限 (bytes)", display.TextProps{FontSize: 12})
				ui.Box(c).Width(140).Children(func() {
					field.Input(c, &a.fShellCap, field.InputProps{Size: theme.Small})
				})
			})
			if hint := a.syncShellSettings(); hint != "" {
				display.Text(c, hint, display.TextProps{Type: display.TextDanger, FontSize: 12})
			}
		}
	})
}

// experimentalCard is one experimental-plugin toggle card: title, 实验性 tag,
// description and the enable switch.
func (a *app) experimentalCard(c *ui.Context, name, desc, key string) {
	on := a.experimentalOn(key)
	plgCard(c, nil, func() {
		plgIcon(c, lucide.FlaskConical())
		plgTitle(c, name, cimui.Ellipsis(desc, 120), func() {
			display.Tag(c, "实验性", display.TagProps{Color: display.TagWarning, Size: theme.Small})
		})
	}, func() {
		plgSwitch(c, "启用 "+name, on, func(v bool) { a.setExperimental(key, v) })
	}, nil)
}

// installRow is the Add-plugin entry of the installed section.
func (a *app) installRow(c *ui.Context) {
	ui.Column(c).Gap(6).Padding(4, 0).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Grow(1).Basis(0).Children(func() {
				field.Input(c, &a.installInput, field.InputProps{Placeholder: "Git 仓库地址或本地目录路径", Prefix: lucide.Package()})
			})
			if action.Button(c, "添加插件", action.ButtonProps{Variant: action.Primary}).Clicked() {
				a.installPackage()
			}
		})
		display.Text(c, "支持 Git 仓库和本地目录", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		display.Text(c, "请确认插件来源可信。插件在本机以你的权限运行，来源不明的插件可能损坏 Cimi Harness，或读取和泄露你的数据。", display.TextProps{Type: display.TextWarning, FontSize: 12})
	})
}

// packageCard is one installed package: name/version/source + state, with
// expandable per-tool (child plugin) switches and a two-step uninstall.
func (a *app) packageCard(c *ui.Context, p PluginPackage) {
	open := a.boolRef(a.pkgOpen, p.ID)
	plgCard(c, open, func() {
		plgIcon(c, lucide.Package())
		plgTitle(c, p.Name, cimui.Ellipsis(p.Description, 100), func() {
			plgSmallTag(c, "v"+p.Version)
			plgSmallTag(c, p.Source)
		})
	}, func() {
		display.Text(c, a.cfg.packageState(p), display.TextProps{Type: display.TextSecondary, FontSize: 12})
	}, func() {
		if p.Origin != "" {
			display.Text(c, "来源："+p.Origin, display.TextProps{Type: display.TextSecondary, FontSize: 12})
		}
		for _, tl := range p.Tools {
			tool := tl
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
					display.Text(c, tool.Name, display.TextProps{Code: true})
					display.Text(c, cimui.Ellipsis(tool.Description, 90), display.TextProps{Type: display.TextSecondary, FontSize: 12})
				})
				plgSwitch(c, "启用 "+tool.Name, a.cfg.packageChildOn(p.ID, tool.Name), func(v bool) {
					a.setEnabled(p.ID+"/"+tool.Name, v)
				})
			})
		}
		label := "卸载"
		if a.confirmUninstall == p.ID {
			label = "再次点击确认卸载"
		}
		ui.Row(c).Children(func() {
			if action.Button(c, label, action.ButtonProps{Size: theme.Small}).Clicked() {
				a.uninstallPackageUI(p)
			}
		})
	})
}

// installPackage installs from the composer input: an existing directory is
// imported locally; a git-looking URL is cloned (REQ-004 FR-6).
func (a *app) installPackage() {
	src := strings.TrimSpace(a.installInput)
	a.installInput = ""
	a.errText = ""
	if src == "" {
		a.errText = "请输入本地插件目录路径或 git URL"
		return
	}
	var (
		p   PluginPackage
		err error
	)
	if st, serr := os.Stat(src); serr == nil && st.IsDir() {
		p, err = installFromPath(a.dataDir, src)
	} else if strings.HasPrefix(src, "git@") || strings.HasSuffix(src, ".git") ||
		strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://") {
		p, err = installFromGit(a.dataDir, src)
	} else {
		err = fmt.Errorf("目录不存在，也无法识别为 git URL（git 地址请以 .git 结尾或 git@ 开头）")
	}
	if err != nil {
		a.errText = "安装失败：" + err.Error()
		return
	}
	a.hotReload("插件包 "+p.Name, true)
	a.note(fmt.Sprintf("插件包已安装：%s v%s（%d 个工具，已热加载）", p.Name, p.Version, len(p.Tools)))
}

// uninstallPackageUI runs the two-step uninstall (REQ-004 FR-7).
func (a *app) uninstallPackageUI(p PluginPackage) {
	if a.confirmUninstall != p.ID {
		a.confirmUninstall = p.ID
		return
	}
	a.confirmUninstall = ""
	if err := uninstallPackage(a.dataDir, p.ID); err != nil {
		a.errText = "卸载失败：" + err.Error()
		return
	}
	a.hotReload("插件包 "+p.Name, true)
	a.note("插件包已卸载：" + p.Name + "（已热加载）")
}

// ---- 插件市场（REQ-006）----

// marketAddRow adds one index (URL or local file path).
func (a *app) marketAddRow(c *ui.Context) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 0).Children(func() {
		ui.Box(c).Grow(1).Basis(0).Children(func() {
			field.Input(c, &a.marketInput, field.InputProps{Placeholder: "索引地址：https://…/market.json 或本地路径…", Prefix: lucide.Store()})
		})
		if action.Button(c, "添加索引", action.ButtonProps{Variant: action.Primary}).Clicked() {
			a.addMarketIndex()
		}
	})
}

func (a *app) addMarketIndex() {
	src := strings.TrimSpace(a.marketInput)
	a.marketInput = ""
	a.errText = ""
	if src == "" {
		a.errText = "请输入索引地址"
		return
	}
	for _, existing := range loadMarketIndexes(a.dataDir) {
		if existing == src {
			a.errText = "索引已存在"
			return
		}
	}
	indexes := append(loadMarketIndexes(a.dataDir), src)
	if err := saveMarketIndexes(a.dataDir, indexes); err != nil {
		a.errText = "保存失败：" + err.Error()
		return
	}
	a.refreshMarket()
}

func (a *app) marketIndexRow(c *ui.Context, src string) {
	plgCard(c, nil, func() {
		display.Icon(c, lucide.Store(), display.IconProps{Size: display.IconSmall})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
			display.Text(c, cimui.Ellipsis(src, 90), display.TextProps{Code: true, Rows: 1})
		})
	}, func() {
		label := "删除"
		if a.confirmRemoveMarket == src {
			label = "确认删除"
		}
		if action.Button(c, label, action.ButtonProps{Size: theme.Small}).Clicked() {
			a.removeMarketIndexUI(src)
		}
	}, nil)
}

func (a *app) removeMarketIndexUI(src string) {
	if a.confirmRemoveMarket != src {
		a.confirmRemoveMarket = src
		return
	}
	a.confirmRemoveMarket = ""
	var indexes []string
	for _, existing := range loadMarketIndexes(a.dataDir) {
		if existing != src {
			indexes = append(indexes, existing)
		}
	}
	if err := saveMarketIndexes(a.dataDir, indexes); err != nil {
		a.errText = "保存失败：" + err.Error()
		return
	}
	a.refreshMarket()
}

// marketStatusRow is the refresh control and fetch state.
func (a *app) marketStatusRow(c *ui.Context) {
	empty := !a.marketLoading && a.marketErr == "" && len(a.marketEntries) == 0 && len(loadMarketIndexes(a.dataDir)) == 0
	ui.Column(c).Gap(8).Padding(4, 0).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if action.Button(c, "刷新市场", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.refreshMarket()
			}
			switch {
			case a.marketLoading:
				feedback.Spin(c, feedback.SpinProps{Size: theme.Small}, nil)
				display.Text(c, "拉取中…", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			case a.marketErr != "":
			case len(a.marketEntries) > 0:
				display.Text(c, fmt.Sprintf("共 %d 个可用插件包", len(a.marketEntries)), display.TextProps{Type: display.TextSecondary, FontSize: 12})
			case !empty:
				display.Text(c, "点「刷新市场」加载索引条目", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			}
		})
		if a.marketErr != "" {
			feedback.Alert(c, "拉取失败："+cimui.Ellipsis(a.marketErr, 80), feedback.AlertProps{Type: feedback.Error})
		}
		if empty {
			display.Empty(c, display.EmptyProps{Icon: lucide.Store(), Title: "还没有插件市场", Description: "添加一个插件市场索引，即可在这里浏览和安装其中的插件"})
		}
	})
}

// refreshMarket fetches all indexes off the UI thread and applies results
// via onMain (inline in headless tests).
func (a *app) refreshMarket() {
	if a.marketLoading {
		return
	}
	a.marketLoading = true
	indexes := loadMarketIndexes(a.dataDir)
	go func() {
		entries, err := fetchAllIndexes(indexes)
		a.onMain(func() {
			a.marketLoading = false
			a.marketErr = ""
			if err != nil {
				a.marketErr = err.Error()
			}
			a.marketEntries = entries
		})
	}()
}

// marketEntryCard is one installable package from the indexes.
func (a *app) marketEntryCard(c *ui.Context, e MarketEntry) {
	installed := false
	for _, pkg := range a.pkgCache {
		if pkg.ID == e.ID {
			installed = true
		}
	}
	plgCard(c, nil, func() {
		plgIcon(c, lucide.Package())
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			plgTitle(c, e.Name, cimui.Ellipsis(e.Description, 100), func() {
				plgSmallTag(c, "v"+e.Version)
				plgSmallTag(c, e.Source)
			})
			display.Text(c, e.Origin, display.TextProps{Type: display.TextSecondary, FontSize: 11, Rows: 1})
		})
	}, func() {
		if installed {
			display.Tag(c, "已安装", display.TagProps{Color: display.TagSuccess, Icon: lucide.Check()})
		} else if action.Button(c, "安装", action.ButtonProps{Variant: action.Primary, Size: theme.Small}).Clicked() {
			a.installMarketEntry(e)
		}
	}, nil)
}

func (a *app) installMarketEntry(e MarketEntry) {
	a.errText = ""
	p, err := installFromMarketEntry(a.dataDir, e)
	if err != nil {
		a.errText = "安装失败：" + err.Error()
		return
	}
	a.hotReload("插件包 "+p.Name, true)
	a.note(fmt.Sprintf("已从市场安装：%s v%s（%d 个工具，已热加载）", p.Name, p.Version, len(p.Tools)))
}

// ---- MCP 服务器（REQ-005）----

func (a *app) mcpServerNames() []string {
	servers := a.allMCPServers()
	names := make([]string, 0, len(servers))
	for n := range servers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// mcpAddRow is the add-server form of the MCP section.
func (a *app) mcpAddRow(c *ui.Context) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 0).Children(func() {
		ui.Row(c).Width(160).Shrink(0).Children(func() {
			field.Input(c, &a.mcpNameInput, field.InputProps{Placeholder: "名称（如 sqlite）", Prefix: lucide.Server()})
		})
		ui.Box(c).Grow(1).Basis(0).Children(func() {
			field.Input(c, &a.mcpCmdInput, field.InputProps{Placeholder: "启动命令，空格分词（如 uvx mcp-server-sqlite）…"})
		})
		if action.Button(c, "添加服务器", action.ButtonProps{Variant: action.Primary}).Clicked() {
			a.addMCPServer()
		}
	})
}

// addMCPServer validates and persists one server (command split by spaces).
func (a *app) addMCPServer() {
	name := strings.TrimSpace(a.mcpNameInput)
	cmdline := strings.TrimSpace(a.mcpCmdInput)
	a.mcpNameInput, a.mcpCmdInput = "", ""
	a.errText = ""
	switch {
	case name == "":
		a.errText = "请输入服务器名称"
		return
	case !pkgIDRe.MatchString(name):
		a.errText = "名称仅限小写字母/数字/-/_.（字母开头）"
		return
	case cmdline == "":
		a.errText = "请输入启动命令"
		return
	}
	servers := loadMCPServers(a.dataDir)
	if _, ok := servers[name]; ok {
		a.errText = "MCP 服务器 " + name + " 已存在"
		return
	}
	fields := strings.Fields(cmdline)
	servers[name] = MCPServerConfig{Command: fields[0], Args: fields[1:]}
	if err := saveMCPServers(a.dataDir, servers); err != nil {
		a.errText = "保存失败：" + err.Error()
		return
	}
	a.hotReload("MCP 服务器 "+name, false)
	a.note("MCP 服务器已添加：" + name + "（已热加载）")
}

// removeMCPServerUI deletes a server after two-step confirmation.
func (a *app) removeMCPServerUI(name string) {
	if a.confirmRemoveMCP != name {
		a.confirmRemoveMCP = name
		return
	}
	a.confirmRemoveMCP = ""
	servers := loadMCPServers(a.dataDir)
	delete(servers, name)
	if err := saveMCPServers(a.dataDir, servers); err != nil {
		a.errText = "保存失败：" + err.Error()
		return
	}
	a.mcp.forget(name)
	a.hotReload("MCP 服务器 "+name, false)
	a.note("MCP 服务器已删除：" + name + "（已热加载）")
}

// mcpServerCard is one configured server: name + command + state, with
// expandable tool list, server switch and two-step removal.
func (a *app) mcpServerCard(c *ui.Context, name string) {
	cfg := a.allMCPServers()[name]
	open := a.boolRef(a.mcpOpen, name)
	on := a.enabledTool("mcp/" + name)
	plgCard(c, open, func() {
		plgIcon(c, lucide.Server())
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				display.Text(c, name, display.TextProps{Strong: true})
				display.Text(c, cfg.Command+" "+strings.Join(cfg.Args, " "), display.TextProps{Code: true, FontSize: 11, Rows: 1})
			})
			label, msg := a.mcp.serverStatus(name)
			if msg != "" {
				display.Text(c, "最近错误："+cimui.Ellipsis(msg, 90), display.TextProps{Type: display.TextDanger, FontSize: 12, Rows: 1})
			} else if label == "已连接" {
				display.Text(c, "已连接", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			} else {
				display.Text(c, "未连接（首次调用时启动）", display.TextProps{Type: display.TextSecondary, FontSize: 12})
			}
		})
	}, func() {
		pluginBadge(c, on)
	}, func() {
		if tools, ok := a.mcpToolCache[name]; ok {
			for _, tl := range tools {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					display.Text(c, mcpSpecName(name, tl.Name), display.TextProps{Code: true})
					display.Text(c, cimui.Ellipsis(tl.Description, 80), display.TextProps{Type: display.TextSecondary, FontSize: 12, Rows: 1})
				})
			}
		} else {
			ui.Row(c).Children(func() {
				if action.Button(c, "加载工具清单", action.ButtonProps{Size: theme.Small}).Clicked() {
					if cl, err := a.mcp.ClientFor(name); err == nil {
						if list, lerr := cl.ListTools(); lerr == nil {
							a.mcpToolCache[name] = list
						} else {
							a.errText = "加载失败：" + lerr.Error()
						}
					} else {
						a.errText = "连接失败：" + err.Error()
					}
				}
			})
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			display.Text(c, "启用", display.TextProps{FontSize: 12})
			plgSwitch(c, "启用 "+name, on, func(v bool) { a.setEnabled("mcp/"+name, v) })
		})
		label := "删除"
		if a.confirmRemoveMCP == name {
			label = "再次点击确认删除"
		}
		ui.Row(c).Children(func() {
			if action.Button(c, label, action.ButtonProps{Size: theme.Small}).Clicked() {
				a.removeMCPServerUI(name)
			}
		})
	})
}

func (a *app) setEnabled(name string, on bool) {
	if a.cfg.EnabledTools == nil {
		a.cfg.EnabledTools = map[string]bool{}
	}
	a.cfg.EnabledTools[name] = on
	_ = saveConfig(a.cfg, a.cfgPath)
	a.hotReload("插件 "+name, false)
}

// pluginControl backs the agent's plugins tool (REQ-002): the model can
// list, inspect, enable and disable plugins. Changes persist via
// setEnabled and remount the live toolset (Cordis-style HMR).
func (a *app) pluginControl(action, id string) (string, bool) {
	all := builtinPlugins()
	switch action {
	case "list":
		var b strings.Builder
		fmt.Fprintf(&b, "共 %d 个内置插件：", len(all))
		for _, g := range pluginGroups(all) {
			fmt.Fprintf(&b, "\n\n[%s]", g.Category)
			for _, p := range g.Plugins {
				state := "关"
				if a.enabledTool(p.ID) {
					state = "开"
				}
				fmt.Fprintf(&b, "\n- %s（%s）%s — %s", p.ID, state, p.Name, p.Description)
			}
		}
		return b.String(), false
	case "info":
		p, ok := pluginByID(all, id)
		if !ok {
			return "error: 未知插件 " + id + "；用 action=list 查看全部", true
		}
		state := "已停用"
		if a.enabledTool(p.ID) {
			state = "已启用"
		}
		toolsJoined := strings.Join(p.Tools, ",")
		if len(p.Tools) == 0 {
			toolsJoined = "（无，贡献系统提示词）"
		}
		return fmt.Sprintf("id=%s\n名称=%s\n版本=v%s\n分类=%s\n来源=%s\n挂载工具=%s\n状态=%s\n描述=%s",
			p.ID, p.Name, p.Version, p.Category, p.Source, toolsJoined, state, p.Description), false
	case "enable", "disable":
		p, ok := pluginByID(all, id)
		if !ok {
			return "error: 未知插件 " + id + "；用 action=list 查看全部", true
		}
		on := action == "enable"
		a.setEnabled(p.ID, on)
		verb := "已启用"
		if !on {
			verb = "已停用"
		}
		tail := ""
		if p.Kind == "control" && !on {
			tail = "（注意：这会移除你自己的 plugins 工具，用户仍可在插件页恢复）"
		}
		return fmt.Sprintf("插件 %s（%s）%s。%s%s", p.ID, p.Name, verb, a.pluginHMR, tail), false
	default:
		return "error: 未知 action " + action + "（可选 list / info / enable / disable）", true
	}
}
