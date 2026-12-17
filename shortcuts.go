package main

import (
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"

	"mygo-harness/internal/tools"
)

// Application menu bar. Desktop accelerators match the Harness shortcut
// defaults: Ctrl+N starts a session and Ctrl+, opens settings. Click
// handlers run on the main thread and reuse the existing actions.

func navigateAction(a *app, page string) func(*mygo.MenuItem, *mygo.Window) {
	return func(*mygo.MenuItem, *mygo.Window) {
		a.selectedID = "page:" + page
	}
}

// buildAppMenu assembles the application menu template (pure data, safe to
// construct headless for tests).
func buildAppMenu(a *app) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{ID: "menu-new-session", Label: "新会话", Accelerator: menuAccelerator(a.chordFor("new-session")),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.newSession() }},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "显示", Submenu: []*mygo.MenuItem{
			{ID: "menu-chat", Label: "对话", Accelerator: "CmdOrCtrl+1", Click: navigateAction(a, "chat")},
			{ID: "menu-trajectory", Label: "轨迹", Accelerator: "CmdOrCtrl+2", Click: navigateAction(a, "trajectory")},
			{ID: "menu-plugins", Label: "插件", Accelerator: "CmdOrCtrl+3", Click: navigateAction(a, "plugins")},
			{ID: "menu-schedule", Label: "定时任务", Accelerator: "CmdOrCtrl+4", Click: navigateAction(a, "schedule")},
			mygo.Separator(),
			{ID: "menu-settings", Label: "设置", Accelerator: menuAccelerator(a.chordFor("open-settings")),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings() }},
		}},
	})
}

// dispatchShortcuts handles chords that are not owned by the text input.
// Ctrl+N and Ctrl+, match the desktop defaults. Escape is owned by the
// composer so a focused field and this shortcut cannot both count one press.
func (a *app) dispatchShortcuts(c *ui.Context) {
	if a.recordingID != "" {
		a.captureRecording(c)
		return
	}
	if a.pressed(c, a.chordFor("new-session")) {
		a.newSession()
	}
	if a.pressed(c, a.chordFor("search-sessions")) {
		a.searchOpen = true
		a.focusSearch = 2
	}
	if a.pressed(c, a.chordFor("add-workspace")) {
		a.shortcutAddWorkspace()
	}
	if a.pressed(c, a.chordFor("rename-session")) {
		a.shortcutRenameSession()
	}
	if a.pressed(c, a.chordFor("fork-session")) {
		a.shortcutForkSession()
	}
	if a.pressed(c, a.chordFor("archive-session")) {
		a.shortcutArchiveSession()
	}
	if a.pressed(c, a.chordFor("workspace-files")) {
		a.shortcutWorkspaceFiles()
	}
	if a.pressed(c, a.chordFor("new-browser")) {
		a.shortcutBrowser()
	}
	if a.pressed(c, a.chordFor("new-terminal")) {
		a.shortcutNewTerminal()
	}
	if a.pressed(c, a.chordFor("open-settings")) {
		a.openSettings()
	}
	if chord := a.chordFor("stop"); chord != "" && chord != "Esc Esc" && a.pressed(c, chord) && a.busy {
		a.stop()
	}
}

// composerKey is the conversation input chord. Plain Enter while a turn is
// running queues. Ctrl+Enter is the complementary gesture: steer while
// running, otherwise send. Two Escapes within 500ms stop the running turn.
func (a *app) composerKey(k ui.TextKey) bool {
	if a.recordingID != "" {
		return false
	}
	if a.keyMatches(k, a.chordFor("steer")) {
		text := strings.TrimSpace(k.Text())
		if text == "" {
			return true
		}
		if a.busy {
			a.steer(text)
		} else {
			a.input = text
			a.send()
		}
		k.SetText("")
		a.input = ""
		return true
	}
	if a.busy && a.keyMatches(k, a.chordFor("queue")) {
		text := strings.TrimSpace(k.Text())
		if text != "" || len(a.pendingFiles) > 0 {
			a.enqueueDraft(text)
		}
		k.SetText("")
		a.input = ""
		return true
	}
	if !a.busy && a.keyMatches(k, a.chordFor("send")) {
		if k.Key == ui.KeyEnter && k.Mods == 0 {
			return false
		}
		text := strings.TrimSpace(k.Text())
		if text == "" {
			return true
		}
		a.input = text
		a.send()
		k.SetText("")
		a.input = ""
		return true
	}
	if a.chordFor("stop") == "Esc Esc" && k.Key == ui.KeyEscape && k.Mods == 0 {
		a.escapeStop()
		return true
	}
	if a.busy && a.chordFor("stop") != "Esc Esc" && a.keyMatches(k, a.chordFor("stop")) {
		a.stop()
		return true
	}
	return false
}

// escapeStop cancels only the second Escape of the same running session
// inside the 500ms stop sequence.
func (a *app) escapeStop() {
	if !a.busy || a.ses == nil {
		a.escAt = time.Time{}
		a.escSession = ""
		return
	}
	now := time.Now()
	same := a.escSession == a.ses.Meta.ID && !a.escAt.IsZero() && now.Sub(a.escAt) <= 500*time.Millisecond
	a.escAt = time.Time{}
	a.escSession = ""
	if same {
		a.stop()
		return
	}
	a.escAt = now
	a.escSession = a.ses.Meta.ID
}

func (a *app) shortcutAddWorkspace() {
	if a.win == nil && a.chooseDirectory == nil {
		a.errText = "目录选择器不可用"
		return
	}
	if a.directoryBusy {
		a.errText = "正在选择或添加工作区"
		return
	}
	a.directoryBusy = true
	a.pickAndAddWorkspace()
	a.directoryBusy = false
}

