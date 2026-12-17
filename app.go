package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	cimui "mygo-harness/internal/ui"
	"mygo-harness/internal/agent"
	"mygo-harness/internal/llm"
	"mygo-harness/internal/mcp"
	"mygo-harness/internal/tools"
)

// ---- icons (Lucide-style strokes, as the original's icon set) ----

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	icoChat     = icon(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`)
	icoTraj     = icon(`<path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/>`)
	icoPlugin   = icon(`<path d="M12 22a2 2 0 0 1-2-2v-1a1 1 0 0 0-1-1H8a2 2 0 0 1-2-2v-1a1 1 0 0 0-1-1H4a2 2 0 0 1-2-2 2 2 0 0 1 2-2h1a1 1 0 0 0 1-1V7a2 2 0 0 1 2-2h1a1 1 0 0 0 1-1 2 2 0 0 1 2-2 2 2 0 0 1 2 2 1 1 0 0 0 1 1h1a2 2 0 0 1 2 2v1a1 1 0 0 0 1 1h1a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-1a1 1 0 0 0-1 1v1a2 2 0 0 1-2 2h-1a1 1 0 0 0-1 1v1a2 2 0 0 1-2 2z"/>`)
	icoGear     = icon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`)
	icoWrench   = icon(`<path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/>`)
	icoBot      = icon(`<rect x="4" y="8" width="16" height="12" rx="2"/><path d="M12 8V4M8 4h8M9 14h.01M15 14h.01"/>`)
	icoList     = icon(`<path d="M9 11l3 3L22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/>`)
	icoFolder   = icon(`<path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/>`)
	icoPlus     = icon(`<path d="M5 12h14M12 5v14"/>`)
	icoSend     = icon(`<path d="M12 19V5"/><path d="m5 12 7-7 7 7"/>`)
	icoUp       = icon(`<path d="M18 15l-6-6-6 6"/>`)
	icoShield   = icon(`<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`)
	icoDown     = icon(`<path d="M6 9l6 6 6-6"/>`)
	icoUser     = icon(`<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>`)
	icoGlobe    = icon(`<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>`)
	icoCompass  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none"><path d="M8 14C11.3137 14 14 11.3137 14 8C14 4.68629 11.3137 2 8 2C4.68629 2 2 4.68629 2 8C2 11.3137 4.68629 14 8 14Z" stroke="currentColor"/><path d="M10.6101 5.39014L8.99014 8.99014L5.39014 10.6101L7.01014 7.01014L10.6101 5.39014Z" fill="currentColor"/></svg>`))
	icoPal      = icon(`<circle cx="13.5" cy="6.5" r=".5"/><circle cx="17.5" cy="10.5" r=".5"/><circle cx="8.5" cy="7.5" r=".5"/><circle cx="6.5" cy="12.5" r=".5"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.926 0 1.648-.746 1.648-1.688 0-.437-.18-.835-.437-1.125-.29-.289-.438-.652-.438-1.125a1.64 1.64 0 0 1 1.668-1.668h1.996c3.051 0 5.555-2.503 5.555-5.554C21.965 6.012 17.461 2 12 2z"/>`)
	icoArc      = icon(`<rect x="2" y="3" width="20" height="5" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	icoHeart    = icon(`<path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z"/>`)
	icoSearch   = icon(`<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`)
	icoSliders  = icon(`<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/>`)
	icoPanel    = icon(`<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M15 3v18"/>`)
	icoStop     = icon(`<rect x="6" y="6" width="12" height="12" rx="1"/>`)
	icoMore     = icon(`<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>`)
	icoCopy     = icon(`<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	icoThumbsUp = icon(`<path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/>`)
	icoThumbsDn = icon(`<path d="M17 14V2"/><path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z"/>`)
	icoSun      = icon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>`)
	icoMoon     = icon(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	icoMonitor  = icon(`<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/>`)
	icoClose    = icon(`<path d="M18 6 6 18M6 6l12 12"/>`)
	icoColumns  = icon(`<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M12 3v18"/>`)
	icoTerminal = icon(`<polyline points="4 17 10 11 4 5"/><line x1="12" x2="20" y1="19" y2="19"/>`)
	icoFileText = icon(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z"/><path d="M14 2v6h6M16 13H8M16 17H8M10 9H8"/>`)
)

// ---- chat list items ----

type toolView struct {
	id            string
	name          string
	args          string
	result        string
	running       bool
	failed        bool
	open          bool
	outputOpen    bool
	wrapCode      bool
	fileCollapsed map[int]bool
}

type uiMsg struct {
	id            int
	role          string // user | assistant | tool | todo | subagent
	text          string
	files         []string // 附件名（REQ-011，用户消息）
	images        []sentImage
	reasoning     string
	reasoningOpen bool
	tool          *toolView
	todos         []agent.TodoItem
	desc          string
	parent        int    // owning subagent message id; 0 is the main timeline
	feedback      string // positive | negative
	changesOpen   bool
	todoOpen      bool
	done          bool
	stopped       bool
	at            time.Time // when the message was sent or received
	// scheduleID / scheduleDeliveredAt mark a user message injected by a timer.
	scheduleID          string
	scheduleDeliveredAt string
}

// scheduleJumpTarget scrolls chat to one delivered reminder after opening its Session.
type scheduleJumpTarget struct {
	sessionID   string
	scheduleID  string
	deliveredAt string
	needle      string
}

// sentImage is one image the user sent, kept so the bubble can open the original.
type sentImage struct {
	name   string
	data   []byte
	bmp    *ui.Bitmap
	open   bool
	failed bool
}

type pendingApproval struct {
	id   string
	tool string
	args string
	ch   chan agent.Decision
}

type planDecision struct {
	approved bool
	feedback string
}

// pump batches streaming deltas into at most one repaint per tick.
type pump struct {
	win *mygo.Window
	mu  sync.Mutex
	fns []func()
	t   *time.Timer
}

func newPump(w *mygo.Window) *pump { return &pump{win: w} }

func (p *pump) add(fn func()) {
	p.mu.Lock()
	p.fns = append(p.fns, fn)
	if p.t == nil {
		p.t = time.AfterFunc(60*time.Millisecond, p.flush)
	}
	p.mu.Unlock()
}

func (p *pump) flush() {
	p.mu.Lock()
	fns := p.fns
	p.fns = nil
	p.t = nil
	p.mu.Unlock()
	if len(fns) == 0 {
		return
	}
	if p.win == nil { // headless (tests): run inline
		for _, f := range fns {
			f()
		}
		return
	}
	p.win.Update(func() {
		for _, f := range fns {
			f()
		}
	})
}

func (p *pump) stop() { p.flush() }

// app is the whole UI state; mutations happen on the main thread, either
// inside the view (clicks) or through Window.Update from goroutines.
type app struct {
	win     *mygo.Window
	cfg     *Config
	cfgPath string
	theme   *ui.Theme

	store   *Store
	dataDir string
	// cmhHome is the shared cmh home; empty when sharing is off.
	cmhHome string
	// dreamOn runs memory consolidation after a finished turn. Tests leave it off.
	dreamOn bool
	presets []Preset

	// current session
	ses  *Session
	msgs []*uiMsg

	// Chat window follows Harness loadOlder / turnWindow.minTurns=2, then
	// drops the 50-message floor: only the current and previous user turns
	// stay in msgs until the user pages older history.
	eventStart   int
	hasOlder     bool
	loadingOlder bool
	pagedFromTop bool

	list          ui.ListState
	railScroll    ui.ScrollState
	railScrollTop bool
	railHot       int
	railOlderID   string
	railOlderAt   int
	railOlder     []railMark
	md            markdown.Options
	nextID int

	skillCacheKey string
	skillCacheAt  time.Time
	skillCache    []Skill
	mentionDir    string
	mentionDirAt  time.Time
	mentionNames  []mentionName

	input           string
	followupText    string
	followupSession string
	busy            bool
	status          string
	errText         string

	ag       *agent.Agent
	cancel   context.CancelFunc
	pump     *pump
	liveTurn *liveTurn

	toolNames     map[string]string
	focusComposer int // frames left to hand keyboard focus back to the composer
	focusSearch   int // frames left to focus the session search field
	directoryBusy bool
	escAt         time.Time    // first Escape of a stop chord
	escSession    string       // session that owned that first Escape
	savedAt       time.Time    // last successful settings save
	userMenu      bool         // user-row popup menu open
	settingsWin   *mygo.Window // the settings child window, if open
	setSection    string       // settings window: selected section label

	// 账号（历史余额字段保留以免配置迁移报错；设置页不再展示）
	balLoading              bool
	balFetched              bool
	balErr                  string
	balTotal, balTopped     string
	balGranted, balCurrency string

	// 使用统计
	statsLoading, statsLoaded  bool
	statsSessions, statsEvents int

	setList ui.ListState // settings window content scroll

	pending        *pendingApproval
	asking         *questionAsk
	approvalToolID string
	alwaysAllow    map[string]bool
	approvalMu     sync.Mutex

	// navigation & sidebar
	page             string // chat | trajectory | plugins | schedule | settings
	sessions         []*SessionMeta
	searchCacheQ     string
	searchCacheArch  string
	searchCacheHits  []searchHit
	searchCacheMore  bool
	searchCacheOK    bool
	query            string
	searchOpen       bool
	selectedID       string
	loadedID         string
	wsOpen           map[string]*bool
	chooseDirectory  func() (string, error)
	chooseFiles      func() ([]string, error)
	planOn           bool
	todoDockOpen     bool
	goal             string
	goalPhase        string
	goalArmed        bool
	goalEditing      bool
	goalDraft        string
	goalID           string
	goalRevision     int
	goalBlocked      string
	goalBlockCode    string
	goalMax          int
	goalRounds       int
	goalRoundActive  bool
	sendingGoalRound bool
	feedbackOpen     bool
	feedbackMsgID    int
	feedbackRating   string
	feedbackCategory string
	feedbackNote     string
	feedbackToast    string
	composeMode      string
	navOpen          bool
	confirmDel       bool
	archiveStopOpen  bool
	archiveStopID    string
	archiveStopTitle string
	archiveUndoID    string
	// pendingToast is shown once, at the top center, on the next frame.
	pendingToast *toastNotice
	viewMenu         bool
	subagentMenu     bool
	subagentFocus    int
	workspaceChip    bool
	codeView         bool
	slashHeld        bool
	planReview       bool
	planText         string
	planFeedback     string
	planWait         chan planDecision
	sendQueue        []queuedMessage
	viewGen          int
	queueExpanded    bool
	queueEditing     bool
	queueEditAt      int
	queueDraft       string
	fullConfirm      bool
	fullAck          bool
	renameID         string
	renameText       string
	renameOpen       bool
	rowMenu          map[string]*bool
	sessionMarks     map[string]int
	copiedID         string
	defaultWS        string
	copiedMsg        int
	copiedReply      string
	dragID           string
	dragKey          string
	dragOver         string
	dragHalf         string
	dragPinned       bool
	dragDown         bool
	dragMoved        bool
	wsDragID         string
	wsDragOver       string
	wsDragHalf       string
	wsDragDown       bool
	wsDragMoved      bool
	wsDragClaimed    bool

	rightOpen           bool
	rightGuide          bool
	rightGuideList      ui.ListState
	rightTabs           []sideTab
	rightIndex          int
	rightWidth          float32
	sawTerminalStarting bool
	rightNote           string
	rightActive         int
	rightTermIn         string
	termRenameID        int
	termRenameText      string
	shellMenu           bool
	shellLoading        bool
	shellLoadErr        string
	shellChoices        []tools.ShellChoice
	terminalCleanups    []terminalCleanup
	rightFilesDir       string
	lastBrowserURL      string
	lastBrowserTitle    string
	sideWidth           float32
	renameWS            string
	renameWSText        string
	renameWSOpen        bool
	deleteWS            string
	deleteWSOpen        bool
	folderErrOpen       bool
	folderErrText       string

	// trajectory page
	traj          []Event
	trajSession   string
	trajQuery     string
	trajSel       int // selected event index in the loaded window; -1 = none
	trajDetailTab string
	trajStart     int // first loaded event index in the on-disk log
	trajEnd       int // exclusive end index of the loaded window
	trajHasOlder  bool
	trajScroll    ui.ScrollState
	stepsOpen     map[int]bool            // folded turn steps the user expanded, by first step id
	stepsLocked   map[int]bool            // answer text already collapsed this segment once
	stepsScroll   map[int]*ui.ScrollState // scroll offset of an expanded steps block
	stopAt        time.Time
	copiedTool    int

	chatImages    func(url string) (ui.ImageSource, error)
	chatImagesDir string

	// plugins page
	pluginList ui.ListState
	// REQ-004：内置清单搜索（页/设置各记一份）、详情展开、安装输入、卸载确认
	pluginQuery      string
	pluginTab        string
	pluginInfo       bool
	setPluginQuery   string
	pluginOpen       map[string]*bool
	pkgOpen          map[string]*bool
	installInput     string
	confirmUninstall string
	pkgCache         []PluginPackage
	pluginHMR        string
	pluginMTimes     map[string]time.Time
	hmrLastPoll      time.Time

	// REQ-005：MCP 服务器管理（插件页第四段）
	mcp              *MCPManager
	mcpNameInput     string
	mcpCmdInput      string
	mcpOpen          map[string]*bool
	confirmRemoveMCP string
	mcpToolCache     map[string][]mcp.Tool

	// REQ-006：插件市场（实验开关门控）
	marketInput         string
	marketLoading       bool
	marketErr           string
	marketEntries       []MarketEntry
	confirmRemoveMarket string

	// 定时任务（schedule manager）
	sched             *ScheduleStore
	schedList         ui.ListState
	schedQuery        string
	schedFilter       int // 0 全部 / 1 已开启 / 2 已结束
	schedSelected     string
	schedDetailTab    int // 0 规则 / 1 运行记录
	schedConfirmDel   bool
	schedLastDeliver  time.Time
	schedCreateOpen   bool
	schedCreateErr    string
	schedEditingID    string // non-empty: create modal is editing this task
	schedNewTitle     string
	schedNewPrompt    string
	schedNewKind      int     // 0 一次性 / 1 每天 / 2 工作日 / 3 每周 / 4 固定间隔
	schedNewAt        string  // 一次性：本地时间
	schedNewTime      string  // 每天/工作日/每周：HH:mm
	schedNewEvery     string  // 固定间隔数值
	schedNewEveryUnit int     // 0 分钟 / 1 小时 / 2 天
	schedNewWeekdays  [7]bool // 周一…周日
	schedNewSession   string
	schedJump         *scheduleJumpTarget
	schedHighlightID  int
	pendingSchedID    string // stamped onto the next send() user event
	pendingSchedAt    string
	schedBGRunning    bool
	schedBGQueue      []schedBGJob

	// settings page
	settingsList                 ui.ListState
	fKey, fURL, fModel, fWorkDir string
	autoApprove                  bool
	catalog                      []CatalogModel
	catalogAddID                 string
	catalogAddName               string
	catalogErr                   string
	presetDetail                 string
	presetMenu                   bool
	shortcutRef                  bool
	shortcutEdit                 bool
	shortcutQuery                string
	recordingID                  string
	shortcutMsg                  string
	shortcutResetAsk             bool

	// Shell 设置卡（REQ-007）：一发式/持久 shell 的超时与输出上限
	fShellTimeout, fShellCap string

	// REQ-010：会话内模型选择器
	modelMenu    bool
	modelFetched bool
	modelOptions []string

	// REQ-011：附件
	pendingFiles     []pendingAttachment
	attachMenu       bool
	attachMenuIdx    int    // keyboard highlight in the / / ＋ command menu
	attachMenuFilter string // last slash filter used to bound attachMenuIdx
	attachInput      string
	attachScroll     ui.ScrollState
	attachShown      int
	attachRailLive   bool
	attachPending    float32
	// pendingSkill is a skill chosen from the / menu; the next send loads it.
	pendingSkill string

	// REQ-015：用量统计
	usageAll       map[string]*usageDay
	usageUpdated   time.Time
	metrics        turnMetrics
	sessionMetrics map[string]*sessionStats

	// liveRuns holds sessions that keep generating after the UI switched away.
	liveRuns map[string]*liveRun

	// REQ-013：权限预设（composer 访问模式）
	accessMenu bool

	// preset editor
	epOpen   bool
	epLabel  string
	epPrompt string

	// 桌宠
	petWin            *mygo.Window
	petVisible        bool
	petScene          string
	petBubble         string
	petShownAt        time.Time
	petAnimAt         time.Time
	petLastAct        time.Time
	petPreviewAt      time.Time
	petBmp            *ui.Bitmap
	petBmpPath        string
	petPromptsOpen    bool
	petPromptDraft    map[string]string
	petWaitLatched    bool
	petApproveLatched bool
}

// dataDirOverride lets tests redirect all storage away from the real
// user directories.
var dataDirOverride string

func newApp() *app {
	dir := appDataDir()
	migrateErr := migrateLegacyData(dir)
	cfg, path := loadConfig()
	home := cmhHome()
	var cmhErrs []string
	var cmh cmhState
	if home != "" {
		if k, err := readCMHAPIKey(home); err != nil {
			cmhErrs = append(cmhErrs, err.Error())
		} else if k != "" {
			cfg.APIKey = k
		}
		var err error
		if cmh, err = readCMHState(home); err != nil {
			cmhErrs = append(cmhErrs, err.Error())
		} else if cfg.mergeCMHWorkspaces(cmh.workspaces) {
			cfg.ensureWorkspaces()
			_ = saveConfig(cfg, path)
		}
	}
	a := &app{
		cfg:           cfg,
		cfgPath:       path,
		theme:         dshTheme(cfg.Theme),
		page:          "chat",
		alwaysAllow:   map[string]bool{},
		toolNames:     map[string]string{},
		wsOpen:        map[string]*bool{},
		navOpen:       true,
		trajSel:       -1,
		railHot:       -1,
		trajDetailTab: "overview",
		pluginOpen:    map[string]*bool{},
		pkgOpen:       map[string]*bool{},
		mcpOpen:       map[string]*bool{},
		mcpToolCache:  map[string][]mcp.Tool{},
		focusComposer: 1,
		fKey:          cfg.APIKey,
		fURL:          cfg.BaseURL,
		fModel:        cfg.Model,
		fWorkDir:      cfg.WorkDir,
		autoApprove:   cfg.AutoApprove,
		sideWidth:     280,
		codeView:      cfg.CodeView,
		catalog:       append([]CatalogModel(nil), cfg.effectiveCatalog()...),
		modelOptions:  catalogIDs(cfg.effectiveCatalog()),
	}
	a.dataDir = dir
	a.cmhHome = home
	a.defaultWS = defaultWorkspaceDir()
	a.listDefaultWorkspace()
	a.store = newStore(filepath.Join(dir, "profiles"))
	a.sched = newScheduleStore(a.store.Root)
	if home != "" {
		a.store.Mirror = filepath.Join(dir, "cmh-sessions")
		if n := syncCMHSessions(home, a.store.Mirror, cfg.Mode, cmh); n > 0 {
			cmhErrs = append(cmhErrs, fmt.Sprintf("有 %d 个 cmh 会话无法读取", n))
		}
		a.store.invalidateList()
	}
	if migrateErr != nil {
		cmhErrs = append([]string{migrateErr.Error()}, cmhErrs...)
	}
	a.errText = strings.Join(cmhErrs, "；")
	a.presets = loadPresets(dir)
	a.refreshSessions()
	a.refreshPackages()
	a.mcp = newMCPManager(dir)
	a.mcp.extraDir = home
	a.usageAll = loadUsage(dir)
	a.setSection = "账号"
	a.dreamOn = true
	// Shell 设置卡初值与 tools 包同步（REQ-007）
	if cfg.ShellTimeoutMS > 0 {
		a.fShellTimeout = strconv.Itoa(cfg.ShellTimeoutMS)
	}
	if cfg.ShellOutputCap > 0 {
		a.fShellCap = strconv.Itoa(cfg.ShellOutputCap)
	}
	if cfg.ShellTimeoutMS > 0 {
		tools.DefaultTimeout = cfg.shellTimeout()
	} else {
		tools.DefaultTimeout = 120 * time.Second
	}
	tools.OutputCapBytes = cfg.shellOutputCap()
	return a
}

func (a *app) refreshSessions() {
	a.store.invalidateList()
	a.sessions = a.store.List()
	a.searchCacheOK = false
}

// refreshPackages rescans installed plugin packages (startup + install/uninstall).
func (a *app) refreshPackages() {
	a.pkgCache = installedPackages(a.dataDir)
	a.pluginMTimes = pluginFileMTimes(a.dataDir, a.pkgCache)
}

// syncShellSettings persists the Shell card inputs and applies them to the
// tools package (REQ-007). Returns a short error hint, or "" when clean.
func (a *app) syncShellSettings() string {
	outStr, capStr := strings.TrimSpace(a.fShellTimeout), strings.TrimSpace(a.fShellCap)
	outMS, capB := 0, 0
	if outStr != "" {
		v, err := strconv.Atoi(outStr)
		if err != nil {
			return "命令超时需为整数（毫秒）"
		}
		outMS = v
	}
	if capStr != "" {
		v, err := strconv.Atoi(capStr)
		if err != nil {
			return "输出上限需为整数（字节）"
		}
		capB = v
	}
	changed := false
	if outMS > 0 && outMS != a.cfg.ShellTimeoutMS {
		a.cfg.ShellTimeoutMS = outMS
		changed = true
	}
	if capB > 0 && capB != a.cfg.ShellOutputCap {
		a.cfg.ShellOutputCap = capB
		changed = true
	}
	if changed {
		_ = saveConfig(a.cfg, a.cfgPath)
	}
	tools.DefaultTimeout = a.cfg.shellTimeout()
	tools.OutputCapBytes = a.cfg.shellOutputCap()
	return ""
}

// boolRef lazily allocates a toggle for detail-expand state.
func (a *app) boolRef(m map[string]*bool, key string) *bool {
	if b, ok := m[key]; ok {
		return b
	}
	v := false
	m[key] = &v
	return &v
}

// setExperimental persists an experimental switch (REQ-004 FR-2).
func (a *app) setExperimental(key string, on bool) {
	if a.cfg.Experimental == nil {
		a.cfg.Experimental = map[string]bool{}
	}
	a.cfg.Experimental[key] = on
	_ = saveConfig(a.cfg, a.cfgPath)
	if key == "persistent_terminals" {
		a.hotReload("实验开关 "+key, false)
	}
}

// onMain runs fn on the UI thread; headless tests (no window) run inline.
func (a *app) onMain(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	a.win.Update(fn)
}

func (a *app) enabledTool(name string) bool { return a.cfg.enabledTool(name) }

func (a *app) experimentalOn(key string) bool { return a.cfg.experimentalOn(key) }

// effectiveModel returns the session's model override or the global default.
func (a *app) effectiveModel() string {
	if a.ses != nil && a.ses.Meta.Model != "" {
		return a.ses.Meta.Model
	}
	return a.cfg.Model
}

// ensureModels fetches the /models list once (async); on failure it falls
// back to the built-in DeepSeek list plus the current model.
func (a *app) selectorModels() []string {
	if a.cfg.CatalogCustomized {
		return catalogIDs(a.cfg.effectiveCatalog())
	}
	if len(a.modelOptions) > 0 {
		return a.modelOptions
	}
	return catalogIDs(defaultCatalog())
}

func (a *app) ensureModels() {
	if a.cfg.CatalogCustomized {
		a.modelOptions = catalogIDs(a.cfg.effectiveCatalog())
		a.modelFetched = true
		return
	}
	if a.modelFetched {
		return
	}
	a.modelFetched = true
	client := llm.New(a.cfg.BaseURL, a.cfg.APIKey)
	go func() {
		list, err := client.ListModels(context.Background())
		a.onMain(func() {
			if err != nil || len(list) == 0 {
				list = []string{"deepseek-chat", "deepseek-reasoner"}
			}
			if cur := a.effectiveModel(); cur != "" {
				known := false
				for _, m := range list {
					if m == cur {
						known = true
					}
				}
				if !known {
					list = append([]string{cur}, list...)
				}
			}
			a.modelOptions = list
		})
	}()
}

// switchSessionModel sets the session model and remembers it as the default
// for subsequent new sessions (REQ-010). With no open session it only updates
// the default used by the next send / 新会话.
func (a *app) switchSessionModel(m string) {
	m = strings.TrimSpace(m)
	if m == "" {
		return
	}
	a.modelMenu = false
	a.rememberDefaultModel(m)
	if a.ses == nil {
		a.errText = ""
		a.note("已设为新任务默认：" + m)
		return
	}
	a.ses.Meta.Model = m
	if !effortKnown(m, a.ses.Meta.ReasoningEffort) {
		a.ses.Meta.ReasoningEffort = ""
	}
	a.ses.Touch()
	a.refreshSessions()
	a.dropAgent()
	a.note("已切换为 " + m + "，新建会话将默认使用")
}

// rememberDefaultModel persists the model new sessions should start with.
func (a *app) rememberDefaultModel(m string) {
	m = strings.TrimSpace(m)
	if m == "" || a.cfg.Model == m {
		a.fModel = m
		return
	}
	a.cfg.Model = m
	a.fModel = m
	_ = saveConfig(a.cfg, a.cfgPath)
}

type effortLevel struct {
	id   string
	name string
}

func reasoningLevels(model string) []effortLevel {
	m := strings.ToLower(model)
	if strings.Contains(m, "reasoner") || strings.Contains(m, "v4") || strings.Contains(m, "-r1") {
		return []effortLevel{{"low", "Low"}, {"medium", "Medium"}, {"high", "High"}}
	}
	return nil
}

func effortKnown(model, id string) bool {
	if id == "" {
		return true
	}
	for _, level := range reasoningLevels(model) {
		if level.id == id {
			return true
		}
	}
	return false
}

func (a *app) sessionEffort() string {
	if a.ses == nil {
		return ""
	}
	if !effortKnown(a.effectiveModel(), a.ses.Meta.ReasoningEffort) {
		return ""
	}
	return a.ses.Meta.ReasoningEffort
}

func (a *app) effortLabel() string {
	id := a.sessionEffort()
	if id == "" {
		return ""
	}
	for _, level := range reasoningLevels(a.effectiveModel()) {
		if level.id == id {
			return level.name
		}
	}
	return ""
}

func (a *app) modelTriggerLabel() string {
	model := a.effectiveModel()
	if len(reasoningLevels(model)) == 0 {
		return "选择模型，当前 " + model
	}
	name := "Default"
	if label := a.effortLabel(); label != "" {
		name = label
	}
	return "选择模型，当前 " + model + "，推理等级 " + name
}

// effortChoice sets the session's reasoning effort; "" is the model default.
// With no open session it starts a draft in the default workspace so the
// welcome composer can set effort before the first send.
func (a *app) effortChoice(id string) {
	a.modelMenu = false
	if a.ses == nil {
		a.newDraftSession()
		if a.ses == nil {
			if a.errText == "" {
				a.errText = "无法在默认工作区创建会话"
			}
			return
		}
	}
	a.ses.Meta.ReasoningEffort = id
	a.ses.Touch()
	a.dropAgent()
}

func (a *app) fullAccessConfirm(c *ui.Context) {
	a.cmpFullAccessModal(c)
}

// decideApproval applies the permission preset (REQ-013): 仅可查看 denies
// mutating tools outright, 完全信任 auto-approves, 工作区写入 runs the
// interactive approval flow via ask.
func (a *app) decideApproval(ses *Session, toolName, args string, ask func() agent.Decision) agent.Decision {
	switch a.cfg.accessMode() {
	case "仅可查看":
		ses.AppendEvent("approval", map[string]any{"tool": toolName, "decision": "denied-readonly"})
		return agent.Deny
	case "完全权限":
		return agent.AllowOnce
	}
	if a.alwaysAllow[toolName] {
		return agent.AllowOnce
	}
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()
	if a.alwaysAllow[toolName] {
		return agent.AllowOnce
	}
	d := ask()
	if d == agent.AllowAlways {
		a.alwaysAllow[toolName] = true
		d = agent.AllowOnce
	}
	ses.AppendEvent("approval", map[string]any{"tool": toolName, "args": args, "decision": int(d)})
	return d
}

// setAccessMode persists the permission preset (REQ-013).
func (a *app) setAccessMode(m string) {
	a.cfg.AccessMode = m
	m = a.cfg.accessMode()
	a.cfg.AccessMode = m
	a.cfg.AutoApprove = m == "完全权限"
	_ = saveConfig(a.cfg, a.cfgPath)
	a.note("访问模式已切换：" + m)
}

func (a *app) requestFullAccess() {
	a.fullAck = false
	a.fullConfirm = true
}

// autoTitleAsync generates an LLM session title from the first user
// message (the original's session-title-first-prompt-llm strategy); on any
// error the ellipsis fallback title stays.
func (a *app) autoTitleAsync(first string) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return
	}
	client := llm.New(a.cfg.BaseURL, a.cfg.APIKey)
	ses := a.ses
	model := a.effectiveModel()
	go func() {
		out, err := client.Complete(context.Background(), model,
			"你为编码助手的对话生成简短中文标题：只输出标题本身，不超过 12 个字，不加引号、句号或前缀。",
			"对话的第一条用户消息：\n"+first, 24)
		if err != nil {
			return
		}
		title := strings.TrimSpace(strings.Trim(out, "\"“”''。."))
		title = strings.Join(strings.Fields(title), " ")
		if r := []rune(title); len(r) > 24 {
			title = string(r[:24])
		}
		if title == "" {
			return
		}
		a.onMain(func() {
			ses.Meta.Title = title
			ses.Touch()
			a.refreshSessions()
		})
	}()
}

