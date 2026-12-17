package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-harness/internal/llm"
	"mygo-harness/internal/tools"
)

func newTestApp(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	dataDirOverride = dir
	defaultWorkspaceOverride = filepath.Join(t.TempDir(), "default-workspace")
	t.Cleanup(func() { dataDirOverride = ""; defaultWorkspaceOverride = "" })
	a := newApp()
	a.dreamOn = false
	a.cfg.WorkDir = t.TempDir() // sessions group under a stable fake workspace
	a.fWorkDir = a.cfg.WorkDir
	a.cfg.Workspaces = []string{normalizeWS(a.cfg.WorkDir)}
	return a
}

// mockDeepSeek returns an SSE server that answers every chat completion
// with a two-chunk reply carrying the given content.
func mockDeepSeek(t *testing.T, content string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		chunks := []string{content[:len(content)/2], content[len(content)/2:]}
		for _, c := range chunks {
			b, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{{"delta": map[string]any{"content": c}}},
			})
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func waitFor(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(msg)
}

// The full first-run flow: welcome → type → send creates a default-workspace
// session and returns a reply (no separate 新会话 click).
func TestNewSessionAndSend(t *testing.T) {
	a := newTestApp(t)
	srv := mockDeepSeek(t, "你好，我是测试回复。")
	a.cfg.BaseURL = srv.URL
	a.cfg.APIKey = "sk-test"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	if !tt.HasText("Cimi Harness") || !tt.HasText("Everyone, AI Native") {
		t.Fatalf("welcome missing: %v", tt.Texts())
	}
	if a.ses != nil {
		t.Fatal("welcome must start without a session")
	}

	tt.Type("你好")
	if a.input != "你好" {
		t.Fatalf("composer input = %q, typing did not land", a.input)
	}

	if err := tt.Click("发送消息"); err != nil {
		t.Fatalf("click 发送: %v", err)
	}
	waitFor(t, func() bool { return a.ses != nil && !a.busy }, "send never finished")
	if a.ses == nil {
		t.Fatalf("send must create a session; err=%q", a.errText)
	}
	if a.page != "chat" {
		t.Errorf("page = %q, want chat", a.page)
	}

	var reply string
	for _, m := range a.msgs {
		if m.role == "assistant" {
			reply = m.text
		}
	}
	if !strings.Contains(reply, "测试回复") {
		t.Errorf("assistant reply = %q", reply)
	}
	evs := a.ses.Events()
	if len(evs) < 3 { // session + user + assistant(+tool…)
		t.Errorf("trajectory events = %d, want >= 3", len(evs))
	}
}

