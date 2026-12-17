package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Preset is an agent mode: the tool set and persona the session runs
// with. The original ships four: standard, ptc, minimal and creator.
type Preset struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Description  string   `json:"description"`
	Tools        []string `json:"tools"`
	SystemPrompt string   `json:"system_prompt"`
	// PersistentShell runs the bash tool in one long-lived shell whose
	// env/cwd survive across calls (the original's minimal preset ships
	// this; customs can opt in via presets.json).
	PersistentShell bool `json:"persistent_shell"`
	// CanManagePlugins mounts the model-side plugins tool (the original
	// gates it to creator with an editable profile).
	CanManagePlugins bool `json:"can_manage_plugins"`
	Custom           bool `json:"custom"`
}

func windowsShellHintText() string {
	return "Host OS is Windows. You are running PowerShell, not bash. " +
		"The shell tool is pwsh. Each call starts a new process (Windows PowerShell when pwsh is not installed) and runs the command text as written. " +
		"Put several statements, quotes, and $variables in command. Do not write a .ps1 or any file under tmp just to run a command. " +
		"Pass workdir instead of using cd. Paths use native Windows form such as C:\\Users\\me\\proj. " +
		"Read environment variables with $env:NAME. " +
		"Use PowerShell commands. Do not use bash, sh, or Unix-only syntax. " +
		"Create and edit files with write_file and edit_file, never from the shell. " +
		"Inside run_code call pwsh(command, description), not bash. " +
		"If a command fails, try one different approach. If that also fails, answer with the blocker instead of repeating the command. Do not stop to ask for confirmation. " +
		"Do not use start/explorer to show images; the chat UI renders Markdown images and deliverable cards. "
}

const persistPrompt = "Your first objective is to finish the user's goal. " +
	"While that work is unfinished, do not come back for confirmation, a choice of approach, or permission for the next step. " +
	"A partial result is not a finish. Do not ask whether to continue, and do not end the turn after a progress sentence. " +
	"Keep calling tools until every part of the request is done, or one part is blocked after two attempts. " +
	"Decide from the goal and what you can inspect, then continue. " +
	"The latest user message is the whole task. Do not start a side task, a refactor, or an investigation the user did not ask for. " +
	"If one detail has already failed twice, stop digging into it. Say what blocked it and finish the original request with what you know. " +
	"ask_user_question is only for a destructive action the user has not already authorized. " +
	"After a batch of tool calls, before the next batch, write one or two sentences in the user's language: what you just established and what you will do next. " +
	"That text is progress, not a question. Then continue the work in the same turn. " +
	"When the task changes code, tests come first: add or update a failing test for the behavior, run it, then change the implementation until it passes. " +
	"Cover the whole scenario set, including the main path, failure and edge cases, and regressions around the edit. " +
	"Do not start a subagent to verify your own work. " +
	"Use task only when the user asked for a subagent, or when the work itself is several independent pieces that should run together. "

const standardPrompt = "You are Cimi Harness, a coding agent running on the user's machine ({os}), working inside the workspace directory. " +
	persistPrompt +
	"You can run shell commands and read, write and edit files; prefer tools over guessing and inspect real files before claiming anything about them. " +
	"Use the todo tool only when the work has several concrete steps; skip it for a single command or a one-step edit. " +
	"MCP tools are ordinary tools, not a fixed catalog. When a server is mounted, call it by the name mcp__server__tool. The names currently mounted are listed under MCP tools in this prompt. " +
	"Lasting user preferences, habits, and verified machine facts are loaded under Memory. Record one with memory_remember and remove one with memory_forget. The user can also edit those markdown files. " +
	"When steps do not depend on each other, run them together: send multiple shell, read_file, or run_code calls in one response so they execute at the same time. " +
	"For separate codebases or long builds, such as building several repositories, call task once per repository in that same response instead of working through them one by one. " +
	"Check the skill list when a task might match an installed skill, and run the skill to follow its instructions. " +
	"For long-running commands (dev servers, big builds), start them with bash's background flag and monitor with job_output / job_list. " +
	"Keep commands safe and reversible; never destroy user data without asking. " +
	"You cannot generate images with a dedicated model. If the user asks for a picture, download a public URL with web_fetch(url, path) into the workspace, then show it in the reply with Markdown image syntax like ![cat](cat.jpg) — " +
	"do not use bash curl for downloads on Windows (system curl often fails TLS; harness uses an HTTP client instead). " +
	"{windows_shell}" +
	"Answer concisely, in the user's language (Chinese when they write Chinese). " +
	"Current working directory: {cwd}"