// recordUsage accumulates one call's usage into today's bucket and
// persists (REQ-015). Called from agent goroutines; state changes go
// through onMain.
func (a *app) recordUsage(u llm.Usage) {
	id := ""
	if a.ses != nil {
		id = a.ses.Meta.ID
	}
	a.recordUsageFor(id, u)
}

// recordUsageFor accumulates one call into sessionID's session-wide stats
// and today's bucket. sessionID is captured when the agent is created so a
// parked session does not write into the foreground bar.
func (a *app) recordUsageFor(sessionID string, u llm.Usage) {
	a.onMain(func() {
		a.addSessionUsage(sessionID, u)
		key := todayKey()
		d := a.usageAll[key]
		if d == nil {
			d = &usageDay{}
			a.usageAll[key] = d
		}
		d.Calls++
		d.PromptTokens += u.PromptTokens
		d.CompletionTokens += u.CompletionTokens
		a.usageUpdated = time.Now()
		_ = saveUsage(a.dataDir, a.usageAll)
	})
}

// usageCard is the sidebar's daily usage summary (REQ-015), mirroring the
// original's Today / tokens / calls / cost card.
func (a *app) usageCard(c *ui.Context) {
	t := c.Theme()
	day := a.usageAll[todayKey()]
	if day == nil {
		day = &usageDay{}
	}
	ui.Column(c).Gap(4).Padding(8, 10).Radius(10).Background(t.Background).Children(func() {
		todayRow := ui.Row(c).Gap(6).AlignItems(ui.Center)
		todayRow.Children(func() {
			ui.Text(c, "Today").Bold().FontSize(11).TextColor(t.TextMuted)
			ui.Spacer(c)
			if a.cfg.UsageCollapsed {
				ui.Icon(c, icoUp).FontSize(10)
			} else {
				ui.Icon(c, icoDown).FontSize(10)
			}
		})
		if todayRow.Clicked() {
			a.cfg.UsageCollapsed = !a.cfg.UsageCollapsed
			_ = saveConfig(a.cfg, a.cfgPath)
		}
		if a.cfg.UsageCollapsed {
			return
		}
		stats := ui.Text(c, fmt.Sprintf("%s tokens · %d calls", fmtTokens(day.PromptTokens+day.CompletionTokens), day.Calls)).
			FontSize(12)
		if stats.Clicked() {
			a.setSection = "账号"
			if !a.statsLoaded && !a.statsLoading {
				go a.fetchStats()
			}
			a.openSettings()
		}
		updated := ""
		if !a.usageUpdated.IsZero() {
			updated = fmt.Sprintf(" · Updated %s", a.usageUpdated.Format("15:04"))
		}
		ui.Text(c, fmt.Sprintf("DeepSeek ¥%.2f（估算）%s", estimateCost(*day), updated)).
			FontSize(10).TextColor(t.TextMuted)
	})
}

