package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"mygo-harness/internal/llm"
	"mygo-harness/internal/mcp"
)

// MCP server config lives in <dataDir>/mcp.json; each enabled server's
// tools mount through the same channel as plugin-package tools (REQ-004).
// Gating: the "mcp" registry plugin is the master switch, "mcp/<name>"
// toggles one server; MCP tools default to mutating (approval gate).

type MCPServerConfig struct {
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

type mcpConfigFile struct {
	Servers map[string]MCPServerConfig `json:"servers"`
}

func mcpConfigPath(dataDir string) string { return filepath.Join(dataDir, "mcp.json") }

func readMCPFile(path string) map[string]MCPServerConfig {
	b, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return map[string]MCPServerConfig{}
	}
	var wrapped struct {
		Servers    map[string]MCPServerConfig `json:"servers"`
		MCPServers map[string]MCPServerConfig `json:"mcpServers"`
	}
	if json.Unmarshal(b, &wrapped) == nil {
		if len(wrapped.Servers) > 0 {
			return wrapped.Servers
		}
		if len(wrapped.MCPServers) > 0 {
			return wrapped.MCPServers
		}
	}
	var direct map[string]MCPServerConfig
	if json.Unmarshal(b, &direct) == nil && len(direct) > 0 && mcpMapHasCommand(direct) {
		return direct
	}
	var list []struct {
		Name       string            `json:"name"`
		ServerName string            `json:"serverName"`
		Command    string            `json:"command"`
		Args       []string          `json:"args"`
		Env        map[string]string `json:"env"`
	}
	if json.Unmarshal(b, &list) == nil && len(list) > 0 {
		out := map[string]MCPServerConfig{}
		for _, item := range list {
			name := item.Name
			if name == "" {
				name = item.ServerName
			}
			if name == "" || strings.TrimSpace(item.Command) == "" {
				continue
			}
			out[name] = MCPServerConfig{Command: item.Command, Args: item.Args, Env: item.Env}
		}
		if len(out) > 0 {
			return out
		}
	}
	return map[string]MCPServerConfig{}
}

func mcpMapHasCommand(m map[string]MCPServerConfig) bool {
	for _, cfg := range m {
		if strings.TrimSpace(cfg.Command) != "" {
			return true
		}
	}
	return false
}

func loadMCPServers(dataDir string) map[string]MCPServerConfig {
	return readMCPFile(mcpConfigPath(dataDir))
}

func (a *app) allMCPServers() map[string]MCPServerConfig {
	if a.mcp != nil {
		a.mcp.extraDir = a.cmhHome
		if a.ses != nil {
			a.mcp.workspace = a.ses.Meta.Workspace
		}
		return a.mcp.servers()
	}
	return mergeMCPDirs(a.dataDir, a.cmhHome, "")
}

func mergeMCPDirs(dataDir, cmhHome, workspace string) map[string]MCPServerConfig {
	s := map[string]MCPServerConfig{}
	add := func(dir string, names ...string) {
		if dir == "" {
			return
		}
		for _, name := range names {
			for k, cfg := range readMCPFile(filepath.Join(dir, name)) {
				if _, ok := s[k]; !ok && strings.TrimSpace(cfg.Command) != "" {
					s[k] = cfg
				}
			}
		}
	}
	add(dataDir, "mcp.json")
	if cmhHome != "" && cmhHome != dataDir {
		add(cmhHome, "mcp.json")
	}
	add(workspace, "mcp.json", ".mcp.json", filepath.Join(".cursor", "mcp.json"))
	return s
}