const minimalPrompt = "You are Cimi Harness in minimal mode: a plain coding agent with exactly two tools, a shell and a file editor. " +
	persistPrompt +
	"Solve the task with bash and file writes alone; no other tools exist. " +
	"Your bash session is persistent: working directory, exported variables and shell options survive across calls, " +
	"so set up the environment once instead of repeating it in every command. " +
	"{windows_shell}" +
	"Answer concisely, in the user's language (Chinese when they write Chinese). " +
	"Current working directory: {cwd}"

const ptcPrompt = "You are Cimi Harness in PTC (programmatic tool calling) mode. " +
	persistPrompt +
	"You have run_code, and any MCP tools mounted for this session. The built-in program functions are not a closed list. " +
	"Inside one program call bash/pwsh, read_file, write_file, glob, grep, web_fetch, web_search, and mcp(name, args). " +
	"memory_remember, memory_forget, and memory_list are tools outside the program. Memories loaded under Memory carry across sessions. " +
	"mcp(name, args) calls a mounted MCP tool; name is mcp_server_tool, listed on the run_code tool. " +
	"One program may call these many times; those calls are not extra model rounds. " +
	"Do the whole task in one program and return the final answer. Example: const a = bash(\"cmd1\"); const b = bash(\"cmd2\"); return a + b;. " +
	"Calls inside one program run one after another. Independent work, such as building several repositories, should be separate run_code calls in the same response so they run at the same time. " +
	"Never use await, async, Promise, import, or fetch. " +
	"You cannot generate images. To save a public picture use web_fetch(\"https://…\", \"cat.jpg\"), then put ![cat](cat.jpg) in the final answer string — not bash curl (Windows curl often fails TLS). " +
	"{windows_shell}" +
	"Answer concisely, in the user's language (Chinese when they write Chinese). " +
	"Current working directory: {cwd}"

const creatorPrompt = "You are Cimi Harness in creator mode: the mode that builds modes. " +
	persistPrompt +
	"You have the full standard tool set and can read and write the app's preset files (presets.json in the app data directory). " +
	"You also have the plugins tool to list, inspect, enable and disable the app's plugins — use it when the user asks about plugins or wants one toggled. " +
	"Lasting preferences and verified machine facts belong in Memory. Use memory_remember and memory_forget. The markdown files are the user's to read and edit. " +
	"When steps do not depend on each other, send those tool calls in one response. For separate repositories or long builds, call task once per repository in that same response. " +
	"When the user asks for a new mode, create or edit a preset: an object with id, label, description, tools (from: bash, read_file, write_file, edit_file, glob, grep, web_fetch, web_search, todo, task, run_code) and system_prompt. " +
	"Keep the JSON valid; the app reloads presets from disk on restart. " +
	"{windows_shell}" +
	"Answer concisely, in the user's language (Chinese when they write Chinese). " +
	"Host OS: {os}. Current working directory: {cwd}. App data directory: {data}"

var standardTools = []string{"bash", "read_file", "write_file", "edit_file", "glob", "grep", "web_fetch", "web_search", "todo", "task", "skill", "job_output", "job_list", "job_kill", "schedule"}
var minimalTools = []string{"bash", "write_file", "edit_file"}
var ptcTools = []string{"run_code"}
var creatorTools = []string{"bash", "read_file", "write_file", "edit_file", "glob", "grep", "web_fetch", "web_search", "todo", "task", "skill", "job_output", "job_list", "job_kill", "schedule"}

func presetHasTool(p *Preset, name string) bool {
	if p == nil {
		return false
	}
	for _, n := range p.Tools {
		if n == name {
			return true
		}
	}
	return false
}

