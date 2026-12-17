package main

import "testing"

func TestPlanReviewSummary(t *testing.T) {
	title, description := planReviewSummary("# 登录计划\n\n先补测试，再改登录。")
	if title != "登录计划" || description != "先补测试，再改登录。" {
		t.Fatalf("summary %q %q", title, description)
	}
	title, description = planReviewSummary("# Release notes\n\nFirst **paragraph** with [a link](https://example.com).")
	if title != "Release notes" || description != "First paragraph with a link." {
		t.Fatalf("markup %q %q", title, description)
	}
	title, description = planReviewSummary("# 只有标题")
	if title != "只有标题" || description != "" {
		t.Fatalf("heading only %q %q", title, description)
	}
}
