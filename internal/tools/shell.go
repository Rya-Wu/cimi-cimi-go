package tools

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// PersistentShell keeps one long-running bash process so the working
// directory, exported variables and shell options survive across calls —
// the persistent shell the original harness ships for its minimal preset
// (dsh-tool-bash-persistent). Commands go in over stdin; the result is
// collected until a per-call nonce marker line, so partial lines and
// model output can never be mistaken for the terminator. A dead or
// timed-out shell is torn down (whole process group) and transparently
// restarted on the next call.
type PersistentShell struct {
	mu        sync.Mutex
	dir       string
	env       []string
	path      string
	kind      string
	n         int // nonce counter
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	outR      *os.File
	buf       *bufio.Reader
	exited    bool
	exitKnown bool
	exitCode  int
}

// NewPersistentShell returns an idle shell that will start bash in dir on
// first use. Call Close to release the process when the owning agent is
// discarded.
func NewPersistentShell(dir string) *PersistentShell {
	if dir == "" {
		dir, _ = os.Getwd()
	}
	return &PersistentShell{dir: dir, env: os.Environ()}
}

// Use selects the shell program for the next start. An empty path keeps the platform default.
func (s *PersistentShell) Use(path, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.path = path
	s.kind = kind
}

// EnsureStarted launches the shell if it is not already running.
func (s *PersistentShell) EnsureStarted() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil {
		return nil
	}
	return s.start()
}

func (s *PersistentShell) program() (string, []string) {
	if s.path != "" {
		if s.kind == "powershell" {
			return s.path, []string{"-NoLogo", "-NoProfile", "-NoExit", "-Command", "function prompt { '' }"}
		}
		return s.path, []string{"--noprofile", "--norc"}
	}
	return shellProgram()
}

func (s *PersistentShell) commandPayload(command, end string) string {
	switch s.kind {
	case "powershell":
		return powershellPayload(command, end)
	case "bash":
		return bashPayload(command, end)
	default:
		return shellPayload(command, end)
	}
}

func bashPayload(command, end string) string {
	return command + "\n" +
		"__dsh_rc=$?\n" +
		"printf '\\n%s%d\\n' '" + end + "' \"$__dsh_rc\"\n"
}

func powershellPayload(command, end string) string {
	// Reset LASTEXITCODE before each command. A sticky non-zero value from an
	// earlier native exe was marking successful cmdlets as rc=1.
	return "$ProgressPreference = 'SilentlyContinue'\r\n" +
		"$global:LASTEXITCODE = 0\r\n" +
		command + "\r\n" +
		"if ($?) { $__dsh_rc = 0 } elseif ($null -ne $LASTEXITCODE -and $LASTEXITCODE -ne 0) { $__dsh_rc = $LASTEXITCODE } else { $__dsh_rc = 1 }\r\n" +
		"Write-Output ''\r\n" +
		"Write-Output ('" + end + "' + $__dsh_rc)\r\n" +
		"[Console]::Out.Flush()\r\n"
}

func (s *PersistentShell) start() error {
	name, args := s.program()
	cmd := exec.Command(name, args...)
	cmd.Dir = s.dir
	cmd.Env = s.env
	// Own process group: a timeout must take down command trees (make,
	// npm run …), not just the shell that spawned them.
	configureProcessGroup(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	r, w, err := os.Pipe()
	if err != nil {
		stdin.Close()
		return err
	}
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Start(); err != nil {
		stdin.Close()
		r.Close()
		w.Close()
		return err
	}
	// The child holds the write end now; ours must not block EOF.
	w.Close()
	s.cmd = cmd
	s.stdin = stdin
	s.outR = r
	s.buf = bufio.NewReaderSize(r, 32*1024)
	s.exited = false
	s.exitKnown = false
	return nil
}

// recordExitLocked stores the already-finished process code. A missing
// process state still counts as an ended shell with an unknown code.
func (s *PersistentShell) recordExitLocked() {
	s.exited = true
	s.exitKnown = false
	if s.cmd == nil {
		return
	}
	if s.cmd.ProcessState == nil && s.cmd.Process != nil {
		state, _ := s.cmd.Process.Wait()
		if state != nil {
			s.exitCode = state.ExitCode()
			s.exitKnown = true
			return
		}
	}
	if s.cmd.ProcessState != nil {
		s.exitCode = s.cmd.ProcessState.ExitCode()
		s.exitKnown = true
	}
}

// ExitStatus reports whether the shell ended on its own and the code to
// show. An unknown code is an em dash. A shell we killed or reset returns
// ended=false.
func (s *PersistentShell) ExitStatus() (code string, ended bool) {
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

// killLocked tears the current process down; next Run starts fresh.
func (s *PersistentShell) killLocked() {
	if s.cmd != nil {
		if s.cmd.Process != nil {
			_ = killProcessTree(s.cmd.Process)
			_, _ = s.cmd.Process.Wait()
		}
		_ = s.cmd.Wait()
	}
	if s.stdin != nil {
		_ = s.stdin.Close()
	}
	if s.outR != nil {
		_ = s.outR.Close()
	}
	s.cmd, s.stdin, s.outR, s.buf = nil, nil, nil, nil
}

// EndShellProcess kills one shell process. Tests replace it to force a cleanup failure.
var EndShellProcess = killProcessTree

// Close releases the shell process. If the process is still alive afterward,
// Close returns that error and keeps the handle so the caller can retry.
func (s *PersistentShell) Close() error {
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

// Connected reports whether the started shell process is still alive.
// A shell that has not been started is not connected.
func (s *PersistentShell) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil || s.cmd.Process == nil || s.exited {
		return false
	}
	return processAlive(s.cmd.Process)
}

// Interrupt kills the shell process and leaves the handle so the view can
// show that the connection dropped.
func (s *PersistentShell) Interrupt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd != nil && s.cmd.Process != nil {
		_ = killProcessTree(s.cmd.Process)
	}
}

// Running reports whether a bash process is alive right now (used by tests
// and for status display; lazily started shells report false before use).
func (s *PersistentShell) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil
}

