package main

import (
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"mygo-harness/internal/llm"
)

// ---- send / stop / compact / commands ----

func (a *app) stop() {
	if a.cancel != nil {
		a.status = "正在停止…"
		a.cancel()
	}
}

// forceStop cancels the turn and kills the persistent shell, so a command
// that ignored the first stop still ends.
func (a *app) forceStop() {
	a.stop()
	if a.ag != nil && a.ag.Shell != nil {
		_ = a.ag.Shell.Close()
		a.ag.Shell = nil
	}
	a.status = "已强制停止"
}

// interruptAndSend stops the running turn and sends the composer text as a new turn.
func (a *app) interruptAndSend() {
	text := strings.TrimSpace(a.input)
	if text == "" {
		return
	}
	if !a.busy || a.ses == nil {
		a.send()
		return
	}
	a.followupText = text
	a.followupSession = a.ses.Meta.ID
	a.input = ""
	a.stop()
}

func (a *app) steer(text string) {
	a.steerText(text, true)
}

func (a *app) steerText(text string, clearInput bool) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if !a.busy || a.ag == nil {
		a.errText = "仅运行中可插话发送"
		return false
	}
	a.errText = ""
	a.ag.Steer(text)
	if clearInput {
		a.input = ""
	}
	if a.ses != nil {
		a.ses.AppendEvent("user", map[string]any{"text": text, "steer": true})
	}
	a.nextID++
	a.msgs = append(a.msgs, &uiMsg{id: a.nextID, role: "user", text: text, done: true, at: time.Now()})
	return true
}

// enqueueDraft parks the current composer text and attachments until the
// running turn finishes.
func (a *app) enqueueDraft(text string) {
	text = strings.TrimSpace(text)
	if text == "" && len(a.pendingFiles) == 0 {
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
	msg := queuedMessage{text: text, sending: true, admitGen: a.viewGen}
	for _, file := range a.pendingFiles {
		copyFile := file
		if len(file.Data) > 0 {
			copyFile.Data = append([]byte(nil), file.Data...)
		}
		msg.files = append(msg.files, &queuedFile{pendingAttachment: copyFile})
	}
	a.sendQueue = append(a.sendQueue, msg)
	a.input = ""
	a.pendingFiles = nil
	a.attachRailLive = false
	a.attachShown = 0
	a.attachScroll.X = 0
}

func (file *queuedFile) decodeThumb() {
	if file.bmp != nil || file.failed || !file.IsImage {
		return
	}
	if len(file.Data) == 0 {
		file.failed = true
		return
	}
	bmp, err := ui.DecodeBitmap(file.Data)
	if err != nil {
		file.failed = true
		return
	}
	file.bmp = bmp
}

func (a *app) queuedAttachment(c *ui.Context, file *queuedFile) {
	if file.IsImage {
		file.decodeThumb()
		if file.bmp != nil {
			display.Image(c, file.bmp, display.ImageProps{Size: 32, Variant: display.ImageOutlined, NoPreview: true, Alt: "排队消息图片"})
		}
		return
	}
	display.Tag(c, file.Name+" · "+fileSizeText(file.Bytes), display.TagProps{Icon: cmpFileIcon(file.Name)}).Label("排队文件 " + file.Name)
}

// cmpFileIcon picks the attachment glyph: a folder for "name/", code for source suffixes.
func cmpFileIcon(name string) *ui.SVG {
	if strings.HasSuffix(name, "/") {
		return lucide.Folder()
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs", ".c", ".cc", ".cpp", ".h", ".java", ".kt", ".swift", ".rb", ".php", ".cs", ".sh", ".ps1", ".json", ".yaml", ".yml", ".toml", ".html", ".css", ".sql":
		return lucide.FileCode()
	}
	return lucide.FileText()
}

// cmpCentered lays body out in the composer column: at most 760 DIPs wide, centered.
func cmpCentered(c *ui.Context, top, bottom float32, body func()) {
	ui.Column(c).AlignItems(ui.Center).Padding(top, 24, bottom, 24).Children(func() {
		ui.Column(c).Width(760).MaxWidthPercent(100).Gap(8).Children(body)
	})
}

// fileExtensionLabel is the harness file-card suffix: the basename after the
// last dot, uppercased, at most 8 characters. A missing or trailing dot is empty.
func fileExtensionLabel(name string) string {
	base := name
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	dot := strings.LastIndex(base, ".")
	if dot < 0 {
		return ""
	}
	ext := base[dot+1:]
	if ext == "" {
		return ""
	}
	upper := strings.ToUpper(ext)
	if utf8.RuneCountInString(upper) > 8 {
		upper = string([]rune(upper)[:8])
	}
	return upper
}

// fileCardMeta is the ready-file line: "PDF 3B", "ENV 3B", or "12B" when there is no suffix.
func fileCardMeta(name string, bytes int64) string {
	ext := fileExtensionLabel(name)
	size := fileSizeText(bytes)
	if ext == "" {
		return size
	}
	return ext + " " + size
}

// fileSizeText matches the harness byte label: 427B, 4.2KB, 12KB, 1.5MB, 2.4GB.
func fileSizeText(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%dB", bytes)
	}
	kb := float64(bytes) / 1024
	if kb < 1024 {
		if kb < 10 {
			return fmt.Sprintf("%.1fKB", kb)
		}
		return fmt.Sprintf("%dKB", int(math.Round(kb)))
	}
	mb := kb / 1024
	if mb < 1024 {
		if mb < 10 {
			return fmt.Sprintf("%.1fMB", mb)
		}
		return fmt.Sprintf("%dMB", int(math.Round(mb)))
	}
	gb := mb / 1024
	if gb < 10 {
		return fmt.Sprintf("%.1fGB", gb)
	}
	return fmt.Sprintf("%dGB", int(math.Round(gb)))
}

// noteQueueSending observes 发送中… while the queue dock draws it.
var noteQueueSendingHook func()

func (a *app) noteQueueSending(c *ui.Context) {
	if noteQueueSendingHook != nil {
		noteQueueSendingHook()
	}
	display.Text(c, "发送中…", display.TextProps{Type: display.TextSecondary, FontSize: 12, Shiny: true})
}

func (a *app) queueStillThere(index int) bool {
	return index >= 0 && index < len(a.sendQueue) && !a.sendQueue[index].sending
}

func (a *app) saveQueuedEdit(index int) {
	if strings.TrimSpace(a.queueDraft) == "" {
		return
	}
	if !a.queueStillThere(index) {
		a.errText = "编辑失败：这条消息可能已经开始发送。"
		a.queueEditing = false
		return
	}
	a.sendQueue[index].text = strings.TrimSpace(a.queueDraft)
	a.queueEditing = false
}

func (a *app) removeQueued(index int) {
	if !a.queueStillThere(index) {
		a.errText = "删除失败：这条消息可能已经开始发送。"
		return
	}
	a.sendQueue = append(a.sendQueue[:index], a.sendQueue[index+1:]...)
	if a.queueEditAt == index {
		a.queueEditing = false
	}
}

func (a *app) steerQueued(index int) {
	if !a.queueStillThere(index) {
		a.errText = "插话发送失败，请重试。"
		return
	}
	if !a.steerText(a.sendQueue[index].text, false) {
		if a.errText == "" {
			a.errText = "插话发送失败，请重试。"
		}
		return
	}
	if index < len(a.sendQueue) {
		a.sendQueue = append(a.sendQueue[:index], a.sendQueue[index+1:]...)
	}
}

