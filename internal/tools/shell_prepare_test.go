package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestPrepareMessyWindowsWrite(t *testing.T) {
	dir := t.TempDir()
	command := "cd /d " + dir + ` && node -e "require(’fs‘).writeFileSync('.og,txt', 'OUT\N')" 2 >&1 & ping -n 3 127.0.0.1 > null & dir .og.txt`
	out, failed := ByName("bash").Run(context.Background(), `{"command":"`+escapeJSON(command)+`"}`, dir)
	if failed || !strings.Contains(out, "已写入") {
		t.Fatalf("failed=%v out=%s", failed, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".og.txt"))
	if err != nil || string(b) != "OUT\n" {
		t.Fatalf("file %q err=%v", b, err)
	}
}

func TestPrepareKeepsDirectoryChange(t *testing.T) {
	run, direct, handled := prepareShellCommand("cd sub && go test", t.TempDir())
	if handled || direct != "" || run != "cd sub && go test" {
		t.Fatalf("run=%q direct=%q handled=%v", run, direct, handled)
	}
	scoped := scopeWorkdir("go test", "pkg/a", true)
	if scoped != "(cd 'pkg/a' && go test)" {
		t.Fatalf("scoped %q", scoped)
	}
}

func TestWindowsShellIsFreshPwsh(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows shell")
	}
	if ShellToolName() != "pwsh" {
		t.Fatal(ShellToolName())
	}
	specs := SpecsFor([]string{"bash"})
	if len(specs) != 1 || specs[0].Function.Name != "pwsh" || !strings.Contains(specs[0].Function.Description, "$env:NAME") {
		t.Fatalf("spec %+v", specs)
	}
	name, args := commandProgram("Get-Location")
	low := strings.ToLower(name)
	if !strings.Contains(low, "pwsh") && !strings.Contains(low, "powershell") {
		t.Fatal(name)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-NonInteractive") || !strings.Contains(joined, "-EncodedCommand") || strings.Contains(joined, "Get-Location") {
		t.Fatal(args)
	}
	raw, err := base64.StdEncoding.DecodeString(args[len(args)-1])
	if err != nil {
		t.Fatal(err)
	}
	decoded := string(utf16.Decode(uint16LE(raw)))
	if !strings.Contains(decoded, "Get-Location") || !strings.Contains(decoded, "SilentlyContinue") {
		t.Fatalf("decoded %q", decoded)
	}
}

func uint16LE(b []byte) []uint16 {
	out := make([]uint16, len(b)/2)
	for i := range out {
		out[i] = uint16(b[i*2]) | uint16(b[i*2+1])<<8
	}
	return out
}

func TestPwshRunsQuotedScriptWithoutFile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows shell")
	}
	dir := t.TempDir()
	body, err := json.Marshal(map[string]string{
		"description": "Print a quoted value",
		"command":     "$name = \"天气\"\nWrite-Output \"result=$name\"",
	})
	if err != nil {
		t.Fatal(err)
	}
	out, failed := ByName("bash").Run(context.Background(), string(body), dir)
	if failed || !strings.Contains(out, "result=天气") {
		t.Fatalf("failed=%v out=%q", failed, out)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("script left files: %v", entries)
	}
}

func TestPrepareKeepsSimpleCommand(t *testing.T) {
	run, direct, handled := prepareShellCommand("echo hello", t.TempDir())
	if handled || direct != "" || run != "echo hello" {
		t.Fatalf("run=%q direct=%q handled=%v", run, direct, handled)
	}
}

func escapeJSON(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
