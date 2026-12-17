package main

// Sharing with cmh (the deepseek-harness desktop) happens through its home
// directory, $DSH_HOME or ~/.cmh:
//
//   - Cimi keeps its own data in <home>/cimi-go.
//   - The DeepSeek API key is the DEEPSEEK_API_KEY reference in
//     <home>/.credentials.yaml, written under cmh's <file>.lock protocol.
//   - cmh workspaces (<home>/storages/workspace.json) are imported read-only:
//     cmh keeps that file's state in memory and overwrites outside edits.
//   - cmh sessions (released Session format v4) are imported under
//     <home>/cimi-go/cmh-sessions as owned Cimi sessions (same id, no cmh
//     badge). Cimi never writes the cmh zstd log. Sync creates missing
//     imports and leaves existing ones alone (including clearing legacy
//     Source=cmh on upgrade).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/klauspost/compress/zstd"
	"go.yaml.in/yaml/v3"

	cimui "mygo-harness/internal/ui"
	"mygo-harness/internal/llm"
)

// cmhHomeOverride is the cmh home while dataDirOverride is set; empty keeps
// tests away from the real ~/.cmh.
var cmhHomeOverride string

const (
	cmhCredentialsFile = ".credentials.yaml"
	cmhAPIKeyRef       = "DEEPSEEK_API_KEY"
	// cmhLockWait bounds how long a credentials write waits for another
	// writer; the write runs on the UI thread.
	cmhLockWait = 3 * time.Second
)

// cmhHome resolves the cmh home like dsh-home-paths: a non-blank $DSH_HOME,
// otherwise ~/.cmh. It returns "" when sharing is unavailable.
func cmhHome() string {
	if dataDirOverride != "" {
		return cmhHomeOverride
	}
	if v := strings.TrimSpace(os.Getenv("DSH_HOME")); v != "" {
		return normalizeWS(expandHome(v))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cmh")
}

func expandHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:])
	}
	return p
}

// appDataDir is where Cimi keeps config.json and profiles.
func appDataDir() string {
	if dataDirOverride != "" {
		return dataDirOverride
	}
	if home := cmhHome(); home != "" {
		return filepath.Join(home, "cimi-go")
	}
	return legacyDataDirs()[0]
}

// legacyDataDirs lists the directories earlier builds stored data in, most
// specific first.
func legacyDataDirs() []string {
	var out []string
	if d := userDataDir(); d != "" {
		out = append(out, d)
	}
	if base, err := os.UserConfigDir(); err == nil {
		out = append(out, filepath.Join(base, "Cimi Harness"), filepath.Join(base, "mygo-harness"))
	}
	return append(out, ".mygo-harness")
}

// migrateLegacyData copies the first legacy directory holding a config.json
// into dst when dst has none yet. The source stays in place. MyGo's
// window-state.json stays with the application data directory MyGo owns.
func migrateLegacyData(dst string) error {
	if dataDirOverride != "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dst, "config.json")); err == nil {
		return nil
	}
	for _, src := range legacyDataDirs() {
		if samePath(normalizeWS(src), normalizeWS(dst)) {
			continue
		}
		if _, err := os.Stat(filepath.Join(src, "config.json")); err != nil {
			continue
		}
		if err := copyTree(src, dst, map[string]bool{"window-state.json": true}); err != nil {
			return fmt.Errorf("从 %s 迁移数据失败: %w", src, err)
		}
		return nil
	}
	return nil
}

func copyTree(src, dst string, skipTop map[string]bool) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel != "." && !strings.ContainsRune(rel, filepath.Separator) && skipTop[rel] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p) //nolint:gosec
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o600)
	})
}

// ---- credentials ----