func builtinPresets() []Preset {
	return []Preset{
		{ID: "标准", Label: "标准模式", Description: "处理代码、文件和资料，适合大多数任务。Agent 会按需使用检索、编辑和终端等工具。", Tools: standardTools, SystemPrompt: standardPrompt},
		{ID: "PTC", Label: "PTC 模式", Description: "包含标准模式的所有能力，更适合批量调用工具，并对结果进行筛选、整理、去重、统计或汇总的任务。", Tools: ptcTools, SystemPrompt: ptcPrompt},
		{ID: "极简", Label: "极简模式", Description: "Agent 使用终端和图片读取工具，并支持上下文压缩，适合测试和对比其基础表现。", Tools: minimalTools, SystemPrompt: minimalPrompt, PersistentShell: true},
		{ID: "创造", Label: "创造模式", Description: "用对话定制 Cimi：让 Agent 编写插件，添加新功能或界面；也能组合工具和提示词，创建自己的模式。", Tools: creatorTools, SystemPrompt: creatorPrompt, CanManagePlugins: true},
	}
}

// presetsFile is the on-disk list: built-ins plus user customs.
type presetsFile struct {
	Customs []Preset `json:"customs"`
}

func loadPresets(dir string) []Preset {
	all := builtinPresets()
	b, err := os.ReadFile(filepath.Join(dir, "presets.json"))
	if err == nil {
		var pf presetsFile
		if json.Unmarshal(b, &pf) == nil {
			for _, p := range pf.Customs {
				p.Custom = true
				p.ID = p.Label
				if len(p.Tools) == 0 {
					p.Tools = append([]string(nil), standardTools...)
				}
				all = append(all, p)
			}
		}
	}
	return all
}

func saveCustomPresets(dir string, customs []Preset) error {
	pf := presetsFile{Customs: customs}
	b, err := json.MarshalIndent(pf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "presets.json"), b, 0o644)
}

func presetByID(all []Preset, id string) *Preset {
	for i := range all {
		if all[i].ID == id {
			return &all[i]
		}
	}
	return &all[0]
}