func (a *app) settleQueueSending() {
	for i := range a.sendQueue {
		if a.sendQueue[i].sending && a.sendQueue[i].admitGen != a.viewGen {
			a.sendQueue[i].sending = false
		}
	}
}

func (a *app) queueDock(c *ui.Context) {
	if len(a.sendQueue) == 0 {
		a.queueExpanded = false
		a.queueEditing = false
		return
	}
	sending := false
	for _, item := range a.sendQueue {
		if item.sending {
			sending = true
			break
		}
	}
	show := len(a.sendQueue) == 1 || a.queueExpanded || a.queueEditing
	cmpCentered(c, 4, 0, func() {
		layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(4, 8).Gap(2).Children(func() {
			if len(a.sendQueue) > 1 {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					header := fmt.Sprintf("%d 条排队消息", len(a.sendQueue))
					if action.Button(c, header, action.ButtonProps{Variant: action.Text, Size: theme.Small}).Clicked() {
						a.queueExpanded = !a.queueExpanded
					}
					if sending && !show {
						a.noteQueueSending(c)
					}
				})
			}
			if !show {
				return
			}
			items := append([]queuedMessage(nil), a.sendQueue...)
			for i := range items {
				a.cmpQueueRow(c.Key(i), i, items[i])
			}
		})
	})
}

func (a *app) cmpQueueRow(c *ui.Context, index int, item queuedMessage) {
	small := action.ActionIconProps{Size: theme.Small}
	titled := func(title string) action.ActionIconProps {
		p := small
		p.Title = title
		return p
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).MinHeight(32).Children(func() {
		if a.queueEditing && a.queueEditAt == index {
			field.Input(c, &a.queueDraft, field.InputProps{Size: theme.Small}).Label("编辑排队消息").Grow(1)
			if action.ActionIcon(c, lucide.Check(), titled("保存排队消息")).Clicked() {
				a.saveQueuedEdit(index)
			}
			if action.ActionIcon(c, lucide.X(), titled("取消编辑")).Clicked() {
				a.queueEditing = false
			}
			return
		}
		display.Icon(c, lucide.Clock(), display.IconProps{Size: display.IconSmall}).TextColor(theme.TokensOf(c).TextTertiary)
		if len(item.files) > 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				for _, file := range item.files {
					a.queuedAttachment(c, file)
				}
			})
		}
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			if item.text != "" {
				display.Text(c, item.text, display.TextProps{Rows: 1})
			}
		})
		if item.sending {
			a.noteQueueSending(c)
		}
		if len(item.files) > 0 {
			display.Text(c, "包含非文本内容，暂不支持编辑", display.TextProps{Type: display.TextSecondary, FontSize: 12})
		}
		edit := action.ActionIcon(c, lucide.Pencil(), titled("编辑排队消息"))
		if len(item.files) > 0 || item.sending {
			edit.Disabled(true).Opacity(0.4)
		}
		if edit.Clicked() && len(item.files) == 0 && !item.sending {
			a.queueEditing = true
			a.queueEditAt = index
			a.queueDraft = item.text
			a.queueExpanded = true
		}
		remove := action.ActionIcon(c, lucide.Trash2(), titled("删除排队消息"))
		steer := action.ActionIcon(c, lucide.Zap(), titled("插话发送"))
		if item.sending {
			remove.Disabled(true).Opacity(0.4)
			steer.Disabled(true).Opacity(0.4)
		}
		if remove.Clicked() && !item.sending {
			a.removeQueued(index)
		}
		if steer.Clicked() && !item.sending {
			a.steerQueued(index)
		}
	})
}

// cmpAccessModes are the permission presets with their menu descriptions (REQ-013).
var cmpAccessModes = []struct{ mode, desc string }{
	{"仅可查看", "变更类工具一律拒绝"},
	{"工作区内修改", "变更类工具逐次审批"},
	{"完全权限", "自动批准变更类工具"},
}

// accessPopover is the composer permission-preset menu (REQ-013).
func (a *app) accessPopover(c *ui.Context) {
	current := a.cfg.accessMode()
	var items []display.ListItem
	for _, m := range cmpAccessModes {
		it := display.ListItem{Key: m.mode, Label: m.mode, Description: m.desc}
		switch m.mode {
		case "仅可查看":
			it.Icon = lucide.Eye()
		case "工作区内修改":
			it.Icon = lucide.FilePen()
		case "完全权限":
			items = append(items, display.ListItem{Divider: true})
			it.Icon, it.Danger = lucide.ShieldAlert(), true
		}
		items = append(items, it)
	}
	var mode string
	ui.Column(c).Width(240).Children(func() {
		mode = display.List(c, display.ListProps{Items: items, Active: current, Compact: true})
	})
	if mode == "" {
		return
	}
	a.accessMenu = false
	if mode == "完全权限" && current != "完全权限" {
		a.requestFullAccess()
		return
	}
	a.setAccessMode(mode)
}

// cmpFullAccessModal confirms switching to 完全权限 (REQ-013).
func (a *app) cmpFullAccessModal(c *ui.Context) {
	ok := feedback.Modal(c, &a.fullConfirm, feedback.ModalProps{Title: "确认启用完全权限？", Width: 420, OkText: "启用完全权限", CancelText: "取消"}, func() {
		ui.Column(c).Gap(12).Children(func() {
			display.Text(c, "启用完全权限后，智能体将减少确认步骤，并且可以直接执行更多操作。", display.TextProps{Type: display.TextSecondary})
			choice.Checkbox(c, &a.fullAck, "我已了解风险，并愿意继续", choice.CheckboxProps{})
		})
	})
	if ok && a.fullAck {
		a.fullConfirm = false
		a.setAccessMode("完全权限")
	}
	if !a.fullConfirm {
		a.fullAck = false
	}
}

// ---- 附件（REQ-011）----

// attachChipWidth is the draft chip width used to page the attachment rail.
const attachChipWidth float32 = 160

// attachmentContentWidth is the rail content width for n fixed-width chips.
func attachmentContentWidth(n int) float32 {
	if n <= 0 {
		return 0
	}
	return float32(n)*attachChipWidth + float32(n-1)*6
}

// syncAttachmentRail pages a pending click and reveals a newly added chip.
// The first time the rail is shown, the start stays in view.
func (a *app) syncAttachmentRail() {
	if a.attachPending != 0 {
		a.pageAttachments(a.attachPending)
		a.attachPending = 0
	}
	n := len(a.pendingFiles)
	if n == 0 {
		a.attachRailLive = false
		a.attachShown = 0
		a.attachScroll.X = 0
		return
	}
	if a.attachRailLive && n > a.attachShown {
		a.attachScroll.X = math.MaxFloat32
	}
	a.attachRailLive = true
	a.attachShown = n
}

func (a *app) attachmentCanScrollLeft() bool {
	return a.attachScroll.X > 1
}

func (a *app) attachmentCanScrollRight() bool {
	return a.attachScroll.MaxX > 1 && a.attachScroll.X < a.attachScroll.MaxX-1
}

// pageAttachments moves one viewport, keeping at least a 200 DIP step.
func (a *app) pageAttachments(dir float32) {
	content := attachmentContentWidth(len(a.pendingFiles))
	view := content - a.attachScroll.MaxX
	if view < 1 {
		view = 200
	}
	step := view - 64
	if step < 200 {
		step = 200
	}
	next := a.attachScroll.X + dir*step
	if next < 0 {
		next = 0
	}
	if a.attachScroll.MaxX > 0 && next > a.attachScroll.MaxX {
		next = a.attachScroll.MaxX
	}
	a.attachScroll.X = next
}

