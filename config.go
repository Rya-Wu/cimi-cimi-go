package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
)

// Config persists the app settings as JSON in the user data directory.
type Config struct {
	APIKey  string `json:"api_key"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	WorkDir string `json:"work_dir"`
	// Workspaces are the directories the user created or added. They stay
	// in the sidebar even when they have no sessions yet. WorkDir is the
	// one new sessions open in.
	Workspaces []string `json:"workspaces,omitempty"`
	// WorkspaceTitles are display names. The directory on disk is unchanged.
	WorkspaceTitles map[string]string `json:"workspace_titles,omitempty"`
	// WorkspaceCreated is when each workspace was added, as RFC3339.
	WorkspaceCreated map[string]string `json:"workspace_created,omitempty"`
	// HiddenWorkspaces were removed from the list. Their sessions stay under 未分组.
	HiddenWorkspaces []string `json:"hidden_workspaces,omitempty"`
	// GroupBy is workspace, workspace-tree, or flat. Empty means workspace.
	GroupBy string `json:"group_by,omitempty"`
	// OrderBy is updated or manual. Empty means updated.
	OrderBy string `json:"order_by,omitempty"`
	// ArchivedFilter is default, show, or only. Empty means default.
	ArchivedFilter string `json:"archived_filter,omitempty"`
	// SessionOrder is the manual session order for each workspace key.
	SessionOrder map[string][]string `json:"session_order,omitempty"`

	Temperature  float64         `json:"temperature"`
	MaxTokens    int             `json:"max_tokens"`
	Mode         string          `json:"mode"`
	EnabledTools map[string]bool `json:"enabled_tools,omitempty"`
	AutoApprove  bool            `json:"auto_approve"`
	Theme        string          `json:"theme"`
	// CodeView is the General “显示代码工作视图” switch.
	CodeView bool `json:"code_view,omitempty"`
	// Experimental holds the plugins-page experimental switches (e.g.
	// "persistent_terminals" — keep shells alive across tool calls for
	// every preset, the original's experimental plugin).
	Experimental map[string]bool `json:"experimental,omitempty"`
	// Shell settings card (the original's View Shell): default command
	// timeout in ms and per-stream output cap in bytes; 0 = built-in
	// default (60000 / 64000). Output beyond the cap spills to a temp file.
	ShellTimeoutMS int `json:"shell_timeout_ms,omitempty"`
	ShellOutputCap int `json:"shell_output_cap,omitempty"`
	// AccessMode is the permission preset (REQ-013): 只读 | 工作区写入 |
	// 完全信任; empty = 工作区写入. AutoApprove is the legacy switch,
	// migrated on load.
	AccessMode string `json:"access_mode,omitempty"`
	// UsageCollapsed hides the sidebar usage card body (REQ-015).
	UsageCollapsed bool `json:"usage_collapsed,omitempty"`
	// CompactAtPercent starts automatic history compaction once the latest
	// prompt reaches this share of the model context. 0 means 70.
	CompactAtPercent int `json:"compact_at_percent,omitempty"`
	// CatalogCustomized is set once the user edits the model catalog.
	// An empty Catalog then means the selector lists no models.
	CatalogCustomized bool           `json:"catalog_customized,omitempty"`
	Catalog           []CatalogModel `json:"catalog,omitempty"`
	// Keybindings overrides shortcut chords by command id. An empty value removes the chord.
	Keybindings map[string]string `json:"keybindings,omitempty"`
	// Pet holds desktop-companion preferences (settings → 桌宠).
	Pet PetConfig `json:"pet,omitempty"`
}

func defaultConfig() *Config {
	return &Config{
		BaseURL:     "https://api.deepseek.com",
		Model:       "deepseek-chat",
		Temperature: 0.7,
		MaxTokens:   8192,
		Mode:        "标准",
		Theme:       "雾白",
	}
}

// configPath resolves <app data>/config.json.
func configPath() string {
	return filepath.Join(appDataDir(), "config.json")
}

func userDataDir() (dir string) {
	defer func() { _ = recover() }() // App.Path before App.Run may panic on some backends
	d, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || d == "" {
		return ""
	}
	return d
}

func loadConfig() (*Config, string) {
	p := configPath()
	cfg := defaultConfig()
	if b, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(b, cfg)
	}
	if cfg.APIKey == "" {
		if k := os.Getenv("DEEPSEEK_API_KEY"); k != "" {
			cfg.APIKey = k
		}
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.deepseek.com"
	}
	if cfg.Model == "" {
		cfg.Model = "deepseek-chat"
	}
	if cfg.Mode == "" {
		cfg.Mode = "标准"
	}
	// 旧配置的 auto_approve 迁移为权限预设（REQ-013）
	if cfg.AccessMode == "" && cfg.AutoApprove {
		cfg.AccessMode = "完全权限"
	}
	cfg.Theme = "雾白"
	cfg.ensurePet()
	cfg.ensureWorkspaces()
	return cfg, p
}

func saveConfig(cfg *Config, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// enabledTool reports whether a built-in tool (a "plugin") is on. A nil
// map means everything is enabled.
func (c *Config) enabledTool(name string) bool {
	if c.EnabledTools == nil {
		return true
	}
	v, ok := c.EnabledTools[name]
	if !ok {
		return true
	}
	return v
}

// experimentalOn reports whether an experimental switch is enabled.
func (c *Config) experimentalOn(name string) bool {
	return c.Experimental != nil && c.Experimental[name]
}

// accessMode returns the normalized permission preset.
func (c *Config) accessMode() string {
	switch c.AccessMode {
	case "只读", "仅可查看":
		return "仅可查看"
	case "完全信任", "完全权限":
		return "完全权限"
	default:
		return "工作区内修改"
	}
}

// shellTimeout returns the default bash command timeout. 0 (the default)
// means unlimited; a positive value is the wall-clock limit in ms.
func (c *Config) shellTimeout() time.Duration {
	ms := c.ShellTimeoutMS
	if ms <= 0 {
		return 0
	}
	return time.Duration(ms) * time.Millisecond
}

// compactAtPercent is the context occupancy that starts automatic compaction.
func (c *Config) compactAtPercent() int {
	if c == nil || c.CompactAtPercent <= 0 {
		return 70
	}
	if c.CompactAtPercent > 100 {
		return 100
	}
	return c.CompactAtPercent
}

// shellOutputCap returns the bash output cap in bytes, clamped to
// 1KB..16MB (0 → 64000).
func (c *Config) shellOutputCap() int {
	capBytes := c.ShellOutputCap
	if capBytes <= 0 {
		capBytes = 64000
	}
	return min(max(capBytes, 1024), 16*1024*1024)
}
