package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// Memory is markdown the user can open. User facts live in one file.
// Workspace facts live in another. A new session reads both.

const (
	memoryMaxItems = 40
	memoryMaxRunes = 200
	memoryIntro    = "这个文件可以直接改。保存后，新的会话会读到这里的内容。"
)

var (
	memoryMu     sync.Mutex
	memorySecret = regexp.MustCompile(`(?i)(api[_-]?key|password|secret|sk-[A-Za-z0-9]{10,})`)
)

type memoryBullet struct {
	Kind string
	Text string
}

func memoryDir(dataDir string) string { return filepath.Join(dataDir, "memory") }

func userMemoryPath(dataDir string) string {
	return filepath.Join(memoryDir(dataDir), "user.md")
}

func workspaceMemoryPath(dataDir, workspace string) string {
	sum := sha256.Sum256([]byte(normalizeWS(workspace)))
	return filepath.Join(memoryDir(dataDir), "workspaces", hex.EncodeToString(sum[:8])+".md")
}

func canonMemoryKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "profile", "画像":
		return "profile"
	case "habit", "习惯":
		return "habit"
	case "machine", "机器":
		return "machine"
	case "project", "项目":
		return "project"
	default:
		return ""
	}
}

func memoryHeading(kind string) string {
	switch kind {
	case "profile":
		return "画像"
	case "habit":
		return "习惯"
	case "machine":
		return "机器"
	case "project":
		return "项目"
	default:
		return ""
	}
}

func memoryKindOfHeading(title string) string {
	switch strings.TrimSpace(title) {
	case "画像":
		return "profile"
	case "习惯":
		return "habit"
	case "机器":
		return "machine"
	case "项目":
		return "project"
	case "备注":
		return "notes"
	default:
		return ""
	}
}

func normalizeMemoryText(text string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
}

func limitMemoryText(text string) (string, error) {
	text = normalizeMemoryText(text)
	if text == "" {
		return "", errors.New("内容为空")
	}
	if utf8.RuneCountInString(text) > memoryMaxRunes {
		return "", errors.New("一条记忆超过 200 字")
	}
	if memorySecret.MatchString(text) {
		return "", errors.New("记忆里不能写密钥")
	}
	return text, nil
}

type memoryFile struct {
	Bullets []memoryBullet
	Notes   string
}

func loadMemoryFile(path string) memoryFile {
	b, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return memoryFile{}
	}
	var doc memoryFile
	var notes []string
	kind := ""
	for _, line := range strings.Split(string(b), "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "# ") {
			continue
		}
		if strings.HasPrefix(trim, "## ") {
			kind = memoryKindOfHeading(strings.TrimPrefix(trim, "## "))
			continue
		}
		if trim == "" || trim == memoryIntro || strings.HasPrefix(trim, "工作区：") {
			continue
		}
		if kind == "notes" {
			notes = append(notes, strings.TrimRight(line, "\r"))
			continue
		}
		if kind != "" && strings.HasPrefix(trim, "- ") {
			text := normalizeMemoryText(strings.TrimPrefix(trim, "- "))
			if text != "" {
				doc.Bullets = append(doc.Bullets, memoryBullet{Kind: kind, Text: text})
			}
			continue
		}
		notes = append(notes, strings.TrimRight(line, "\r"))
	}
	doc.Notes = strings.TrimSpace(strings.Join(notes, "\n"))
	return doc
}