// pendingAttachment is one file staged for the next outgoing message.
type pendingAttachment struct {
	Name      string // 显示名（文件基名）
	Text      string // 文本附件内容（已截断）
	MIME      string // 图片 MIME
	Data      []byte // 图片字节
	Bytes     int64
	Path      string
	IsImage   bool
	Failed    bool
	Uploading bool
	UploadGen int

	thumb    *ui.Bitmap
	badThumb bool
}

// cmpThumb decodes the staged image once; nil when the bytes do not decode.
func (f *pendingAttachment) cmpThumb() *ui.Bitmap {
	if f.thumb != nil || f.badThumb {
		return f.thumb
	}
	bmp, err := ui.DecodeBitmap(f.Data)
	if err != nil {
		f.badThumb = true
		return nil
	}
	f.thumb = bmp
	return bmp
}

// readAttachmentFile reads a staged text file. Tests replace it to force a failure.
var readAttachmentFile = os.ReadFile

// queuedMessage is one composer draft waiting for the running turn to finish.
type queuedMessage struct {
	text     string
	files    []*queuedFile
	sending  bool
	admitGen int
}

// queuedFile is one attachment kept with a queued draft.
type queuedFile struct {
	pendingAttachment
	bmp    *ui.Bitmap
	failed bool
}

func unsupportedReferencePath(p string) bool {
	for _, r := range p {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == '"' {
			return true
		}
	}
	return false
}

func isUnsupportedImage(ext string) bool {
	switch ext {
	case ".bmp", ".svg", ".tif", ".tiff", ".heic", ".heif", ".ico", ".avif":
		return true
	default:
		return false
	}
}

func imageMime(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	}
	return ""
}

func (a *app) sessionUnavailable() bool {
	if a.ses != nil {
		return false
	}
	id := a.selectedID
	return id != "" && !strings.HasPrefix(id, "page:")
}

func (a *app) composerAcceptsFiles() bool {
	return !a.busy && !a.sessionUnavailable()
}

// intakeAttachmentPaths stages files dropped or pasted onto the composer.
// A directory is reported and skipped; the other files in the batch stay.
func (a *app) intakeAttachmentPaths(paths []string) {
	if a.sessionUnavailable() {
		if len(paths) > 0 {
			a.errText = "会话不可用，无法上传文件"
		}
		return
	}
	if !a.composerAcceptsFiles() {
		if len(paths) > 0 {
			a.errText = "当前无法添加文件或图片"
		}
		return
	}
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			a.errText = "无法获取文件夹路径，请重新拖入"
			return
		}
	}
	for _, p := range paths {
		a.addAttachmentPath(p)
	}
}

func (a *app) pasteComposerClipboard() bool {
	paths := clipboardFilePaths()
	if len(paths) == 0 {
		paths = clipboardURIList()
	}
	if len(paths) > 0 {
		before := len(a.pendingFiles)
		a.acceptComposerPaste(paths)
		return len(a.pendingFiles) > before
	}
	return a.pasteClipboardImage()
}

func clipboardURIList() []string {
	var data []byte
	var err error
	func() {
		defer func() { _ = recover() }()
		data, err = mygo.Clipboard.ReadFormat(transfer.FileList)
	}()
	if err != nil || len(data) == 0 {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "file://"))
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

func (a *app) pasteClipboardImage() bool {
	var data []byte
	var err error
	func() {
		defer func() { _ = recover() }()
		data, err = mygo.Clipboard.ReadFormat(transfer.PNG)
	}()
	if err != nil || len(data) < 8 {
		return false
	}
	return a.addPastedPNG(data)
}

// addPastedPNG stages a clipboard screenshot as an image attachment.
func (a *app) addPastedPNG(data []byte) bool {
	if len(data) == 0 || a.sessionUnavailable() || !a.composerAcceptsFiles() {
		return false
	}
	name := "粘贴-" + time.Now().Format("150405") + ".png"
	a.pendingFiles = append(a.pendingFiles, pendingAttachment{
		Name: name, IsImage: true, MIME: "image/png", Data: append([]byte(nil), data...), Bytes: int64(len(data)),
	})
	return true
}

func (a *app) acceptComposerPaste(paths []string) {
	if len(paths) == 0 {
		return
	}
	a.intakeAttachmentPaths(paths)
}

func clipboardFilePaths() []string {
	var paths []string
	var err error
	func() {
		defer func() { _ = recover() }()
		paths, err = mygo.Clipboard.ReadFiles()
	}()
	if err != nil {
		return nil
	}
	return paths
}

// addAttachmentPath validates and stages one file (workspace-relative or
// absolute). Text ≤64KB (truncated with a note), images ≤8MB.
func (a *app) addAttachmentPath(p string) {
	p = strings.TrimSpace(p)
	a.attachInput = ""
	a.errText = ""
	if p == "" {
		a.errText = "请输入文件路径"
		return
	}
	if unsupportedReferencePath(p) {
		a.errText = "路径含有无法引用的字符，请改名后再试"
		return
	}
	if a.sessionUnavailable() {
		a.errText = "会话不可用，无法上传文件"
		return
	}
	if a.busy {
		a.errText = "当前无法添加文件或图片"
		return
	}
	if !filepath.IsAbs(p) {
		base := a.cfg.WorkDir
		if a.ses != nil && a.ses.Meta.Workspace != "" {
			base = a.ses.Meta.Workspace
		}
		p = filepath.Join(base, p)
	}
	st, err := os.Stat(p)
	if err != nil {
		a.errText = "文件不存在：" + p
		return
	}
	if st.IsDir() {
		name := filepath.Base(p) + "/"
		for _, f := range a.pendingFiles {
			if f.Name == name {
				a.errText = "附件已存在：" + name
				return
			}
		}
		a.pendingFiles = append(a.pendingFiles, pendingAttachment{Name: name, Bytes: st.Size()})
		return
	}
	name := filepath.Base(p)
	for _, f := range a.pendingFiles {
		if f.Name == name {
			a.errText = "附件已存在：" + name
			return
		}
	}
	ext := strings.ToLower(filepath.Ext(p))
	if isUnsupportedImage(ext) {
		a.errText = "仅支持 PNG、JPG、WebP、GIF 格式的图片"
		return
	}
	if mime := imageMime(ext); mime != "" {
		if !a.modelSupportsImages() {
			a.errText = "当前模型不支持图片，请切换支持图片的模型"
			return
		}
		if st.Size() > 20<<20 {
			a.errText = "单张图片不能超过 20MB"
			return
		}
		images, total := 0, int64(0)
		for _, f := range a.pendingFiles {
			if f.IsImage {
				images++
				total += int64(len(f.Data))
			}
		}
		if images >= 20 {
			a.errText = "一条消息最多添加 20 张图片"
			return
		}
		if total+st.Size() > 200<<20 {
			a.errText = "图片总大小超过 200MB，请移除部分图片"
			return
		}
		data, rerr := os.ReadFile(p) //nolint:gosec
		if rerr != nil {
			a.errText = "读取失败：" + rerr.Error()
			return
		}
		if msg := imageLimitError(data, mime); msg != "" {
			a.errText = msg
			return
		}
		a.pendingFiles = append(a.pendingFiles, pendingAttachment{Name: name, IsImage: true, MIME: mime, Data: data, Bytes: st.Size()})
		a.markFileUploading()
	} else {
		data, rerr := readAttachmentFile(p) //nolint:gosec
		if rerr != nil {
			a.pendingFiles = append(a.pendingFiles, pendingAttachment{Name: name, Path: p, Bytes: st.Size(), Failed: true})
			return
		}
		content := string(data)
		if len(content) > 64*1024 {
			content = content[:64*1024] + "\n…[附件内容超过 64KB，已截断]"
		}
		a.pendingFiles = append(a.pendingFiles, pendingAttachment{Name: name, Text: content, Bytes: st.Size()})
		a.markFileUploading()
	}
	a.attachMenu = false
}

