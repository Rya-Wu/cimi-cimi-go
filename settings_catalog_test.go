package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestModelCatalogAndPresetCards(t *testing.T) {
	a := newTestApp(t)
	a.openSettings()
	a.setSection = "模型"
	tt := ui.NewTester(a.view, 1400, 2200)
	tt.Frame()
	for _, want := range []string{"模型目录", "正在使用适配器默认模型", "deepseek-chat", "DeepSeek-V4-Pro", "添加模型", "API 密钥缺失", "模型 ID", "显示名称"} {
		if !tt.HasText(want) {
			t.Fatalf("model section missing %q: %v", want, tt.Texts())
		}
	}
	for _, ban := range []string{"上下文窗口", "最大输出 token 数", "新模型上下文窗口", "新模型最大输出"} {
		if tt.HasText(ban) {
			t.Fatalf("capacity field still shown: %q in %v", ban, tt.Texts())
		}
	}
	tt.Click("添加模型")
	tt.Frame()
	if !tt.HasText("模型 ID 不能为空。") {
		t.Fatalf("blank id: %v", tt.Texts())
	}
	a.catalogAddID = "custom-1"
	a.catalogAddName = "自定义"
	tt.Click("添加模型")
	tt.Frame()
	if !a.cfg.CatalogCustomized || !tt.HasText("已自定义模型目录") || !tt.HasText("custom-1") {
		t.Fatalf("add: customized=%v texts=%v", a.cfg.CatalogCustomized, tt.Texts())
	}
	if !containsID(a.selectorModels(), "custom-1") || containsID(a.selectorModels(), "not-there") {
		t.Fatalf("selector = %v", a.selectorModels())
	}
	tt.Click("删除模型 custom-1")
	tt.Frame()
	tt.Click("恢复默认模型")
	tt.Frame()
	if a.cfg.CatalogCustomized || tt.HasText("custom-1") {
		t.Fatalf("restore: customized=%v", a.cfg.CatalogCustomized)
	}
	if !tt.HasText("正在使用适配器默认模型") {
		t.Fatalf("restored status: %v", tt.Texts())
	}

	a.setSection = "Agent 预设"
	tt.Frame()
	for _, want := range []string{
		"选择 Agent 的工具和工作方式。日常任务用「标准模式」，扩展 Cimi 的能力用「创造模式」。",
		"内置", "标准模式", "PTC 模式", "极简模式", "创造模式",
		"新任务默认", "设为新任务默认",
		"处理代码、文件和资料，适合大多数任务。Agent 会按需使用检索、编辑和终端等工具。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("presets missing %q", want)
		}
	}
	tt.Click("设为新任务默认 PTC 模式")
	tt.Frame()
	if a.cfg.Mode != "PTC" {
		t.Fatalf("mode = %q", a.cfg.Mode)
	}
	if tt.HasText("自定义") || tt.HasText("让 Agent 帮我创建预设模式") || tt.HasText("查看配置") {
		t.Fatalf("custom preset module still shown: %v", tt.Texts())
	}
}

func containsID(ids []string, id string) bool {
	return strings.Contains(strings.Join(ids, "\n"), id)
}

func TestDeleteNonLastCatalogModel(t *testing.T) {
	a := newTestApp(t)
	a.openSettings()
	a.setSection = "模型"
	tt := ui.NewTester(a.view, 1400, 2200)
	tt.Frame()
	if len(a.catalog) < 3 {
		t.Fatalf("catalog %v", a.catalog)
	}
	first, second, last := a.catalog[0].ID, a.catalog[1].ID, a.catalog[len(a.catalog)-1].ID
	for _, id := range []string{first, second} {
		if err := tt.Click("删除模型 " + id); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		for _, m := range a.catalog {
			if m.ID == id {
				t.Fatalf("%s still in catalog", id)
			}
		}
	}
	if tt.HasText("删除模型 "+first) || !tt.HasText("删除模型 "+last) {
		t.Fatalf("rows after delete: %v", tt.Texts())
	}
}
