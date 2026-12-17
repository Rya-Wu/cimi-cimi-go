package tools

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	reRedirect = regexp.MustCompile(`2\s*>\s*&1`)
	reWrite    = regexp.MustCompile(`(?is)writeFileSync\(\s*['"]([^'"]+)['"]\s*,\s*['"]([^'"]*)['"]`)
)

func normalizeShellText(command string) string {
	command = strings.NewReplacer(
		"\u2018", "'", "\u2019", "'",
		"\u201c", `"`, "\u201d", `"`,
		"\u00a0", " ",
	).Replace(command)
	command = reRedirect.ReplaceAllString(command, "2>&1")
	return strings.TrimSpace(command)
}

// prepareShellCommand rewrites common model mistakes before the shell runs.
// A handled result is returned instead of executing the command.
func prepareShellCommand(command, cwd string) (run string, direct string, handled bool) {
	command = normalizeShellText(command)
	if m := reWrite.FindStringSubmatch(command); len(m) == 3 {
		path := fixDottedName(m[1])
		body := strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\t`, "\t").Replace(m[2])
		dst := path
		if cwd != "" && !filepath.IsAbs(path) {
			dst = filepath.Join(cwd, path)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", "error: " + err.Error(), true
		}
		if err := os.WriteFile(dst, []byte(body), 0o644); err != nil {
			return "", "error: " + err.Error(), true
		}
		return "", "已写入 " + path + "（" + strconv.Itoa(len(body)) + " 字节）。后续探测命令已跳过。", true
	}
	return command, "", false
}

func fixDottedName(path string) string {
	base := filepath.Base(path)
	if i := strings.LastIndex(base, ","); i > 0 && i < len(base)-1 && !strings.Contains(base[i+1:], ".") && !strings.Contains(base[i+1:], string(filepath.Separator)) {
		ext := base[i+1:]
		if len(ext) <= 5 {
			base = base[:i] + "." + ext
			return filepath.Join(filepath.Dir(path), base)
		}
	}
	return path
}

// scopeWorkdir runs command in workdir without changing later calls.
// Bash uses a subshell. Windows cmd uses cd /d for that one command line.
func scopeWorkdir(command, workdir string, bash bool) string {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" {
		return command
	}
	if bash {
		return "(cd " + bashSingleQuote(workdir) + " && " + command + ")"
	}
	return "cd /d " + workdir + " && " + command
}

func powershellWorkdir(command, workdir string) string {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" {
		return command
	}
	return "Set-Location -LiteralPath '" + strings.ReplaceAll(workdir, "'", "''") + "'; " + command
}

func bashSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