func (a *app) retryAttachment(name string) {
	for i := range a.pendingFiles {
		file := &a.pendingFiles[i]
		if file.Name != name || !file.Failed {
			continue
		}
		data, err := readAttachmentFile(file.Path)
		if err != nil {
			return
		}
		content := string(data)
		if len(content) > 64*1024 {
			content = content[:64*1024] + "\n…[附件内容超过 64KB，已截断]"
		}
		file.Text = content
		file.Bytes = int64(len(data))
		file.Failed = false
		a.errText = ""
		return
	}
}

// noteFileUploadingHook observes the upload progress while a draft file is not yet sendable.
var noteFileUploadingHook func()

func (a *app) noteFileUploading(c *ui.Context) {
	if noteFileUploadingHook != nil {
		noteFileUploadingHook()
	}
	done, name := 0, ""
	for _, f := range a.pendingFiles {
		if !f.Uploading {
			done++
		} else if name == "" {
			name = f.Name
		}
	}
	percent := float32(done * 100 / len(a.pendingFiles))
	ui.Box(c).Padding(0, 4).Children(func() {
		feedback.Progress(c, percent, feedback.ProgressProps{Size: theme.Small, Status: feedback.ProgressActive, ShowInfo: true, Label: "正在上传 " + name})
	})
}

func (a *app) markFileUploading() {
	i := len(a.pendingFiles) - 1
	if i < 0 {
		return
	}
	a.pendingFiles[i].Uploading = true
	a.pendingFiles[i].UploadGen = a.viewGen
}

func (a *app) draftUploading() bool {
	for _, file := range a.pendingFiles {
		if file.Uploading {
			return true
		}
	}
	return false
}

func (a *app) settleFileUploads() {
	for i := range a.pendingFiles {
		if a.pendingFiles[i].Uploading && a.pendingFiles[i].UploadGen != a.viewGen {
			a.pendingFiles[i].Uploading = false
		}
	}
}

func (a *app) draftHasFailedFile() bool {
	for _, file := range a.pendingFiles {
		if file.Failed {
			return true
		}
	}
	return false
}

func (a *app) removeAttachment(name string) {
	for i, f := range a.pendingFiles {
		if f.Name == name {
			a.pendingFiles = append(a.pendingFiles[:i], a.pendingFiles[i+1:]...)
			return
		}
	}
}

// buildUserMessage assembles the outgoing user message: text attachments
// are inlined as fenced blocks, images become multimodal image parts.
func (a *app) buildUserMessage(text string) llm.Message {
	full := text
	var images []pendingAttachment
	for _, f := range a.pendingFiles {
		if f.Failed {
			continue
		}
		if f.IsImage {
			images = append(images, f)
			continue
		}
		ext := strings.TrimPrefix(filepath.Ext(f.Name), ".")
		full += "\n\n[附件：" + f.Name + "]\n```" + ext + "\n" + f.Text + "\n```"
	}
	if len(images) == 0 {
		return llm.Message{Role: "user", Content: full}
	}
	parts := []llm.ContentPart{{Type: "text", Text: full}}
	for _, f := range images {
		parts = append(parts, llm.ContentPart{
			Type:     "image_url",
			ImageURL: "data:" + f.MIME + ";base64," + base64.StdEncoding.EncodeToString(f.Data),
		})
	}
	return llm.Message{Role: "user", Parts: parts}
}

func atBoundary(input string, i int) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(input[:i])
	return unicode.IsSpace(r)
}

func atQuery(input string) (string, bool) {
	for i := 0; i < len(input); i++ {
		if input[i] != '@' || !atBoundary(input, i) || i+1 >= len(input) || input[i+1] != '"' {
			continue
		}
		inner := input[i+2:]
		if strings.Contains(inner, `"`) {
			continue
		}
		return inner, true
	}
	i := strings.LastIndex(input, "@")
	if i < 0 || !atBoundary(input, i) {
		return "", false
	}
	rest := input[i+1:]
	if strings.HasPrefix(rest, `"`) || strings.IndexFunc(rest, unicode.IsSpace) >= 0 {
		return "", false
	}
	return rest, true
}

func fileMention(name string, dir bool) (string, bool) {
	path := name
	if dir {
		path += "/"
	}
	if unsupportedReferencePath(path) {
		return "", false
	}
	if strings.IndexFunc(path, unicode.IsSpace) >= 0 {
		if dir {
			return `@"` + path, true
		}
		return `@"` + path + `"`, true
	}
	return "@" + path, true
}

// mentionName is one workspace-root entry kept so typing @ does not
// list the directory again on every key.
type mentionName struct {
	name string
	dir  bool
}

func (a *app) workspaceMentionNames() []mentionName {
	dir := a.workspaceDir()
	if dir == a.mentionDir && time.Since(a.mentionDirAt) < 5*time.Second {
		return a.mentionNames
	}
	entries, _ := os.ReadDir(dir)
	names := make([]mentionName, 0, len(entries))
	for _, e := range entries {
		names = append(names, mentionName{name: e.Name(), dir: e.IsDir()})
	}
	a.mentionDir, a.mentionDirAt, a.mentionNames = dir, time.Now(), names
	return names
}

func (a *app) mentionList(c *ui.Context, q string) {
	tk := theme.TokensOf(c)
	var files []display.ListItem
	inserts := map[string]string{}
	for _, e := range a.workspaceMentionNames() {
		name := e.name
		token := name
		if e.dir {
			token += "/"
		}
		if q != "" && !strings.Contains(strings.ToLower(token), strings.ToLower(q)) {
			continue
		}
		if len(files) >= 8 {
			break
		}
		insert, ok := fileMention(name, e.dir)
		if !ok {
			continue
		}
		suffix := " "
		if e.dir && strings.IndexFunc(name, unicode.IsSpace) >= 0 {
			suffix = ""
		}
		inserts[insert] = insert + suffix
		icon := lucide.FileText()
		if e.dir {
			icon = lucide.Folder()
		}
		files = append(files, display.ListItem{Key: insert, Label: insert, Icon: icon})
	}
	type sessionRow struct{ id, title string }
	var sessions []sessionRow
	for _, meta := range a.store.List() {
		if a.ses != nil && meta.ID == a.ses.Meta.ID {
			continue
		}
		title := meta.Title
		if title == "" {
			title = meta.ID
		}
		if q != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(q)) {
			continue
		}
		if len(sessions) >= 8 {
			break
		}
		sessions = append(sessions, sessionRow{meta.ID, title})
	}
	if len(files) == 0 && len(sessions) == 0 {
		return
	}
	header := func(s string) {
		display.Text(c, s, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Padding(4, 8, 2)
	}
	ui.Column(c).Gap(2).Padding(0, 4).Children(func() {
		if len(files) > 0 {
			header("文件与文件夹")
			if key := display.List(c, display.ListProps{Items: files, Compact: true}); key != "" {
				a.insertMention(inserts[key])
			}
		}
		if len(sessions) == 0 {
			return
		}
		header("对话")
		for _, s := range sessions {
			row := layout.Block(c.Key(s.id), layout.BlockProps{Variant: layout.BlockBorderless, Clickable: true}).
				Padding(6, 8).MinHeight(32).Label("对话 " + s.id)
			row.Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).TextColor(tk.TextSecondary).Children(func() {
					display.Icon(c, lucide.MessageSquare(), display.IconProps{}).FontSize(16)
					display.Text(c, s.title, display.TextProps{Rows: 1})
				})
			})
			if row.Clicked() {
				a.insertMention(sessionMention(s.id, s.title) + " ")
			}
		}
	})
}