// currentPreset resolves the session's (or default) preset.
func (a *app) currentPreset() *Preset {
	mode := a.cfg.Mode
	if a.ses != nil && a.ses.Meta.Mode != "" {
		mode = a.ses.Meta.Mode
	}
	return presetByID(a.presets, mode)
}

// ---- view ----

func (a *app) view(c *ui.Context) {
	a.viewGen++
	a.query = sanitizeSearchQuery(a.query)
	applyHarnessSelection(a.theme)
	c.SetTheme(a.theme)
	a.md.Reveal = &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1}
	a.useMarkdownCodeBlocks()
	a.dispatchShortcuts(c)
	if a.schedLastDeliver.IsZero() || time.Since(a.schedLastDeliver) >= time.Second {
		a.schedLastDeliver = time.Now()
		a.deliverDueSchedules()
	}
	if strings.HasPrefix(a.selectedID, "page:") {
		a.page = strings.TrimPrefix(a.selectedID, "page:")
	} else if a.selectedID != "" && a.loadedID != a.selectedID {
		a.loadSession(a.selectedID)
	}
	tk := theme.TokensOf(c)
	bar := c.TitleBar()
	var side ui.Element
	ui.Column(c).Fill().Background(tk.BgLayout).Radius(12).Clip().Children(func() {
		ui.Row(c).Height(max(bar.Height, 48)).Padding(0, max(bar.Right, 12), 0, max(bar.Left, 16)).
			Gap(10).AlignItems(ui.Center).DragWindow().Children(func() {
			brandMark(c, 40)
			ui.Text(c, "Cimi").Bold().FontSize(22).Label("Cimi")
		})
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			side = a.sidebar(c)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Padding(8, 8, 8, 0).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinHeight(0).Radius(tk.BorderRadiusLG).Border(1, tk.BorderSecondary).
					Background(tk.BgContainer).Clip().Children(func() {
					switch a.page {
					case "plugins":
						a.pluginsView(c)
					case "schedule":
						a.scheduleView(c)
					default:
						a.chatShell(c)
					}
				})
			})
			a.rightRail(c)
		})
	})
	a.showPendingToast(c)
	feedback.ToastHost(c, feedback.ToastHostProps{Placement: feedback.ToastTop})
	a.sidebarGrip(c, side)
	a.workspaceDialogs(c)
	a.sessionDialogs(c)
	if a.page == "settings" {
		if a.recordingID != "" && c.Shortcut(0, ui.KeyEscape) {
			a.recordingID = ""
			a.shortcutMsg = ""
		}
		open := true
		feedback.Modal(c, &open, feedback.ModalProps{Width: 900, NoFooter: true}, func() {
			ui.Column(c).Height(640).Children(func() {
				a.settingsWindowView(c)
			})
		})
		if !open {
			a.recordingID = ""
			a.shortcutMsg = ""
			a.page = "chat"
		}
	}
	a.settleStartingTerminals()
	a.settleShellMenu()
	a.settleQueueSending()
	a.settleFileUploads()
	a.settlePluginHMR()
	a.settlePet()
	a.watchPetScenes()
}

