package main

import (
	"strings"
)

// CatalogModel is one row in the settings model catalog.
type CatalogModel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// ImageInput reports that the model accepts image input.
	ImageInput bool `json:"image_input,omitempty"`
}

func defaultCatalog() []CatalogModel {
	return []CatalogModel{
		{ID: "deepseek-chat", Name: "deepseek-chat", ImageInput: true},
		{ID: "deepseek-reasoner", Name: "deepseek-reasoner", ImageInput: true},
		{ID: "deepseek-flash", Name: "DeepSeek-V4.1-Flash", ImageInput: true},
		{ID: "deepseek-v4-pro", Name: "DeepSeek-V4-Pro", ImageInput: true},
	}
}

func (c *Config) effectiveCatalog() []CatalogModel {
	if c.CatalogCustomized {
		return append([]CatalogModel(nil), c.Catalog...)
	}
	return defaultCatalog()
}

func (a *app) modelSupportsImages() bool {
	id := a.effectiveModel()
	if strings.HasPrefix(id, "deepseek-") {
		return true
	}
	for _, m := range a.cfg.effectiveCatalog() {
		if m.ID == id {
			return m.ImageInput
		}
	}
	return false
}

func catalogIDs(models []CatalogModel) []string {
	out := make([]string, 0, len(models))
	for _, m := range models {
		if id := strings.TrimSpace(m.ID); id != "" {
			out = append(out, id)
		}
	}
	return out
}

func catalogEqual(a, b []CatalogModel) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (a *app) syncCatalog() {
	if catalogEqual(a.catalog, defaultCatalog()) {
		a.cfg.CatalogCustomized = false
		a.cfg.Catalog = nil
		a.modelOptions = catalogIDs(defaultCatalog())
		a.modelFetched = false
		return
	}
	a.cfg.CatalogCustomized = true
	a.cfg.Catalog = append([]CatalogModel(nil), a.catalog...)
	a.modelOptions = catalogIDs(a.catalog)
}

func (a *app) catalogStatus() string {
	if a.cfg.CatalogCustomized {
		return "已自定义模型目录"
	}
	return "正在使用适配器默认模型"
}
