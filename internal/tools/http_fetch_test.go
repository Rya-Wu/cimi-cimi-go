package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestCurlAndFetchSucceedFirstTry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html><body>合肥 晴 22°C</body></html>"))
	}))
	t.Cleanup(srv.Close)
	cases := []string{
		`curl -sL "` + srv.URL + `"`,
		`curl -s ` + srv.URL,
		`wget -q -O - ` + srv.URL,
	}
	passed := 0
	for _, command := range cases {
		out, failed := ByName("bash").Run(context.Background(), `{"command":`+strconv.Quote(command)+`}`, t.TempDir())
		if failed || !strings.Contains(out, "合肥") {
			t.Errorf("command failed: %s\n%s", command, out)
			continue
		}
		passed++
	}
	out, failed := ByName("web_fetch").Run(context.Background(), `{"url":"`+srv.URL+`"}`, t.TempDir())
	if failed || !strings.Contains(out, "合肥") {
		t.Fatalf("web_fetch: failed=%v out=%s", failed, out)
	}
	passed++
	if passed < 4 {
		t.Fatalf("passed %d/4", passed)
	}
}

func TestCommandMatrixPassRate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("matrix-ok"))
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	commands := []string{
		"echo matrix-ok",
		"echo alpha&& echo beta",
		`curl -sL "` + srv.URL + `"`,
		"curl -s " + srv.URL,
		"wget -q -O - " + srv.URL,
	}
	passed := 0
	for _, command := range commands {
		out, failed := ByName("bash").Run(context.Background(), `{"command":`+strconv.Quote(command)+`}`, dir)
		if failed || !strings.Contains(out, "matrix-ok") && !strings.Contains(out, "alpha") {
			t.Errorf("fail %q -> %v %q", command, failed, out)
			continue
		}
		passed++
	}
	if _, failed := ByName("web_fetch").Run(context.Background(), `{"url":"`+srv.URL+`"}`, dir); !failed {
		passed++
	} else {
		t.Error("web_fetch failed")
	}
	total := len(commands) + 1
	if passed*100/total < 95 {
		t.Fatalf("pass rate %d/%d", passed, total)
	}
}

func TestLocalCommandsPassRate(t *testing.T) {
	dir := t.TempDir()
	commands := []string{
		`echo hello-cimi`,
		`echo one&& echo two`,
	}
	passed := 0
	for _, command := range commands {
		out, failed := ByName("bash").Run(context.Background(), `{"command":`+strconv.Quote(command)+`}`, dir)
		if failed || strings.TrimSpace(out) == "" {
			t.Errorf("%s -> failed=%v out=%q", command, failed, out)
			continue
		}
		passed++
	}
	if passed*100/len(commands) < 95 && passed != len(commands) {
		t.Fatalf("pass rate %d/%d", passed, len(commands))
	}
}

