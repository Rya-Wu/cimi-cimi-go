package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSlashMenuListsAndFiltersSkills(t *testing.T) {
	a := newTestApp(t)
	cmhHomeOverride = filepath.Join(a.dataDir, ".cmh")
	agentsHomeOverride = filepath.Join(a.dataDir, ".agents")
	t.Cleanup(func() { cmhHomeOverride = ""; agentsHomeOverride = "" })
	a.cmhHome = cmhHomeOverride
	writeSkill(t, filepath.Join(a.cmhHome, "skills"), "deploy", "description: 发布流程", "步骤一")
	writeSkill(t, filepath.Join(a.cmhHome, "skills"), "review", "description: 代码审查", "审查正文")

	a.input = "/"
	a.slashHeld = false
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	for _, want := range []string{"技能", "deploy", "review", "发布流程", "指令", "压缩"} {
		if !tt.HasText(want) {
			t.Fatalf("slash menu missing %q: %v", want, tt.Texts())
		}
	}

	a.input = "/dep"
	a.slashHeld = false
	tt.Frame()
	if !tt.HasText("deploy") || tt.HasText("review") {
		t.Fatalf("filter /dep: %v", tt.Texts())
	}
	if tt.HasText("压缩") {
		t.Fatalf("commands should filter out on /dep: %v", tt.Texts())
	}
}

func TestPickComposerSkillArmsPending(t *testing.T) {
	a := newTestApp(t)
	a.input = "/dep 补充说明"
	a.pickComposerSkill("deploy")
	if a.pendingSkill != "deploy" || a.input != "补充说明" {
		t.Fatalf("pending=%q input=%q", a.pendingSkill, a.input)
	}
}

func TestSendInvokesPendingSkill(t *testing.T) {
	a := newTestApp(t)
	cmhHomeOverride = filepath.Join(a.dataDir, ".cmh")
	t.Cleanup(func() { cmhHomeOverride = "" })
	a.cmhHome = cmhHomeOverride
	writeSkill(t, filepath.Join(a.cmhHome, "skills"), "deploy", "description: 发布", "步骤一")
	ses, err := a.store.New(a.cfg.WorkDir, "标准", "s")
	if err != nil {
		t.Fatal(err)
	}
	a.ses = ses
	a.cfg.APIKey = "sk-test"
	a.pendingSkill = "deploy"
	a.input = "从 staging 开始"
	// Avoid a real network turn: only check the message we would show / build.
	display := "/" + a.pendingSkill + " " + strings.TrimSpace(a.input)
	body, failed := a.skillControl("run", a.pendingSkill)
	if failed || !strings.Contains(body, "步骤一") {
		t.Fatalf("skill body: %q failed=%v", body, failed)
	}
	model := body + "\n\n" + strings.TrimSpace(a.input)
	if !strings.Contains(model, "从 staging 开始") || !strings.HasPrefix(display, "/deploy") {
		t.Fatalf("display=%q model=%q", display, model)
	}
	a.input = "/deploy 直接发送"
	name := slashCommandName(a.input)
	sk, ok := a.lookupSkill(name)
	if !ok || sk.Name != "deploy" || slashCommandRest(a.input) != "直接发送" {
		t.Fatalf("slash skill parse: name=%q ok=%v rest=%q", name, ok, slashCommandRest(a.input))
	}
}

func TestSlashFilterQuery(t *testing.T) {
	if got := slashFilterQuery("/Dep Loy"); got != "dep" {
		t.Fatalf("got %q", got)
	}
	if got := slashFilterQuery("hello"); got != "" {
		t.Fatalf("non-slash %q", got)
	}
}