// readCMHAPIKey returns the stored DEEPSEEK_API_KEY reference, or "" when the
// document or entry is absent. Errors never quote the document.
func readCMHAPIKey(home string) (string, error) {
	b, err := os.ReadFile(filepath.Join(home, cmhCredentialsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var doc struct {
		Version int               `yaml:"version"`
		Refs    map[string]string `yaml:"refs"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return "", errors.New("cmh 凭据文件不是有效的 YAML")
	}
	if doc.Version != 1 {
		return "", nil
	}
	return strings.TrimSpace(doc.Refs[cmhAPIKeyRef]), nil
}

// writeCMHAPIKey sets or, for an empty key, removes the DEEPSEEK_API_KEY
// reference. It re-reads the document under the writer lock and changes only
// that entry, so cmh's other references and records survive.
func writeCMHAPIKey(home, key string) error {
	path := filepath.Join(home, cmhCredentialsFile)
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return withCMHFileLock(path, func() error {
		var root yaml.Node
		b, err := os.ReadFile(path) //nolint:gosec
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case len(bytes.TrimSpace(b)) > 0:
			if err := yaml.Unmarshal(b, &root); err != nil {
				return errors.New("cmh 凭据文件不是有效的 YAML")
			}
		}
		if root.Kind == 0 {
			root = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
		}
		doc := root.Content[0]
		if doc.Kind != yaml.MappingNode {
			return errors.New("cmh 凭据文件顶层不是映射")
		}
		if v := yamlGet(doc, "version"); v == nil {
			if len(doc.Content) > 0 {
				return errors.New("cmh 凭据文件是旧版格式，请先用 cmh 打开一次完成迁移")
			}
			yamlSet(doc, "version", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "1"})
		} else if v.Value != "1" {
			return fmt.Errorf("cmh 凭据文件版本 %q 不受支持", v.Value)
		}
		refs := yamlGet(doc, "refs")
		if refs == nil || refs.Kind == yaml.ScalarNode && refs.Tag == "!!null" {
			refs = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			yamlSet(doc, "refs", refs)
		}
		if refs.Kind != yaml.MappingNode {
			return errors.New("cmh 凭据文件的 refs 不是映射")
		}
		refs.Style = 0
		if key == "" {
			yamlDelete(refs, cmhAPIKeyRef)
		} else {
			yamlSet(refs, cmhAPIKeyRef, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key, Style: yaml.DoubleQuotedStyle})
		}
		var out bytes.Buffer
		enc := yaml.NewEncoder(&out)
		enc.SetIndent(2)
		if err := enc.Encode(&root); err != nil {
			return err
		}
		if err := enc.Close(); err != nil {
			return err
		}
		return writeFileAtomic(path, out.Bytes(), 0o600)
	})
}

func yamlGet(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func yamlSet(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = v
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
}

func yamlDelete(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

// withCMHFileLock runs fn while holding <path>.lock, created exclusively with
// this process's pid like dsh-atomic-write. A lock whose pid names no live
// process is removed.
func withCMHFileLock(path string, fn func() error) error {
	lock := path + ".lock"
	deadline := time.Now().Add(cmhLockWait)
	for {
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec
		if err == nil {
			_, werr := fmt.Fprintf(f, "%d\n", os.Getpid())
			if cerr := f.Close(); werr == nil {
				werr = cerr
			}
			if werr != nil {
				_ = os.Remove(lock) // the claim never became valid
				return werr
			}
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		if staleLock(lock) {
			_ = os.Remove(lock) // a concurrent remover reaching it first is equivalent
			continue
		}
		if time.Now().After(deadline) {
			return errors.New("cmh 凭据文件正被其他程序写入，请稍后重试")
		}
		time.Sleep(50 * time.Millisecond)
	}
	defer func() { _ = os.Remove(lock) }() // removal failure leaves a stale lock the next writer clears
	return fn()
}

func staleLock(lock string) bool {
	b, err := os.ReadFile(lock) //nolint:gosec
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 || pid == os.Getpid() {
		return false
	}
	return !processAlive(pid)
}

func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		_ = p.Release() // FindProcess opened a handle only to prove existence
		return true
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name) // the temp file is ours and unreferenced
	}
	return err
}

// ---- workspaces ----

type cmhWorkspace struct {
	Path, Title string
	CreatedAt   time.Time
}

// cmhState is what workspace.json says about workspaces and sessions.
type cmhState struct {
	workspaces       []cmhWorkspace
	pinned, archived map[string]bool
}

// readCMHState reads <home>/storages/workspace.json (unit workspace v2). A
// missing file is an empty state.
func readCMHState(home string) (cmhState, error) {
	st := cmhState{pinned: map[string]bool{}, archived: map[string]bool{}}
	b, err := os.ReadFile(filepath.Join(home, "storages", "workspace.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	var doc struct {
		Unit struct {
			Name    string `json:"name"`
			Version int    `json:"version"`
		} `json:"unit"`
		Global struct {
			WorkspaceIDs []string `json:"workspaceIds"`
			Archived     []string `json:"archivedSessionIds"`
			Pinned       []string `json:"pinnedSessionIds"`
		} `json:"global"`
		Tables struct {
			Workspaces map[string]struct {
				Path      string `json:"path"`
				Title     string `json:"title"`
				CreatedAt string `json:"createdAt"`
			} `json:"workspaces"`
		} `json:"tables"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return st, fmt.Errorf("cmh workspace.json 无法解析: %w", err)
	}
	if doc.Unit.Name != "workspace" || doc.Unit.Version != 2 {
		return st, fmt.Errorf("cmh workspace.json 版本 %s v%d 不受支持", doc.Unit.Name, doc.Unit.Version)
	}
	for _, id := range doc.Global.WorkspaceIDs {
		w, ok := doc.Tables.Workspaces[id]
		if !ok || strings.TrimSpace(w.Path) == "" {
			continue
		}
		at, _ := time.Parse(time.RFC3339Nano, w.CreatedAt) // a malformed stamp leaves the creation time unknown
		st.workspaces = append(st.workspaces, cmhWorkspace{Path: w.Path, Title: w.Title, CreatedAt: at})
	}
	for _, id := range doc.Global.Pinned {
		st.pinned[id] = true
	}
	for _, id := range doc.Global.Archived {
		st.archived[id] = true
	}
	return st, nil
}

// mergeCMHWorkspaces adds cmh workspaces the user has not listed or removed.
// A title equal to the directory name is cmh's default and is not copied.
func (cfg *Config) mergeCMHWorkspaces(list []cmhWorkspace) bool {
	changed := false
	for _, w := range list {
		p := normalizeWS(w.Path)
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err != nil || !info.IsDir() {
			continue
		}
		known := false
		for _, h := range append(append([]string(nil), cfg.Workspaces...), cfg.HiddenWorkspaces...) {
			if samePath(h, p) {
				known = true
				break
			}
		}
		if known {
			continue
		}
		cfg.Workspaces = append(cfg.Workspaces, p)
		if t := strings.TrimSpace(w.Title); t != "" && t != filepath.Base(p) {
			if cfg.WorkspaceTitles == nil {
				cfg.WorkspaceTitles = map[string]string{}
			}
			cfg.WorkspaceTitles[p] = t
		}
		if !w.CreatedAt.IsZero() {
			if cfg.WorkspaceCreated == nil {
				cfg.WorkspaceCreated = map[string]string{}
			}
			cfg.WorkspaceCreated[p] = w.CreatedAt.Format(time.RFC3339)
		}
		changed = true
	}
	return changed
}

// ---- sessions ----

// cmhMirrorVersion is part of every mirror stamp; bump it when
// convertCMHSession changes so existing mirrors are rebuilt.
const cmhMirrorVersion = 2

// cmhLogNames are the Session format v4 log names, compressed first.
var cmhLogNames = []string{"session.v4.jsonl.zstd", "session.v4.jsonl"}

// syncCMHSessions imports cmh sessions under mirror/s. Existing imports are
// left alone (pin/archive refreshed; legacy Source=cmh cleared). Missing
// imports are built from the cmh log. Imports whose cmh log disappeared and
// that still carry the legacy read-only Source are removed. Delegated child
// sessions are skipped. It returns how many top-level sessions could not be read.
func syncCMHSessions(home, mirror, mode string, st cmhState) (failed int) {
	seen := map[string]bool{}
	groups, _ := os.ReadDir(filepath.Join(home, "sessions")) // no sessions directory means no cmh sessions
	for _, g := range groups {
		if !g.IsDir() {
			continue
		}
		dirs, err := os.ReadDir(filepath.Join(home, "sessions", g.Name()))
		if err != nil {
			failed++
			continue
		}
		for _, d := range dirs {
			if !d.IsDir() || !strings.HasPrefix(d.Name(), "session-") {
				continue
			}
			id := d.Name()
			err := mirrorCMHSession(filepath.Join(home, "sessions", g.Name(), id), filepath.Join(mirror, "s", id), mode, st)
			switch {
			case err == nil:
				seen[id] = true
			case errors.Is(err, errCMHSkipped):
			default:
				// keep the last good mirror of a log that fails to read now
				seen[id] = true
				failed++
			}
		}
	}
	old, _ := os.ReadDir(filepath.Join(mirror, "s")) // no mirror root means nothing to prune
	for _, e := range old {
		if !e.IsDir() || seen[e.Name()] {
			continue
		}
		dir := filepath.Join(mirror, "s", e.Name())
		var m SessionMeta
		if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil && json.Unmarshal(b, &m) == nil && m.ReadOnly() {
			_ = os.RemoveAll(dir) // a leftover mirror is rebuilt or pruned again next start
		}
	}
	return failed
}

// errCMHSkipped marks a delegated child session or one without a human
// message; neither is mirrored.
var errCMHSkipped = errors.New("cmh session not mirrored")

func mirrorCMHSession(src, dst, mode string, st cmhState) error {
	var logPath string
	var info os.FileInfo
	for _, name := range cmhLogNames {
		if fi, err := os.Stat(filepath.Join(src, name)); err == nil {
			logPath, info = filepath.Join(src, name), fi
			break
		}
	}
	if logPath == "" {
		return fmt.Errorf("%s 没有 Session v4 日志", filepath.Base(src))
	}
	stamp := fmt.Sprintf("m%d:%s:%d:%d", cmhMirrorVersion, filepath.Base(logPath), info.Size(), info.ModTime().UnixNano())
	id := filepath.Base(src)
	var cur SessionMeta
	if b, err := os.ReadFile(filepath.Join(dst, "meta.json")); err == nil && json.Unmarshal(b, &cur) == nil {
		// Keep the owned Trajectory; clear legacy Source=cmh so the list
		// never shows a cmh badge after upgrade, and refresh pin/archive.
		cur.Source = ""
		cur.Pinned, cur.Archived = st.pinned[id], st.archived[id]
		return writeJSON(filepath.Join(dst, "meta.json"), &cur)
	}
	lines, err := readCMHLog(logPath)
	if err != nil {
		return err
	}
	conv, err := convertCMHSession(lines, mode)
	if err != nil {
		return err
	}
	conv.meta.Source = ""
	conv.meta.SourceStamp = stamp
	conv.meta.Pinned, conv.meta.Archived = st.pinned[id], st.archived[id]
	tmp := dst + ".tmp"
	_ = os.RemoveAll(tmp) // leftover from an interrupted build
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	var events bytes.Buffer
	for _, ev := range conv.events {
		b, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		events.Write(append(b, '\n'))
	}
	if err := os.WriteFile(filepath.Join(tmp, "events.jsonl"), events.Bytes(), 0o600); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(tmp, "history.json"), conv.history); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(tmp, "meta.json"), &conv.meta); err != nil {
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// readCMHLog returns the log's JSON lines. A .zstd log is a sequence of
// zstd frames, one per append.
func readCMHLog(path string) ([][]byte, error) {
	f, err := os.Open(path) //nolint:gosec
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".zstd") {
		d, err := zstd.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer d.Close()
		r = d
	}
	br := bufio.NewReaderSize(r, 256*1024)
	var lines [][]byte
	for {
		line, err := br.ReadBytes('\n')
		if t := bytes.TrimSpace(line); len(t) > 0 {
			lines = append(lines, t)
		}
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

type cmhLine struct {
	Type            string          `json:"type"`
	Version         int             `json:"version"`
	ID              string          `json:"id"`
	CreatedAt       int64           `json:"createdAt"`
	Cwd             string          `json:"cwd"`
	DelegationDepth int             `json:"delegationDepth"`
	Time            int64           `json:"time"`
	SurfaceOp       string          `json:"surfaceOp"`
	Data            json.RawMessage `json:"data"`
}

type cmhBlock struct {
	Type       string `json:"type"`
	Text       string `json:"text"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Arguments  string `json:"arguments"`
	Attachment *struct {
		Name string `json:"name"`
	} `json:"attachment"`
}

type cmhMessage struct {
	Role       string     `json:"role"`
	Content    []cmhBlock `json:"content"`
	ToolCallID string     `json:"toolCallId"`
	IsError    bool       `json:"isError"`
	Source     struct {
		Kind string `json:"kind"`
	} `json:"source"`
}

func (m cmhMessage) text(kind string) string {
	var parts []string
	for _, b := range m.Content {
		if b.Type == kind && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

type cmhConverted struct {
	meta    SessionMeta
	events  []Event
	history []llm.Message
}

// convertCMHSession projects a v4 log onto Cimi events and model history.
// Only surface appends count: a compaction rewrite replaces history the
// mirror already shows. User-role messages from producers other than the
// human (system reminders, skill catalogs) are cmh context and are dropped.
// Event types Cimi does not draw are skipped. A session without a human
// message yields errCMHSkipped.
func convertCMHSession(lines [][]byte, mode string) (cmhConverted, error) {
	var out cmhConverted
	if len(lines) == 0 {
		return out, errors.New("cmh 会话日志为空")
	}
	var head cmhLine
	if err := json.Unmarshal(lines[0], &head); err != nil || head.Type != "session" {
		return out, errors.New("cmh 会话日志缺少 session 头")
	}
	if head.Version != 4 {
		return out, fmt.Errorf("cmh 会话格式 v%d 不受支持", head.Version)
	}
	if head.DelegationDepth > 0 {
		return out, errCMHSkipped
	}
	created := time.UnixMilli(head.CreatedAt)
	ws := normalizeWS(head.Cwd)
	out.meta = SessionMeta{ID: head.ID, Workspace: ws, Mode: mode, CreatedAt: created, UpdatedAt: created}
	add := func(at int64, kind string, data map[string]any) {
		out.events = append(out.events, Event{Time: time.UnixMilli(at), Kind: kind, Data: data})
	}
	add(head.CreatedAt, "session", map[string]any{"mode": mode, "workspace": ws})
	toolNames := map[string]string{}
	var title, firstUser string
	for _, raw := range lines[1:] {
		var ln cmhLine
		if json.Unmarshal(raw, &ln) != nil {
			continue
		}
		if ln.Time > 0 {
			out.meta.UpdatedAt = time.UnixMilli(ln.Time)
		}
		appended := ln.SurfaceOp == "" || ln.SurfaceOp == "append"
		switch ln.Type {
		case "session/title":
			var d struct {
				Title string `json:"title"`
			}
			if json.Unmarshal(ln.Data, &d) == nil && strings.TrimSpace(d.Title) != "" {
				title = d.Title
			}
		case "user/message":
			var m cmhMessage
			if !appended || json.Unmarshal(ln.Data, &m) != nil || m.Source.Kind != "user" {
				continue
			}
			text := m.text("text")
			data := map[string]any{"text": text}
			var names []string
			for _, b := range m.Content {
				if (b.Type == "image" || b.Type == "file") && b.Attachment != nil && b.Attachment.Name != "" {
					names = append(names, b.Attachment.Name)
				}
			}
			if len(names) > 0 {
				data["attachments"] = names
			}
			add(ln.Time, "user", data)
			if firstUser == "" {
				firstUser = text
			}
			out.history = append(out.history, llm.Message{Role: "user", Content: text})
		case "assistant/message":
			var d struct {
				Message cmhMessage `json:"message"`
			}
			if !appended || json.Unmarshal(ln.Data, &d) != nil {
				continue
			}
			msg := llm.Message{Role: "assistant", Content: d.Message.text("text")}
			for _, b := range d.Message.Content {
				if b.Type != "tool-call" {
					continue
				}
				var tc llm.ToolCall
				tc.ID, tc.Type = b.ID, "function"
				tc.Function.Name, tc.Function.Arguments = b.Name, b.Arguments
				msg.ToolCalls = append(msg.ToolCalls, tc)
			}
			if msg.Content != "" {
				add(ln.Time, "assistant", map[string]any{"message": map[string]any{"role": "assistant", "content": msg.Content}})
			}
			if msg.Content != "" || len(msg.ToolCalls) > 0 {
				out.history = append(out.history, msg)
			}
		case "tool/call":
			var d struct {
				CallID    string `json:"callId"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			}
			if json.Unmarshal(ln.Data, &d) != nil {
				continue
			}
			toolNames[d.CallID] = d.Name
			add(ln.Time, "tool_start", map[string]any{"id": d.CallID, "name": d.Name, "args": d.Arguments})
		case "tool/result":
			var d struct {
				Message cmhMessage `json:"message"`
			}
			if !appended || json.Unmarshal(ln.Data, &d) != nil {
				continue
			}
			result := d.Message.text("text")
			add(ln.Time, "tool", map[string]any{"id": d.Message.ToolCallID, "name": toolNames[d.Message.ToolCallID], "result": result, "failed": d.Message.IsError})
			out.history = append(out.history, llm.Message{Role: "tool", Content: result, ToolCallID: d.Message.ToolCallID})
		case "turn/end":
			var d struct {
				Reason struct {
					Kind  string `json:"kind"`
					Error struct {
						Message string `json:"message"`
					} `json:"error"`
				} `json:"reason"`
			}
			if json.Unmarshal(ln.Data, &d) != nil {
				continue
			}
			switch d.Reason.Kind {
			case "aborted":
				add(ln.Time, "stopped", nil)
			case "error":
				add(ln.Time, "error", map[string]any{"text": d.Reason.Error.Message})
			}
		}
	}
	if firstUser == "" {
		return out, errCMHSkipped
	}
	out.meta.Title = title
	if out.meta.Title == "" {
		out.meta.Title = cimui.Ellipsis(firstUser, 24)
	}
	out.history = pairToolResults(out.history)
	return out, nil
}

// pairToolResults makes the history acceptable to a chat API: every
// assistant tool call is answered before the next non-tool message, and a
// result whose call is not pending is dropped.
func pairToolResults(in []llm.Message) []llm.Message {
	var out []llm.Message
	pending := map[string]bool{}
	var order []string
	flush := func() {
		for _, id := range order {
			if pending[id] {
				out = append(out, llm.Message{Role: "tool", ToolCallID: id, Content: "error: 该工具调用在 cmh 中没有返回结果"})
			}
		}
		pending, order = map[string]bool{}, nil
	}
	for _, m := range in {
		switch m.Role {
		case "tool":
			if !pending[m.ToolCallID] {
				continue
			}
			pending[m.ToolCallID] = false
			out = append(out, m)
		default:
			flush()
			out = append(out, m)
			for _, tc := range m.ToolCalls {
				pending[tc.ID] = true
				order = append(order, tc.ID)
			}
		}
	}
	flush()
	return out
}
