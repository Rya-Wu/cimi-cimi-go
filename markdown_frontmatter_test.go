package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMarkdownFrontmatterFields(t *testing.T) {
	source, body, ok := splitFrontmatter("---\nname: pdf\ndescription: Extract text\n---\n# Body\n")
	if !ok || source != "name: pdf\ndescription: Extract text" || body != "# Body\n" {
		t.Fatalf("split: ok=%v source=%q body=%q", ok, source, body)
	}
	keys, values, verbatim, empty := frontmatterFields(source)
	if verbatim || empty || len(keys) != 2 || keys[0] != "name" || values[0] != "pdf" || values[1] != "Extract text" {
		t.Fatalf("fields: %v %v verbatim=%v empty=%v", keys, values, verbatim, empty)
	}
	if _, _, ok := splitFrontmatter("---\nname: pdf"); ok {
		t.Fatal("unterminated block was treated as frontmatter")
	}
	if _, _, verbatim, _ := frontmatterFields("- first\n- second"); !verbatim {
		t.Fatal("sequence should stay verbatim")
	}
	if _, _, verbatim, empty := frontmatterFields("# comment"); verbatim || !empty {
		t.Fatal("comment block should collapse")
	}

	a := newTestApp(t)
	note := filepath.Join(a.cfg.WorkDir, "skill.md")
	if err := os.WriteFile(note, []byte("---\nname: pdf\n---\n# 正文\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.rightOpen = true
	a.openMarkdownTab("skill.md")
	tt := ui.NewTester(a.view, 1400, 800)
	tt.Frame()
	if !tt.HasText("name") || !tt.HasText("pdf") || !tt.HasText("正文") {
		t.Fatalf("preview: %v", tt.Texts())
	}
}