func saveMemoryFile(path, title, workspace string, doc memoryFile) error {
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString(memoryIntro)
	b.WriteString("\n\n")
	if workspace != "" {
		b.WriteString("工作区：")
		b.WriteString(workspace)
		b.WriteString("\n\n")
	}
	kinds := []string{"profile", "habit", "machine"}
	if workspace != "" {
		kinds = []string{"project"}
	}
	for _, kind := range kinds {
		b.WriteString("## ")
		b.WriteString(memoryHeading(kind))
		b.WriteString("\n\n")
		for _, item := range doc.Bullets {
			if item.Kind != kind {
				continue
			}
			b.WriteString("- ")
			b.WriteString(item.Text)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	if strings.TrimSpace(doc.Notes) != "" {
		b.WriteString("## 备注\n\n")
		b.WriteString(strings.TrimSpace(doc.Notes))
		b.WriteString("\n")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func rememberBullet(path, title, workspace, kind, text string, allowed []string) (string, error) {
	kind = canonMemoryKind(kind)
	if kind == "" || !memoryKindAllowed(kind, allowed) {
		return "", errors.New("kind 不适用于这个范围")
	}
	text, err := limitMemoryText(text)
	if err != nil {
		return "", err
	}
	memoryMu.Lock()
	defer memoryMu.Unlock()
	doc := loadMemoryFile(path)
	for _, item := range doc.Bullets {
		if item.Kind == kind && item.Text == text {
			return "已经记得：" + text, nil
		}
	}
	if len(doc.Bullets) >= memoryMaxItems {
		return "", errors.New("这个文件已经有 40 条记忆")
	}
	doc.Bullets = append(doc.Bullets, memoryBullet{Kind: kind, Text: text})
	if err := saveMemoryFile(path, title, workspace, doc); err != nil {
		return "", err
	}
	return "已写入 " + path + "：" + text, nil
}

func forgetBullet(path, title, workspace, kind, text string) (string, error) {
	kind = canonMemoryKind(kind)
	text = normalizeMemoryText(text)
	if kind == "" || text == "" {
		return "", errors.New("kind 和 text 都要填")
	}
	memoryMu.Lock()
	defer memoryMu.Unlock()
	doc := loadMemoryFile(path)
	next := make([]memoryBullet, 0, len(doc.Bullets))
	found := false
	for _, item := range doc.Bullets {
		if item.Kind == kind && item.Text == text {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return "没有这条记忆", nil
	}
	doc.Bullets = next
	if err := saveMemoryFile(path, title, workspace, doc); err != nil {
		return "", err
	}
	return "已从 " + path + " 删除：" + text, nil
}

func memoryKindAllowed(kind string, allowed []string) bool {
	for _, k := range allowed {
		if k == kind {
			return true
		}
	}
	return false
}

func readMemoryFile(path string) memoryFile {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	return loadMemoryFile(path)
}

func memoryMarkdown(path string) string {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	b, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// memoryPrompt is the cross-session section inserted into every agent prompt.
func memoryPrompt(dataDir, workspace string) string {
	var b strings.Builder
	b.WriteString("\n\n# Memory\n")
	b.WriteString("These markdown files persist across sessions. The user can open and edit them. A fact here is guidance and does not override the user's current message. Workspace entries win over user entries when they conflict.\n")
	userPath := userMemoryPath(dataDir)
	b.WriteString("User file: ")
	b.WriteString(userPath)
	b.WriteByte('\n')
	if body := memoryMarkdown(userPath); body != "" {
		b.WriteString(body)
		b.WriteByte('\n')
	} else {
		b.WriteString("(no user memories yet)\n")
	}
	if workspace != "" {
		wsPath := workspaceMemoryPath(dataDir, workspace)
		b.WriteString("Workspace file: ")
		b.WriteString(wsPath)
		b.WriteByte('\n')
		if body := memoryMarkdown(wsPath); body != "" {
			b.WriteString(body)
			b.WriteByte('\n')
		} else {
			b.WriteString("(no workspace memories yet)\n")
		}
	}
	return b.String()
}

func (a *app) memoryTarget(scope, workspace string) (path, title, wsLine string, allowed []string, err error) {
	switch strings.TrimSpace(scope) {
	case "user":
		return userMemoryPath(a.dataDir), "用户记忆", "", []string{"profile", "habit", "machine"}, nil
	case "workspace":
		if strings.TrimSpace(workspace) == "" {
			return "", "", "", nil, errors.New("当前没有工作区")
		}
		return workspaceMemoryPath(a.dataDir, workspace), "工作区记忆", workspace, []string{"project"}, nil
	default:
		return "", "", "", nil, errors.New("scope 只能是 user 或 workspace")
	}
}

func (a *app) memoryTool(name, args string) (string, bool) {
	var in struct {
		Scope string `json:"scope"`
		Kind  string `json:"kind"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal([]byte(args), &in); err != nil {
		return "error: 参数不是合法 JSON: " + err.Error(), true
	}
	ws := ""
	if a.ses != nil {
		ws = a.ses.Meta.Workspace
	}
	switch name {
	case "memory_list":
		scope := strings.TrimSpace(in.Scope)
		if scope == "" {
			scope = "all"
		}
		var b strings.Builder
		if scope == "user" || scope == "all" {
			b.WriteString(userMemoryPath(a.dataDir))
			b.WriteByte('\n')
			if body := memoryMarkdown(userMemoryPath(a.dataDir)); body != "" {
				b.WriteString(body)
			} else {
				b.WriteString("(空)")
			}
			b.WriteString("\n\n")
		}
		if scope == "workspace" || scope == "all" {
			if ws == "" {
				b.WriteString("(没有工作区)\n")
			} else {
				b.WriteString(workspaceMemoryPath(a.dataDir, ws))
				b.WriteByte('\n')
				if body := memoryMarkdown(workspaceMemoryPath(a.dataDir, ws)); body != "" {
					b.WriteString(body)
				} else {
					b.WriteString("(空)")
				}
			}
		}
		if scope != "user" && scope != "workspace" && scope != "all" {
			return "error: scope 只能是 user、workspace 或 all", true
		}
		return strings.TrimSpace(b.String()), false
	case "memory_remember":
		path, title, line, allowed, err := a.memoryTarget(in.Scope, ws)
		if err != nil {
			return "error: " + err.Error(), true
		}
		msg, err := rememberBullet(path, title, line, in.Kind, in.Text, allowed)
		if err != nil {
			return "error: " + err.Error(), true
		}
		return msg, false
	case "memory_forget":
		path, title, line, _, err := a.memoryTarget(in.Scope, ws)
		if err != nil {
			return "error: " + err.Error(), true
		}
		msg, err := forgetBullet(path, title, line, in.Kind, in.Text)
		if err != nil {
			return "error: " + err.Error(), true
		}
		return msg, false
	default:
		return "error: 未知记忆工具 " + name, true
	}
}