// ---- session lifecycle ----

// newSession starts a session that names no workspace (the sidebar's 新会话,
// its shortcut and /new) in the default workspace.
func (a *app) newSession() {
	ws := a.ensureDefaultWorkspace()
	if ws == "" {
		return
	}
	a.newSessionIn(ws)
}

// newDraftSession starts the session a welcome-page draft needs, in the
// workspace its workspace chip shows.
func (a *app) newDraftSession() {
	ws := a.currentWorkspace()
	if ws == "" {
		return
	}
	a.newSessionIn(ws)
}

// currentWorkspace returns the workspace new sessions use, creating and
// selecting the default workspace when no registered workspace is selected.
func (a *app) currentWorkspace() string {
	if a.hasWorkspace() && normalizeWS(a.cfg.WorkDir) != "" && !a.workspaceHidden(a.cfg.WorkDir) {
		return a.cfg.WorkDir
	}
	return a.ensureDefaultWorkspace()
}

func (a *app) newSessionIn(workspace string) {
	a.parkForeground()
	workspace = normalizeWS(workspace)
	if workspace == "" {
		a.errText = "请先选择工作区"
		return
	}
	if open := a.wsOpenFor(workspace); open != nil {
		*open = true
	}
	ses, err := a.store.New(workspace, a.cfg.Mode, "新会话")
	if err != nil {
		a.errText = "创建会话失败: " + err.Error()
		return
	}
	if model := strings.TrimSpace(a.cfg.Model); model != "" {
		ses.Meta.Model = model
		_ = ses.saveMeta()
	}
	ses.AppendEvent("session", map[string]any{"mode": ses.Meta.Mode, "workspace": ses.Meta.Workspace, "model": ses.Meta.Model})
	a.bumpSession(ses.Meta.ID, ses.Meta.Workspace)
	a.refreshSessions()
	a.selectedID = ses.Meta.ID
	a.page = "chat"
	a.loadSession(ses.Meta.ID)
}

func (a *app) loadSession(id string) {
	if a.ses != nil && a.ses.Meta.ID == id && a.loadedID == id {
		a.selectedID = id
		return
	}
	a.parkForeground()
	if a.restoreLiveRun(id) {
		a.list = ui.ListState{}
		a.pagedFromTop = false
		a.loadingOlder = false
		a.subagentMenu = false
		a.subagentFocus = 0
		a.traj = nil
		a.trajSession = ""
		a.trajSel = -1
		a.focusComposer = 2
		a.setSessionUnread(id, false)
		a.page = "chat"
		return
	}
	ses, err := a.store.Open(id)
	if err != nil {
		a.loadedID = a.selectedID
		return
	}
	if ses.Meta.ReadOnly() {
		if promoted, err := a.store.Promote(ses); err == nil {
			ses = promoted
		}
	}
	a.ses = ses
	a.msgs = nil
	a.list = ui.ListState{}
	a.nextID = 0
	a.errText = ""
	a.status = ""
	a.input = ""
	a.goal = ""
	a.goalPhase = ""
	a.goalArmed = false
	a.goalEditing = false
	a.goalID = ""
	a.goalRevision = 0
	a.goalBlocked = ""
	a.goalBlockCode = ""
	a.goalMax = 0
	a.goalRounds = 0
	a.goalRoundActive = false
	a.dropAgent()
	a.cancel = nil
	a.pending = nil
	a.asking = nil
	a.planReview = false
	a.liveTurn = nil
	a.subagentMenu = false
	a.subagentFocus = 0
	a.traj = nil
	a.trajSession = ""
	a.trajSel = -1
	a.list = ui.ListState{}
	a.pagedFromTop = false
	a.loadingOlder = false
	a.toolNames = map[string]string{}
	a.focusComposer = 2
	page, start, hasMore := ses.pageTail(chatWindowTurns)
	a.eventStart = start
	a.hasOlder = hasMore
	if ev, ok := ses.lastEventOfKind("goal", start); ok {
		a.applyEvent(&a.msgs, ev)
	}
	for _, ev := range page {
		a.applyEvent(&a.msgs, ev)
	}
	a.loadedID = id
	a.metrics = a.metricsView(id)
	a.setSessionUnread(id, false)
}

// chatWindowTurns is the resident Chat window: current turn plus the previous
// one. Harness HISTORY_PAGE_OPTIONS uses minTurns 2 and also minMessages 50;
// Cimi keeps only those two turns in memory until the user pages older history.
const chatWindowTurns = 2

// olderPageTurns is one extra user turn prepended per loadOlder / scroll-to-top.
const olderPageTurns = 1

