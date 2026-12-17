package main

import (
	"path/filepath"
	"strings"
	"time"

	_ "embed"
)

//go:embed assets/pet-default.jpg
var petDefaultJPG []byte

// PetConfig persists desktop-pet preferences.
type PetConfig struct {
	Enabled bool   `json:"enabled,omitempty"`
	Motion  string `json:"motion,omitempty"`
	// ImagePath is an absolute path to a custom skin; empty uses the embedded default.
	ImagePath string `json:"image_path,omitempty"`
	// ShowWhenFocused lets the pet appear while the main window is focused.
	// Default false: only remind when the client is minimized, hidden, or unfocused.
	ShowWhenFocused bool `json:"show_when_focused,omitempty"`
	// Scale is the floating window size multiplier; 0 means 1.
	Scale float64 `json:"scale,omitempty"`
	// PosSet marks that PosX/PosY were chosen by the user (drag).
	PosSet bool `json:"pos_set,omitempty"`
	PosX   int  `json:"pos_x,omitempty"`
	PosY   int  `json:"pos_y,omitempty"`
	// Scenes maps scene id → enabled. Missing keys use the default (on).
	Scenes map[string]bool `json:"scenes,omitempty"`
	// Prompts maps scene id → bubble text. Empty values fall back to defaults.
	Prompts map[string]string `json:"prompts,omitempty"`
}

// petScene describes one reminder trigger.
type petScene struct {
	ID, Label, DefaultPrompt string
}

// petScenes is the ordered settings list.
var petScenes = []petScene{
	{ID: "wait_input", Label: "等待用户输入", DefaultPrompt: "有一处选择，正安静等你点头"},
	{ID: "task_done", Label: "任务完成", DefaultPrompt: "这一程走完了，结果已在灯下"},
	{ID: "need_approval", Label: "需要审批", DefaultPrompt: "一步权限，落在你的手边"},
	{ID: "error", Label: "出错失败", DefaultPrompt: "路上绊了一下，需要你看一眼"},
	{ID: "schedule_due", Label: "定时任务到期", DefaultPrompt: "约好的时辰到了，记得来看看"},
	{ID: "idle", Label: "长时间无操作", DefaultPrompt: "这边静了很久，不知你是否还在"},
	{ID: "new_message", Label: "收到新消息", DefaultPrompt: "有新的声响轻轻落在桌上"},
}

// petMotions are the entrance-style labels shown in settings.
var petMotions = []string{"如约而至", "微光浮现", "从容落座", "悄然靠近"}

const (
	petIdleAfter   = 12 * time.Minute
	petWindowW     = 240
	petWindowH     = 300
	petImageSize   = 148
	petAnimDur     = 780 * time.Millisecond
	petScaleMin    = 0.55
	petScaleMax    = 2.2
	petScaleStep   = 0.08
	petOutsideGap  = 12
)

func defaultPetConfig() PetConfig {
	scenes := map[string]bool{}
	prompts := map[string]string{}
	for _, s := range petScenes {
		scenes[s.ID] = true
		prompts[s.ID] = s.DefaultPrompt
	}
	return PetConfig{
		Enabled: false,
		Motion:  petMotions[1], // 微光浮现
		Scenes:  scenes,
		Prompts: prompts,
	}
}

func (c *Config) ensurePet() {
	if c.Pet.Scenes == nil {
		c.Pet.Scenes = map[string]bool{}
	}
	if c.Pet.Prompts == nil {
		c.Pet.Prompts = map[string]string{}
	}
	if c.Pet.Motion == "" || !petMotionOK(c.Pet.Motion) {
		c.Pet.Motion = petMotions[1]
	}
	for _, s := range petScenes {
		if _, ok := c.Pet.Scenes[s.ID]; !ok {
			c.Pet.Scenes[s.ID] = true
		}
		if strings.TrimSpace(c.Pet.Prompts[s.ID]) == "" {
			c.Pet.Prompts[s.ID] = s.DefaultPrompt
		}
	}
}

func petMotionOK(name string) bool {
	for _, m := range petMotions {
		if m == name {
			return true
		}
	}
	return false
}

func (c *Config) petSceneOn(id string) bool {
	c.ensurePet()
	return c.Pet.Enabled && c.Pet.Scenes[id]
}

func (c *Config) petPrompt(id string) string {
	c.ensurePet()
	if p := strings.TrimSpace(c.Pet.Prompts[id]); p != "" {
		return p
	}
	for _, s := range petScenes {
		if s.ID == id {
			return s.DefaultPrompt
		}
	}
	return ""
}

func (c *Config) petMotionIndex() int {
	c.ensurePet()
	for i, m := range petMotions {
		if m == c.Pet.Motion {
			return i
		}
	}
	return 1
}

// petOnlyWhenAway reports whether the floating pet should stay hidden while
// the main client is focused and visible.
func (c *Config) petOnlyWhenAway() bool {
	c.ensurePet()
	return !c.Pet.ShowWhenFocused
}

func (c *Config) petScale() float64 {
	c.ensurePet()
	s := c.Pet.Scale
	if s <= 0 {
		s = 1
	}
	if s < petScaleMin {
		return petScaleMin
	}
	if s > petScaleMax {
		return petScaleMax
	}
	return s
}

func (c *Config) setPetScale(s float64) {
	c.ensurePet()
	if s < petScaleMin {
		s = petScaleMin
	}
	if s > petScaleMax {
		s = petScaleMax
	}
	c.Pet.Scale = s
}

func petCustomImageDir(dataDir string) string {
	return filepath.Join(dataDir, "pet")
}

func petScaledSize(scale float64) (w, h, img int) {
	if scale <= 0 {
		scale = 1
	}
	w = int(float64(petWindowW)*scale + 0.5)
	h = int(float64(petWindowH)*scale + 0.5)
	img = int(float64(petImageSize)*scale + 0.5)
	if w < 120 {
		w = 120
	}
	if h < 140 {
		h = 140
	}
	if img < 72 {
		img = 72
	}
	return w, h, img
}
