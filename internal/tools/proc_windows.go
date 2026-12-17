//go:build windows

package tools

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	bashProbe sync.Once
	bashOK    bool
)

// bashInstalled reports whether bash is on PATH and can run a command.
// The result is cached for the process; adding bash to PATH takes effect
// on the next launch.
func bashInstalled() bool {
	bashProbe.Do(func() {
		path, err := exec.LookPath("bash")
		if err != nil {
			return
		}
		cmd := exec.Command(path, "-c", "echo ok")
		HideConsole(cmd)
		out, err := cmd.CombinedOutput()
		bashOK = err == nil && strings.Contains(string(out), "ok")
	})
	return bashOK
}

func shellIsBash() bool { return false }

func pwshExe() string {
	if path, err := exec.LookPath("pwsh"); err == nil {
		return path
	}
	return "powershell.exe"
}

func shellProgram() (string, []string) {
	return pwshExe(), []string{"-NoLogo", "-NoProfile", "-NoExit", "-Command", "$ProgressPreference='SilentlyContinue'; function prompt { '' }"}
}

func interactiveShellProgram() (string, []string) {
	return pwshExe(), []string{"-NoLogo", "-NoProfile"}
}

func commandProgram(command string) (string, []string) {
	return pwshExe(), []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodePowerShell(pwshScript(command))}
}

// pwshScript turns off the progress host. With no console, that host waits
// forever and the pipe never closes.
func pwshScript(command string) string {
	return "$ProgressPreference = 'SilentlyContinue'\r\n" + command
}

func encodePowerShell(command string) string {
	units := utf16.Encode([]rune(command))
	buf := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(buf[i*2:], unit)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// shellCommand runs a script without a workspace file. A script that would
// overflow the process command line falls back to a system temp file, which
// is removed when the process finishes.
func shellCommand(command string) (string, []string, func()) {
	name, args := commandProgram(command)
	if len(strings.Join(args, " ")) < 30000 {
		return name, args, func() {}
	}
	f, err := os.CreateTemp("", "cimi-pwsh-*.ps1")
	if err != nil {
		return name, args, func() {}
	}
	path := f.Name()
	_, werr := f.WriteString("\uFEFF" + pwshScript(command))
	cerr := f.Close()
	if werr != nil || cerr != nil {
		os.Remove(path)
		return name, args, func() {}
	}
	return pwshExe(), []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-File", path}, func() { os.Remove(path) }
}

// runCaptured runs one command and returns its combined output. Descendants
// go in a job that dies when the job handle closes, so a child that inherited
// the output pipe cannot keep the read blocked after the command itself ends.
func runCaptured(ctx context.Context, name string, args []string, dir string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	if stdin, err := os.Open(os.DevNull); err == nil {
		cmd.Stdin = stdin
		defer stdin.Close()
	}
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	cmd.Stdout = w
	cmd.Stderr = w
	HideConsole(cmd)
	configureProcessGroup(cmd)
	job := newKillJob()
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		closeJob(job)
		return "", err
	}
	w.Close()
	assignJob(job, cmd.Process.Pid)
	var buf bytes.Buffer
	readDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(readDone)
	}()
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()
	var runErr error
	select {
	case runErr = <-waitDone:
	case <-ctx.Done():
		closeJob(job)
		job = 0
		_ = killProcessTree(cmd.Process)
		runErr = <-waitDone
		if runErr == nil {
			runErr = ctx.Err()
		}
	}
	closeJob(job)
	_ = killProcessTree(cmd.Process)
	_ = r.Close()
	<-readDone
	return buf.String(), runErr
}

func newKillJob() windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		windows.CloseHandle(job)
		return 0
	}
	return job
}

func assignJob(job windows.Handle, pid int) {
	if job == 0 || pid <= 0 {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_ = windows.AssignProcessToJobObject(job, h)
}

func closeJob(job windows.Handle) {
	if job != 0 {
		_ = windows.CloseHandle(job)
	}
}

func processAlive(p *os.Process) bool {
	if p == nil {
		return false
	}
	h, err := syscall.OpenProcess(0x1000, false, uint32(p.Pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259
}

func killProcessTree(p *os.Process) error {
	if p == nil {
		return nil
	}
	cmd := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(p.Pid))
	HideConsole(cmd)
	return cmd.Run()
}

func shellPayload(command, end string) string {
	return powershellPayload(command, end)
}