func (a *app) applyChatEvent(msgs *[]*uiMsg, ev Event) {
	switch ev.Kind {
	case "goal", "error", "session", "approval", "compact":
		return
	}
	a.applyEvent(msgs, ev)
}

// releaseOlderChat drops paged-in history once the user is back at the bottom,
// so a long session does not keep every turn's payloads resident.
func (a *app) releaseOlderChat() {
	if a.ses == nil || a.busy || !a.pagedFromTop {
		return
	}
	page, start, hasMore := a.ses.pageTail(chatWindowTurns)
	a.msgs = nil
	a.nextID = 0
	for _, ev := range page {
		a.applyEvent(&a.msgs, ev)
	}
	a.eventStart = start
	a.hasOlder = hasMore
	a.pagedFromTop = false
	a.list = ui.ListState{}
}

// loadOlderTurns prepends the next older user turn from events.jsonl into msgs.
func (a *app) loadOlderTurns() bool {
	if a.ses == nil || !a.hasOlder || a.loadingOlder {
		return false
	}
	a.loadingOlder = true
	page, start, hasMore := a.ses.pageBefore(a.eventStart, olderPageTurns)
	if len(page) == 0 || start >= a.eventStart {
		a.hasOlder = false
		a.loadingOlder = false
		return false
	}
	var older []*uiMsg
	for _, ev := range page {
		a.applyChatEvent(&older, ev)
	}
	a.msgs = append(older, a.msgs...)
	a.eventStart = start
	a.hasOlder = hasMore
	a.pagedFromTop = true
	a.loadingOlder = false
	return true
}

func eventInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	default:
		return 0
	}
}

// applyEvent folds one trajectory event into the chat list (used both for
// replay and, via pump, for live updates).
func (a *app) applyEvent(msgs *[]*uiMsg, ev Event) {
	a.nextID++
	id := a.nextID
	switch ev.Kind {
	case "user":
		text, _ := ev.Data["text"].(string)
		sid, _ := ev.Data["schedule_id"].(string)
		sAt, _ := ev.Data["schedule_delivered_at"].(string)
		*msgs = append(*msgs, &uiMsg{
			id: id, role: "user", text: text, done: true, at: ev.Time,
			scheduleID: sid, scheduleDeliveredAt: sAt,
		})
	case "assistant":
		b, err := json.Marshal(ev.Data["message"])
		if err != nil {
			return
		}
		var m llm.Message
		if json.Unmarshal(b, &m) != nil {
			return
		}
		*msgs = append(*msgs, &uiMsg{id: id, role: "assistant", text: m.Content, reasoning: m.Reasoning, done: true, at: ev.Time})
	case "tool_start":
		name, _ := ev.Data["name"].(string)
		args, _ := ev.Data["args"].(string)
		tid, _ := ev.Data["id"].(string)
		*msgs = append(*msgs, &uiMsg{id: id, role: "tool", done: true, at: ev.Time,
			tool: &toolView{id: tid, name: name, args: args, running: true}})
	case "tool":
		tid, _ := ev.Data["id"].(string)
		name, _ := ev.Data["name"].(string)
		result, _ := ev.Data["result"].(string)
		failed, _ := ev.Data["failed"].(bool)
		merged := false
		for _, m := range *msgs {
			if m.tool != nil && m.tool.id == tid {
				m.tool.result = result
				m.tool.failed = failed
				m.tool.running = false
				if name != "" {
					m.tool.name = name
				}
				merged = true
				break
			}
		}
		if !merged {
			*msgs = append(*msgs, &uiMsg{id: id, role: "tool", done: true, at: ev.Time,
				tool: &toolView{id: tid, name: name, result: result, failed: failed}})
		}
	case "todo":
		var items []agent.TodoItem
		if b, err := json.Marshal(ev.Data["items"]); err == nil && json.Unmarshal(b, &items) == nil {
			*msgs = append(*msgs, &uiMsg{id: id, role: "todo", todos: items, done: true})
		}
	case "subagent":
		desc, _ := ev.Data["description"].(string)
		out, _ := ev.Data["output"].(string)
		*msgs = append(*msgs, &uiMsg{id: id, role: "subagent", desc: desc, text: out, done: true})
	case "goal":
		objective, _ := ev.Data["objective"].(string)
		phase, _ := ev.Data["phase"].(string)
		armed, _ := ev.Data["armed"].(bool)
		a.goal = objective
		a.goalPhase = phase
		a.goalArmed = armed
		a.goalEditing = false
		a.goalBlocked = ""
		if id, _ := ev.Data["id"].(string); id != "" {
			a.goalID = id
		}
		if rev := eventInt(ev.Data["revision"]); rev > 0 {
			a.goalRevision = rev
		}
		if max := eventInt(ev.Data["maxGoalRounds"]); max > 0 {
			a.goalMax = max
		}
		if _, ok := ev.Data["roundsStarted"]; ok {
			a.goalRounds = eventInt(ev.Data["roundsStarted"])
		}
		if reason, ok := ev.Data["blockedReason"].(map[string]any); ok {
			a.goalBlocked, _ = reason["message"].(string)
			a.goalBlockCode, _ = reason["code"].(string)
		}
	case "feedback":
		ordinal := eventInt(ev.Data["assistant"])
		rating, _ := ev.Data["rating"].(string)
		if ordinal <= 0 {
			break
		}
		n := 0
		for _, msg := range *msgs {
			if msg.role == "assistant" && msg.done {
				n++
				if n == ordinal {
					msg.feedback = rating
					break
				}
			}
		}
	case "error":
		text, _ := ev.Data["text"].(string)
		if isCanceled(errors.New(text)) {
			markStopped(msgs, id)
			break
		}
		a.errText = text
	case "stopped":
		markStopped(msgs, id)
	case "note":
		text, _ := ev.Data["text"].(string)
		*msgs = append(*msgs, &uiMsg{id: id, role: "assistant", text: text, done: true, at: ev.Time})
	}
}

// markStopped flags the turn's trailing assistant message as canceled, adding
// one when the turn ended on a tool card.
func markStopped(msgs *[]*uiMsg, id int) {
	if n := len(*msgs); n > 0 && (*msgs)[n-1].role == "assistant" {
		(*msgs)[n-1].stopped = true
		(*msgs)[n-1].done = true
		return
	}
	*msgs = append(*msgs, &uiMsg{id: id, role: "assistant", stopped: true, done: true})
}

func (a *app) deleteSession() {
	if a.ses == nil {
		return
	}
	if a.busy {
		a.stop()
	}
	_ = a.ses.Delete()
	a.refreshSessions()
	a.ses = nil
	a.msgs = nil
	a.eventStart = 0
	a.hasOlder = false
	a.pagedFromTop = false
	a.selectedID = ""
	a.loadedID = ""
	a.page = "chat"
}

func (a *app) stopAndArchive() {
	id := a.archiveStopID
	if id == "" {
		return
	}
	a.archiveStopID = ""
	a.removeSession(id, a.viewingSession(id))
}

func (a *app) sessionHasCompletedTurn(ses *Session) bool {
	if ses == nil {
		return false
	}
	if a.loadedID == ses.Meta.ID {
		for _, m := range a.msgs {
			if m.role == "assistant" && m.done && strings.TrimSpace(m.text) != "" {
				return true
			}
		}
		return false
	}
	marks := ses.eventMarks()
	for i := len(marks) - 1; i >= 0; i-- {
		if marks[i].kind != "assistant" {
			continue
		}
		evs := ses.eventsRange(i, i+1)
		if len(evs) != 1 {
			continue
		}
		for _, part := range snippetCandidates(evs[0].Data) {
			if strings.TrimSpace(part) != "" {
				return true
			}
		}
	}
	return false
}

func (a *app) forkSession() {
	if a.ses == nil {
		return
	}
	if !a.sessionHasCompletedTurn(a.ses) {
		a.errText = "当前会话没有已结束的轮次"
		return
	}
	dst, err := a.store.Fork(a.ses)
	if err != nil {
		a.errText = "无法分叉会话，请重试"
		return
	}
	if strings.TrimSpace(a.ses.Meta.Title) == "" {
		dst.Meta.Title = "未命名 (fork)"
		_ = dst.saveMeta()
	}
	a.errText = ""
	a.refreshSessions()
	a.selectedID = dst.Meta.ID
	a.page = "chat"
}

// promoteCMHSession turns an open cmh mirror into an owned session in place
// so the next turn appends to Cimi's Trajectory and never to the cmh log.
func (a *app) promoteCMHSession() bool {
	if a.ses == nil || !a.ses.Meta.ReadOnly() {
		return true
	}
	dst, err := a.store.Promote(a.ses)
	if err != nil {
		a.errText = "无法续聊同步会话: " + err.Error()
		return false
	}
	a.ses = dst
	a.refreshSessions()
	return true
}

