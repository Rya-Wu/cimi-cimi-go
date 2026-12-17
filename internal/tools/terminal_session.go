package tools

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	gopty "github.com/aymanbagabas/go-pty"
	mgterm "github.com/egoist/mygo/plugins/terminal"
)

const terminalScreenCap = 256 * 1024

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?=]*[A-Za-z@]|\x1b\][^\x07]*(?:\x07|\x1b\\)|\x1b[()][0-9A-Za-z]|\x1b[=>]`)

// TerminalSession is a sidebar PTY: ConPTY on Windows, a posix PTY elsewhere.
// When libghostty-vt loads, the screen is a Ghostty emulator (xterm-256color);
// otherwise output is kept as stripped text.
type TerminalSession struct {
	mu sync.Mutex

	dir, path, kind string

	pty  gopty.Pty
	cmd  *gopty.Cmd
	conn *onceCloser
	vt   *mgterm.Terminal

	screen   []byte
	onOutput func()

	exited    bool
	exitKnown bool
	exitCode  int
	waitOnce  sync.Once
}

type onceCloser struct {
	io.ReadWriteCloser
	once sync.Once
	err  error
}

func (c *onceCloser) Close() error {
	c.once.Do(func() { c.err = c.ReadWriteCloser.Close() })
	return c.err
}

// Resize lets the Ghostty view size the PTY to the cells it shows, so the
// shell wraps and redraws its prompt at the view's width.
func (c *onceCloser) Resize(cols, rows int) error {
	if p, ok := c.ReadWriteCloser.(gopty.Pty); ok && cols > 0 && rows > 0 {
		return p.Resize(cols, rows)
	}
	return nil
}

// NewTerminalSession returns an idle PTY session that starts on EnsureStarted.
func NewTerminalSession(dir string) *TerminalSession {
	if dir == "" {
		dir, _ = os.Getwd()
	}
	return &TerminalSession{dir: dir}
}

// Use selects the shell program for the next start.
func (s *TerminalSession) Use(path, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path = path
	s.kind = kind
}

// SetOnOutput is called from a reader goroutine after new bytes arrive
// when the Ghostty view is not driving frames.
func (s *TerminalSession) SetOnOutput(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onOutput = fn
}

func (s *TerminalSession) program() (string, []string) {
	if s.path != "" {
		if s.kind == "powershell" {
			return s.path, []string{"-NoLogo", "-NoProfile"}
		}
		return s.path, []string{"--noprofile", "--norc"}
	}
	return interactiveShellProgram()
}

func enterBytes() []byte {
	if runtime.GOOS == "windows" {
		return []byte{'\r', '\n'}
	}
	return []byte{'\n'}
}

// EnsureStarted launches the PTY if it is not already running.
func (s *TerminalSession) EnsureStarted() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil {
		return nil
	}
	return s.startLocked()
}

func (s *TerminalSession) startLocked() error {
	name, args := s.program()
	resolved, err := exec.LookPath(name)
	if err != nil {
		return err
	}
	p, err := gopty.New()
	if err != nil {
		return err
	}
	cmd := p.Command(resolved, args...)
	cmd.Dir = s.dir
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return err
	}
	_ = p.Resize(80, 24)
	s.pty = p
	s.cmd = cmd
	s.conn = &onceCloser{ReadWriteCloser: p}
	s.exited = false
	s.exitKnown = false
	s.waitOnce = sync.Once{}
	s.waitOnce.Do(func() {
		go s.reap()
	})
	if err := mgterm.Load(); err == nil {
		term, err := mgterm.New(mgterm.Options{
			Conn: s.conn,
			Dir:  s.dir,
			Env:  []string{"TERM=xterm-256color", "COLORTERM=truecolor"},
			OnExit: func(code int) {
				s.mu.Lock()
				s.exited = true
				s.exitCode = code
				s.exitKnown = true
				s.mu.Unlock()
			},
		})
		if err == nil {
			s.vt = term
			return nil
		}
	}
	go s.pump()
	return nil
}

func (s *TerminalSession) reap() {
	if s.cmd == nil || s.cmd.Process == nil {
		return
	}
	state, err := s.cmd.Process.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exited = true
	if err == nil && state != nil {
		s.exitCode = state.ExitCode()
		s.exitKnown = true
	}
}

func (s *TerminalSession) pump() {
	buf := make([]byte, 32*1024)
	for {
		s.mu.Lock()
		p := s.pty
		s.mu.Unlock()
		if p == nil {
			return
		}
		n, err := p.Read(buf)
		if n > 0 {
			s.appendScreen(buf[:n])
			s.fireOutput()
		}
		if err != nil {
			return
		}
	}
}

func (s *TerminalSession) appendScreen(chunk []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	text := ansiEscape.ReplaceAll(bytes.ReplaceAll(chunk, []byte{'\r'}, nil), nil)
	s.screen = append(s.screen, text...)
	if len(s.screen) > terminalScreenCap {
		s.screen = append([]byte(nil), s.screen[len(s.screen)-terminalScreenCap:]...)
	}
}

func (s *TerminalSession) fireOutput() {
	s.mu.Lock()
	fn := s.onOutput
	s.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// Emulator is the Ghostty terminal, or nil when the native library is missing.
func (s *TerminalSession) Emulator() *mgterm.Terminal {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vt
}

// Screen is the current visible text, including scrollback when Ghostty is loaded.
func (s *TerminalSession) Screen() string {
	s.mu.Lock()
	vt := s.vt
	plain := string(s.screen)
	s.mu.Unlock()
	if vt != nil {
		if text := strings.TrimSpace(vt.Text()); text != "" {
			return vt.Text()
		}
	}
	return plain
}

// Write sends raw bytes to the PTY, as typed input.
func (s *TerminalSession) Write(p []byte) error {
	if err := s.EnsureStarted(); err != nil {
		return err
	}
	s.mu.Lock()
	vt := s.vt
	conn := s.conn
	s.mu.Unlock()
	if vt != nil {
		vt.Send(p)
		return nil
	}
	if conn == nil {
		return io.ErrClosedPipe
	}
	_, err := conn.Write(p)
	return err
}

// Run writes one line and waits for the screen to settle. The JSON matches
// the bash tool so existing sidebar tests keep their call sites.
func (s *TerminalSession) Run(ctx context.Context, argsJSON string) (string, bool) {
	var a struct {
		Command   string `json:"command"`
		TimeoutOK int    `json:"timeout_seconds"`
	}
	if err := args(context.Background(), argsJSON, &a); err != nil {
		return err.Error(), true
	}
	if strings.TrimSpace(a.Command) == "" {
		return "error: command is empty", true
	}
	if err := s.EnsureStarted(); err != nil {
		return "error: 启动持久 bash: " + err.Error(), true
	}
	before := s.Screen()
	if err := s.Write(append([]byte(a.Command), enterBytes()...)); err != nil {
		return "error: 持久 bash 无法接收命令，已重置", true
	}
	timeout := resolveToolTimeout(a.TimeoutOK)
	if timeout <= 0 {
		timeout = 30 * time.Second // interactive echo wait only; not a tool ceiling
	}
	if dl, ok := ctx.Deadline(); ok {
		if remain := time.Until(dl); remain > 0 && remain < timeout {
			timeout = remain
		}
	}
	out := s.waitDelta(before, a.Command, timeout)
	if ctx.Err() != nil {
		return "[canceled]", true
	}
	if !s.Connected() {
		return out + "\n[exit] bash 会话已退出（执行了 exit 或进程终止）；状态已清零，下次调用将自动重启新 shell", true
	}
	return out, false
}

func (s *TerminalSession) waitDelta(before, needle string, timeout time.Duration) string {
	if timeout > 8*time.Second {
		timeout = 8 * time.Second
	}
	deadline := time.Now().Add(timeout)
	last := before
	idleAt := time.Time{}
	for time.Now().Before(deadline) {
		now := s.Screen()
		if now != last {
			last = now
			idleAt = time.Now()
		}
		ready := now != before
		if needle != "" {
			// The echoed command wraps at the PTY width.
			ready = strings.Contains(strings.ReplaceAll(now, "\n", ""), needle) && now != before
		}
		if ready && !idleAt.IsZero() && time.Since(idleAt) > 250*time.Millisecond {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if last == before {
		return ""
	}
	if strings.HasPrefix(last, before) {
		return last[len(before):]
	}
	return last
}

// ExitStatus reports whether the shell ended on its own and the code to show.
func (s *TerminalSession) ExitStatus() (code string, ended bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.exited {
		return "", false
	}
	if !s.exitKnown {
		return "—", true
	}
	return strconv.Itoa(s.exitCode), true
}

// Close releases the PTY. If the process is still alive afterward, Close
// returns that error and keeps the handle so the caller can retry.
func (s *TerminalSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		err := EndShellProcess(s.cmd.Process)
		if err != nil && processAlive(s.cmd.Process) {
			return err
		}
	}
	s.killLocked()
	return nil
}

func (s *TerminalSession) killLocked() {
	if s.vt != nil {
		_ = s.vt.Close()
		s.vt = nil
	}
	if s.cmd != nil && s.cmd.Process != nil {
		_ = killProcessTree(s.cmd.Process)
	}
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	s.pty = nil
	s.cmd = nil
}

// Connected reports whether the started PTY process is still alive.
func (s *TerminalSession) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil || s.cmd.Process == nil || s.exited {
		return false
	}
	return processAlive(s.cmd.Process)
}

// Interrupt kills the process and leaves the handle so the view can show
// that the connection dropped.
func (s *TerminalSession) Interrupt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		_ = killProcessTree(s.cmd.Process)
	}
}

// Running reports whether a PTY process handle is held.
func (s *TerminalSession) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}
