package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// shortcutCommand is one editable chord. Commands that share a group may use the same chord.
type shortcutCommand struct {
	id       string
	label    string
	group    string
	fallback string
	shared   string
}

var shortcutCommands = []shortcutCommand{
	{id: "new-session", label: "新会话", group: "应用操作", fallback: "Ctrl+N"},
	{id: "search-sessions", label: "搜索会话", group: "应用操作", fallback: "Ctrl+K"},
	{id: "add-workspace", label: "添加工作区", group: "应用操作", fallback: "Ctrl+O"},
	{id: "rename-session", label: "重命名会话", group: "应用操作", fallback: "Ctrl+Alt+G"},
	{id: "fork-session", label: "分叉会话", group: "应用操作", fallback: "Ctrl+Alt+F"},
	{id: "archive-session", label: "归档会话", group: "应用操作", fallback: "Ctrl+Shift+A"},
	{id: "workspace-files", label: "工作区文件", group: "应用操作", fallback: "Ctrl+P"},
	{id: "new-browser", label: "浏览器", group: "应用操作", fallback: "Ctrl+T"},
	{id: "new-terminal", label: "新建终端", group: "应用操作", fallback: "Ctrl+`"},
	{id: "open-settings", label: "打开设置", group: "应用操作", fallback: "Ctrl+,"},
	{id: "send", label: "发送", group: "消息输入", fallback: "Enter", shared: "submit"},
	{id: "queue", label: "排队", group: "消息输入", fallback: "Enter", shared: "submit"},
	{id: "steer", label: "插话", group: "消息输入", fallback: "Ctrl+Enter"},
	{id: "stop", label: "停止生成", group: "消息输入", fallback: "Esc Esc"},
}

var fixedShortcuts = []struct{ label, chord string }{
	{"移动菜单选择", "↑ ↓"},
	{"选择菜单项", "Enter"},
	{"关闭菜单或顶层弹窗", "Esc"},
}

func shortcutByID(id string) (shortcutCommand, bool) {
	for _, cmd := range shortcutCommands {
		if cmd.id == id {
			return cmd, true
		}
	}
	return shortcutCommand{}, false
}

func (a *app) chordFor(id string) string {
	cmd, ok := shortcutByID(id)
	if !ok {
		return ""
	}
	if a.cfg != nil && a.cfg.Keybindings != nil {
		if chord, overridden := a.cfg.Keybindings[id]; overridden {
			return chord
		}
	}
	return cmd.fallback
}

func (a *app) chordCustomized(id string) bool {
	cmd, ok := shortcutByID(id)
	return ok && a.chordFor(id) != cmd.fallback
}

func (a *app) customizedShortcutCount() int {
	n := 0
	for _, cmd := range shortcutCommands {
		if a.chordCustomized(cmd.id) {
			n++
		}
	}
	return n
}

func chordText(chord string) string {
	if chord == "" {
		return "暂无快捷键"
	}
	return chord
}

func menuAccelerator(chord string) string {
	if chord == "" || strings.Contains(chord, " ") {
		return ""
	}
	if strings.HasPrefix(chord, "Ctrl+") {
		return "CmdOrCtrl+" + strings.TrimPrefix(chord, "Ctrl+")
	}
	return chord
}

func (a *app) saveChord(id, chord string) {
	if a.cfg.Keybindings == nil {
		a.cfg.Keybindings = map[string]string{}
	}
	a.cfg.Keybindings[id] = chord
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) chordConflict(id, chord string) string {
	cmd, _ := shortcutByID(id)
	switch chord {
	case "Enter":
		if cmd.shared != "submit" {
			return "已被「选择菜单项」占用"
		}
	case "Esc", "↑", "↓":
		label := "关闭菜单或顶层弹窗"
		if chord != "Esc" {
			label = "移动菜单选择"
		}
		return "已被「" + label + "」占用"
	}
	for _, other := range shortcutCommands {
		if other.id == id || a.chordFor(other.id) != chord {
			continue
		}
		if cmd.shared != "" && cmd.shared == other.shared {
			continue
		}
		return "已被「" + other.label + "」占用"
	}
	return ""
}

func (a *app) assignRecording(chord string) {
	id := a.recordingID
	if id == "" {
		return
	}
	if msg := a.chordConflict(id, chord); msg != "" {
		a.shortcutMsg = msg
		return
	}
	a.saveChord(id, chord)
	a.recordingID = ""
	a.shortcutMsg = "已修改"
}

type chordKey struct {
	mods  ui.Modifiers
	key   ui.Key
	chord string
}

func recordableChords() []chordKey {
	var out []chordKey
	add := func(mods ui.Modifiers, prefix string) {
		for _, item := range namedKeys() {
			out = append(out, chordKey{mods: mods, key: item.key, chord: prefix + item.name})
		}
	}
	add(ui.Ctrl, "Ctrl+")
	add(ui.Ctrl|ui.Shift, "Ctrl+Shift+")
	add(ui.Alt, "Alt+")
	add(ui.Ctrl|ui.Alt, "Ctrl+Alt+")
	for _, item := range namedKeys() {
		out = append(out, chordKey{key: item.key, chord: item.name})
	}
	return out
}