func (a *app) send() {
	text := strings.TrimSpace(a.input)
	if text == "" || a.busy {
		return
	}
	if a.currentWorkspace() == "" {
		return
	}
	args, tokened := goalArgs(text)
	if a.composeMode == "goal" || tokened {
		if !a.promoteCMHSession() {
			return
		}
		if tokened {
			text = args
		}
		if text == "" {
			a.errText = "请输入目标内容"
			a.focusComposer = 2
			return
		}
		a.applyGoalCommand(text)
		a.input = ""
		a.composeMode = ""
		a.focusComposer = 2
		return
	}
	if a.composeMode == "feedback" {
		a.input = ""
		a.composeMode = ""
		a.focusComposer = 2
		if a.ses == nil {
			a.newDraftSession()
		}
		a.openSessionFeedback(text)
		return
	}
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		a.errText = "尚未设置 API Key，请到「设置」填写"
		a.selectedID = "page:settings"
		return
	}
	if a.draftUploading() {
		a.errText = "文件还在上传，请等待上传完成后发送"
		return
	}
	if a.draftHasFailedFile() {
		a.errText = "上传失败，点击重试"
		return
	}
	if strings.HasPrefix(text, "/") {
		name := slashCommandName(text)
		if sk, ok := a.lookupSkill(name); ok {
			a.pendingSkill = sk.Name
			text = slashCommandRest(text)
		} else if slashKnown(name) {
			if len(a.pendingFiles) > 0 && slashRejectsAttachments(text) {
				a.errText = "/" + name + " 不接受附件，请先移除附件"
				return
			}
			a.command(text)
			return
		}
	}
	if !a.promoteCMHSession() {
		return
	}
	if a.ses == nil {
		a.newDraftSession()
		if a.ses == nil {
			if a.errText == "" {
				a.errText = "无法在默认工作区创建会话"
			}
			return
		}
	}

	displayText := text
	modelText := text
	if a.pendingSkill != "" {
		skName := a.pendingSkill
		a.pendingSkill = ""
		displayText = "/" + skName
		if text != "" {
			displayText += " " + text
		}
		if body, failed := a.skillControl("run", skName); !failed {
			modelText = body
			if text != "" {
				modelText += "\n\n" + text
			} else {
				modelText += "\n\n请按照上述技能指令开始执行。"
			}
		}
	}

	a.input = ""
	a.focusComposer = 2 // keep typing the next message after 发送
	a.errText = ""
	names := make([]string, 0, len(a.pendingFiles))
	var images []sentImage
	for _, f := range a.pendingFiles {
		names = append(names, f.Name)
		if f.IsImage && len(f.Data) > 0 {
			images = append(images, sentImage{name: f.Name, data: append([]byte(nil), f.Data...)})
		}
	}
	evData := map[string]any{"text": displayText}
	if len(names) > 0 {
		evData["attachments"] = names
	}
	var schedID, schedAt string
	if a.pendingSchedID != "" {
		schedID, schedAt = a.pendingSchedID, a.pendingSchedAt
		evData["schedule_id"] = schedID
		evData["schedule_delivered_at"] = schedAt
		a.pendingSchedID, a.pendingSchedAt = "", ""
	}
	if !a.sendingGoalRound {
		a.goalRoundActive = false
	}
	a.ses.AppendEvent("user", evData)
	a.bumpSession(a.ses.Meta.ID, a.ses.Meta.Workspace)
	if a.ses.Meta.Title == "新会话" {
		a.ses.Retitle(cimui.Ellipsis(displayText, 24))
		a.refreshSessions()
		a.autoTitleAsync(displayText)
	}
	a.nextID++
	a.msgs = append(a.msgs, &uiMsg{
		id: a.nextID, role: "user", text: displayText, files: names, images: images, done: true, at: time.Now(),
		scheduleID: schedID, scheduleDeliveredAt: schedAt,
	})
	a.nextID++
	reply := &uiMsg{id: a.nextID, role: "assistant", at: time.Now()}
	a.msgs = append(a.msgs, reply)
	a.liveTurn = &liveTurn{cur: reply}
	a.touchPetActivity()
	a.busy = true
	a.status = "思考中…"

	userMsg := a.buildUserMessage(modelText)
	a.pendingFiles = nil

	if a.ag == nil {
		a.ag = a.newAgentFor(a.ses)
	}
	a.ag.CompactAt = a.compactTokenLimit()

	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel

	p := a.pump
	if p == nil {
		p = newPump(a.win)
		a.pump = p
	}
	ses := a.ses
	runID := ses.Meta.ID
	runAg := a.ag
	cbs := agent.Callbacks{
		OnContent: func(d string) {
			p.add(func() {
				msgs, nextID, turn, _, _, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				stepTurn(msgs, nextID, turn).text += d
			})
		},
		OnReasoning: func(d string) {
			p.add(func() {
				msgs, nextID, turn, _, _, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				stepTurn(msgs, nextID, turn).reasoning += d
			})
		},
		OnToolStart: func(id, name, args string) {
			p.add(func() {
				msgs, nextID, turn, _, _, _, fg, ok := a.bindRun(runID)
				if !ok {
					return
				}
				if fg {
					a.toolNames[id] = name
					a.approvalToolID = id
				} else if lr := a.liveRuns[runID]; lr != nil {
					if lr.toolNames == nil {
						lr.toolNames = map[string]string{}
					}
					lr.toolNames[id] = name
					lr.approvalToolID = id
				}
				closeTurn(msgs, turn)
				*nextID++
				*msgs = append(*msgs, &uiMsg{
					id:   *nextID,
					role: "tool",
					done: true,
					at:   time.Now(),
					tool: &toolView{id: id, name: name, args: args, running: true, open: true},
				})
			})
			ses.AppendEvent("tool_start", map[string]any{"id": id, "name": name, "args": args})
		},
		OnPTCStep: func(name, args, result string, failed bool) {
			p.add(func() {
				msgs, nextID, _, _, _, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				*nextID++
				*msgs = append(*msgs, &uiMsg{
					id:   *nextID,
					role: "tool",
					done: true,
					at:   time.Now(),
					tool: &toolView{name: name, args: args, result: result, failed: failed},
				})
				if name == "write_file" || name == "edit_file" {
					_, path, _ := toolSummary(&toolView{name: name, args: args})
					a.refreshTextTab(path)
				}
			})
			ses.AppendEvent("tool", map[string]any{"name": name, "args": args, "result": result, "failed": failed, "nested": true})
		},
		OnToolEnd: func(id, result string, failed bool) {
			if failed && ctx.Err() != nil {
				result = "用户已取消"
			}
			p.add(func() {
				msgs, _, _, _, _, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				for _, m := range *msgs {
					if m.tool != nil && m.tool.id == id {
						m.tool.result = result
						m.tool.running = false
						m.tool.failed = failed
						m.tool.open = false
						if m.tool.name == "write_file" || m.tool.name == "edit_file" {
							_, path, _ := toolSummary(m.tool)
							a.refreshTextTab(path)
						}
					}
				}
			})
			toolName := ""
			if a.loadedID == runID {
				toolName = a.toolNames[id]
			} else if lr := a.liveRuns[runID]; lr != nil {
				toolName = lr.toolNames[id]
			}
			ses.AppendEvent("tool", map[string]any{"id": id, "name": toolName, "result": result, "failed": failed})
		},
		OnStatus: func(s string) {
			p.add(func() {
				if _, _, _, _, setStatus, _, _, ok := a.bindRun(runID); ok {
					setStatus(s)
				}
			})
		},
		OnRefreshTools: func() {
			a.mountMCPTools(runAg)
		},
		OnCompacted: func(summary string) {
			p.add(func() { a.publishCompact(runID, ses, runAg, summary) })
		},
		OnApproval: func(toolName, args string) agent.Decision {
			return a.decideApproval(ses, toolName, args, func() agent.Decision {
				ch := make(chan agent.Decision, 1)
				p.add(func() {
					ap := &pendingApproval{tool: toolName, args: args, ch: ch}
					if a.loadedID == runID {
						ap.id = a.approvalToolID
						a.pending = ap
					} else if lr := a.liveRuns[runID]; lr != nil {
						ap.id = lr.approvalToolID
						lr.pending = ap
					}
				})
				d := <-ch
				p.add(func() {
					if a.loadedID == runID {
						a.pending = nil
					} else if lr := a.liveRuns[runID]; lr != nil {
						lr.pending = nil
					}
				})
				return d
			})
		},
		OnQuestion: func(args string) (string, bool) {
			q, err := parseQuestion(args)
			if err != nil {
				return "error: 参数不是合法 JSON: " + err.Error(), true
			}
			if len(q.items) == 0 {
				return "error: 请先完成这道问题。", true
			}
			ch := make(chan questionResult, 1)
			q.ch = ch
			p.add(func() {
				if a.loadedID == runID {
					a.asking = q
				} else if lr := a.liveRuns[runID]; lr != nil {
					lr.asking = q
				}
			})
			res := <-ch
			p.add(func() {
				if a.loadedID == runID {
					a.asking = nil
				} else if lr := a.liveRuns[runID]; lr != nil {
					lr.asking = nil
				}
			})
			return res.text, res.failed
		},
		OnGoal: func(name, args string) (string, bool) {
			type goalResult struct {
				text   string
				failed bool
			}
			ch := make(chan goalResult, 1)
			p.add(func() {
				text, failed := a.applyGoalTool(name, args)
				ch <- goalResult{text, failed}
			})
			res := <-ch
			return res.text, res.failed
		},
		OnPlanReview: func(plan string) (bool, string) {
			ch := make(chan planDecision, 1)
			p.add(func() {
				if a.loadedID == runID {
					a.planText = plan
					a.planReview = true
					a.planWait = ch
				} else if lr := a.liveRuns[runID]; lr != nil {
					lr.planText = plan
					lr.planReview = true
					lr.planWait = ch
				}
			})
			d := <-ch
			p.add(func() {
				if a.loadedID == runID {
					a.planReview = false
					if d.approved {
						a.planOn = false
					}
					if a.ag != nil {
						a.ag.PlanMode = a.planOn
					}
				} else if lr := a.liveRuns[runID]; lr != nil {
					lr.planReview = false
					if lr.ag != nil {
						lr.ag.PlanMode = a.planOn && !d.approved
					}
				}
			})
			return d.approved, d.feedback
		},
		OnTodo: func(items []agent.TodoItem) {
			p.add(func() {
				msgs, nextID, _, _, _, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				*nextID++
				*msgs = append(*msgs, &uiMsg{id: *nextID, role: "todo", todos: items, done: true})
			})
			b, _ := json.Marshal(items)
			var raw []map[string]any
			_ = json.Unmarshal(b, &raw)
			ses.AppendEvent("todo", map[string]any{"items": raw})
		},
		OnSubagentStart: func(desc string) {
			p.add(func() {
				msgs, nextID, _, _, setStatus, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				*nextID++
				*msgs = append(*msgs, &uiMsg{id: *nextID, role: "subagent", desc: desc, done: false, at: time.Now()})
				setStatus("1 个子智能体，正在运行")
			})
		},
		OnSubagentStep: func(desc, id, name, args, result string, failed, start bool) {
			p.add(func() {
				msgs, nextID, _, _, _, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				var owner *uiMsg
				for i := len(*msgs) - 1; i >= 0; i-- {
					if (*msgs)[i].role == "subagent" && (*msgs)[i].desc == desc && !(*msgs)[i].done {
						owner = (*msgs)[i]
						break
					}
				}
				if owner == nil {
					return
				}
				if start && id != "" {
					*nextID++
					*msgs = append(*msgs, &uiMsg{
						id: *nextID, role: "tool", parent: owner.id, done: true, at: time.Now(),
						tool: &toolView{id: id, name: name, args: args, running: true},
					})
					return
				}
				if start {
					*nextID++
					*msgs = append(*msgs, &uiMsg{
						id: *nextID, role: "tool", parent: owner.id, done: true, at: time.Now(),
						tool: &toolView{name: name, args: args, result: result, failed: failed},
					})
					return
				}
				for _, row := range *msgs {
					if row.parent == owner.id && row.tool != nil && row.tool.id == id {
						row.tool.result = result
						row.tool.failed = failed
						row.tool.running = false
					}
				}
			})
		},
		OnSubagentEnd: func(desc, output string) {
			p.add(func() {
				msgs, nextID, _, _, setStatus, _, _, ok := a.bindRun(runID)
				if !ok {
					return
				}
				for i := len(*msgs) - 1; i >= 0; i-- {
					m := (*msgs)[i]
					if m.role == "subagent" && !m.done && m.desc == desc {
						m.text = output
						m.done = true
						setStatus("思考中…")
						return
					}
				}
				*nextID++
				*msgs = append(*msgs, &uiMsg{id: *nextID, role: "subagent", desc: desc, text: output, done: true})
				setStatus("思考中…")
			})
			ses.AppendEvent("subagent", map[string]any{"description": desc, "output": output})
		},
		OnAssistantMessage: func(m llm.Message) {
			b, _ := json.Marshal(m)
			var raw map[string]any
			_ = json.Unmarshal(b, &raw)
			ses.AppendEvent("assistant", map[string]any{"message": raw})
		},
		OnDone: func(err error) {
			p.stop()
			a.onMain(func() {
				msgs, nextID, turn, setBusy, setStatus, setErr, foreground, ok := a.bindRun(runID)
				if !ok {
					return
				}
				setBusy(false)
				setStatus("")
				if foreground {
					a.cancel = nil
					a.liveTurn = nil
				} else if lr := a.liveRuns[runID]; lr != nil {
					lr.cancel = nil
					lr.turn = nil
				}
				canceled := isCanceled(err) || err != nil && ctx.Err() != nil
				last := stepTurn(msgs, nextID, turn)
				if turn != nil && *turn != nil {
					last = (*turn).cur
					if canceled {
						last = stepTurn(msgs, nextID, turn)
					}
				}
				if last != nil {
					last.done = true
					last.reasoningOpen = false
					if canceled {
						last.stopped = true
					}
				}
				if canceled {
					ses.AppendEvent("stopped", nil)
				} else if err != nil {
					setErr(err.Error())
					ses.AppendEvent("error", map[string]any{"text": err.Error()})
					if foreground {
						a.petTrigger("error")
					}
				} else if foreground {
					unfocused := a.win != nil && !a.win.IsDestroyed() && !a.win.IsFocused()
					if unfocused {
						a.petTrigger("new_message")
					} else {
						a.petTrigger("task_done")
					}
				}
				if !canceled {
					viewing := a.selectedID == ses.Meta.ID && (a.win == nil || a.win.IsDestroyed() || a.win.IsFocused())
					a.setSessionUnread(ses.Meta.ID, !viewing)
				}
				ag := runAg
				if foreground && a.ag != nil {
					ag = a.ag
				} else if lr := a.liveRuns[runID]; lr != nil && lr.ag != nil {
					ag = lr.ag
				}
				if ag != nil {
					ses.SaveHistory(ag.History)
					if !canceled && err == nil {
						a.startDream(ses.Meta.Workspace, ag.History)
					}
				}
				ses.Touch()
				a.refreshSessions()
				if !foreground {
					if lr := a.liveRuns[runID]; lr != nil && !lr.busy {
						delete(a.liveRuns, runID)
					}
					return
				}
				if foreground && a.followupText != "" && a.followupSession == ses.Meta.ID {
					a.input = a.followupText
					a.followupText = ""
					a.followupSession = ""
					a.send()
					return
				}
				if len(a.sendQueue) > 0 {
					next := a.sendQueue[0]
					a.sendQueue = a.sendQueue[1:]
					a.input = next.text
					a.pendingFiles = a.pendingFiles[:0]
					for _, file := range next.files {
						a.pendingFiles = append(a.pendingFiles, file.pendingAttachment)
					}
					if strings.TrimSpace(next.text) != "" {
						a.send()
					}
					return
				}
				a.drainScheduleAgentQueue()
				if err == nil && a.maybeAutoCompact() {
					return
				}
				if canceled && a.goalRoundActive && a.goalPhase == "active" && a.goalArmed {
					a.setGoal(a.goal, "paused", false)
					return
				}
				if err == nil {
					a.driveGoalRound()
				}
			})
		},
	}
	go a.ag.RunMessage(ctx, userMsg, cbs)
}

