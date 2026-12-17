//go:build !windows

package tools

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func shellProgram() (string, []string) {
	return "bash", []string{"--noprofile", "--norc"}
}

func interactiveShellProgram() (string, []string) {
	return "bash", []string{"--noprofile", "--norc"}
}

func shellIsBash() bool { return true }

func commandProgram(command string) (string, []string) {
	return "bash", []string{"-c", command}
}

func shellCommand(command string) (string, []string, func()) {
	name, args := commandProgram(command)
	return name, args, func() {}
}

func runCaptured(ctx context.Context, name string, args []string, dir string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	configureProcessGroup(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func processAlive(p *os.Process) bool {
	if p == nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}

func killProcessTree(p *os.Process) error {
	if p == nil {
		return nil
	}
	return syscall.Kill(-p.Pid, syscall.SIGKILL)
}

func shellPayload(command, end string) string {
	return command + "\n" +
		"__dsh_rc=$?\n" +
		"printf '\\n%s%d\\n' '" + end + "' \"$__dsh_rc\"\n"
}
