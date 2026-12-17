package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWebToolCard(t *testing.T) {
	sources, truncated, ok := parseWebSearch("1. Titled\n   https://example.com/a\n   excerpt\n\n2. Other\n   https://plain.example.org/b\n")
	if !ok || truncated || len(sources) != 2 || sources[0].title != "Titled" || sources[0].url != "https://example.com/a" || sources[0].snippet != "excerpt" || sources[1].title != "Other" {
		t.Fatalf("search parse %#v %v %v", sources, truncated, ok)
	}
	if webLinkLabel("https://plain.example.org/b", "") != "plain.example.org" {
		t.Fatalf("hostname %q", webLinkLabel("https://plain.example.org/b", ""))
	}
	if webLinkLabel("file:///etc/passwd", "") != "file:///etc/passwd" {
		t.Fatal("file label")
	}
	if webSafeHTTP("javascript:alert(1)") || !webSafeHTTP("https://example.com") {
		t.Fatal("safe href")
	}
	empty, truncated, ok := parseWebSearch("(无搜索结果，或被限流；请稍后重试或用 web_fetch 直接访问)")
	if !ok || truncated || len(empty) != 0 {
		t.Fatalf("empty %#v", empty)
	}
	var b strings.Builder
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&b, "%d. Source %d\n   https://site-%d.example.com/page\n\n", i, i, i)
	}
	capped, truncated, ok := parseWebSearch(strings.TrimSpace(b.String()))
	if !ok || !truncated || len(capped) != 8 {
		t.Fatalf("cap %#v %v", capped, truncated)
	}
	status, trunc, ok := parseWebFetch("[HTTP 200]\nhello\n…[已截断]")
	if !ok || status != 200 || !trunc {
		t.Fatalf("fetch trunc %d %v %v", status, trunc, ok)
	}
	status, trunc, ok = parseWebFetch("(HTTP 404，无文本内容)")
	if !ok || status != 404 || trunc {
		t.Fatalf("fetch empty %d %v", status, trunc)
	}
	status, trunc, ok = parseWebFetch("已保存 cat.jpg（HTTP 200，34992 字节，image/jpeg）")
	if !ok || status != 200 || trunc {
		t.Fatalf("fetch save %d %v %v", status, trunc, ok)
	}
	if webFetchSavePath(`{"url":"https://x","path":"cat.jpg"}`) != "cat.jpg" {
		t.Fatal("save path")
	}
	if _, _, ok = parseWebFetch("error: timeout"); ok {
		t.Fatal("error parsed")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)

	a := newTestApp(t)
	a.page = "chat"
	show := func(msg *uiMsg) *ui.Tester {
		a.rightOpen = false
		a.rightTabs = nil
		a.rightIndex = 0
		a.rightGuide = true
		a.errText = ""
		showToolMsg(a, msg)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		return tt
	}
	joined := func(tt *ui.Tester) string { return strings.Join(tt.Texts(), "\n") }

	search := show(&uiMsg{id: 1, role: "tool", done: true, tool: &toolView{
		name: "web_search", args: `{"query":"cimi"}`,
		result: "1. Titled\n   " + srv.URL + "\n   excerpt\n\n2. Other\n   https://plain.example.org/b\n",
		open:   true,
	}})
	text := joined(search)
	if !strings.Contains(text, "Titled") || !strings.Contains(text, "excerpt") || !strings.Contains(text, "Other") || strings.Contains(text, "参数") || strings.Contains(text, "未找到结果") {
		t.Fatalf("search: %v", search.Texts())
	}
	if err := search.Click("打开 " + srv.URL); err != nil {
		t.Fatal(err)
	}
	search.Frame()
	if !a.rightOpen {
		t.Fatal("search link did not open the right sidebar")
	}

	none := show(&uiMsg{id: 2, role: "tool", done: true, tool: &toolView{
		name: "web_search", args: `{"query":"zzz"}`, result: "(无搜索结果，或被限流；请稍后重试或用 web_fetch 直接访问)", open: true,
	}})
	if !none.HasText("未找到结果") || none.HasText("参数") {
		t.Fatalf("empty ui: %v", none.Texts())
	}

	cut := show(&uiMsg{id: 3, role: "tool", done: true, tool: &toolView{
		name: "web_search", args: `{"query":"q"}`, result: strings.TrimSpace(b.String()), open: true,
	}})
	if !cut.HasText("来源列表已截断") || !cut.HasText("Source 1") || !cut.HasText("Source 8") {
		t.Fatalf("truncated: %v", cut.Texts())
	}

	unsafe := show(&uiMsg{id: 4, role: "tool", done: true, tool: &toolView{
		name: "web_search", args: `{"query":"x"}`,
		result: "1. Dangerous\n   javascript:alert(1)\n\n2. Raw\n   not a url\n",
		open:   true,
	}})
	if !unsafe.HasText("Dangerous") || !unsafe.HasText("Raw") {
		t.Fatalf("unsafe: %v", unsafe.Texts())
	}

	fetch := show(&uiMsg{id: 5, role: "tool", done: true, tool: &toolView{
		name: "web_fetch", args: `{"url":"` + srv.URL + `/page"}`, result: "[HTTP 200]\nhello body\n…[已截断]", open: true,
	}})
	text = joined(fetch)
	if !strings.Contains(text, srv.URL+"/page") || !strings.Contains(text, "HTTP 200") || !strings.Contains(text, "内容已截断") || strings.Contains(text, "hello body") || strings.Contains(text, "参数") {
		t.Fatalf("fetch: %v", fetch.Texts())
	}

	missing := show(&uiMsg{id: 6, role: "tool", done: true, tool: &toolView{
		name: "web_fetch", args: `{"url":"https://example.com/missing"}`, result: "(HTTP 404，无文本内容)", open: true,
	}})
	if !missing.HasText("HTTP 404") || missing.HasText("内容已截断") {
		t.Fatalf("404: %v", missing.Texts())
	}

	fileURL := show(&uiMsg{id: 7, role: "tool", done: true, tool: &toolView{
		name: "web_fetch", args: `{"url":"file:///etc/passwd"}`, result: "[HTTP 200]\nx", open: true,
	}})
	if !fileURL.HasText("file:///etc/passwd") || !fileURL.HasText("HTTP 200") {
		t.Fatalf("file fetch: %v", fileURL.Texts())
	}

	failed := show(&uiMsg{id: 8, role: "tool", done: true, tool: &toolView{
		name: "web_search", args: `{"query":"x"}`, result: "error: timeout", failed: true, open: true,
	}})
	if !failed.HasText("error: timeout") || failed.HasText("未找到结果") {
		t.Fatalf("failed: %v", failed.Texts())
	}

	running := show(&uiMsg{id: 9, role: "tool", tool: &toolView{
		name: "web_fetch", args: `{"url":"https://example.com"}`, running: true, open: true,
	}})
	if running.HasText("HTTP") || running.HasText("参数") {
		t.Fatalf("running: %v", running.Texts())
	}
}