func (a *app) shortcutRenameSession() {
	if a.ses == nil {
		a.errText = "请先选择一个会话"
		return
	}
	if a.renameOpen || a.folderErrOpen || a.deleteWSOpen || a.archiveStopOpen {
		return
	}
	a.requestSessionRename(a.ses.Meta.ID, a.ses.Meta.Title)
}

func (a *app) shortcutForkSession() {
	if a.ses == nil {
		a.errText = "请先选择一个会话"
		return
	}
	a.forkSession()
}

func (a *app) shortcutWorkspaceFiles() {
	if a.ses == nil {
		a.errText = "请先选择会话"
		return
	}
	a.rightOpen = true
	a.rightActive = 0
	a.openFilesTab()
}

func (a *app) shortcutNewTerminal() {
	if a.ses == nil {
		a.errText = "请先选择会话"
		return
	}
	a.errText = ""
	a.rightOpen = true
	a.rightActive = 0
	a.openTerminalTab(tools.ShellChoice{})
}

func (a *app) shortcutBrowser() {
	if a.ses == nil {
		a.errText = "请先打开一个会话"
		return
	}
	a.rightOpen = true
	a.rightActive = 0
	a.openBlankBrowserTab()
}

func (a *app) shortcutArchiveSession() {
	if a.ses == nil {
		a.errText = "请先选择一个会话"
		return
	}
	a.archiveSession(&a.ses.Meta)
}

func (a *app) archiveSession(m *SessionMeta) {
	if m == nil {
		return
	}
	if !m.Archived && a.busy && a.ses != nil && a.ses.Meta.ID == m.ID {
		a.archiveStopID = m.ID
		a.archiveStopTitle = m.Title
		a.archiveStopOpen = true
		return
	}
	if m.Archived {
		a.mutateSession(m.ID, func(s *Session) { s.Meta.Archived = false })
		if a.archiveUndoID == m.ID {
			a.archiveUndoID = ""
		}
		return
	}
	a.removeSession(m.ID, a.viewingSession(m.ID))
}

// removeSession deletes the session. The open chat moves to the next row
// only when this session is the one on screen.
func (a *app) removeSession(id string, viewing bool) {
	next := ""
	if viewing {
		next = a.sessionAfter(id)
	}
	if a.busy && a.ses != nil && a.ses.Meta.ID == id {
		a.stop()
	}
	if ses, err := a.store.Open(id); err == nil {
		_ = ses.Delete()
	}
	a.refreshSessions()
	a.pendingToast = &toastNotice{text: "会话已删除"}
	if !viewing {
		return
	}
	if a.ag != nil && a.ses != nil && a.ses.Meta.ID == id {
		a.ag = nil
	}
	if next == "" {
		a.ses = nil
		a.msgs = nil
		a.eventStart = 0
		a.hasOlder = false
		a.pagedFromTop = false
		a.selectedID = ""
		a.loadedID = ""
		a.page = "chat"
		a.ag = nil
		return
	}
	a.selectedID = next
	a.page = "chat"
	a.loadSession(next)
}

func (a *app) viewingSession(id string) bool {
	if id == "" {
		return false
	}
	if a.loadedID == id || (a.ses != nil && a.ses.Meta.ID == id) {
		return true
	}
	return a.page == "chat" && a.selectedID == id
}

// sessionAfter is the sidebar row after id, or the row before it when id is last.
func (a *app) sessionAfter(id string) string {
	ids := a.listedSessionIDs()
	idx := -1
	for i, sid := range ids {
		if sid == id {
			idx = i
			break
		}
	}
	if idx >= 0 && idx+1 < len(ids) {
		return ids[idx+1]
	}
	if idx > 0 {
		return ids[idx-1]
	}
	for _, sid := range ids {
		if sid != id {
			return sid
		}
	}
	return ""
}

func (a *app) listedSessionIDs() []string {
	groups := a.workspaceGroups()
	var ids []string
	var walk func(g wsGroup)
	walk = func(g wsGroup) {
		for _, m := range g.items {
			if m != nil && m.ID != "" {
				ids = append(ids, m.ID)
			}
		}
		if a.groupMode() == "workspace-tree" {
			for _, child := range groups {
				if a.workspaceParent(child.workspace, groups) == g.workspace {
					walk(child)
				}
			}
		}
	}
	for _, g := range groups {
		if a.groupMode() == "workspace-tree" && a.workspaceParent(g.workspace, groups) != "" {
			continue
		}
		walk(g)
	}
	return ids
}

type toastNotice struct {
	text, action, undoID string
}

func (a *app) showPendingToast(c *ui.Context) {
	if a.pendingToast == nil {
		return
	}
	t := a.pendingToast
	a.pendingToast = nil
	undo := t.undoID
	feedback.ShowToast(c, feedback.ToastProps{
		ID:          "app-notice",
		Description: t.text,
		Type:        feedback.ToastSuccess,
		Action:      t.action,
		OnAction: func() {
			if undo == "" {
				return
			}
			a.mutateSession(undo, func(s *Session) { s.Meta.Archived = false })
			if a.archiveUndoID == undo {
				a.archiveUndoID = ""
			}
		},
	})
}

// mountAppMenu attaches the menu bar in windowed mode; failure costs only
// the shortcuts (MyGo keeps a default menu).
func mountAppMenu(a *app) {
	if a.win == nil {
		return
	}
	if menu := buildAppMenu(a); menu != nil {
		mygo.App.SetMenu(menu)
	} else {
		log.Println("应用菜单构建失败，使用默认菜单")
	}
}