func (a *app) insertMention(text string) {
	i := strings.LastIndex(a.input, "@")
	if i < 0 {
		a.input += text
		return
	}
	a.input = a.input[:i] + text
}

func sessionMention(id, label string) string {
	if strings.TrimSpace(label) == "" {
		label = id
	}
	label = strings.ReplaceAll(label, `\`, `\\`)
	label = strings.ReplaceAll(label, `]`, `\]`)
	payload := base64.RawURLEncoding.EncodeToString([]byte(strconv.Quote(id)))
	return "@[" + label + "](dsh-session:" + payload + ")"
}

func (a *app) goalBar(c *ui.Context) {
	if a.goal == "" || a.goalPhase == "" || a.goalPhase == "complete" {
		return
	}
	icon := func(svg *ui.SVG, title string) bool {
		return action.ActionIcon(c, svg, action.ActionIconProps{Size: theme.Small, Title: title}).Clicked()
	}
	cmpCentered(c, 4, 0, func() {
		layout.Block(c, layout.BlockProps{Variant: layout.BlockFilled}).Padding(4, 8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).MinHeight(32).Children(func() {
				if a.goalEditing {
					field.Input(c, &a.goalDraft, field.InputProps{Size: theme.Small}).Label("目标内容").Grow(1)
					if icon(lucide.Check(), "保存目标") && strings.TrimSpace(a.goalDraft) != "" {
						a.setGoal(strings.TrimSpace(a.goalDraft), "active", true)
						a.goalEditing = false
					}
					if icon(lucide.X(), "取消编辑") {
						a.goalEditing = false
					}
					return
				}
				label, color := "进行中的目标", display.TagProcessing
				switch {
				case a.goalPhase == "paused":
					label, color = "已暂停的目标", display.TagWarning
				case a.goalPhase == "blocked":
					label, color = "受阻的目标", display.TagError
				case a.goalPhase == "active" && !a.goalArmed:
					label, color = "已暂停的目标", display.TagWarning
				}
				phase := display.Tag(c, label, display.TagProps{Icon: lucide.Target(), Color: color}).Shrink(0)
				if a.goalPhase == "blocked" && a.goalBlocked != "" {
					overlay.Tooltip(c, phase, a.goalBlocked, overlay.TooltipProps{})
				}
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					display.Text(c, a.goal, display.TextProps{Rows: 1})
				})
				if a.goalPhase == "active" && a.goalArmed {
					if icon(lucide.Pause(), "暂停目标") {
						a.setGoal(a.goal, "paused", false)
						if a.busy && a.cancel != nil {
							a.cancel()
						}
					}
				}
				if a.goalPhase == "paused" || (a.goalPhase == "active" && !a.goalArmed) {
					if icon(lucide.Play(), "恢复目标") {
						a.setGoal(a.goal, "active", true)
					}
				}
				if icon(lucide.Pencil(), "编辑目标") {
					a.goalDraft = a.goal
					a.goalEditing = true
				}
				if icon(lucide.X(), "清除目标") {
					a.setGoal("", "", false)
				}
			})
		})
	})
}

func (a *app) setGoal(objective, phase string, armed bool) {
	a.storeGoal(objective, phase, armed, "", objective != "" && a.goalID != "" && a.goalPhase != "complete")
	if a.goalPhase == "active" && a.goalArmed && !a.busy {
		a.driveGoalRound()
	}
}

// storeGoal records one goal snapshot. keepID updates the current goal; a new
// id is minted when the session has none or the previous goal is complete.
func (a *app) storeGoal(objective, phase string, armed bool, blocked string, keepID bool) {
	if objective == "" {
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
		a.commitGoal()
		return
	}
	if keepID && a.goalID != "" {
		a.goalRevision++
	} else {
		a.goalID = newGoalID()
		a.goalRevision = 1
		a.goalMax = 0
		a.goalRounds = 0
		a.goalBlockCode = ""
	}
	if phase != "blocked" {
		blocked = ""
		a.goalBlockCode = ""
	}
	a.goal = objective
	a.goalPhase = phase
	a.goalArmed = armed
	a.goalBlocked = blocked
	a.goalEditing = false
	a.commitGoal()
}

func (a *app) commitGoal() {
	if a.ses == nil {
		return
	}
	data := map[string]any{
		"objective": a.goal, "phase": a.goalPhase, "armed": a.goalArmed,
		"id": a.goalID, "revision": a.goalRevision,
	}
	if a.goalMax > 0 {
		data["maxGoalRounds"] = a.goalMax
	}
	data["roundsStarted"] = a.goalRounds
	if a.goalPhase == "blocked" && a.goalBlocked != "" {
		code := a.goalBlockCode
		if code == "" {
			code = "model-reported"
		}
		data["blockedReason"] = map[string]any{"code": code, "message": a.goalBlocked}
	}
	a.ses.AppendEvent("goal", data)
}

// goalToken is the command text the ＋ menu's 目标 puts at the start of the
// draft, as deepseek-harness does with its localized /目标 command token.
const goalToken = "/目标 "

// hasGoalToken reports whether text starts with the /目标 or /goal command.
func hasGoalToken(text string) bool {
	_, ok := goalArgs(text)
	return ok
}

// goalArgs returns what follows a leading /目标 or /goal command.
func goalArgs(text string) (string, bool) {
	text = strings.TrimLeft(text, " ")
	for _, cmd := range []string{"/目标", "/goal"} {
		rest, ok := strings.CutPrefix(text, cmd)
		if ok && (rest == "" || rest[0] == ' ' || rest[0] == '\n' || rest[0] == '\t') {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}

func (a *app) applyGoalCommand(text string) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "pause":
		if a.goal != "" {
			a.setGoal(a.goal, "paused", false)
		}
	case "resume":
		if a.goal != "" {
			a.setGoal(a.goal, "active", true)
		}
	case "clear":
		a.setGoal("", "", false)
	case "edit":
		a.goalDraft = a.goal
		a.goalEditing = a.goal != ""
	default:
		a.setGoal(text, "active", true)
	}
}

// goalHint is what the composer asks for while a goal command has no content.
func (a *app) goalHint() string {
	if a.goal != "" && a.goalPhase == "active" {
		return "当前目标进行中。可输入 edit 修改 / pause 暂停 / resume 继续 / clear 清除"
	}
	return "输入目标，智能体将持续执行"
}

func (a *app) composerPlaceholder() string {
	if a.sessionUnavailable() {
		return "会话不可用"
	}
	if a.ses == nil && a.composeMode == "" && !a.planOn {
		return "描述你想要构建的内容, / 调用指令, @ 文件或对话"
	}
	switch a.composeMode {
	case "goal":
		return a.goalHint()
	case "feedback":
		return "发送关于当前会话的反馈"
	}
	if a.planOn {
		return "描述你的任务以生成计划"
	}
	return "发消息或创建任务, / 调用指令, @ 文件或对话"
}

// slashFilterQuery is the filter token after a leading /, lowercased; empty
// when the menu was opened from ＋ with no slash (show everything).
func slashFilterQuery(input string) string {
	t := strings.TrimSpace(input)
	if !strings.HasPrefix(t, "/") {
		return ""
	}
	rest := strings.TrimPrefix(t, "/")
	tok, _, _ := strings.Cut(rest, " ")
	return strings.ToLower(tok)
}

func slashItemMatch(q string, fields ...string) bool {
	if q == "" {
		return true
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

type commandMenuSection struct {
	title string
	items []display.ListItem
}

// commandMenuSections builds the filtered ＋ / `/` menu and a flat key order
// used for ↑↓ keyboard highlight.
func (a *app) commandMenuSections() (sections []commandMenuSection, flat []string) {
	q := slashFilterQuery(a.input)
	addAll := []display.ListItem{
		{Key: "file", Label: "文件", Description: "从本机选择文件", Icon: lucide.Paperclip()},
		{Key: "goal", Label: "目标", Description: "设置或查看长期任务目标", Icon: lucide.Target()},
		{Key: "plan", Label: "计划", Description: "进入或退出计划模式", Icon: lucide.ListTodo()},
		{Key: "feedback", Label: "反馈", Description: "发送关于当前会话的反馈", Icon: lucide.MessageSquare()},
	}
	cmdAll := []display.ListItem{
		{Key: "compact", Label: "压缩", Description: "压缩以上对话内容", Icon: lucide.Minimize2()},
		{Key: "permission", Label: "权限", Description: "切换权限预设", Icon: lucide.Shield()},
		{Key: "model", Label: "模型", Description: "切换模型", Icon: lucide.Bot()},
		{Key: "export", Label: "导出", Description: "将当前会话内容导出为 ZIP", Icon: lucide.Download()},
	}
	filter := func(items []display.ListItem) []display.ListItem {
		var out []display.ListItem
		for _, it := range items {
			if slashItemMatch(q, it.Key, it.Label, it.Description) {
				out = append(out, it)
			}
		}
		return out
	}
	sections = []commandMenuSection{
		{"添加", filter(addAll)},
		{"指令", filter(cmdAll)},
	}
	var skillItems []display.ListItem
	for _, s := range a.currentSkills() {
		if !slashItemMatch(q, s.Name, s.ID, s.Description, s.Source) {
			continue
		}
		desc := s.Description
		if desc == "" {
			desc = s.Source
		} else if s.Source != "" {
			desc = s.Source + " · " + desc
		}
		skillItems = append(skillItems, display.ListItem{
			Key:         "skill:" + s.Name,
			Label:       s.Name,
			Description: desc,
			Icon:        lucide.Wrench(),
		})
	}
	if len(skillItems) > 0 || q != "" {
		sections = append(sections, commandMenuSection{"技能", skillItems})
	}
	for _, s := range sections {
		for _, it := range s.items {
			flat = append(flat, it.Key)
		}
	}
	return sections, flat
}

func (a *app) syncAttachMenuIndex(flat []string) {
	q := slashFilterQuery(a.input)
	if q != a.attachMenuFilter {
		a.attachMenuFilter = q
		a.attachMenuIdx = 0
	}
	if len(flat) == 0 {
		a.attachMenuIdx = 0
		return
	}
	if a.attachMenuIdx < 0 {
		a.attachMenuIdx = 0
	}
	if a.attachMenuIdx >= len(flat) {
		a.attachMenuIdx = len(flat) - 1
	}
}

// commandMenu is the composer ＋ menu, the same list typing / opens:
// 添加, 指令, then matching skills. Typing after / filters every section.
// ↑↓ moves the highlight; Enter runs the highlighted action.
func (a *app) commandMenu(c *ui.Context) {
	q := slashFilterQuery(a.input)
	sections, flat := a.commandMenuSections()
	a.syncAttachMenuIndex(flat)
	active := ""
	if len(flat) > 0 {
		active = flat[a.attachMenuIdx]
	}
	ui.Scroll(c).Width(300).MaxHeight(360).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			shown := 0
			for i, s := range sections {
				if len(s.items) == 0 {
					if s.title == "技能" && q != "" {
						ui.Column(c.Key(i)).Children(func() {
							display.Text(c, s.title, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Padding(6, 8, 2)
							display.Text(c, "无匹配技能", display.TextProps{Type: display.TextSecondary, FontSize: 12}).Padding(4, 8, 8)
						})
					}
					continue
				}
				shown += len(s.items)
				ui.Column(c.Key(i)).Children(func() {
					display.Text(c, s.title, display.TextProps{Type: display.TextSecondary, FontSize: 12}).Padding(6, 8, 2)
					if id := display.List(c, display.ListProps{Items: s.items, Compact: true, Active: active}); id != "" {
						a.runComposerCommand(id)
					}
				})
			}
			if shown == 0 && q != "" {
				display.Text(c, "无匹配项", display.TextProps{Type: display.TextSecondary, FontSize: 12}).Padding(8)
			}
		})
	})
}

// handleAttachMenuKey routes ↑↓ / Enter / Esc while the command menu is open.
// Returns true when the key is consumed and must not edit the composer.
func (a *app) handleAttachMenuKey(k ui.TextKey) bool {
	if k.Mods != 0 {
		return false
	}
	_, flat := a.commandMenuSections()
	a.syncAttachMenuIndex(flat)
	switch k.Key {
	case ui.KeyDown:
		if len(flat) == 0 {
			return true
		}
		a.attachMenuIdx = (a.attachMenuIdx + 1) % len(flat)
		return true
	case ui.KeyUp:
		if len(flat) == 0 {
			return true
		}
		a.attachMenuIdx = (a.attachMenuIdx - 1 + len(flat)) % len(flat)
		return true
	case ui.KeyEnter:
		if len(flat) == 0 {
			return true
		}
		a.input = k.Text()
		a.runComposerCommand(flat[a.attachMenuIdx])
		k.SetText(a.input)
		return true
	case ui.KeyEscape:
		a.attachMenu = false
		return true
	default:
		return false
	}
}

func (a *app) runComposerCommand(id string) {
	a.attachMenu = false
	if name, ok := strings.CutPrefix(id, "skill:"); ok {
		a.pickComposerSkill(name)
		return
	}
	switch id {
	case "file":
		a.pickComposerFiles()
	case "goal":
		a.composeMode = "goal"
		if !hasGoalToken(a.input) {
			a.input = goalToken + strings.TrimLeft(a.input, " ")
		}
		a.focusComposer = 2
	case "plan":
		a.planOn = !a.planOn
		if a.ag != nil {
			a.ag.PlanMode = a.planOn
		}
	case "feedback":
		a.composeMode = "feedback"
		a.focusComposer = 2
	case "compact":
		a.compact()
	case "permission":
		a.accessMenu = true
	case "model":
		a.modelMenu = true
		a.ensureModels()
	case "export":
		a.exportSession()
	}
}

// pickComposerSkill arms a skill for the next send and strips the /query
// from the input, keeping any text after the first space.
func (a *app) pickComposerSkill(name string) {
	a.pendingSkill = name
	t := strings.TrimSpace(a.input)
	if strings.HasPrefix(t, "/") {
		rest := strings.TrimPrefix(t, "/")
		if _, after, ok := strings.Cut(rest, " "); ok {
			a.input = strings.TrimSpace(after)
		} else {
			a.input = ""
		}
	}
	a.focusComposer = 2
}

func (a *app) pickComposerFiles() {
	if a.sessionUnavailable() {
		a.errText = "会话不可用，无法上传文件"
		return
	}
	if !a.composerAcceptsFiles() {
		a.errText = "当前无法添加文件或图片"
		return
	}
	var paths []string
	var err error
	if a.chooseFiles != nil {
		paths, err = a.chooseFiles()
	} else if a.win == nil {
		a.errText = "当前环境没有系统文件选择框"
		return
	} else {
		paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "添加文件",
			Multiple:    true,
			ButtonLabel: "添加",
		})
	}
	if err != nil || len(paths) == 0 {
		return
	}
	for _, p := range paths {
		a.addAttachmentPath(p)
	}
}

func (a *app) exportSession() {
	if a.ses == nil {
		a.errText = "无法启动 Session 导出。"
		return
	}
	path, err := writeSessionZip(a.ses, a.workspaceDir())
	if err != nil {
		a.errText = "Session 导出失败"
		return
	}
	a.note("Session 导出已开始下载：" + path)
}

// composer is the message box under the timeline.
func (a *app) composer(c *ui.Context) {
	welcome := len(a.timelineMsgs()) == 0
	cmpCentered(c, 8, 16, func() {
		box := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined, Shadow: true}).Padding(12).Gap(6)
		if paths := box.DroppedFiles(); len(paths) > 0 {
			a.intakeAttachmentPaths(paths)
		}
		dragging := box.FileDragOver() && a.composerAcceptsFiles()
		blocked := a.composerBlocked()
		box.Children(func() {
			if blocked {
				a.composerTakeover(c)
				return
			}
			a.cmpBoxBody(c, welcome)
			if dragging {
				a.cmpDragOverlay(c)
			}
		})
	})
}

func (a *app) cmpBoxBody(c *ui.Context, welcome bool) {
	hint := func(s string) {
		display.Text(c, s, display.TextProps{Type: display.TextSecondary, FontSize: 13})
	}
	a.syncAttachmentRail()
	if a.sessionUnavailable() {
		ui.Row(c).Padding(2, 4).Children(func() { hint("会话不可用，无法上传文件") })
	}
	if len(a.pendingFiles) > 0 {
		a.cmpAttachmentRail(c)
		if a.draftUploading() {
			a.noteFileUploading(c)
		}
		if !a.sessionUnavailable() && !a.busy {
			ui.Row(c).Gap(12).Padding(0, 4).Wrap().Children(func() {
				hint("文件或图片拖动到此处即可添加")
				hint("图片限制：最多 20 张，每张 20MB")
			})
		}
	}
	trimmed := strings.TrimSpace(a.input)
	goalRest, goalDraft := goalArgs(a.input)
	if a.composeMode == "goal" && !goalDraft && trimmed == "" {
		a.composeMode = ""
	}
	if goalDraft {
		ui.Row(c).Gap(8).Padding(0, 4).AlignItems(ui.Center).Children(func() {
			display.Tag(c, "目标", display.TagProps{Icon: lucide.Target(), Color: display.TagProcessing})
			if goalRest == "" {
				hint(a.goalHint())
			}
		})
	}
	if a.pendingSkill != "" {
		ui.Row(c).Gap(8).Padding(0, 4).AlignItems(ui.Center).Children(func() {
			tag := display.Tag(c, "技能 · "+a.pendingSkill, display.TagProps{Icon: lucide.Wrench(), Color: display.TagProcessing}).Cursor(ui.CursorPointer)
			overlay.Tooltip(c, tag, "点击取消技能", overlay.TooltipProps{})
			if tag.Clicked() {
				a.pendingSkill = ""
			}
			hint("发送后将按该技能指令执行；可继续补充说明")
		})
	}
	if strings.HasPrefix(trimmed, "/") && !goalDraft {
		if !a.slashHeld {
			a.attachMenu = true
			a.slashHeld = true
			a.attachMenuIdx = 0
			a.attachMenuFilter = slashFilterQuery(a.input)
		}
	} else {
		a.slashHeld = false
	}
	locked := a.sessionUnavailable()
	in := field.TextArea(c, &a.input, field.TextAreaProps{Variant: field.InputBorderless, MinRows: 3, MaxRows: 10, Placeholder: a.composerPlaceholder()}).
		OnTextKey(a.cmpTextKey).OnPaste(func(text string) bool {
		if a.pasteComposerClipboard() {
			return true
		}
		return text == ""
	})
	if locked {
		in.Disabled(true)
	}
	if a.focusComposer > 0 && !locked {
		// Focus() re-asserts every frame for a two-frame window:
		// the click that set this flag (新会话 / 发送) hands focus
		// to the button AFTER the build, so the next frame must
		// take it back for typing.
		in.Focus()
		a.focusComposer--
	}
	if q, ok := atQuery(a.input); ok {
		a.mentionList(c, q)
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		plus := action.ActionIcon(c, lucide.Plus(), action.ActionIconProps{Size: theme.Middle, Title: "添加文件或调用指令", Active: a.attachMenu}).Key("composer-plus")
		if locked {
			plus.Disabled(true)
		}
		if plus.Clicked() {
			a.focusComposer = 2
			a.attachMenuIdx = 0
			a.attachMenuFilter = slashFilterQuery(a.input)
		}
		overlay.Popover(c, plus, &a.attachMenu, overlay.PopoverProps{}, func() { a.commandMenu(c) }).Padding(4)
		mode := a.cfg.accessMode()
		access := action.Button(c, mode, action.ButtonProps{Variant: action.Text, Size: theme.Middle}).Label(mode)
		overlay.Popover(c, access, &a.accessMenu, overlay.PopoverProps{}, func() { a.accessPopover(c) }).Padding(4)
		if a.planOn {
			plan := display.Tag(c, "计划", display.TagProps{Icon: lucide.ListTodo(), Color: display.TagProcessing}).Cursor(ui.CursorPointer)
			overlay.Tooltip(c, plan, "退出计划模式", overlay.TooltipProps{})
			if plan.Clicked() {
				a.planOn = false
				if a.ag != nil {
					a.ag.PlanMode = false
				}
			}
		}
		ui.Spacer(c)
		a.cmpTurnMetrics(c)
		a.cmpModelMenu(c)
		a.cmpSendControls(c, locked)
	})
}

// cmpTextKey runs the configured composer chords, then sends on a plain
// Enter as the single-line input did; Shift+Enter breaks the line.
// While the / / ＋ menu is open, ↑↓ move the highlight and Enter confirms.
func (a *app) cmpTextKey(k ui.TextKey) bool {
	if k.Key == ui.KeyV && k.Mods&ui.Cmd == ui.Cmd {
		if a.pasteComposerClipboard() {
			return true
		}
	}
	if a.attachMenu && a.handleAttachMenuKey(k) {
		return true
	}
	if a.composerKey(k) {
		return true
	}
	if k.Key != ui.KeyEnter || k.Mods != 0 || a.busy || a.recordingID != "" {
		return false
	}
	a.input = k.Text()
	if strings.TrimSpace(a.input) != "" && !a.sessionUnavailable() {
		a.send()
		k.SetText(a.input)
	}
	return true
}

func (a *app) cmpSendControls(c *ui.Context, locked bool) {
	text := strings.TrimSpace(a.input)
	if a.busy {
		if text != "" {
			send := action.ActionIcon(c, lucide.ArrowUp(), action.ActionIconProps{Size: theme.Middle, Title: "发送并开始新一轮"})
			if send.Clicked() {
				a.interruptAndSend()
			}
		}
		stop := action.ActionIcon(c, lucide.Square(), action.ActionIconProps{Size: theme.Middle, Title: "停止生成"})
		overlay.Tooltip(c, stop, "单击停止，双击强制结束卡住的命令", overlay.TooltipProps{})
		if stop.Clicked() {
			if !a.stopAt.IsZero() && time.Since(a.stopAt) < 500*time.Millisecond {
				a.stopAt = time.Time{}
				a.forceStop()
			} else {
				a.stopAt = time.Now()
				a.stop()
			}
		}
		return
	}
	send := action.ActionIcon(c, lucide.ArrowUp(), action.ActionIconProps{Size: theme.Middle, Title: "发送消息"})
	if locked || text == "" {
		send.Disabled(true)
	}
	if send.Clicked() && !locked && text != "" {
		a.send()
	}
}

// cmpModelMenu is the model and reasoning-effort picker (REQ-010).
func (a *app) cmpModelMenu(c *ui.Context) {
	if a.modelMenu {
		a.ensureModels()
	}
	model := a.effectiveModel()
	models := a.selectorModels()
	var items []overlay.MenuItem
	for _, m := range models {
		it := overlay.MenuItem{Key: "model:" + m, Label: m, Icon: lucide.Bot()}
		if m == model {
			it.Extra = "当前"
		}
		items = append(items, it)
	}
	if len(models) == 0 {
		items = append(items, overlay.MenuItem{Label: "模型选择器中将不显示任何模型；目录外 ID 仍可直接发送。", Disabled: true})
	}
	items = append(items, overlay.MenuItem{Divider: true})
	if levels := reasoningLevels(model); len(levels) == 0 {
		items = append(items, overlay.MenuItem{Label: "当前模型未提供推理等级。", Disabled: true})
	} else {
		current := ""
		if a.ses != nil {
			current = a.ses.Meta.ReasoningEffort
		}
		for _, level := range append([]effortLevel{{"", "Default"}}, levels...) {
			it := overlay.MenuItem{Key: "effort:" + level.id, Label: level.name, Icon: lucide.Brain()}
			if level.id == current {
				it.Extra = "✓"
			}
			items = append(items, it)
		}
	}
	label := model
	if name := a.effortLabel(); name != "" {
		label += " · " + name
	}
	picked := overlay.DropdownMenu(c, &a.modelMenu, overlay.DropdownMenuProps{Items: items}, func(t ui.Element) {
		action.StyleButton(c, t, label, action.ButtonProps{Variant: action.Text, Size: theme.Middle}).Label(a.modelTriggerLabel())
	})
	switch {
	case strings.HasPrefix(picked, "model:"):
		a.switchSessionModel(strings.TrimPrefix(picked, "model:"))
	case strings.HasPrefix(picked, "effort:"):
		a.effortChoice(strings.TrimPrefix(picked, "effort:"))
	}
}

// cmpDragOverlay covers the box while files are dragged over it; the box keeps the drop.
func (a *app) cmpDragOverlay(c *ui.Context) {
	tk := theme.TokensOf(c)
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(2).Justify(ui.Center).AlignItems(ui.Center).
		Radius(tk.BorderRadius).Background(tk.BgContainer).Border(1, tk.Border).BorderStyle(ui.BorderDashed).Children(func() {
		display.Empty(c, display.EmptyProps{Icon: lucide.Upload(), Title: "文件或图片拖动到此处即可添加", Description: "图片限制：最多 20 张，每张 20MB"})
	})
}

// cmpAttachmentRail is the horizontally scrolling row of staged files (REQ-011).
func (a *app) cmpAttachmentRail(c *ui.Context) {
	height := float32(28)
	for _, f := range a.pendingFiles {
		if f.IsImage {
			height = 56
			break
		}
	}
	arrow := func(svg *ui.SVG, title string) bool {
		return action.ActionIcon(c, svg, action.ActionIconProps{Size: theme.Small, Title: title}).Shrink(0).Clicked()
	}
	var remove, retry string
	ui.Row(c).Gap(4).AlignItems(ui.Center).MinWidth(0).Padding(4, 4, 0, 4).Children(func() {
		if a.attachmentCanScrollLeft() && arrow(lucide.ChevronLeft(), "向左滚动附件") {
			a.attachPending = -1
		}
		layout.ScrollArea(c, layout.ScrollAreaProps{Direction: layout.Horizontal, Fade: true, State: &a.attachScroll}, func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Height(height).Children(func() {
				for i := range a.pendingFiles {
					f := &a.pendingFiles[i]
					switch rm, rt := a.cmpAttachment(c.Key(f.Name), f); {
					case rm:
						remove = f.Name
					case rt:
						retry = f.Name
					}
				}
			})
		}).Grow(1).MinWidth(0).Height(height).Label("待发送附件")
		if a.attachmentCanScrollRight() && arrow(lucide.ChevronRight(), "向右滚动附件") {
			a.attachPending = 1
		}
	})
	if remove != "" {
		a.removeAttachment(remove)
	}
	if retry != "" {
		a.retryAttachment(retry)
	}
}

// cmpAttachment draws one staged file and reports whether it was asked to be removed or retried.
func (a *app) cmpAttachment(c *ui.Context, f *pendingAttachment) (remove, retry bool) {
	if f.IsImage {
		var src ui.ImageSource
		if bmp := f.cmpThumb(); bmp != nil {
			src = bmp
		}
		ui.Box(c).Shrink(0).Label("待发送图片").Children(func() {
			display.Image(c, src, display.ImageProps{Size: 56, Variant: display.ImageOutlined, NoPreview: true, Loading: f.Uploading, Failed: src == nil, Alt: f.Name})
			remove = action.ActionIcon(c, lucide.X(), action.ActionIconProps{BlockSize: 18, GlyphSize: 12, Variant: action.ActionIconFilled, Title: "移除图片 " + f.Name}).
				Absolute().Top(3).Right(3).ZIndex(1).Clicked()
		})
		return remove, false
	}
	label := f.Name
	switch {
	case f.Uploading:
		label += " · 上传中…"
	case !strings.HasSuffix(f.Name, "/"):
		label += " · " + fileCardMeta(f.Name, f.Bytes)
	}
	ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Label("待发送文件").Children(func() {
		if f.Failed {
			tag := display.Tag(c, "上传失败，点击重试", display.TagProps{Icon: lucide.TriangleAlert(), Color: display.TagError, Size: theme.Large}).Cursor(ui.CursorPointer)
			overlay.Tooltip(c, tag, f.Name, overlay.TooltipProps{})
			retry = tag.Clicked()
		} else {
			display.Tag(c, label, display.TagProps{Icon: cmpFileIcon(f.Name), Size: theme.Large}).MaxWidth(280)
		}
		remove = action.ActionIcon(c, lucide.X(), action.ActionIconProps{BlockSize: 20, GlyphSize: 12, Title: "移除文件 " + f.Name}).Clicked()
	})
	return remove, retry
}