func namedKeys() []struct {
	key  ui.Key
	name string
} {
	letters := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	out := make([]struct {
		key  ui.Key
		name string
	}, 0, 40)
	for i, r := range letters {
		out = append(out, struct {
			key  ui.Key
			name string
		}{ui.KeyA + ui.Key(i), string(r)})
	}
	for i := 0; i <= 9; i++ {
		out = append(out, struct {
			key  ui.Key
			name string
		}{ui.Key0 + ui.Key(i), string(rune('0' + i))})
	}
	out = append(out,
		chordName(ui.KeyComma, ","),
		chordName(ui.KeyPeriod, "."),
		chordName(ui.KeySlash, "/"),
		chordName(ui.KeyBackquote, "`"),
		chordName(ui.KeyEnter, "Enter"),
		chordName(ui.KeyEscape, "Esc"),
		chordName(ui.KeyUp, "↑"),
		chordName(ui.KeyDown, "↓"),
	)
	return out
}

func chordName(key ui.Key, name string) struct {
	key  ui.Key
	name string
} {
	return struct {
		key  ui.Key
		name string
	}{key, name}
}

func (a *app) captureRecording(c *ui.Context) {
	if c.Shortcut(0, ui.KeyEscape) {
		a.recordingID = ""
		a.shortcutMsg = ""
		return
	}
	for _, item := range recordableChords() {
		if item.mods == 0 || !c.Shortcut(item.mods, item.key) {
			continue
		}
		if item.mods == 0 {
			a.shortcutMsg = "请同时按下 Command、Ctrl 或 Alt 修饰键。"
			return
		}
		a.assignRecording(item.chord)
		return
	}
	for _, item := range namedKeys() {
		if c.Shortcut(0, item.key) {
			a.shortcutMsg = "请同时按下 Command、Ctrl 或 Alt 修饰键。"
			return
		}
	}
}

func (a *app) pressed(c *ui.Context, chord string) bool {
	mods, key, ok := parseChord(chord)
	return ok && c.Shortcut(mods, key)
}

func (a *app) keyMatches(k ui.TextKey, chord string) bool {
	mods, key, ok := parseChord(chord)
	return ok && k.Mods == mods && k.Key == key
}

func parseChord(chord string) (ui.Modifiers, ui.Key, bool) {
	if chord == "" || strings.Contains(chord, " ") {
		return 0, 0, false
	}
	parts := strings.Split(chord, "+")
	var mods ui.Modifiers
	name := parts[len(parts)-1]
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "Ctrl":
			mods |= ui.Ctrl
		case "Shift":
			mods |= ui.Shift
		case "Alt":
			mods |= ui.Alt
		default:
			return 0, 0, false
		}
	}
	for _, item := range namedKeys() {
		if item.name == name {
			return mods, item.key, true
		}
	}
	return 0, 0, false
}

// shortcutReference lists every command and its chord, grouped, as rows of
// an outlined settings block. Each row is labeled "<command>  <chord>".
func (a *app) shortcutReference(c *ui.Context) {
	last := ""
	for i, cmd := range shortcutCommands {
		if i > 0 {
			setDivider(c.Key("ref-div-" + cmd.id))
		}
		if cmd.group != last {
			ui.Row(c.Key("ref-group-"+cmd.group)).Padding(10, 16, 0).Children(func() {
				display.Text(c, cmd.group, display.TextProps{Type: display.TextSecondary, FontSize: 12, Strong: true})
			})
			last = cmd.group
		}
		chord := a.chordFor(cmd.id)
		setRow(c.Key("ref-"+cmd.id), cmd.label, "", func() { setHotkey(c, chord) }).
			Padding(8, 16).Label(cmd.label + "  " + chordText(chord))
	}
}