// isCanceled reports whether a run ended because the user stopped it: the
// agent's 已停止, or a context cancellation surfacing from a request or tool.
func isCanceled(err error) bool {
	return err != nil && (err.Error() == "已停止" || errors.Is(err, context.Canceled) || strings.Contains(err.Error(), context.Canceled.Error()))
}

// dropAgent discards the session agent, releasing its persistent shell.
func (a *app) dropAgent() {
	if a.ag != nil {
		if a.ag.Shell != nil {
			a.ag.Shell.Close()
		}
		a.ag = nil
	}
}

// currentSkills resolves the skill list for the active session's workspace
// using the same roots as cmh (project .dsh/.agents and user ~/.cmh/~/.agents).
func (a *app) currentSkills() []Skill {
	ws := a.cfg.WorkDir
	if a.ses != nil && a.ses.Meta.Workspace != "" {
		ws = a.ses.Meta.Workspace
	}
	home := a.cmhHome
	if home == "" {
		home = cmhHome()
	}
	agents := agentsHome()
	key := home + "\n" + agents + "\n" + ws
	if key == a.skillCacheKey && time.Since(a.skillCacheAt) < 5*time.Second {
		return a.skillCache
	}
	skills := discoverSkills(home, agents, ws)
	a.skillCacheKey, a.skillCacheAt, a.skillCache = key, time.Now(), skills
	return skills
}

// skillControl backs the agent's skill tool (REQ-003): list the discovered
// SKILL.md packs or run one to load its instructions.
func (a *app) skillControl(action, name string) (string, bool) {
	skills := a.currentSkills()
	switch action {
	case "list":
		if len(skills) == 0 {
			return "(没有已安装的技能；把技能放到 ~/.cmh/skills/<名称>/SKILL.md、~/.agents/skills/<名称>/SKILL.md、工作区/.dsh/skills/ 或 工作区/.agents/skills/)", false
		}
		var b strings.Builder
		for _, s := range skills {
			fmt.Fprintf(&b, "- %s（%s）— %s\n", s.Name, s.Source, s.Description)
		}
		return strings.TrimRight(b.String(), "\n"), false
	case "run":
		for _, s := range skills {
			if s.Name == name || s.ID == name {
				return "【技能：" + s.Name + "（" + s.Source + "）】请严格按以下指令执行：\n\n" + s.Body, false
			}
		}
		return "error: 未知技能 " + name + "；用 action=list 查看全部", true
	default:
		return "error: 未知 action " + action + "（可选 list / run）", true
	}
}

func (a *app) newAgentFor(ses *Session) *agent.Agent {
	ag := &agent.Agent{
		Client:          llm.New(a.cfg.BaseURL, a.cfg.APIKey),
		Model:           a.effectiveModel(),
		Temperature:     a.cfg.Temperature,
		MaxTokens:       a.cfg.MaxTokens,
		ReasoningEffort: a.sessionEffort(),
		WorkDir:         ses.Meta.Workspace,
		PlanMode:        a.planOn,
		CompactAt:       a.compactTokenLimit(),
	}
	sid := ses.Meta.ID
	ag.Client.OnUsage = func(u llm.Usage) { a.recordUsageFor(sid, u) }
	a.bindSessionAgent(ag, ses)
	if h := ses.LoadHistory(); len(h) > 0 {
		ag.History = h
	}
	return ag
}

// mountMCPTools attaches the current MCP servers to ag. A server written
// into mcp.json during a turn is visible on the next model request.
func (a *app) mountMCPTools(ag *agent.Agent) {
	if ag == nil || a.mcp == nil {
		return
	}
	var specs []llm.ToolSpec
	var runners map[string]func(ctx context.Context, argsJSON string) (string, bool)
	var mutating map[string]bool
	var errs []string
	cfgPath := mcpConfigPath(a.dataDir)
	if a.enabledTool("mcp") {
		specs, runners, mutating, errs = a.mcp.collectSpecs(a)
		ag.NoteMCP(cfgPath, specs, errs)
	} else {
		ag.NoteMCP(cfgPath, nil, nil)
	}
	ag.ReplaceMCP(specs, runners, mutating)
}

