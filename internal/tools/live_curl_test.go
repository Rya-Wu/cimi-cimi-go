package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebFetchSavesRawBody is the harness-aligned download path: Go HTTP
// writes the bytes. Shell curl on Windows often fails TLS (exit 35/52).
func TestWebFetchSavesRawBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte{0xff, 0xd8, 0xff, 0xd9, 0x00, 0x01, 0x02, 0x03})
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	b, _ := json.Marshal(map[string]any{"url": srv.URL + "/cat", "path": "pics/cat.jpg"})
	out, failed := ByName("web_fetch").Run(context.Background(), string(b), dir)
	if failed || !strings.Contains(out, "已保存 pics/cat.jpg") {
		t.Fatalf("failed=%v out=%q", failed, out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "pics", "cat.jpg"))
	if err != nil || len(got) != 8 {
		t.Fatalf("file=%v err=%v", got, err)
	}
}

func TestLiveWebFetchSaveImage(t *testing.T) {
	if os.Getenv("CIMI_LIVE_NET") == "" {
		t.Skip("set CIMI_LIVE_NET=1")
	}
	dir := t.TempDir()
	b, _ := json.Marshal(map[string]any{
		"url":  "https://cataas.com/cat?width=400",
		"path": "kitten.jpg",
	})
	out, failed := ByName("web_fetch").Run(context.Background(), string(b), dir)
	t.Logf("failed=%v out=%s", failed, out)
	if failed {
		t.Fatal(out)
	}
	fi, err := os.Stat(filepath.Join(dir, "kitten.jpg"))
	if err != nil || fi.Size() < 100 {
		t.Fatalf("saved=%v size err=%v out=%s", fi, err, out)
	}
}
