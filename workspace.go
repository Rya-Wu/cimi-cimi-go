package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// normalizeWS returns a cleaned absolute path. An empty input stays empty.
func normalizeWS(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return filepath.Clean(p)
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func wsKey(p string) string {
	p = normalizeWS(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

// ensureWorkspaces keeps the registered list free of blanks and removed
// directories. An empty list stays empty: a removed last workspace is not
// put back from the working directory.
func (cfg *Config) ensureWorkspaces() {
	hidden := func(p string) bool {
		for _, h := range cfg.HiddenWorkspaces {
			if samePath(h, p) {
				return true
			}
		}
		return false
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		p = normalizeWS(p)
		if p == "" || hidden(p) {
			return
		}
		key := wsKey(p)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}
	for _, w := range cfg.Workspaces {
		add(w)
	}
	if hidden(cfg.WorkDir) {
		cfg.WorkDir = ""
	}
	if cfg.WorkDir == "" && len(out) > 0 {
		cfg.WorkDir = out[0]
	}
	add(cfg.WorkDir)
	cfg.Workspaces = out
}

// registerWorkspace remembers dir and makes it the workspace new sessions use.
func (a *app) registerWorkspace(dir string) {
	dir = normalizeWS(dir)
	if dir == "" {
		return
	}
	a.cfg.WorkDir = dir
	a.fWorkDir = dir
	a.cfg.ensureWorkspaces()
	a.rememberWorkspaceCreated(dir)
	_ = saveConfig(a.cfg, a.cfgPath)
}

func (a *app) rememberWorkspaceCreated(dir string) {
	dir = normalizeWS(dir)
	if dir == "" {
		return
	}
	if a.cfg.WorkspaceCreated == nil {
		a.cfg.WorkspaceCreated = map[string]string{}
	}
	if strings.TrimSpace(a.cfg.WorkspaceCreated[dir]) != "" {
		return
	}
	a.cfg.WorkspaceCreated[dir] = time.Now().Format(time.RFC3339)
}

// addWorkspace registers an existing directory. The system directory
// picker is what creates a new folder; this only adopts the chosen path.
func (a *app) addWorkspace(path string) error {
	path = normalizeWS(path)
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("目录不存在")
	}
	a.registerWorkspace(path)
	a.page = "chat"
	a.selectedID = ""
	return nil
}

func (a *app) sideSpan() float32 {
	w := a.sideWidth
	if w == 0 {
		w = 280
	}
	w = float32(math.Round(float64(w)))
	if w < 264 {
		return 264
	}
	if w > 420 {
		return 420
	}
	return w
}

func (a *app) workspaceNameConflict(ws, title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	for _, w := range a.cfg.Workspaces {
		if samePath(w, ws) {
			continue
		}
		if a.workspaceLabel(w) == title {
			return fmt.Sprintf("已存在名为“%s”的工作区。", title)
		}
	}
	return ""
}

func (a *app) workspaceLabel(ws string) string {
	if ws == "未分组" {
		return ws
	}
	if a.cfg.WorkspaceTitles != nil {
		if title := strings.TrimSpace(a.cfg.WorkspaceTitles[normalizeWS(ws)]); title != "" {
			return title
		}
	}
	if a.defaultWS != "" && samePath(normalizeWS(ws), a.defaultWS) {
		return defaultWorkspaceName
	}
	return shortWS(ws)
}

func (a *app) workspaceHidden(ws string) bool {
	for _, h := range a.cfg.HiddenWorkspaces {
		if samePath(h, ws) {
			return true
		}
	}
	return false
}

func (a *app) renameWorkspace(ws, title string) bool {
	title = strings.TrimSpace(title)
	if title == "" || a.workspaceNameConflict(ws, title) != "" {
		return false
	}
	if a.cfg.WorkspaceTitles == nil {
		a.cfg.WorkspaceTitles = map[string]string{}
	}
	a.cfg.WorkspaceTitles[normalizeWS(ws)] = title
	_ = saveConfig(a.cfg, a.cfgPath)
	return true
}

func (a *app) removeWorkspace(ws string) {
	ws = normalizeWS(ws)
	var keep []string
	for _, w := range a.cfg.Workspaces {
		if !samePath(w, ws) {
			keep = append(keep, w)
		}
	}
	a.cfg.Workspaces = keep
	a.cfg.HiddenWorkspaces = append(a.cfg.HiddenWorkspaces, ws)
	if len(keep) == 0 {
		a.cfg.WorkDir = ""
		a.fWorkDir = ""
	} else if samePath(a.cfg.WorkDir, ws) {
		a.cfg.WorkDir = keep[0]
		a.fWorkDir = keep[0]
	}
	_ = saveConfig(a.cfg, a.cfgPath)
}

// abbreviateHomePath shortens a POSIX home directory to ~. Windows paths stay
// unchanged, matching the harness display helper.
func abbreviateHomePath(path, home string) string {
	if home == "" || isWindowsStylePath(path) || isWindowsStylePath(home) {
		return path
	}
	root := strings.TrimRight(home, "/")
	if root == "" || root == "/" {
		return path
	}
	trimmed := strings.TrimRight(path, "/")
	if trimmed == root {
		return "~"
	}
	if strings.HasPrefix(path, root+"/") {
		return "~" + path[len(root):]
	}
	return path
}

func isWindowsStylePath(path string) bool {
	if strings.HasPrefix(path, `\\`) {
		return true
	}
	return len(path) >= 3 && path[1] == ':' && (path[2] == '/' || path[2] == '\\')
}

func (a *app) workspaceCreatedAt(path string) time.Time {
	path = normalizeWS(path)
	if a.cfg.WorkspaceCreated != nil {
		if raw := strings.TrimSpace(a.cfg.WorkspaceCreated[path]); raw != "" {
			if at, err := time.Parse(time.RFC3339, raw); err == nil {
				return at
			}
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func createdLabel(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	local := at.Local()
	return fmt.Sprintf("创建于 %d年%d月%d日 %02d:%02d", local.Year(), int(local.Month()), local.Day(), local.Hour(), local.Minute())
}

func (a *app) workspaceHover(path, label string) string {
	home, _ := os.UserHomeDir()
	lines := []string{label, abbreviateHomePath(path, home)}
	if created := createdLabel(a.workspaceCreatedAt(path)); created != "" {
		lines = append(lines, created)
	}
	return strings.Join(lines, "\n")
}

// workspaceDropEffect reports whether a dragged workspace may land on target.
// A nested group with a different parent does not accept the drop and does
// not clear it, so the pointer can fall through to an ancestor. A root that
// cannot accept it clears the marker.
func (a *app) workspaceDropEffect(target string) (compatible, clear bool) {
	if a.groupMode() == "flat" || target == "flat" || target == "未分组" {
		return false, true
	}
	if a.groupMode() != "workspace-tree" {
		return true, false
	}
	groups := a.workspaceGroups()
	sourceParent := a.workspaceParent(a.wsDragID, groups)
	targetParent := a.workspaceParent(target, groups)
	if sourceParent == targetParent {
		return true, false
	}
	if targetParent != "" {
		return false, false
	}
	return false, true
}

func (a *app) workspaceSiblings(path string) []string {
	groups := a.workspaceGroups()
	parent := ""
	if a.groupMode() == "workspace-tree" {
		parent = a.workspaceParent(path, groups)
	}
	var sibs []string
	for _, g := range groups {
		if g.workspace == "未分组" || g.workspace == "flat" {
			continue
		}
		if a.groupMode() == "workspace-tree" && a.workspaceParent(g.workspace, groups) != parent {
			continue
		}
		sibs = append(sibs, g.workspace)
	}
	return sibs
}

func (a *app) finishWorkspaceDrag() {
	if a.wsDragID == "" || a.wsDragDown {
		return
	}
	if a.wsDragMoved && a.wsDragOver != "" && !samePath(a.wsDragOver, a.wsDragID) {
		a.commitWorkspaceDrag(a.wsDragID, a.wsDragOver, a.wsDragHalf)
	}
	a.wsDragID = ""
	a.wsDragOver = ""
	a.wsDragMoved = false
}

func (a *app) commitWorkspaceDrag(source, over, half string) {
	sibs := a.workspaceSiblings(source)
	sourceIndex, overIndex := -1, -1
	for i, path := range sibs {
		if samePath(path, source) {
			sourceIndex = i
		}
		if samePath(path, over) {
			overIndex = i
		}
	}
	if sourceIndex < 0 || overIndex < 0 {
		return
	}
	anchor := ""
	if half == "before" {
		anchor = sibs[overIndex]
	} else if overIndex+1 < len(sibs) {
		anchor = sibs[overIndex+1]
	}
	anchorIndex := len(sibs)
	if anchor != "" {
		for i, path := range sibs {
			if samePath(path, anchor) {
				anchorIndex = i
				break
			}
		}
	}
	if anchorIndex == sourceIndex || anchorIndex == sourceIndex+1 {
		return
	}
	a.insertWorkspaceBefore(source, anchor)
}

func (a *app) insertWorkspaceBefore(source, anchor string) {
	source = normalizeWS(source)
	var rest []string
	for _, path := range a.cfg.Workspaces {
		if !samePath(path, source) {
			rest = append(rest, path)
		}
	}
	if anchor == "" {
		a.cfg.Workspaces = append(rest, source)
	} else {
		placed := false
		var next []string
		for _, path := range rest {
			if !placed && samePath(path, anchor) {
				next = append(next, source)
				placed = true
			}
			next = append(next, path)
		}
		if !placed {
			next = append(next, source)
		}
		a.cfg.Workspaces = next
	}
	_ = saveConfig(a.cfg, a.cfgPath)
}

// defaultWorkspaceName is the sidebar label of the first-use workspace while
// it carries no user title.
const defaultWorkspaceName = "默认工作区"

// defaultWorkspaceOverride replaces the Documents-based default workspace
// directory; tests point it at a temporary directory.
var defaultWorkspaceOverride string

// defaultWorkspaceDir resolves <Documents>/deepseek-harness/default-workspace,
// the directory deepseek-harness also uses for its first-use workspace. It
// does not create the directory.
func defaultWorkspaceDir() string {
	if defaultWorkspaceOverride != "" {
		return normalizeWS(defaultWorkspaceOverride)
	}
	docs := documentsDir()
	if docs == "" {
		return ""
	}
	return filepath.Join(docs, "deepseek-harness", "default-workspace")
}

// listDefaultWorkspace creates the default workspace directory and puts it
// first in the sidebar, without changing the selected workspace unless none
// is selected. A default workspace the user removed stays removed. Failures
// leave the list unchanged.
func (a *app) listDefaultWorkspace() {
	dir := a.defaultWS
	if dir == "" || a.workspaceHidden(dir) {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	for _, w := range a.cfg.Workspaces {
		if samePath(w, dir) {
			return
		}
	}
	a.cfg.Workspaces = append([]string{dir}, a.cfg.Workspaces...)
	if normalizeWS(a.cfg.WorkDir) == "" {
		a.cfg.WorkDir = dir
		a.fWorkDir = dir
	}
	a.rememberWorkspaceCreated(dir)
	_ = saveConfig(a.cfg, a.cfgPath)
}

// ensureDefaultWorkspace creates the default workspace directory when needed,
// lifts a previous removal, and makes it the workspace new sessions use. It
// returns "" and sets errText when the directory cannot be created.
func (a *app) ensureDefaultWorkspace() string {
	dir := a.defaultWS
	if dir == "" {
		a.errText = "无法确定默认工作区位置（找不到“文档”文件夹）"
		return ""
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.errText = "创建默认工作区失败: " + err.Error()
		return ""
	}
	var hidden []string
	for _, h := range a.cfg.HiddenWorkspaces {
		if !samePath(h, dir) {
			hidden = append(hidden, h)
		}
	}
	a.cfg.HiddenWorkspaces = hidden
	a.registerWorkspace(dir)
	return dir
}

func (a *app) hasWorkspace() bool {
	for _, w := range a.cfg.Workspaces {
		if normalizeWS(w) != "" && !a.workspaceHidden(w) {
			return true
		}
	}
	return false
}