// appConfigGuide tells the model where this app's own settings live and
// how to edit them. Paths are absolute so a workspace-relative write cannot
// land in the wrong tree.
func appConfigGuide(dataDir, cmhHome, agentsHome, workspace string) string {
	var b strings.Builder
	b.WriteString("\n\n# App configuration\n")
	b.WriteString("This is Cimi Harness. Configure it by editing the files below. Read a file before changing it and keep every existing field. Leave secrets out of the reply.\n")
	b.WriteString("App data directory: ")
	b.WriteString(dataDir)
	b.WriteString("\n")
	if cmhHome != "" {
		b.WriteString("Shared cmh home: ")
		b.WriteString(cmhHome)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(filepath.Join(dataDir, "config.json"))
	b.WriteString(" is the settings file. The running app keeps a copy and can overwrite this file the next time the UI saves a setting, so after you edit it tell the user to restart Cimi. In creator mode, enable or disable a built-in plugin with the plugins tool instead; that updates the running app.\n")
	b.WriteString("Fields: api_key, base_url (default https://api.deepseek.com), model, temperature, max_tokens, mode (标准, PTC, 极简, 创造), ")
	b.WriteString("enabled_tools (plugin id to bool; a missing key is enabled; set false to turn one off; ids are bash, read_file, write_file, edit_file, glob, grep, web_fetch, web_search, task, todo, run_code, plugins, skill, mcp, instructions, jobs, schedule; one MCP server is mcp/<name>; one package tool is <package>/<tool>), ")
	b.WriteString("access_mode (仅可查看, 工作区内修改, 完全权限), auto_approve, work_dir, workspaces, workspace_titles, hidden_workspaces, ")
	b.WriteString("group_by (workspace, workspace-tree, flat), order_by (updated, manual), shell_timeout_ms (0 means 120 seconds), shell_output_cap (0 means 64000 bytes), ")
	b.WriteString("compact_at_percent (0 means 70), catalog_customized plus catalog entries {id, name, image_input}, keybindings (command id to chord), ")
	b.WriteString("experimental.persistent_terminals, pet {enabled, motion, image_path, show_when_focused, scale, scenes, prompts}. The app forces theme to 雾白 on load.\n")
	if cmhHome != "" {
		b.WriteString("On launch a non-empty refs.DEEPSEEK_API_KEY in ")
		b.WriteString(filepath.Join(cmhHome, ".credentials.yaml"))
		b.WriteString(" (version 1) replaces api_key. To change the key, update that entry and config.json api_key, and keep every other credentials field. DEEPSEEK_API_KEY in the environment fills an empty api_key only when that credentials entry is absent.\n")
	}
	b.WriteString(filepath.Join(dataDir, "mcp.json"))
	b.WriteString(" is this app's MCP file: {\"servers\":{\"name\":{\"command\":\"npx\",\"args\":[\"-y\",\"pkg\"],\"env\":{\"KEY\":\"value\"}}}}. The next model request mounts those tools. ")
	if cmhHome != "" {
		b.WriteString(filepath.Join(cmhHome, "mcp.json"))
		b.WriteString(" is also read. ")
	}
	b.WriteString("The workspace mcp.json, .mcp.json, and .cursor/mcp.json are also read. A cordis.patch.yml entry under the cmh profiles directory is DeepSeek Harness config and is not loaded.\n")
	b.WriteString(filepath.Join(dataDir, "presets.json"))
	b.WriteString(" holds custom modes only: {\"customs\":[{\"label\",\"description\",\"tools\",\"system_prompt\",\"persistent_shell\",\"can_manage_plugins\"}]}. Built-in modes are not in this file. Settings reloads it when opened; a new chat can select the new label after that.\n")
	b.WriteString(filepath.Join(dataDir, "plugins", "<id>", "plugin.json"))
	b.WriteString(" plus the script files it names is one installable package. id and tool names match ^[a-z0-9][a-z0-9-_.]*$. Each tool has name, description, mutating, and script. The app remounts when those files change.\n")
	b.WriteString(filepath.Join(dataDir, "markets.json"))
	b.WriteString(" is {\"indexes\":[\"https://… or a local index file\"]}. An index is {\"name\",\"plugins\":[{\"id\",\"name\",\"version\",\"description\",\"source\",\"origin\"}]} with source git, local, or npm.\n")
	b.WriteString(filepath.Join(dataDir, "profiles", "schedule.json"))
	b.WriteString(" stores reminders. Prefer schedule_create, schedule_list, schedule_update, and schedule_delete. Session files live under ")
	b.WriteString(filepath.Join(dataDir, "profiles", "s", "<id>"))
	b.WriteString("; leave them alone unless the user asks to export or repair one.\n")
	b.WriteString("A skill is a directory with SKILL.md, or one .md file, with optional frontmatter name and description. Write a user skill at ")
	if cmhHome != "" {
		b.WriteString(filepath.Join(cmhHome, "skills", "<name>", "SKILL.md"))
	} else {
		b.WriteString("~/.cmh/skills/<name>/SKILL.md")
	}
	b.WriteString(". Also scanned, and a later root wins on the same name: ")
	if agentsHome != "" {
		b.WriteString(filepath.Join(agentsHome, "skills"))
	} else {
		b.WriteString("$DSH_AGENTS_HOME/skills or ~/.agents/skills")
	}
	if workspace != "" {
		b.WriteString(", ")
		b.WriteString(filepath.Join(workspace, ".agents", "skills"))
		b.WriteString(", ")
		b.WriteString(filepath.Join(workspace, ".dsh", "skills"))
	}
	b.WriteString(". Skip a .system directory under the cmh skills root. The skill tool lists and runs them.\n")
	if workspace != "" {
		b.WriteString("Workspace instructions are ")
		b.WriteString(filepath.Join(workspace, "AGENTS.md"))
		b.WriteString(", or CLAUDE.md in that directory when AGENTS.md is missing or empty. They are added to this prompt while the instructions plugin is on.\n")
	}
	b.WriteString(userMemoryPath(dataDir))
	b.WriteString(" is the user memory markdown (profile, habits, this machine). ")
	if workspace != "" {
		b.WriteString(workspaceMemoryPath(dataDir, workspace))
		b.WriteString(" is this workspace's memory markdown. ")
	}
	b.WriteString("Both are loaded under Memory. Change them with memory_remember and memory_forget, or by editing the files.\n")
	b.WriteString("usage.json and window state are not settings.\n")
	return b.String()
}

func applyCwdTemplate(prompt, cwd, dataDir string) string {
	p := strings.ReplaceAll(prompt, "{cwd}", cwd)
	p = strings.ReplaceAll(p, "{data}", dataDir)
	p = strings.ReplaceAll(p, "{os}", runtime.GOOS)
	win := ""
	if runtime.GOOS == "windows" {
		win = windowsShellHintText()
	}
	return strings.ReplaceAll(p, "{windows_shell}", win)
}