// bindSessionAgent remounts the live toolset, package specs, MCP tools, and
// plugin/skill managers onto an existing agent without dropping History.
func (a *app) bindSessionAgent(ag *agent.Agent, ses *Session) {
	preset := presetByID(a.presets, ses.Meta.Mode)
	var names []string
	for _, n := range preset.Tools {
		if a.enabledTool(n) {
			names = append(names, n)
		}
	}
	specs := tools.SpecsFor(names)
	for _, n := range preset.Tools {
		if n == "run_code" {
			specs = append(specs, agent.RunCodeSpec())
		}
	}
	prompt := applyCwdTemplate(preset.SystemPrompt, ses.Meta.Workspace, a.dataDir)
	if a.enabledTool("instructions") {
		if instr := loadWorkspaceInstructions(ses.Meta.Workspace); instr != "" {
			prompt += "\n\n" + instr
		}
	}
	prompt += appConfigGuide(a.dataDir, a.cmhHome, agentsHome(), ses.Meta.Workspace)
	prompt += memoryPrompt(a.dataDir, ses.Meta.Workspace)
	ag.SystemPrompt = prompt
	ag.WorkDir = ses.Meta.Workspace
	ag.PlanMode = a.planOn
	ag.Specs = specs

	hasBash := false
	for _, n := range preset.Tools {
		if n == "bash" {
			hasBash = true
		}
	}
	needShell := tools.ShellToolName() == "bash" && (preset.PersistentShell || (hasBash && a.enabledTool("bash") && a.experimentalOn("persistent_terminals")))
	if needShell {
		if ag.Shell == nil {
			ag.Shell = tools.NewPersistentShell(ses.Meta.Workspace)
		}
	} else if ag.Shell != nil && !a.busy {
		ag.Shell.Close()
		ag.Shell = nil
	}

	var pkgSpecs []llm.ToolSpec
	runners := map[string]func(ctx context.Context, argsJSON string) (string, bool){}
	mutating := map[string]bool{}
	workdir := ses.Meta.Workspace
	shell := ag.Shell
	for _, pkg := range a.pkgCache {
		for _, tl := range pkg.Tools {
			if !a.cfg.packageChildOn(pkg.ID, tl.Name) {
				continue
			}
			tool := tl
			scriptPath := filepath.Join(pluginsRoot(a.dataDir), pkg.ID, tool.Script)
			runners[tool.Name] = func(ctx context.Context, argsJSON string) (string, bool) {
				b, rerr := os.ReadFile(scriptPath) //nolint:gosec
				if rerr != nil {
					return "error: 读取插件脚本失败: " + rerr.Error(), true
				}
				return agent.RunPackageTool(ctx, string(b), argsJSON, workdir, func(nm, aj string) (string, bool) {
					if nm == "bash" && shell != nil {
						return shell.Run(ctx, aj)
					}
					bt := tools.ByName(nm)
					if bt == nil {
						return "error: unknown tool " + nm, true
					}
					return bt.Run(ctx, aj, workdir)
				})
			}
			mutating[tool.Name] = tool.Mutating
			pkgSpecs = append(pkgSpecs, llm.ToolSpec{
				Type: "function",
				Function: llm.ToolDef{
					Name: tool.Name,
					Description: fmt.Sprintf("[插件包 %s v%s] %s",
						pkg.Name, pkg.Version, tool.Description),
					Parameters: map[string]any{"type": "object"},
				},
			})
		}
	}
	ag.PackageSpecs = pkgSpecs
	ag.PackageTools = runners
	ag.MutatingTools = mutating
	if presetHasTool(preset, "schedule") {
		if schedSpecs := a.mountScheduleTools(runners, mutating, ses.Meta.ID); len(schedSpecs) > 0 {
			ag.PackageSpecs = append(ag.PackageSpecs, schedSpecs...)
			ag.PackageTools = runners
			ag.MutatingTools = mutating
		}
	}
	a.mountMCPTools(ag)
	if preset.CanManagePlugins && a.enabledTool("plugins") {
		ag.PluginTool = a.pluginControl
	} else {
		ag.PluginTool = nil
	}
	ag.MemoryTool = a.memoryTool
	ag.SkillTool = nil
	for _, n := range preset.Tools {
		if n == "skill" && a.enabledTool("skill") {
			ag.SkillTool = a.skillControl
		}
	}
	ag.PluginEnabled = a.enabledTool
	ag.Subagent = func() *agent.Agent {
		child := *ag
		child.Depth = ag.Depth + 1
		child.History = nil
		child.Subagent = nil
		return &child
	}
}

// lookupSkill finds an installed skill by name or id.
func (a *app) lookupSkill(name string) (Skill, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Skill{}, false
	}
	for _, s := range a.currentSkills() {
		if s.Name == name || s.ID == name {
			return s, true
		}
	}
	return Skill{}, false
}

// slashCommandRest is the text after the first /token on a slash line.
func slashCommandRest(text string) string {
	t := strings.TrimSpace(text)
	parts := strings.Fields(t)
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(t, parts[0]))
}

// slashCommandName is the first token of a slash line, without the leading slash.
func slashCommandName(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return strings.TrimPrefix(fields[0], "/")
}

// slashKnown reports whether the token is a built-in slash command.
// Anything else is ordinary message text.
func slashKnown(name string) bool {
	switch name {
	case "help", "new", "fork", "trajectory", "compact", "mode", "cwd", "export", "model":
		return true
	default:
		return false
	}
}

// slashRejectsAttachments reports whether this known slash command refuses a
// draft that still has attachments. Commands that do not opt in never submit.
func slashRejectsAttachments(text string) bool {
	switch slashCommandName(text) {
	case "help", "new", "fork", "trajectory", "compact", "mode", "cwd", "export", "model":
		return true
	default:
		return false
	}
}

func (a *app) command(text string) {
	parts := strings.Fields(text)
	switch parts[0] {
	case "/help":
		a.input = ""
		a.note("可用命令：/new 新会话 · /compact 压缩历史 · /fork 分叉会话 · /mode <标准|PTC|极简|创造|…> 设新任务默认模式 · /cwd <目录> 切换工作区 · /trajectory 打开轨迹 · /help 本帮助")
	case "/new":
		a.input = ""
		a.newSession()
	case "/fork":
		a.input = ""
		a.forkSession()
	case "/trajectory":
		a.input = ""
		a.selectedID = "page:trajectory"
	case "/compact":
		a.input = ""
		a.compact()
	case "/mode":
		a.input = ""
		if len(parts) < 2 {
			a.errText = "用法：/mode <名称>，可选：" + strings.Join(presetLabels(a.presets), " / ")
			return
		}
		a.switchMode(strings.Join(parts[1:], " "))
	case "/cwd":
		a.input = ""
		if len(parts) < 2 {
			a.errText = "用法：/cwd <目录>"
			return
		}
		if err := a.addWorkspace(parts[1]); err != nil {
			a.errText = err.Error()
			return
		}
		if a.ses != nil {
			a.ses.Meta.Workspace = a.cfg.WorkDir
			a.ses.Touch()
			a.dropAgent()
		}
		a.refreshSessions()
		a.note("工作区已切换：" + a.cfg.WorkDir)
	case "/export":
		a.input = ""
		if len(parts) > 1 {
			a.errText = "无法启动 Session 导出。"
			return
		}
		a.exportSession()
	case "/model":
		a.input = ""
		if len(parts) < 2 {
			a.errText = "用法：/model <模型名>（当前生效：" + a.effectiveModel() + "，全局默认：" + a.cfg.Model + "）"
			return
		}
		a.switchSessionModel(strings.Join(parts[1:], " "))
	default:
		a.errText = "未知命令 " + parts[0] + "，/help 查看帮助"
	}
}

func (a *app) note(text string) {
	a.nextID++
	a.msgs = append(a.msgs, &uiMsg{id: a.nextID, role: "assistant", text: text, done: true})
	if a.ses != nil {
		a.ses.AppendEvent("note", map[string]any{"text": text})
	}
}

func (a *app) switchMode(label string) {
	p := labelToPreset(a.presets, label)
	a.cfg.Mode = p.ID
	_ = saveConfig(a.cfg, a.cfgPath)
	if a.ses != nil {
		a.note("已设为新任务默认：" + p.Label + "（当前会话模式不变）")
		return
	}
	a.note("已设为新任务默认：" + p.Label)
}

// compactTokenLimit is the estimated prompt size that starts compaction.
func (a *app) compactTokenLimit() int {
	pct := 70
	if a.cfg != nil {
		pct = a.cfg.compactAtPercent()
	}
	return modelContextTokens(a.effectiveModel()) * pct / 100
}

// publishCompact stores the summary and shows it above the live reply.
func (a *app) publishCompact(runID string, ses *Session, ag *agent.Agent, summary string) {
	if ses != nil && ag != nil {
		ses.SaveHistory(ag.History)
		ses.AppendEvent("compact", map[string]any{"summary": cimui.Ellipsis(summary, 400)})
	}
	text := "历史已压缩：" + cimui.Ellipsis(summary, 60)
	if ses != nil {
		ses.AppendEvent("note", map[string]any{"text": text})
	}
	msgs, nextID, turn, _, _, _, _, ok := a.bindRun(runID)
	if !ok {
		return
	}
	*nextID++
	note := &uiMsg{id: *nextID, role: "assistant", text: text, done: true}
	if turn != nil && *turn != nil && (*turn).cur != nil {
		cur := (*turn).cur
		for i, m := range *msgs {
			if m == cur {
				*msgs = append((*msgs)[:i], append([]*uiMsg{note}, (*msgs)[i:]...)...)
				return
			}
		}
	}
	*msgs = append(*msgs, note)
	if a.loadedID == runID && a.metrics.have {
		a.metrics.promptTokens = (len(summary)+1)/2 + 32
	}
}

// maybeAutoCompact starts compaction when the latest prompt fills the
// configured share of the model context. It reports whether a compact started.
func (a *app) maybeAutoCompact() bool {
	if a.cfg == nil || a.busy || a.ag == nil || len(a.ag.History) < 4 {
		return false
	}
	pct, ok := a.metrics.contextPercent(a.effectiveModel())
	if !ok || pct < a.cfg.compactAtPercent() {
		return false
	}
	a.compact()
	return a.busy
}

// compact summarizes the history with the model and replaces it.
func (a *app) compact() {
	if a.busy || a.ag == nil || len(a.ag.History) == 0 {
		a.errText = "没有可压缩的历史"
		return
	}
	a.busy = true
	a.status = "压缩历史中…"
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	ag := a.ag
	p := a.pump
	ses := a.ses
	go func() {
		err := ag.CompactNow(ctx, agent.Callbacks{})
		p.stop()
		a.onMain(func() {
			a.busy = false
			a.cancel = nil
			a.status = ""
			if err != nil {
				a.errText = "压缩失败: " + err.Error()
				return
			}
			summary := ""
			if len(ag.History) > 0 {
				summary = strings.TrimPrefix(ag.History[0].Content, "[历史已压缩] 之前对话的摘要：\n")
			}
			a.publishCompact(ses.Meta.ID, ses, ag, summary)
		})
	}()
}