// Run executes one command in the persistent shell. argsJSON matches the
// one-shot bash tool: {"command": string, "timeout_seconds"?: int}.
func (s *PersistentShell) Run(ctx context.Context, argsJSON string) (string, bool) {
	var a struct {
		Command   string `json:"command"`
		Workdir   string `json:"workdir"`
		TimeoutOK int    `json:"timeout_seconds"`
	}
	if err := args(context.Background(), argsJSON, &a); err != nil {
		return err.Error(), true
	}
	if strings.TrimSpace(a.Command) == "" {
		return "error: command is empty", true
	}
	if run, direct, handled := prepareShellCommand(a.Command, s.dir); handled {
		return direct, strings.HasPrefix(direct, "error:")
	} else if run != "" {
		if s.kind == "powershell" || (s.kind == "" && !shellIsBash()) {
			a.Command = powershellWorkdir(run, a.Workdir)
		} else {
			a.Command = scopeWorkdir(run, a.Workdir, true)
		}
	}
	if text, handled, failed := maybeHTTPCommand(ctx, a.Command); handled {
		return text, failed
	}
	timeout := resolveToolTimeout(a.TimeoutOK)

	s.mu.Lock()
	defer s.mu.Unlock()

	for attempt := 0; attempt < 2; attempt++ {
		if s.cmd == nil {
			if err := s.start(); err != nil {
				return "error: 启动持久 bash: " + err.Error(), true
			}
		}
		s.n++
		end := fmt.Sprintf("__DSH_END_%d_%x:__", s.n, time.Now().UnixNano()&0xffffffff)
		payload := s.commandPayload(a.Command, end)
		if _, err := io.WriteString(s.stdin, payload); err != nil {
			// Write failed before the command could run: restart and try
			// once in a fresh shell.
			s.killLocked()
			continue
		}
		out, rc, dead, timedOut := s.collectLocked(ctx, end, timeout)
		switch {
		case timedOut:
			s.killLocked()
			if ctx.Err() != nil {
				return "[canceled]", true
			}
			label := "无期限"
			if timeout > 0 {
				label = timeout.String()
			}
			return truncateWithSpill(out, OutputCapBytes) + fmt.Sprintf("\n[exit] 命令超时（%s），持久 shell 已重置，下次调用将在新 shell 中执行", label), true
		case dead:
			// The shell itself is gone (exit, kill $$, crash). Never
			// re-run the command — it may have had side effects.
			s.recordExitLocked()
			s.killLocked()
			return truncateWithSpill(out, OutputCapBytes) + "\n[exit] bash 会话已退出（执行了 exit 或进程终止）；状态已清零，下次调用将自动重启新 shell", true
		default:
			if rc != 0 {
				out += fmt.Sprintf("\n[exit] rc=%d", rc)
			}
			if out == "" {
				out = "(no output)"
			}
			return truncateWithSpill(out, OutputCapBytes), rc != 0
		}
	}
	return "error: 持久 bash 无法接收命令，已重置", true
}

// collectLocked reads output lines until the marker, the deadline or EOF.
// A single mutex spans write+read, so calls never interleave.
func (s *PersistentShell) collectLocked(ctx context.Context, end string, timeout time.Duration) (out string, rc int, dead, timedOut bool) {
	// A Windows pipe ignores read deadlines. Closing it and killing the
	// process tree is what unblocks a stuck command, including user cancel.
	var forced atomic.Bool
	watchDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			forced.Store(true)
			if s.cmd != nil && s.cmd.Process != nil {
				_ = killProcessTree(s.cmd.Process)
			}
			if s.outR != nil {
				_ = s.outR.Close()
			}
		case <-watchDone:
		}
	}()
	defer close(watchDone)

	if timeout > 0 {
		_ = s.outR.SetReadDeadline(time.Now().Add(timeout))
	} else {
		_ = s.outR.SetReadDeadline(time.Time{})
	}
	defer func() { _ = s.outR.SetReadDeadline(time.Time{}) }()
	var stop *time.Timer
	if timeout > 0 {
		stop = time.AfterFunc(timeout, func() {
			forced.Store(true)
			if s.cmd != nil {
				_ = killProcessTree(s.cmd.Process)
			}
			if s.outR != nil {
				_ = s.outR.Close()
			}
		})
		defer stop.Stop()
	}

	var lines []string
	for {
		line, err := s.buf.ReadString('\n')
		if err != nil {
			if line != "" {
				lines = append(lines, line)
			}
			if ctx.Err() == nil && (forced.Load() || errors.Is(err, os.ErrDeadlineExceeded)) {
				timedOut = true
			} else {
				dead = true
			}
			break
		}
		if strings.HasPrefix(line, end) {
			if v, perr := strconv.Atoi(strings.TrimSpace(line[len(end):])); perr == nil {
				rc = v
			} else {
				dead = true
			}
			break
		}
		lines = append(lines, line)
	}
	// The marker's leading newline leaves one empty line; drop it.
	if n := len(lines); n > 0 && strings.TrimRight(lines[n-1], "\n") == "" && !timedOut && !dead {
		lines = lines[:n-1]
	}
	for _, l := range lines {
		out += l
	}
	out = decodeConsoleOutput([]byte(out))
	return strings.TrimRight(out, "\n"), rc, dead, timedOut
}