func saveMCPServers(dataDir string, servers map[string]MCPServerConfig) error {
	if servers == nil {
		servers = map[string]MCPServerConfig{}
	}
	b, err := json.MarshalIndent(&mcpConfigFile{Servers: servers}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(mcpConfigPath(dataDir), b, 0o644)
}

// MCPManager owns the connected server clients; a server that died or hit
// a protocol error is respawned on next use.
type MCPManager struct {
	dataDir   string
	extraDir  string
	workspace string

	mu      sync.Mutex
	clients map[string]*mcp.Client
	errs    map[string]string
}

func newMCPManager(dataDir string) *MCPManager {
	return &MCPManager{dataDir: dataDir, clients: map[string]*mcp.Client{}, errs: map[string]string{}}
}

func (m *MCPManager) servers() map[string]MCPServerConfig {
	return mergeMCPDirs(m.dataDir, m.extraDir, m.workspace)
}

// ClientFor returns a live client for the server, (re)spawning as needed.
func (m *MCPManager) ClientFor(name string) (*mcp.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.clients[name]; ok && c != nil {
		return c, nil
	}
	servers := m.servers()
	cfg, ok := servers[name]
	if !ok {
		return nil, fmt.Errorf("未知 MCP 服务器 %s", name)
	}
	command := append([]string{cfg.Command}, cfg.Args...)
	c, err := mcp.Start(name, command, cfg.Env)
	if err != nil {
		m.errs[name] = err.Error()
		return nil, err
	}
	delete(m.errs, name)
	m.clients[name] = c
	return c, nil
}

// fail marks a server broken so the next call respawns it.
func (m *MCPManager) fail(name, msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.errs[name] = msg
	if c := m.clients[name]; c != nil {
		c.Close()
	}
	delete(m.clients, name)
}

// Call invokes one tool on one server.
func (m *MCPManager) Call(server, tool, argsJSON string) (string, bool) {
	c, err := m.ClientFor(server)
	if err != nil {
		return "error: " + err.Error(), true
	}
	text, isErr, err := c.CallTool(context.Background(), tool, argsJSON)
	if err != nil {
		m.fail(server, err.Error())
		return "error: " + err.Error(), true
	}
	if isErr {
		return text, true
	}
	return text, false
}

// serverStatus is what Settings → MCP shows. A live client is connected even
// when an older error is still stored. No client and no error means the
// server has not been started yet.
func (m *MCPManager) serverStatus(name string) (label, err string) {
	if m == nil {
		return "未连接", ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.clients[name]; c != nil {
		return "已连接", ""
	}
	if msg := m.errs[name]; msg != "" {
		return "错误", msg
	}
	return "未连接", ""
}

// serverErr exposes the last error of a server that is not currently connected.
func (m *MCPManager) serverErr(name string) string {
	_, err := m.serverStatus(name)
	return err
}

// forget drops a server entirely (config removed): closes its client and
// clears state.
func (m *MCPManager) forget(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.clients[name]; c != nil {
		c.Close()
	}
	delete(m.clients, name)
	delete(m.errs, name)
}

// mcpSpecName is the model-facing tool name. It matches the harness form
// mcp__server__tool and stays inside the function-name rules.
func mcpSpecName(server, tool string) string {
	raw := "mcp__" + server + "__" + tool
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := b.String()
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

func isMCPToolName(name string) bool {
	return strings.HasPrefix(name, "mcp__") || strings.HasPrefix(name, "mcp_")
}

// collectSpecs assembles tool specs and runners for every enabled server.
// Server-level errors are recorded and shown on the plugins page; a broken
// server never blocks the others.
func (m *MCPManager) collectSpecs(a *app) (specs []llm.ToolSpec, runners map[string]func(ctx context.Context, argsJSON string) (string, bool), mutating map[string]bool, errs []string) {
	runners = map[string]func(ctx context.Context, argsJSON string) (string, bool){}
	mutating = map[string]bool{}
	for name := range a.allMCPServers() {
		if !a.enabledTool("mcp/" + name) {
			continue
		}
		c, err := m.ClientFor(name)
		if err != nil {
			errs = append(errs, name+": "+err.Error())
			continue
		}
		tools, err := c.ListTools()
		if err != nil {
			m.fail(name, err.Error())
			errs = append(errs, name+": "+err.Error())
			continue
		}
		for _, tl := range tools {
			tool := tl
			specName := mcpSpecName(name, tool.Name)
			desc := tool.Description
			if desc == "" {
				desc = "(MCP 工具，无描述)"
			}
			specs = append(specs, llm.ToolSpec{
				Type: "function",
				Function: llm.ToolDef{
					Name:        specName,
					Description: fmt.Sprintf("[MCP %s] %s. Call this tool directly; the wire name is %s.", name, desc, tool.Name),
					Parameters:  mcpParameters(tool.InputSchema),
				},
			})
			runners[specName] = func(ctx context.Context, argsJSON string) (string, bool) {
				return m.Call(name, tool.Name, argsJSON)
			}
			mutating[specName] = true
		}
	}
	return specs, runners, mutating, errs
}

// mcpParameters keeps the schema inside what a chat-completions tool accepts.
func mcpParameters(schema map[string]any) map[string]any {
	if schema == nil {
		return map[string]any{"type": "object", "properties": map[string]any{}}
	}
	props, _ := schema["properties"].(map[string]any)
	clean := map[string]any{}
	for k, v := range props {
		clean[k] = simplifyMCPSchema(v)
	}
	out := map[string]any{"type": "object", "properties": clean}
	if req, ok := schema["required"].([]any); ok && len(req) > 0 {
		out["required"] = req
	}
	return out
}

func simplifyMCPSchema(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return map[string]any{"type": "string"}
	}
	t, _ := m["type"].(string)
	if t == "" {
		t = "string"
	}
	out := map[string]any{"type": t}
	if d, ok := m["description"].(string); ok && d != "" {
		out["description"] = d
	}
	if e, ok := m["enum"]; ok {
		out["enum"] = e
	}
	if t == "array" {
		if items, ok := m["items"]; ok {
			out["items"] = simplifyMCPSchema(items)
		}
	}
	if t == "object" {
		if p, ok := m["properties"].(map[string]any); ok {
			cp := map[string]any{}
			for k, val := range p {
				cp[k] = simplifyMCPSchema(val)
			}
			out["properties"] = cp
		}
	}
	return out
}