// Settings: type an API key and save; the file must contain it.
func TestSettingsSaveKey(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	if err := tt.Click("设置"); err != nil {
		t.Fatalf("open settings: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if a.page != "settings" {
		t.Fatalf("page = %q, want settings", a.page)
	}
	if err := tt.Click("模型"); err != nil {
		t.Fatalf("open model section: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("API Key 输入框"); err != nil {
		t.Fatalf("focus key input: %v (texts=%v)", err, tt.Texts())
	}
	tt.Type("sk-test-abc")
	if a.fKey != "sk-test-abc" {
		t.Fatalf("fKey = %q after typing", a.fKey)
	}
	tt.Frame()
	if a.cfg.APIKey != "sk-test-abc" {
		t.Errorf("cfg.APIKey = %q", a.cfg.APIKey)
	}
	b, err := os.ReadFile(a.cfgPath)
	if err != nil || !strings.Contains(string(b), "sk-test-abc") {
		t.Errorf("config file not saved: err=%v body=%s", err, b)
	}
}

// The sidebar groups sessions under their workspace and reloads them.
func TestSidebarReloadSession(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	id := a.ses.Meta.ID
	a.codeView = true
	tt.Frame()

	// 走到设置页再回来，会话仍应加载且侧栏有分组
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.page != "chat" || a.ses == nil || a.ses.Meta.ID != id {
		t.Fatalf("back to chat: page=%q ses=%v", a.page, a.ses)
	}
	if !tt.HasText("新会话") {
		t.Errorf("session title not visible: %v", tt.Texts())
	}
	// meta 落盘
	b, err := os.ReadFile(filepath.Join(a.store.Root, "s", id, "meta.json"))
	if err != nil || !strings.Contains(string(b), id) {
		t.Errorf("meta.json missing: %v", err)
	}
}

// REQ-001 AC-5: 极简 mounts the persistent shell, 标准 keeps one-shot bash.
func TestPersistentShellPresetWiring(t *testing.T) {
	a := newTestApp(t)

	ses, err := a.store.New(a.cfg.WorkDir, "极简", "minimal-session")
	if err != nil {
		t.Fatal(err)
	}
	ag := a.newAgentFor(ses)
	if ag.Shell == nil {
		t.Fatal("极简 preset did not mount a persistent shell")
	}
	ag.Shell.Close()

	ses2, err := a.store.New(a.cfg.WorkDir, "标准", "standard-session")
	if err != nil {
		t.Fatal(err)
	}
	if ag2 := a.newAgentFor(ses2); ag2.Shell != nil {
		t.Fatal("标准 preset should keep the one-shot bash")
	}
}

// REQ-003 AC-4: the settings 技能 section lists discovered skills with
// source badges; the empty state guides where to drop SKILL.md packs.
func TestSettingsSkillsSection(t *testing.T) {
	a := newTestApp(t)
	cmhHomeOverride = filepath.Join(a.dataDir, ".cmh")
	agentsHomeOverride = filepath.Join(a.dataDir, ".agents")
	t.Cleanup(func() { cmhHomeOverride = ""; agentsHomeOverride = "" })
	a.cmhHome = cmhHomeOverride
	writeSkill(t, filepath.Join(a.cmhHome, "skills"), "deploy", "description: 发布流程", "步骤一")
	a.setSection = "技能"
	tt := ui.NewTester(a.settingsWindowView, 960, 700)
	tt.Frame()
	for _, want := range []string{"已发现的技能", "deploy", "发布流程", "用户"} {
		if !tt.HasText(want) {
			t.Errorf("技能 section missing %q (texts=%v)", want, tt.Texts())
		}
	}

	cmhHomeOverride = ""
	agentsHomeOverride = ""
	a2 := newTestApp(t)
	a2.cmhHome = ""
	a2.setSection = "技能"
	tt2 := ui.NewTester(a2.settingsWindowView, 960, 700)
	tt2.Frame()
	if !tt2.HasText("未发现技能") {
		t.Errorf("empty state missing (texts=%v)", tt2.Texts())
	}
}

func TestPluginsPageHidesMCPAndFooter(t *testing.T) {
	a := newTestApp(t)
	a.selectedID = "page:plugins"
	a.mcpNameInput = "sqlite"
	a.mcpCmdInput = "uvx mcp-server-sqlite --db test.db"
	a.addMCPServer()
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if tt.HasText("MCP 服务器 ·") || tt.HasText("与初代一样") || tt.HasText("还没有 MCP 服务器") {
		t.Fatalf("plugins page still shows MCP or the old footer: %v", tt.Texts())
	}
}

// REQ-006 AC-1/4: the market section is gated by the experimental switch;
// adding a local index and refreshing lists entries; installing one puts
// the package into the installed section.
func TestPluginsPageMarket(t *testing.T) {
	a := newTestApp(t)
	a.selectedID = "page:plugins"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	a.pluginQuery = "zzz" // 收缩内置清单
	tt.Frame()
	if tt.HasText("插件市场 ·") {
		t.Error("market section should be hidden before the switch")
	}
	a.setExperimental("custom_plugin_markets", true)
	tt.Frame()
	if !tt.HasText("自定义插件市场") || !tt.HasText("发现") {
		t.Errorf("discover tab missing after switch (texts=%v)", tt.Texts())
	}
	if err := tt.Click("发现"); err != nil {
		t.Fatalf("open discover: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("插件市场 · 0 索引") {
		t.Errorf("market section missing after switch (texts=%v)", tt.Texts())
	}

	// 本地 git 仓库作为 origin，本地索引文件
	repo := t.TempDir()
	makeGitPluginRepo(t, repo, "mkt-pack")
	idx := filepath.Join(t.TempDir(), "market.json")
	idxBody, err := json.Marshal(map[string]any{
		"name": "t",
		"plugins": []map[string]any{{
			"id": "mkt-pack", "name": "市场包", "version": "1.0.0",
			"description": "来自市场", "source": "git", "origin": repo,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(idx, idxBody, 0o644); err != nil {
		t.Fatal(err)
	}
	a.marketInput = idx
	a.addMarketIndex()
	if a.errText != "" {
		t.Fatalf("add index failed: %s", a.errText)
	}
	waitFor(t, func() bool { return len(a.marketEntries) == 1 }, "market fetch never finished")
	tt.Frame()
	if !tt.HasText("市场包") || !tt.HasText("v1.0.0") || !tt.HasText("刷新市场") {
		t.Errorf("market entries missing (texts=%v)", tt.Texts())
	}

	// 安装 → 已安装段出现，条目卡变为「已安装」
	if err := tt.Click("安装"); err != nil {
		t.Fatalf("click 安装: %v (texts=%v)", err, tt.Texts())
	}
	waitFor(t, func() bool { return len(a.pkgCache) == 1 }, "install never finished")
	tt.Frame()
	if !tt.HasText("已安装") {
		t.Errorf("installed marker missing (texts=%v)", tt.Texts())
	}
}

// REQ-007 AC-4: the Shell card detail exposes timeout/output-cap fields;
// valid changes persist to config.json and apply to the tools package,
// invalid input shows a hint.
func TestShellCardSettings(t *testing.T) {
	a := newTestApp(t)
	a.selectedID = "page:plugins"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	a.pluginQuery = "Shell" // 只剩 Shell 终端一张卡
	tt.Frame()
	if err := tt.Click("Shell 终端"); err != nil {
		t.Fatalf("expand shell card: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("命令超时 (ms)") || !tt.HasText("输出上限 (bytes)") {
		t.Errorf("shell settings missing (texts=%v)", tt.Texts())
	}

	a.fShellTimeout = "30000"
	a.fShellCap = "1024"
	tt.Frame()
	if a.cfg.ShellTimeoutMS != 30000 || a.cfg.ShellOutputCap != 1024 {
		t.Fatalf("config not saved: %+v", a.cfg)
	}
	b, err := os.ReadFile(a.cfgPath)
	if err != nil || !strings.Contains(string(b), `"shell_timeout_ms": 30000`) {
		t.Errorf("config file not persisted: err=%v body=%s", err, b)
	}
	if tools.DefaultTimeout != 30*time.Second || tools.OutputCapBytes != 1024 {
		t.Errorf("tools vars not synced: %v %v", tools.DefaultTimeout, tools.OutputCapBytes)
	}

	a.fShellTimeout = "abc"
	tt.Frame()
	if !tt.HasText("需为整数") {
		t.Errorf("invalid hint missing (texts=%v)", tt.Texts())
	}
}

// REQ-010 AC-2/3: session model override — persistence, agent rebuild,
// global fallback and the /model command.
func TestSessionModelSwitch(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses // store.New 不挂到 app，模拟已加载会话
	if a.effectiveModel() != a.cfg.Model {
		t.Fatal("no override should follow the global default")
	}

	a.switchSessionModel("deepseek-reasoner")
	if a.errText != "" {
		t.Fatalf("switch: %s", a.errText)
	}
	if a.effectiveModel() != "deepseek-reasoner" || a.ag != nil {
		t.Fatalf("override not applied: model=%q ag=%v", a.effectiveModel(), a.ag)
	}
	if a.cfg.Model != "deepseek-reasoner" {
		t.Fatalf("default model not remembered: %q", a.cfg.Model)
	}
	b, err := os.ReadFile(filepath.Join(a.store.Root, "s", ses.Meta.ID, "meta.json"))
	if err != nil || !strings.Contains(string(b), "deepseek-reasoner") {
		t.Errorf("meta.json not persisted: err=%v body=%s", err, b)
	}
	if ag := a.newAgentFor(ses); ag.Model != "deepseek-reasoner" {
		t.Errorf("agent model = %q", ag.Model)
	}

	// /model 命令
	a.command("/model deepseek-chat")
	if a.effectiveModel() != "deepseek-chat" {
		t.Fatalf("/model switch failed: %q", a.effectiveModel())
	}
	if a.cfg.Model != "deepseek-chat" {
		t.Fatalf("default after /model: %q", a.cfg.Model)
	}
	a.errText = ""
	a.command("/model")
	if !strings.Contains(a.errText, "用法") || !strings.Contains(a.errText, "deepseek-chat") {
		t.Fatalf("usage: %q", a.errText)
	}

	// 无会话时只更新新任务默认，不报错
	a2 := newTestApp(t)
	a2.switchSessionModel("welcome-model")
	if a2.errText != "" {
		t.Fatalf("no-session err: %q", a2.errText)
	}
	if a2.cfg.Model != "welcome-model" || a2.ses != nil {
		t.Fatalf("default=%q ses=%v", a2.cfg.Model, a2.ses != nil)
	}
}

func TestNewSessionUsesRememberedModel(t *testing.T) {
	a := newTestApp(t)
	a.cfg.Model = "my-custom-model"
	a.fModel = a.cfg.Model
	a.newSession()
	if a.ses == nil {
		t.Fatal("expected session")
	}
	if a.ses.Meta.Model != "my-custom-model" {
		t.Fatalf("new session model = %q", a.ses.Meta.Model)
	}
	if a.effectiveModel() != "my-custom-model" {
		t.Fatalf("effective = %q", a.effectiveModel())
	}
}

// REQ-010 AC-4: the composer model control opens the picker and switching
// updates the session.
func TestComposerModelMenu(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()

	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.modelOptions = []string{"deepseek-chat", "deepseek-reasoner"}
	a.modelFetched = true // 预置清单，避免网络
	tt.Frame()

	if !tt.HasText("deepseek-chat") {
		t.Errorf("model control text missing (texts=%v)", tt.Texts())
	}
	if err := tt.Click("deepseek-chat"); err != nil {
		t.Fatalf("open menu: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("模型") || !tt.HasText("推理等级") || !tt.HasText("当前模型未提供推理等级。") {
		t.Errorf("picker not open (texts=%v)", tt.Texts())
	}
	if err := tt.Click("deepseek-reasoner"); err != nil {
		t.Fatalf("pick model: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if a.ses.Meta.Model != "deepseek-reasoner" {
		t.Fatalf("session model = %q", a.ses.Meta.Model)
	}
	if a.cfg.Model != "deepseek-reasoner" {
		t.Fatalf("remembered default = %q", a.cfg.Model)
	}
	if err := tt.Click("选择模型，当前 deepseek-reasoner，推理等级 Default"); err != nil {
		t.Fatalf("reopen: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("High") {
		t.Fatalf("effort choices missing: %v", tt.Texts())
	}
	a.effortChoice("high")
	tt.Frame()
	if a.ses.Meta.ReasoningEffort != "high" {
		t.Fatalf("effort %q", a.ses.Meta.ReasoningEffort)
	}
	if !tt.HasText("High") {
		t.Fatalf("effort label missing: %v", tt.Texts())
	}
}

// REQ-011 AC-1/3: text attachments — stage via relative path, chip in the
// composer, inlined fenced content on send, trajectory note, cleared after.
func TestAttachmentTextFlow(t *testing.T) {
	a := newTestApp(t)
	srv := mockDeepSeek(t, "收到附件")
	a.cfg.BaseURL = srv.URL
	a.cfg.APIKey = "sk-test"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "a.txt"), []byte("hello-attachment"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("a.txt")
	if a.errText != "" || len(a.pendingFiles) != 1 {
		t.Fatalf("add failed: %q files=%v", a.errText, a.pendingFiles)
	}
	tt.Frame()
	if !tt.HasText("移除文件 a.txt") || !tt.HasText("待发送文件") {
		t.Errorf("chip missing (texts=%v)", tt.Texts())
	}
	// 不存在路径
	a.addAttachmentPath("nope.txt")
	if !strings.Contains(a.errText, "不存在") {
		t.Fatalf("missing file: %q", a.errText)
	}

	a.input = "看这个文件"
	a.send()
	waitFor(t, func() bool { return !a.busy }, "send never finished")

	hist := a.ses.LoadHistory()
	if len(hist) == 0 || !strings.Contains(hist[0].Content, "[附件：a.txt]") || !strings.Contains(hist[0].Content, "hello-attachment") {
		t.Fatalf("attachment not inlined: %+v", hist)
	}
	found := false
	for _, ev := range a.ses.Events() {
		if ev.Kind == "user" {
			if names, _ := ev.Data["attachments"].([]any); len(names) == 1 && names[0] == "a.txt" {
				found = true
			}
		}
	}
	if !found {
		t.Error("trajectory event missing attachments")
	}
	if len(a.pendingFiles) != 0 {
		t.Errorf("pendingFiles not cleared: %v", a.pendingFiles)
	}
}

// REQ-011 AC-2: image attachments become multimodal parts (data URL) in
// history and the message bubble shows the file name.
func TestAttachmentImageFlow(t *testing.T) {
	a := newTestApp(t)
	srv := mockDeepSeek(t, "看到图了")
	a.cfg.BaseURL = srv.URL
	a.cfg.APIKey = "sk-test"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cfg.WorkDir, "img.png"), encoded.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("img.png")
	if a.errText != "" || len(a.pendingFiles) != 1 || !a.pendingFiles[0].IsImage {
		t.Fatalf("add image failed: %q %v", a.errText, a.pendingFiles)
	}
	tt.Frame()
	if !tt.HasText("待发送图片") || !tt.HasText("移除图片 img.png") {
		t.Fatalf("image chip: %v", tt.Texts())
	}
	a.input = "看这张图"
	a.send()
	waitFor(t, func() bool { return !a.busy }, "send never finished")

	hist := a.ses.LoadHistory()
	if len(hist) == 0 || len(hist[0].Parts) != 2 {
		t.Fatalf("parts missing: %+v", hist)
	}
	if hist[0].Parts[0].Text != "看这张图" || !strings.HasPrefix(hist[0].Parts[1].ImageURL, "data:image/png;base64,") {
		t.Fatalf("parts content: %+v", hist[0].Parts)
	}
	tt.Frame()
	if !tt.HasText("查看原图") || !tt.HasText("img.png，点击查看原图") {
		t.Errorf("image bubble missing (texts=%v)", tt.Texts())
	}
	if err := tt.Click("查看原图"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("原图预览") || !tt.HasText("原图") {
		t.Fatalf("preview: %v", tt.Texts())
	}
	if err := tt.Click("关闭原图预览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("原图预览") {
		t.Fatal("preview stayed open")
	}
	// 超过 20MB 拒绝
	big := filepath.Join(a.cfg.WorkDir, "big.png")
	if err := os.WriteFile(big, make([]byte, 21<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	a.addAttachmentPath("big.png")
	if a.errText != "单张图片不能超过 20MB" {
		t.Fatalf("oversize image: %q", a.errText)
	}
}

// REQ-011 AC-1: the ＋ popover stages attachments; the chip removes them.
func TestComposerAttachUI(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	file := filepath.Join(a.cfg.WorkDir, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.chooseFiles = func() ([]string, error) { return []string{file}, nil }

	if err := tt.Click("添加文件或调用指令"); err != nil {
		t.Fatalf("open command menu: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	for _, want := range []string{"添加", "文件", "目标", "计划", "反馈", "指令", "压缩", "权限", "模型", "导出"} {
		if !tt.HasText(want) {
			t.Errorf("command menu missing %q (texts=%v)", want, tt.Texts())
		}
	}
	if tt.HasText("/help 命令") {
		t.Errorf("help line should be gone: %v", tt.Texts())
	}
	if err := tt.Click("文件"); err != nil {
		t.Fatalf("click 文件: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("a.txt") || !tt.HasText("待发送文件") || !tt.HasText("移除文件 a.txt") || !tt.HasText("图片限制：最多 20 张，每张 20MB") {
		t.Errorf("chip missing after add (texts=%v)", tt.Texts())
	}
	if err := tt.Click("移除文件 a.txt"); err != nil {
		t.Fatalf("click chip remove: %v", err)
	}
	tt.Frame()
	if len(a.pendingFiles) != 0 {
		t.Errorf("attachment not removed: %v", a.pendingFiles)
	}
}

// mockChatAndTitle is a dual-mode mock: streaming requests get the SSE
// reply, non-streaming ones (session titles) get the title completion.
func mockChatAndTitle(t *testing.T, reply, title string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Stream bool `json:"stream"`
		}
		_ = json.Unmarshal(body, &req)
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		if !req.Stream {
			w.Header().Set("Content-Type", "application/json")
			b, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{"content": title}}},
			})
			_, _ = w.Write(b)
			return
		}
		for _, c := range []string{reply[:len(reply)/2], reply[len(reply)/2:]} {
			b, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{{"delta": map[string]any{"content": c}}},
			})
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// REQ-014: the first user message triggers an LLM title that replaces the
// fallback and persists; later messages do not retitle.
func TestAutoSessionTitle(t *testing.T) {
	a := newTestApp(t)
	srv := mockChatAndTitle(t, "好的，我来实现。", "登录功能实现")
	a.cfg.BaseURL = srv.URL
	a.cfg.APIKey = "sk-test"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	a.input = "帮我实现一个登录功能，用 JWT"
	a.send()
	waitFor(t, func() bool { return !a.busy }, "send never finished")
	waitFor(t, func() bool { return a.ses != nil && a.ses.Meta.Title == "登录功能实现" }, "title never applied")

	b, err := os.ReadFile(filepath.Join(a.store.Root, "s", a.ses.Meta.ID, "meta.json"))
	if err != nil || !strings.Contains(string(b), "登录功能实现") {
		t.Errorf("title not persisted: err=%v body=%s", err, b)
	}

	// 第二条消息不重命名
	a.input = "继续"
	a.send()
	waitFor(t, func() bool { return !a.busy }, "second send never finished")
	if a.ses.Meta.Title != "登录功能实现" {
		t.Fatalf("title changed by later message: %q", a.ses.Meta.Title)
	}
}

// REQ-015 AC-3: the sidebar usage card shows Today/tokens/calls/cost,
// opens the usage stats settings, and collapses persistently.
func TestUsageCardUI(t *testing.T) {
	a := newTestApp(t)
	main := ui.NewTester(a.view, 1200, 780)
	main.Frame()
	a.recordUsage(llm.Usage{PromptTokens: 1000, CompletionTokens: 500, TotalTokens: 1500})
	a.recordUsage(llm.Usage{PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150})
	main.Frame()
	if main.HasText("Today") {
		t.Fatal("usage card should stay out of the sidebar")
	}

	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.usageCard(c)
	}, 420, 220)
	tt.Frame()
	if !tt.HasText("Today") || !tt.HasText("1.6K tokens · 2 calls") {
		t.Errorf("usage card missing (texts=%v)", tt.Texts())
	}
	if !tt.HasText("DeepSeek ¥0.01（估算）") {
		t.Errorf("cost line missing (texts=%v)", tt.Texts())
	}
	if err := tt.Click("1.6K tokens · 2 calls"); err != nil {
		t.Fatalf("click stats: %v (texts=%v)", err, tt.Texts())
	}
	if a.page != "settings" && a.settingsWin == nil {
		t.Errorf("stats click did not open settings: page=%q", a.page)
	}
	if a.setSection != "账号" {
		t.Errorf("section = %q, want 账号", a.setSection)
	}
	if err := tt.Click("Today"); err != nil {
		t.Fatalf("collapse: %v", err)
	}
	tt.Frame()
	if !a.cfg.UsageCollapsed || tt.HasText("2 calls") {
		t.Errorf("collapse failed: cfg=%v", a.cfg.UsageCollapsed)
	}
	b, err := os.ReadFile(a.cfgPath)
	if err != nil || !strings.Contains(string(b), `"usage_collapsed": true`) {
		t.Errorf("collapse not persisted: err=%v body=%s", err, b)
	}
	if err := tt.Click("Today"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("2 calls") {
		t.Errorf("expand failed (texts=%v)", tt.Texts())
	}
}

// REQ-001 AC-6: dropping the agent releases the shell process; Close is idempotent.
func TestDropAgentClosesShell(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "极简", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ag = a.newAgentFor(ses)
	sh := a.ag.Shell
	if out, failed := sh.Run(context.Background(), `{"command":"echo hi"}`); failed {
		t.Fatalf("shell did not start: %s", out)
	}
	if !sh.Running() {
		t.Fatal("shell not running after first call")
	}
	a.dropAgent()
	if sh.Running() {
		t.Fatal("shell still running after dropAgent")
	}
	sh.Close() // must not panic
}

// REQ-004 AC-1: the plugins page shows the three sections; search filters
// the built-in list; cards expand to their detail with the switch.
func TestPluginsPageSections(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	a.selectedID = "page:plugins"
	tt.Frame()
	if !tt.HasText("插件") || !tt.HasText("安装、启用和配置插件") || !tt.HasText("内置插件配置 · 17") || !tt.HasText("Shell 终端") {
		t.Errorf("builtin section missing (texts=%v)", tt.Texts())
	}

	// 搜索过滤到 1 项 → 其余分区块上移进入视口
	a.pluginQuery = "读文件"
	tt.Frame()
	if !tt.HasText("内置插件配置 · 1") || !tt.HasText("实验性插件") || !tt.HasText("持久终端") || !tt.HasText("已安装插件 · 0") {
		t.Errorf("filtered sections missing (texts=%v)", tt.Texts())
	}

	// 展开详情
	if err := tt.Click("读文件"); err != nil {
		t.Fatalf("expand card: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("挂载工具：read_file") || !tt.HasText("v0.1.0") {
		t.Errorf("expanded detail missing (texts=%v)", tt.Texts())
	}
}

// REQ-004 AC-3/FR-3: an installed package renders as a card with child
// tools and uninstall; installPackage copies the source dir.
func TestPluginsPageInstalledPackage(t *testing.T) {
	a := newTestApp(t)
	a.selectedID = "page:plugins"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()

	src := t.TempDir()
	writePluginSource(t, src, "demo-pack")
	a.installInput = src
	a.installPackage()
	if a.errText != "" {
		t.Fatalf("install failed: %s", a.errText)
	}
	a.pluginQuery = "zzz" // 内置清单过滤为空，让已安装段进入视口
	tt.Frame()
	if !tt.HasText("已安装插件 · 1") || !tt.HasText("示例包") || !tt.HasText("v1.0.0") {
		t.Errorf("package card missing (texts=%v)", tt.Texts())
	}
	if err := tt.Click("示例包"); err != nil {
		t.Fatalf("expand package: %v (texts=%v)", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("demo_hello") || !tt.HasText("卸载") {
		t.Errorf("package detail missing (texts=%v)", tt.Texts())
	}
	// 两步卸载
	if err := tt.Click("卸载"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("再次点击确认卸载") {
		t.Errorf("uninstall confirm missing (texts=%v)", tt.Texts())
	}
	if err := tt.Click("再次点击确认卸载"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.pkgCache) != 0 {
		t.Errorf("package still installed after uninstall: %+v", a.pkgCache)
	}
}

// REQ-004 AC-2: the persistent terminals experimental switch mounts the
// persistent shell for every bash preset; 极简 always has it.
func TestPersistentTerminalsFlag(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	if ag := a.newAgentFor(ses); ag.Shell != nil {
		t.Error("标准 preset should not mount a shell by default")
	}
	a.setExperimental("persistent_terminals", true)
	if ag := a.newAgentFor(ses); ag.Shell == nil {
		t.Error("flag on but 标准 preset has no persistent shell")
	} else {
		ag.Shell.Close()
	}
	a.setExperimental("persistent_terminals", false)

	ses2, err := a.store.New(a.cfg.WorkDir, "极简", "s2")
	if err != nil {
		t.Fatal(err)
	}
	if ag := a.newAgentFor(ses2); ag.Shell == nil {
		t.Error("极简 preset must always mount the persistent shell")
	} else {
		ag.Shell.Close()
	}
}

// REQ-004 AC-5: installed package tools mount into the agent's toolset and
// respect package/child toggles.
func TestPackageToolAgentWiring(t *testing.T) {
	a := newTestApp(t)
	src := t.TempDir()
	writePluginSource(t, src, "demo-pack")
	if _, err := installFromPath(a.dataDir, src); err != nil {
		t.Fatal(err)
	}
	a.refreshPackages()

	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	ag := a.newAgentFor(ses)
	if len(ag.PackageSpecs) != 1 || ag.PackageSpecs[0].Function.Name != "demo_hello" {
		t.Fatalf("package spec missing: %+v", ag.PackageSpecs)
	}
	if ag.PackageTools["demo_hello"] == nil || ag.MutatingTools["demo_hello"] {
		t.Fatalf("runner/mutating wiring wrong (demo_hello 是只读工具): %+v", ag.MutatingTools)
	}
	if !strings.Contains(ag.PackageSpecs[0].Function.Description, "示例包") {
		t.Errorf("spec description should name the package: %q", ag.PackageSpecs[0].Function.Description)
	}
	// 子插件停用 → spec 消失
	a.setEnabled("demo-pack/demo_hello", false)
	if ag2 := a.newAgentFor(ses); len(ag2.PackageSpecs) != 0 {
		t.Fatalf("child toggle not respected: %+v", ag2.PackageSpecs)
	}
	// 恢复子插件、停用整包 → spec 消失
	a.setEnabled("demo-pack/demo_hello", true)
	a.setEnabled("demo-pack", false)
	if ag3 := a.newAgentFor(ses); len(ag3.PackageSpecs) != 0 {
		t.Fatalf("package toggle not respected: %+v", ag3.PackageSpecs)
	}
}

// REQ-001 AC-6: dropping the agent releases the shell process; Close is idempotent.

// REQ-004 AC-1: the settings 内置插件 section renders the same card list
// with its own search. Headless has no child window, so drive the
// production settingsWindowView directly.
func TestSettingsPluginsSectionGrouped(t *testing.T) {
	a := newTestApp(t)
	a.setSection = "内置插件"
	tt := ui.NewTester(a.settingsWindowView, 960, 700)
	tt.Frame()

	for _, want := range []string{"17 个内置插件", "Shell 终端", "读文件", "已启用"} {
		if !tt.HasText(want) {
			t.Errorf("settings 内置插件 missing %q (texts=%v)", want, tt.Texts())
		}
	}
	a.setPluginQuery = "读文件"
	tt.Frame()
	if !tt.HasText("1 个内置插件") || tt.HasText("Shell 终端") {
		t.Errorf("settings search filter broken (texts=%v)", tt.Texts())
	}
}

func TestCreateWorkspace(t *testing.T) {
	a := newTestApp(t)
	dir := filepath.Join(t.TempDir(), "demo-ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.chooseDirectory = func() (string, error) { return dir, nil }
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("添加工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !samePath(a.cfg.WorkDir, dir) {
		t.Fatalf("workdir = %s, want %s", a.cfg.WorkDir, dir)
	}
	if !tt.HasText("demo-ws") || !tt.HasText("暂无会话") {
		t.Fatalf("sidebar missing the new workspace: %v", tt.Texts())
	}
	if tt.HasText("新建工作区") || tt.HasText("在此新建会话") {
		t.Fatalf("old workspace form is still visible: %v", tt.Texts())
	}
	if err := tt.Click("在“demo-ws”中新建会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ses == nil || !samePath(a.ses.Meta.Workspace, dir) {
		t.Fatalf("session not opened in the new workspace: %+v", a.ses)
	}
	if err := tt.Click("会话菜单 新会话"); err != nil {
		t.Fatalf("session menu: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("置顶会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已置顶") {
		t.Fatalf("pin missing: %v", tt.Texts())
	}
	if err := tt.Click("会话菜单 新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("归档会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("已置顶") || tt.HasText("会话行 新会话") {
		t.Fatalf("archived session still listed: %v", tt.Texts())
	}
	if err := tt.Click("视图选项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("全部对话（显示已归档）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("会话已归档标记") {
		t.Fatalf("archived session not listed: %v", tt.Texts())
	}
	if err := tt.Click("会话行 新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.errText != "已归档对话暂时无法查看，请取消归档后查看" {
		t.Fatalf("archived open: %q", a.errText)
	}
}

func TestBusyArchiveConfirmsStop(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "忙会话")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.selectedID = ses.Meta.ID
	a.loadedID = ses.Meta.ID
	a.busy = true
	a.page = "chat"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("会话状态 运行中") || tt.HasText("置顶 忙会话") {
		t.Fatalf("running row: %v", tt.Texts())
	}
	if err := tt.Click("会话菜单 忙会话"); err != nil {
		t.Fatalf("menu: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("归档会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("停止并删除此会话？") || !tt.HasText("进行中的回合") || !tt.HasText("将被停止的工作") {
		t.Fatalf("confirm: %v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ses.Meta.Archived {
		t.Fatal("cancel archived the session")
	}
	if err := tt.Click("会话菜单 忙会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("归档会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("停止并删除"); err != nil {
		t.Fatalf("confirm delete: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if _, err := a.store.Open(ses.Meta.ID); err == nil {
		t.Fatal("session was not deleted")
	}
	if !tt.HasText("会话已删除") {
		t.Fatalf("toast: %v", tt.Texts())
	}
}

func TestSidebarWidth(t *testing.T) {
	a := newTestApp(t)
	if a.sideSpan() != 280 {
		t.Fatalf("default width %v", a.sideSpan())
	}
	a.sideWidth = 263.4
	if a.sideSpan() != 264 {
		t.Fatalf("floor %v", a.sideSpan())
	}
	a.sideWidth = 420.6
	if a.sideSpan() != 420 {
		t.Fatalf("ceiling %v", a.sideSpan())
	}
	a.sideWidth = 280
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if tt.HasText("调整侧边栏宽度") {
		t.Fatal("drag handle is a labeled column")
	}
	tt.Move(282, 200)
	if tt.Cursor() != ui.CursorResizeEW {
		t.Fatalf("cursor %v", tt.Cursor())
	}
	tt.Press(282, 200)
	tt.Move(360, 200)
	tt.Release(360, 200)
	if a.sideSpan() != 358 {
		t.Fatalf("dragged width %v", a.sideSpan())
	}
}

func TestRenameAndRemoveWorkspace(t *testing.T) {
	a := newTestApp(t)
	other := filepath.Base(a.cfg.WorkDir)
	dir := filepath.Join(t.TempDir(), "demo-ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.addWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.New(dir, "标准", "留在未分组"); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("工作区菜单 demo-ws"); err != nil {
		t.Fatalf("workspace menu: %v texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("重命名工作区") || !tt.HasText("工作区名称") {
		t.Fatalf("rename dialog: %v", tt.Texts())
	}
	tt.Type(" ")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(other)
	if !strings.Contains(a.renameWSText, other) {
		t.Fatalf("field stayed %q", a.renameWSText)
	}
	tt.Frame()
	if !tt.HasText("已存在名为“" + other + "”的工作区。") {
		t.Fatalf("duplicate: text=%q texts=%v", a.renameWSText, tt.Texts())
	}
	if a.workspaceLabel(dir) != "demo-ws" {
		t.Fatal("duplicate rename applied")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("我的应用")
	tt.Frame()
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("我的应用") {
		t.Fatalf("rename missing: %v", tt.Texts())
	}
	if err := tt.Click("工作区菜单 我的应用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("将把“我的应用”从工作区列表中移除。文件夹与会话记录会保留，其会话将显示在“未分组”下。") {
		t.Fatalf("delete copy: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("未分组") || !tt.HasText("留在未分组") {
		t.Fatalf("removed workspace: %v", tt.Texts())
	}
	if !a.workspaceHidden(dir) {
		t.Fatal("workspace still listed")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}

func TestAddExistingWorkspace(t *testing.T) {
	a := newTestApp(t)
	dir := t.TempDir()
	a.chooseDirectory = func() (string, error) { return dir, nil }
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("添加工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !samePath(a.cfg.WorkDir, dir) {
		t.Fatalf("workdir = %s, want %s", a.cfg.WorkDir, dir)
	}
	want := filepath.Base(dir)
	if !tt.HasText(want) {
		t.Fatalf("sidebar missing %q: %v", want, tt.Texts())
	}
}

func TestSanitizeSearchQuery(t *testing.T) {
	if got := sanitizeSearchQuery("a\x00b"); got != "ab" {
		t.Fatalf("nul %q", got)
	}
	long := strings.Repeat("a", 501)
	if got := sanitizeSearchQuery(long); got != strings.Repeat("a", 500) {
		t.Fatalf("ascii len %d", len(got))
	}
	emoji := "😀"
	if got := sanitizeSearchQuery(strings.Repeat("a", 499) + emoji); got != strings.Repeat("a", 499) {
		t.Fatalf("split pair %q", got)
	}
	kept := strings.Repeat("a", 498) + emoji
	if got := sanitizeSearchQuery(kept + "z"); got != kept {
		t.Fatalf("kept pair %q", got)
	}
	a := newTestApp(t)
	a.query = long
	tt := ui.NewTester(a.view, 800, 600)
	tt.Frame()
	if a.query != strings.Repeat("a", 500) {
		t.Fatalf("field len %d", len(a.query))
	}
}

func TestSearchSessionHistory(t *testing.T) {
	a := newTestApp(t)
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "普通标题")
	if err != nil {
		t.Fatal(err)
	}
	ses.AppendEvent("user", map[string]any{"text": "历史里的紫藤暗号"})
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("紫藤暗号")
	tt.Frame()
	if !tt.HasText("搜索结果") || !tt.HasText("普通标题") || !tt.HasText("历史里的紫藤暗号") {
		t.Fatalf("history search: %v", tt.Texts())
	}
	if err := tt.Click("清除搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.query != "" || tt.HasText("搜索结果") || !tt.HasText("普通标题") {
		t.Fatalf("clear: query=%q texts=%v", a.query, tt.Texts())
	}
	if err := tt.Click("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("没有这句")
	tt.Frame()
	if tt.HasText("普通标题") || !tt.HasText("无匹配会话") {
		t.Fatalf("miss: %v", tt.Texts())
	}
}

func TestSearchResultLimitAndArchived(t *testing.T) {
	a := newTestApp(t)
	var oldest *Session
	for i := 0; i < 21; i++ {
		ses, err := a.store.New(a.cfg.WorkDir, "标准", fmt.Sprintf("批量会话 %02d", i))
		if err != nil {
			t.Fatal(err)
		}
		writeSessionUpdated(t, ses, time.Now().Add(time.Duration(i)*time.Minute), false)
		if i == 0 {
			oldest = ses
		}
	}
	archived, err := a.store.New(a.cfg.WorkDir, "标准", "归档里的暗号")
	if err != nil {
		t.Fatal(err)
	}
	archived.AppendEvent("user", map[string]any{"text": "只在归档历史"})
	writeSessionUpdated(t, archived, time.Now(), true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("批量会话")
	tt.Frame()
	if !tt.HasText("批量会话 20") || tt.HasText("批量会话 00") || !tt.HasText("仅显示前 20 条结果，请缩小搜索范围。") {
		t.Fatalf("limit: %v", tt.Texts())
	}
	if oldest == nil || oldest.Meta.Title != "批量会话 00" {
		t.Fatal("oldest session missing")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("只在归档历史")
	tt.Frame()
	if tt.HasText("归档里的暗号") {
		t.Fatalf("hidden archive matched: %v", tt.Texts())
	}
	a.cfg.ArchivedFilter = "show"
	tt.Frame()
	if !tt.HasText("归档里的暗号") || !tt.HasText("只在归档历史") || !tt.HasText("已归档") {
		t.Fatalf("shown archive: %v", tt.Texts())
	}
	if err := tt.Click("搜索结果 归档里的暗号"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.errText != "已归档对话暂时无法查看，请取消归档后查看" {
		t.Fatalf("open archived: %q", a.errText)
	}
	if err := tt.Click("取消归档"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got, err := a.store.Open(archived.Meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta.Archived {
		t.Fatal("search unarchive left the session archived")
	}
}

func TestSearchAssistantSnippetAndPath(t *testing.T) {
	a := newTestApp(t)
	pathDir := filepath.Join(t.TempDir(), "purple-vault", "notes")
	if err := os.MkdirAll(pathDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.New(pathDir, "标准", "路径会话"); err != nil {
		t.Fatal(err)
	}
	assistant, err := a.store.New(a.cfg.WorkDir, "标准", "助手会话")
	if err != nil {
		t.Fatal(err)
	}
	assistant.AppendEvent("assistant", map[string]any{
		"message": map[string]any{"role": "assistant", "content": "助手正文兰花"},
	})
	parts, err := a.store.New(a.cfg.WorkDir, "标准", "分段会话")
	if err != nil {
		t.Fatal(err)
	}
	parts.AppendEvent("assistant", map[string]any{
		"message": map[string]any{"content": []any{map[string]any{"type": "text", "text": "分段里的海棠"}}},
	})
	late, err := a.store.New(a.cfg.WorkDir, "标准", "靠后会话")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(late.dir, "events.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	pad, _ := json.Marshal(Event{Kind: "user", Data: map[string]any{"text": "填充"}})
	for i := 0; i < 4000; i++ {
		if _, err := f.Write(append(pad, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	last, _ := json.Marshal(Event{Kind: "user", Data: map[string]any{"text": "四千条之后的桂花"}})
	if _, err := f.Write(append(last, '\n')); err != nil {
		t.Fatal(err)
	}
	f.Close()
	long := strings.Repeat("木", 241)
	longSes, err := a.store.New(a.cfg.WorkDir, "标准", "长摘录")
	if err != nil {
		t.Fatal(err)
	}
	longSes.AppendEvent("user", map[string]any{"text": long})
	if got := a.store.messageSnippet(longSes.Meta.ID, "木"); len([]rune(got)) != 240 {
		t.Fatalf("snippet runes %d", len([]rune(got)))
	}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("purple-vault")
	tt.Frame()
	if tt.HasText("路径会话") || !tt.HasText("无匹配会话") {
		t.Fatalf("path match: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("兰花")
	tt.Frame()
	if !tt.HasText("助手会话") || !tt.HasText("助手正文兰花") {
		t.Fatalf("assistant content: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("海棠")
	tt.Frame()
	if !tt.HasText("分段会话") || !tt.HasText("分段里的海棠") {
		t.Fatalf("assistant parts: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("桂花")
	tt.Frame()
	if !tt.HasText("靠后会话") || !tt.HasText("四千条之后的桂花") {
		t.Fatalf("late history: %v", tt.Texts())
	}
}

func TestViewOptions(t *testing.T) {
	a := newTestApp(t)
	parent := filepath.Join(t.TempDir(), "parent")
	child := filepath.Join(parent, "child")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.addWorkspace(parent); err != nil {
		t.Fatal(err)
	}
	if err := a.addWorkspace(child); err != nil {
		t.Fatal(err)
	}
	older, err := a.store.New(parent, "标准", "较早的会话")
	if err != nil {
		t.Fatal(err)
	}
	newer, err := a.store.New(parent, "标准", "较新的会话")
	if err != nil {
		t.Fatal(err)
	}
	older.Meta.UpdatedAt = time.Now().Add(-2 * time.Hour)
	b, err := json.MarshalIndent(&older.Meta, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(older.dir, "meta.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	a.store.invalidateList()
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if indexOf(tt.Texts(), "较新的会话") > indexOf(tt.Texts(), "较早的会话") {
		t.Fatalf("recency order: %v", tt.Texts())
	}
	if err := tt.Click("视图选项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("手动排序"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	key := a.orderKey(normalizeWS(parent))
	a.cfg.SessionOrder[key] = []string{older.Meta.ID, newer.Meta.ID}
	tt.Frame()
	if indexOf(tt.Texts(), "较早的会话") > indexOf(tt.Texts(), "较新的会话") {
		t.Fatalf("manual order: %v", tt.Texts())
	}
	if err := tt.Click("视图选项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("单列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("会话") || tt.HasText("parent · 当前") || tt.HasText("child · 当前") {
		t.Fatalf("flat list: %v", tt.Texts())
	}
	if err := tt.Click("视图选项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("按工作区树"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("工作区标题 child") {
		t.Fatalf("tree child missing: %v", tt.Texts())
	}
	folded := false
	a.wsOpen[normalizeWS(parent)] = &folded
	tt.Frame()
	if tt.HasText("工作区标题 child") {
		t.Fatalf("folded tree still shows child: %v", tt.Texts())
	}
	if err := tt.Click("视图选项"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("仅显示已归档"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("暂无已归档会话") {
		t.Fatalf("only archived: %v", tt.Texts())
	}
	if err := tt.Click("查看其他会话"); err != nil {
		t.Fatal(err)
	}
	folded = true
	tt.Frame()
	if !tt.HasText("较早的会话") || a.archiveMode() != "default" {
		t.Fatalf("left only-archived: mode=%s texts=%v", a.archiveMode(), tt.Texts())
	}
}

func TestManualOrderSnapshot(t *testing.T) {
	a := newTestApp(t)
	home := normalizeWS(a.cfg.WorkDir)
	otherDir := filepath.Join(t.TempDir(), "later-ws")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.addWorkspace(otherDir); err != nil {
		t.Fatal(err)
	}
	other := normalizeWS(otherDir)
	oldest, err := a.store.New(home, "标准", "最早")
	if err != nil {
		t.Fatal(err)
	}
	middle, err := a.store.New(home, "标准", "中间")
	if err != nil {
		t.Fatal(err)
	}
	newest, err := a.store.New(other, "标准", "最新")
	if err != nil {
		t.Fatal(err)
	}
	oldest.Meta.UpdatedAt = time.Now().Add(-3 * time.Hour)
	middle.Meta.UpdatedAt = time.Now().Add(-time.Hour)
	middle.Meta.Archived = true
	newest.Meta.UpdatedAt = time.Now()
	for _, ses := range []*Session{oldest, middle, newest} {
		b, err := json.MarshalIndent(&ses.Meta, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ses.dir, "meta.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.store.invalidateList()
	a.setOrderMode("manual")
	flat := a.cfg.SessionOrder["__flat_session_order__"]
	if len(flat) == 0 || flat[0] != newest.Meta.ID {
		t.Fatalf("flat snapshot %v, newest %s", flat, newest.Meta.ID)
	}
	homeOrder := a.cfg.SessionOrder[a.orderKey(home)]
	if len(homeOrder) != 2 || homeOrder[0] != middle.Meta.ID || homeOrder[1] != oldest.Meta.ID {
		t.Fatalf("archived slot %v", homeOrder)
	}
	a.setArchiveMode("show")
	a.setGroupMode("flat")
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	newestAt := indexOf(tt.Texts(), "最新")
	oldestAt := indexOf(tt.Texts(), "最早")
	middleAt := indexOf(tt.Texts(), "中间")
	if newestAt < 0 || oldestAt < 0 || middleAt < 0 || newestAt > oldestAt || middleAt > oldestAt {
		t.Fatalf("shown order newest=%d middle=%d oldest=%d texts=%v", newestAt, middleAt, oldestAt, tt.Texts())
	}
}

func indexOf(texts []string, needle string) int {
	for i, text := range texts {
		if strings.Contains(text, needle) {
			return i
		}
	}
	return -1
}

func TestDragSessionOrder(t *testing.T) {
	a := newTestApp(t)
	home := normalizeWS(a.cfg.WorkDir)
	older, err := a.store.New(home, "标准", "拖拽较早")
	if err != nil {
		t.Fatal(err)
	}
	newer, err := a.store.New(home, "标准", "拖拽较新")
	if err != nil {
		t.Fatal(err)
	}
	older.Meta.UpdatedAt = time.Now().Add(-2 * time.Hour)
	b, err := json.MarshalIndent(&older.Meta, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(older.dir, "meta.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	a.store.invalidateList()
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	src, ok := tt.Find("拖拽较新")
	dst, ok2 := tt.Find("拖拽较早")
	if !ok || !ok2 {
		t.Fatalf("rows missing: %v", tt.Texts())
	}
	x := src.X + src.W/2
	tt.Press(x, src.Y+src.H/2)
	y := dst.Y + dst.H - 1
	tt.Move(dst.X+dst.W/2, y)
	tt.Release(dst.X+dst.W/2, y)
	tt.Frame()
	if a.orderMode() != "manual" {
		t.Fatalf("drag left order %s", a.orderMode())
	}
	newerAt := indexOf(tt.Texts(), "拖拽较新")
	olderAt := indexOf(tt.Texts(), "拖拽较早")
	if newerAt < 0 || olderAt < 0 || olderAt > newerAt {
		t.Fatalf("after drag older=%d newer=%d texts=%v order=%v", olderAt, newerAt, tt.Texts(), a.cfg.SessionOrder[a.orderKey(home)])
	}
	src, ok = tt.Find("拖拽较新")
	dst, ok2 = tt.Find("拖拽较早")
	if !ok || !ok2 {
		t.Fatalf("rows after first drag: %v", tt.Texts())
	}
	tt.Press(src.X+src.W/2, src.Y+src.H/2)
	tt.Move(dst.X+dst.W/2, dst.Y+1)
	tt.Release(dst.X+dst.W/2, dst.Y+1)
	tt.Frame()
	if indexOf(tt.Texts(), "拖拽较新") > indexOf(tt.Texts(), "拖拽较早") {
		t.Fatalf("upward drag: %v order=%v", tt.Texts(), a.cfg.SessionOrder[a.orderKey(home)])
	}
	pinned := newer
	pinned.Meta.Pinned = true
	b, err = json.MarshalIndent(&pinned.Meta, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pinned.dir, "meta.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	a.store.invalidateList()
	before := append([]string(nil), a.cfg.SessionOrder[a.orderKey(home)]...)
	tt.Frame()
	pin, ok := tt.Find("拖拽较新")
	plain, ok2 := tt.Find("拖拽较早")
	if !ok || !ok2 {
		t.Fatalf("pinned rows: %v", tt.Texts())
	}
	tt.Press(pin.X+pin.W/2, pin.Y+pin.H/2)
	tt.Move(plain.X+plain.W/2, plain.Y+plain.H-1)
	tt.Release(plain.X+plain.W/2, plain.Y+plain.H-1)
	tt.Frame()
	got := a.cfg.SessionOrder[a.orderKey(home)]
	if strings.Join(got, ",") != strings.Join(before, ",") {
		t.Fatalf("pinned drag crossed blocks: before %v after %v", before, got)
	}
}

func TestDragOntoHiddenArchiveIsNoop(t *testing.T) {
	a := newTestApp(t)
	home := normalizeWS(a.cfg.WorkDir)
	first, err := a.store.New(home, "标准", "可见甲")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := a.store.New(home, "标准", "隐藏乙")
	if err != nil {
		t.Fatal(err)
	}
	last, err := a.store.New(home, "标准", "可见丙")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	first.Meta.UpdatedAt = now
	hidden.Meta.UpdatedAt = now.Add(-time.Hour)
	hidden.Meta.Archived = true
	last.Meta.UpdatedAt = now.Add(-2 * time.Hour)
	for _, ses := range []*Session{first, hidden, last} {
		b, err := json.MarshalIndent(&ses.Meta, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ses.dir, "meta.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.store.invalidateList()
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	src, ok := tt.Find("可见甲")
	dst, ok2 := tt.Find("可见丙")
	if !ok || !ok2 {
		t.Fatalf("rows: %v", tt.Texts())
	}
	tt.Press(src.X+src.W/2, src.Y+src.H/2)
	tt.Move(dst.X+dst.W/2, dst.Y+1)
	tt.Release(dst.X+dst.W/2, dst.Y+1)
	tt.Frame()
	if a.orderMode() != "updated" {
		t.Fatalf("noop switched mode to %s order=%v", a.orderMode(), a.cfg.SessionOrder)
	}
}

func TestNewSessionWithoutWorkspaceUsesDefault(t *testing.T) {
	a := newTestApp(t)
	for _, w := range append([]string(nil), a.cfg.Workspaces...) {
		a.removeWorkspace(w)
	}
	if a.hasWorkspace() {
		t.Fatal("workspace list still has an entry")
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ses == nil || !samePath(a.ses.Meta.Workspace, defaultWorkspaceOverride) {
		t.Fatalf("session=%+v want workspace %s", a.ses, defaultWorkspaceOverride)
	}
	if info, err := os.Stat(defaultWorkspaceOverride); err != nil || !info.IsDir() {
		t.Fatalf("default workspace not created: %v", err)
	}
	if !tt.HasText(defaultWorkspaceName) {
		t.Fatalf("sidebar lacks %s: %v", defaultWorkspaceName, tt.Texts())
	}
	dir := filepath.Join(t.TempDir(), "picked-ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a.chooseDirectory = func() (string, error) { return dir, nil }
	a.pickAndAddWorkspace()
	tt.Frame()
	if !a.hasWorkspace() || !samePath(a.cfg.WorkDir, dir) {
		t.Fatalf("picked %s workspaces %v", a.cfg.WorkDir, a.cfg.Workspaces)
	}
	if err := tt.Click("新会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ses == nil || !samePath(a.ses.Meta.Workspace, defaultWorkspaceOverride) {
		t.Fatalf("新会话 with %s selected went to %+v", dir, a.ses)
	}
	a.newSessionIn(dir)
	if a.ses == nil || !samePath(a.ses.Meta.Workspace, dir) {
		t.Fatalf("workspace new session went to %+v", a.ses)
	}
}

func TestWelcomeDraftUsesSelectedWorkspace(t *testing.T) {
	a := newTestApp(t)
	a.newDraftSession()
	if a.ses == nil || !samePath(a.ses.Meta.Workspace, a.cfg.WorkDir) || samePath(a.ses.Meta.Workspace, defaultWorkspaceOverride) {
		t.Fatalf("draft session %+v workdir %s", a.ses, a.cfg.WorkDir)
	}
}

func TestFirstLaunchRegistersDefaultWorkspace(t *testing.T) {
	dataDirOverride = t.TempDir()
	defaultWorkspaceOverride = filepath.Join(t.TempDir(), "default-workspace")
	t.Cleanup(func() { dataDirOverride = ""; defaultWorkspaceOverride = "" })
	a := newApp()
	want := normalizeWS(defaultWorkspaceOverride)
	if len(a.cfg.Workspaces) != 1 || !samePath(a.cfg.Workspaces[0], want) || !samePath(a.cfg.WorkDir, want) {
		t.Fatalf("workspaces %v workdir %q", a.cfg.Workspaces, a.cfg.WorkDir)
	}
	if got := a.workspaceLabel(want); got != defaultWorkspaceName {
		t.Fatalf("label %q", got)
	}
	if a.errText != "" {
		t.Fatalf("errText %q", a.errText)
	}
}

func TestExistingWorkspacesGainDefaultWorkspace(t *testing.T) {
	dataDirOverride = t.TempDir()
	defaultWorkspaceOverride = filepath.Join(t.TempDir(), "default-workspace")
	t.Cleanup(func() { dataDirOverride = ""; defaultWorkspaceOverride = "" })
	mine := normalizeWS(t.TempDir())
	b, _ := json.Marshal(map[string]any{"work_dir": mine, "workspaces": []string{mine}})
	if err := os.WriteFile(filepath.Join(dataDirOverride, "config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp()
	want := normalizeWS(defaultWorkspaceOverride)
	if len(a.cfg.Workspaces) != 2 || !samePath(a.cfg.Workspaces[0], want) || !samePath(a.cfg.WorkDir, mine) {
		t.Fatalf("workspaces %v workdir %q", a.cfg.Workspaces, a.cfg.WorkDir)
	}
	a.removeWorkspace(want)
	again := newApp()
	for _, w := range again.cfg.Workspaces {
		if samePath(w, want) {
			t.Fatalf("removed default workspace came back: %v", again.cfg.Workspaces)
		}
	}
}

func TestNewSessionLeadsItsWorkspace(t *testing.T) {
	a := newTestApp(t)
	dir := a.cfg.WorkDir
	older, err := a.store.New(dir, "标准", "旧会话")
	if err != nil {
		t.Fatal(err)
	}
	a.cfg.OrderBy = "manual"
	a.cfg.SessionOrder = map[string][]string{}
	a.bumpSession(older.Meta.ID, dir)
	a.newSessionIn(dir)
	var ids []string
	for _, g := range a.workspaceGroups() {
		if samePath(g.workspace, dir) {
			for _, m := range g.items {
				ids = append(ids, m.ID)
			}
		}
	}
	if len(ids) < 2 || ids[0] != a.ses.Meta.ID || ids[0] == older.Meta.ID {
		t.Fatalf("order %v new %s older %s", ids, a.ses.Meta.ID, older.Meta.ID)
	}
}

func TestArchiveCurrentSessionOpensNext(t *testing.T) {
	a := newTestApp(t)
	older, err := a.store.New(a.cfg.WorkDir, "标准", "留下的会话")
	if err != nil {
		t.Fatal(err)
	}
	current, err := a.store.New(a.cfg.WorkDir, "标准", "正在看的会话")
	if err != nil {
		t.Fatal(err)
	}
	a.refreshSessions()
	a.ses = current
	a.selectedID = current.Meta.ID
	a.loadedID = current.Meta.ID
	a.page = "chat"
	a.archiveSession(&current.Meta)
	if a.ses == nil || a.ses.Meta.ID != older.Meta.ID {
		t.Fatalf("open %v want %s", a.ses, older.Meta.ID)
	}
	if _, err := a.store.Open(current.Meta.ID); err == nil {
		t.Fatal("current session still on disk")
	}
	if a.pendingToast == nil || a.pendingToast.text != "会话已删除" {
		t.Fatalf("toast %#v", a.pendingToast)
	}
}

func TestArchiveOtherSessionStaysPut(t *testing.T) {
	a := newTestApp(t)
	current, err := a.store.New(a.cfg.WorkDir, "标准", "正在看的会话")
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.store.New(a.cfg.WorkDir, "标准", "旁边的会话")
	if err != nil {
		t.Fatal(err)
	}
	a.refreshSessions()
	a.ses = current
	a.selectedID = current.Meta.ID
	a.loadedID = current.Meta.ID
	a.page = "chat"
	a.archiveSession(&other.Meta)
	if a.ses == nil || a.ses.Meta.ID != current.Meta.ID {
		t.Fatalf("left the open session: %v", a.ses)
	}
	if _, err := a.store.Open(other.Meta.ID); err == nil {
		t.Fatal("other session still on disk")
	}
}
