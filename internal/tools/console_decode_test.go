package tools

import (
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestDecodeConsoleOutputUTF8Passthrough(t *testing.T) {
	in := []byte("驱动器 C 中的卷是系统\n")
	if got := decodeConsoleOutput(in); got != string(in) {
		t.Fatalf("got %q", got)
	}
}

func TestDecodeConsoleOutputGBK(t *testing.T) {
	raw, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("已复制 1 个文件"))
	if err != nil {
		t.Fatal(err)
	}
	got := decodeConsoleOutput(raw)
	if got != "已复制 1 个文件" {
		t.Fatalf("got %q want 已复制 1 个文件", got)
	}
}
