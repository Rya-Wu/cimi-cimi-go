package main

import "testing"

func TestBrowserAddressRules(t *testing.T) {
	cases := []struct {
		in, err string
	}{
		{"", "请输入地址。"},
		{"file:///C:/notes.md", "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。"},
		{"file:/work/index.html", "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。"},
		{"ftp:/example.com/file", "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。"},
		{"javascript:alert(1)", "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。"},
		{"data:text/html,hi", "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。"},
		{"ftp://example.com", "只支持 HTTP 和 HTTPS 地址；本地文件请使用文档预览。"},
		{"https://user:secret@example.com", "地址不能包含用户名或密码。"},
		{"http://", "这个地址无效或过长。"},
	}
	for _, tc := range cases {
		_, errText := normalizeBrowserURL(tc.in)
		if errText != tc.err {
			t.Fatalf("%q: got %q want %q", tc.in, errText, tc.err)
		}
	}
	got, errText := normalizeBrowserURL("example.com/docs")
	if errText != "" || got != "https://example.com/docs" {
		t.Fatalf("bare host: %q %q", got, errText)
	}
}