// shortcutEditor replaces the 通用设置 content while editing. Escape while
// recording is taken here, around the focused 修改 button, so it leaves the
// recorder instead of closing the settings dialog.
func (a *app) shortcutEditor(c *ui.Context) {
	root := ui.Column(c).Gap(12)
	if a.recordingID != "" && root.Shortcut(0, ui.KeyEscape) {
		a.recordingID = ""
		a.shortcutMsg = ""
	}
	root.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			setTitle(c, "快捷键")
			if n := a.customizedShortcutCount(); n > 0 {
				display.Tag(c, strings.ReplaceAll("{count} 项已自定义", "{count}", itoa(n)), display.TagProps{Size: theme.Small})
			}
			ui.Spacer(c)
			field.Input(c, &a.shortcutQuery, field.InputProps{Size: theme.Small, Prefix: lucide.Search(), Placeholder: "搜索快捷键"}).Width(140).Label("搜索快捷键")
			if action.Button(c, "恢复全部默认", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.shortcutResetAsk = true
			}
			if action.Button(c, "完成", action.ButtonProps{Size: theme.Small, Variant: action.Primary}).Clicked() {
				a.shortcutEdit = false
				a.recordingID = ""
				a.shortcutResetAsk = false
			}
		})
		if a.shortcutResetAsk {
			feedback.Alert(c, "恢复全部默认快捷键？", feedback.AlertProps{Type: feedback.Warning,
				Description: "将恢复当前平台的默认快捷键。你修改或移除的快捷键都会恢复，其他平台不受影响。"})
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if action.Button(c, "取消", action.ButtonProps{Size: theme.Small}).Clicked() {
					a.shortcutResetAsk = false
				}
				if action.Button(c, "恢复默认", action.ButtonProps{Size: theme.Small, Variant: action.Primary}).Clicked() {
					a.cfg.Keybindings = nil
					_ = saveConfig(a.cfg, a.cfgPath)
					a.shortcutResetAsk = false
					a.recordingID = ""
					a.shortcutMsg = "已恢复默认快捷键"
				}
			})
		}
		if a.recordingID != "" {
			feedback.Alert(c, "按下快捷键", feedback.AlertProps{Type: feedback.Info, Description: "松开组合键即保存。Tab 切换操作，Esc 退出录键。"})
		}
		if a.shortcutMsg != "" {
			kind := display.TextSuccess
			if strings.HasPrefix(a.shortcutMsg, "已被") || strings.HasPrefix(a.shortcutMsg, "请") {
				kind = display.TextWarning
			}
			display.Text(c, a.shortcutMsg, display.TextProps{Type: kind, FontSize: 12})
		}
		query := strings.ToLower(strings.TrimSpace(a.shortcutQuery))
		var groups [][]shortcutCommand
		for _, cmd := range shortcutCommands {
			if query != "" && !strings.Contains(strings.ToLower(cmd.label+" "+a.chordFor(cmd.id)), query) {
				continue
			}
			if n := len(groups); n == 0 || groups[n-1][0].group != cmd.group {
				groups = append(groups, nil)
			}
			groups[len(groups)-1] = append(groups[len(groups)-1], cmd)
		}
		for _, group := range groups {
			display.Text(c.Key("group-"+group[0].group), group[0].group, display.TextProps{Type: display.TextSecondary, FontSize: 12})
			setBlock(c.Key("block-"+group[0].group), func() {
				for i, cmd := range group {
					if i > 0 {
						setDivider(c.Key("div-" + cmd.id))
					}
					a.shortcutEditRow(c.Key("edit-"+cmd.id), cmd)
				}
			})
		}
		var fixed []int
		for i, f := range fixedShortcuts {
			if query == "" || strings.Contains(strings.ToLower(f.label), query) {
				fixed = append(fixed, i)
			}
		}
		display.Text(c, "菜单与弹层", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		setBlock(c, func() {
			for n, i := range fixed {
				if n > 0 {
					setDivider(c.Key(i))
				}
				f := fixedShortcuts[i]
				setRow(c.Key("fixed-"+f.label), f.label, "", func() {
					display.Hotkey(c, f.chord, display.HotkeyProps{Size: theme.Small})
				}).Padding(8, 12, 8, 16)
			}
		})
		if len(groups) == 0 {
			display.Empty(c, display.EmptyProps{Icon: lucide.Keyboard(), Description: "没有匹配的快捷键"})
		}
	})
}

// shortcutEditRow is one editable command: name, chord and the record,
// remove and restore buttons, labeled per command.
func (a *app) shortcutEditRow(c *ui.Context, cmd shortcutCommand) {
	customized := a.chordCustomized(cmd.id)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(8, 12, 8, 16).Children(func() {
		display.Text(c, cmd.label, display.TextProps{})
		if customized && a.shortcutMsg == "" {
			display.Tag(c, "已修改", display.TagProps{Size: theme.Small, Color: display.TagInfo})
		}
		ui.Spacer(c)
		if a.recordingID == cmd.id {
			display.Tag(c, "录制中…", display.TagProps{Size: theme.Small, Color: display.TagProcessing, Icon: lucide.Keyboard()})
		} else if chord := a.chordFor(cmd.id); chord == "" {
			display.Text(c, chordText(chord), display.TextProps{Type: display.TextSecondary, FontSize: 12})
		} else {
			display.Hotkey(c, chord, display.HotkeyProps{Size: theme.Small})
		}
		ui.Box(c).Width(4)
		edit := action.Button(c, "修改", action.ButtonProps{Size: theme.Small, Variant: action.Text}).Label("修改" + cmd.label + "快捷键")
		if edit.Clicked() {
			a.recordingID = cmd.id
			a.shortcutMsg = ""
			a.shortcutResetAsk = false
			edit.Focus()
		}
		if action.Button(c, "移除", action.ButtonProps{Size: theme.Small, Variant: action.Text}).Label("移除" + cmd.label).Clicked() {
			a.saveChord(cmd.id, "")
			a.recordingID = ""
			a.shortcutMsg = "已修改"
		}
		if customized && action.Button(c, "恢复", action.ButtonProps{Size: theme.Small, Variant: action.Text}).Label("恢复"+cmd.label).Clicked() {
			delete(a.cfg.Keybindings, cmd.id)
			_ = saveConfig(a.cfg, a.cfgPath)
			a.shortcutMsg = "已恢复默认快捷键"
		}
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
