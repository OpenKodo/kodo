package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/procutil"
)

type ServerConfig struct {
	Command  string            `json:"command"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Disabled bool              `json:"disabled,omitempty"`
}

type ConfigFile struct {
	MCPServers map[string]ServerConfig `json:"mcpServers"`
}

type PresetServer struct {
	ID          string
	Name        string
	Description string
	Category    string
	Config      ServerConfig
}

type ToolInfo struct {
	Server      string
	Name        string
	FullName    string // mcp__<server>__<tool>
	Description string
	InputSchema map[string]any
}

type ServerStatus struct {
	Name      string
	Command   string
	Args      []string
	Env       map[string]string
	Disabled  bool
	Connected bool
	Untrusted bool
	ToolCount int
	Error     string
	Global    bool
}

type stdioClient struct {
	name   string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	nextID atomic.Int64
}

type rpcReq struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// BuiltinPresets provides 1-click installable MCP server templates in Settings → MCP Servers.
func BuiltinPresets() []PresetServer {
	return []PresetServer{
		{
			ID:          "context7",
			Name:        "Context7 Docs",
			Description: "Up-to-date library & framework documentation lookup",
			Category:    "Docs",
			Config:      ServerConfig{Command: "npx", Args: []string{"-y", "@upstash/context7-mcp"}},
		},
		{
			ID:          "playwright",
			Name:        "Playwright Browser",
			Description: "Headless & interactive browser automation via MCP",
			Category:    "Browser",
			Config:      ServerConfig{Command: "npx", Args: []string{"-y", "@playwright/mcp@latest"}},
		},
		{
			ID:          "github",
			Name:        "GitHub Official",
			Description: "Issues, pull requests, repositories, and Actions workflows",
			Category:    "DevTools",
			Config:      ServerConfig{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-github"}, Env: map[string]string{"GITHUB_PERSONAL_ACCESS_TOKEN": ""}},
		},
		{
			ID:          "fetch",
			Name:        "Web Fetch",
			Description: "Fetch web URLs and convert HTML to clean Markdown",
			Category:    "Web",
			Config:      ServerConfig{Command: "uvx", Args: []string{"mcp-server-fetch"}},
		},
		{
			ID:          "postgres",
			Name:        "PostgreSQL",
			Description: "Inspect schemas and run read-only SQL queries",
			Category:    "Database",
			Config:      ServerConfig{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-postgres", "postgresql://localhost/mydb"}},
		},
		{
			ID:          "sequential-thinking",
			Name:        "Sequential Thinking",
			Description: "Structured reflective step-by-step problem decomposition",
			Category:    "Reasoning",
			Config:      ServerConfig{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-sequential-thinking"}},
		},
	}
}

// Manager discovers and manages local MCP stdio servers from <workspace>/.mcp.json and ~/.kodo/mcp.json.
type Manager struct {
	mu       sync.RWMutex
	clients  map[string]*stdioClient
	tools    []ToolInfo
	statuses []ServerStatus
}

func NewManager() *Manager {
	return &Manager{
		clients: map[string]*stdioClient{},
	}
}

func GlobalConfigPath() string {
	return filepath.Join(config.DataDir(), "mcp.json")
}

func LoadGlobalConfigs() map[string]ServerConfig {
	out := map[string]ServerConfig{}
	data, err := os.ReadFile(GlobalConfigPath())
	if err != nil {
		return out
	}
	var cf ConfigFile
	if err := json.Unmarshal(data, &cf); err == nil {
		for k, v := range cf.MCPServers {
			if v.Command != "" {
				out[k] = v
			}
		}
	}
	return out
}

func SaveGlobalServer(name string, cfg ServerConfig) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.TrimSpace(cfg.Command) == "" {
		return fmt.Errorf("server name and command are required")
	}
	all := LoadGlobalConfigs()
	all[name] = cfg
	return writeGlobalConfigs(all)
}

func DeleteGlobalServer(name string) error {
	all := LoadGlobalConfigs()
	delete(all, name)
	return writeGlobalConfigs(all)
}

func SetGlobalServerDisabled(name string, disabled bool) error {
	all := LoadGlobalConfigs()
	cfg, ok := all[name]
	if !ok {
		return nil
	}
	cfg.Disabled = disabled
	all[name] = cfg
	return writeGlobalConfigs(all)
}

// ParseEnvPairs parses KEY=VALUE entries separated by newlines, commas, or spaces.
func ParseEnvPairs(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	out := map[string]string{}
	normalized := strings.NewReplacer("\r\n", "\n", ",", "\n", ";", "\n").Replace(raw)
	for _, line := range strings.Split(normalized, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		for _, tok := range strings.Fields(line) {
			k, v, ok := strings.Cut(tok, "=")
			k = strings.TrimSpace(k)
			if !ok || k == "" {
				continue
			}
			out[k] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// FormatEnvPairs renders an env map as deterministic KEY=VALUE tokens.
func FormatEnvPairs(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+env[k])
	}
	return strings.Join(parts, ", ")
}

func writeGlobalConfigs(all map[string]ServerConfig) error {
	p := GlobalConfigPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(ConfigFile{MCPServers: all}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

// LoadAndConnect discovers global MCP configs and connects in the background.
// Workspace-local <workspace>/.mcp.json servers are NOT executed unless LoadAndConnectWithTrust(..., true)
// is called after explicit user workspace trust approval.
func (m *Manager) LoadAndConnect(ctx context.Context, workspace string) {
	m.LoadAndConnectWithTrust(ctx, workspace, false)
}

// LoadAndConnectWithTrust loads global ~/.kodo/mcp.json servers and, only when trustWorkspace is true,
// connects workspace-scoped <workspace>/.mcp.json servers. Untrusted workspace servers are surfaced as
// blocked statuses so users can inspect their commands before granting trust.
func (m *Manager) LoadAndConnectWithTrust(ctx context.Context, workspace string, trustWorkspace bool) {
	m.Close()
	globalCfgs := LoadGlobalConfigs()
	wsCfgs := LoadWorkspaceConfigs(workspace)

	if len(globalCfgs) == 0 && len(wsCfgs) == 0 {
		m.mu.Lock()
		m.statuses = nil
		m.tools = nil
		m.mu.Unlock()
		return
	}

	type pendingServer struct {
		name      string
		cfg       ServerConfig
		isGlobal  bool
		untrusted bool
	}

	byName := map[string]pendingServer{}
	for name, cfg := range globalCfgs {
		byName[name] = pendingServer{name: name, cfg: cfg, isGlobal: true}
	}

	var blockedExtras []pendingServer
	for name, cfg := range wsCfgs {
		if trustWorkspace {
			byName[name] = pendingServer{name: name, cfg: cfg, isGlobal: false}
		} else {
			// Never allow an untrusted workspace .mcp.json to execute OR shadow a global server!
			displayName := name
			if _, exists := byName[name]; exists {
				displayName = name + " (workspace .mcp.json)"
			}
			blockedExtras = append(blockedExtras, pendingServer{
				name:      displayName,
				cfg:       cfg,
				isGlobal:  false,
				untrusted: true,
			})
		}
	}

	names := make([]string, 0, len(byName))
	for k := range byName {
		names = append(names, k)
	}
	sort.Strings(names)
	sort.Slice(blockedExtras, func(i, j int) bool { return blockedExtras[i].name < blockedExtras[j].name })

	ordered := make([]pendingServer, 0, len(names)+len(blockedExtras))
	for _, n := range names {
		ordered = append(ordered, byName[n])
	}
	ordered = append(ordered, blockedExtras...)

	var statuses []ServerStatus
	var allTools []ToolInfo

	for _, item := range ordered {
		cfg := item.cfg
		st := ServerStatus{
			Name:      item.name,
			Command:   cfg.Command,
			Args:      cfg.Args,
			Env:       cfg.Env,
			Disabled:  cfg.Disabled,
			Global:    item.isGlobal,
			Untrusted: item.untrusted,
		}
		if item.untrusted {
			st.Error = "Blocked: workspace .mcp.json requires explicit workspace trust"
			statuses = append(statuses, st)
			continue
		}
		if cfg.Disabled {
			statuses = append(statuses, st)
			continue
		}
		tctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		sc, tools, err := startServer(tctx, item.name, cfg)
		cancel()
		if err != nil {
			st.Error = err.Error()
			statuses = append(statuses, st)
			continue
		}
		m.mu.Lock()
		m.clients[item.name] = sc
		m.mu.Unlock()
		st.Connected = true
		st.ToolCount = len(tools)
		statuses = append(statuses, st)
		allTools = append(allTools, tools...)
	}

	m.mu.Lock()
	m.statuses = statuses
	m.tools = allTools
	m.mu.Unlock()
}

// HasUntrustedWorkspaceServers reports whether any <workspace>/.mcp.json servers are currently blocked awaiting trust.
func (m *Manager) HasUntrustedWorkspaceServers() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, st := range m.statuses {
		if st.Untrusted {
			return true
		}
	}
	return false
}

func (m *Manager) Statuses() []ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]ServerStatus(nil), m.statuses...)
}

func (m *Manager) Tools() []ToolInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]ToolInfo(nil), m.tools...)
}

func (m *Manager) ToolDefinitions() []gateway.ToolDef {
	m.mu.RLock()
	defer m.mu.RUnlock()
	defs := make([]gateway.ToolDef, 0, len(m.tools))
	for _, t := range m.tools {
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		defs = append(defs, gateway.ToolDef{
			Type: "function",
			Function: gateway.FunctionDef{
				Name:        t.FullName,
				Description: fmt.Sprintf("[MCP:%s] %s", t.Server, t.Description),
				Parameters:  schema,
			},
		})
	}
	return defs
}

func (m *Manager) IsMCPTool(fullName string) bool {
	return strings.HasPrefix(fullName, "mcp__")
}

func (m *Manager) CallTool(ctx context.Context, fullName, argsJSON string) (string, error) {
	parts := strings.SplitN(strings.TrimPrefix(fullName, "mcp__"), "__", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid MCP tool name: %s", fullName)
	}
	serverName, toolName := parts[0], parts[1]

	m.mu.RLock()
	sc, ok := m.clients[serverName]
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("MCP server %q not connected", serverName)
	}

	var args map[string]any
	if strings.TrimSpace(argsJSON) != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}
	if args == nil {
		args = map[string]any{}
	}

	raw, err := sc.call(ctx, "tools/call", map[string]any{
		"name":      toolName,
		"arguments": args,
	})
	if err != nil {
		return "", err
	}
	var res struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &res); err == nil && len(res.Content) > 0 {
		var b strings.Builder
		for _, item := range res.Content {
			if item.Text != "" {
				b.WriteString(item.Text + "\n")
			}
		}
		return strings.TrimSpace(b.String()), nil
	}
	return string(raw), nil
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, sc := range m.clients {
		if sc.stdin != nil {
			_ = sc.stdin.Close()
		}
		if sc.cmd != nil && sc.cmd.Process != nil {
			_ = sc.cmd.Process.Kill()
		}
	}
	m.clients = map[string]*stdioClient{}
}

// LoadWorkspaceConfigs parses <workspace>/.mcp.json without executing anything,
// rejecting symlinks that resolve outside workspace.
func LoadWorkspaceConfigs(workspace string) map[string]ServerConfig {
	out := map[string]ServerConfig{}
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return out
	}
	realWS := config.CanonicalWorkspacePath(workspace)
	if realWS == "" {
		return out
	}
	mcpFile := filepath.Join(realWS, ".mcp.json")
	resolvedFile, err := filepath.EvalSymlinks(mcpFile)
	if err != nil {
		return out
	}
	if resolvedFile != mcpFile && !strings.HasPrefix(resolvedFile, realWS+string(filepath.Separator)) {
		return out
	}
	data, err := os.ReadFile(resolvedFile)
	if err != nil {
		return out
	}
	var cf ConfigFile
	if err := json.Unmarshal(data, &cf); err == nil {
		for k, v := range cf.MCPServers {
			if strings.TrimSpace(k) != "" && strings.TrimSpace(v.Command) != "" {
				out[k] = v
			}
		}
	}
	return out
}

func startServer(ctx context.Context, name string, cfg ServerConfig) (*stdioClient, []ToolInfo, error) {
	cmd := exec.Command(cfg.Command, cfg.Args...)
	procutil.HideWindow(cmd)
	cmd.Env = os.Environ()
	for k, v := range cfg.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}

	sc := &stdioClient{
		name:   name,
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReaderSize(stdout, 256*1024),
	}

	_, err = sc.call(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "kodo", "version": "0.4.0"},
	})
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, nil, fmt.Errorf("initialize failed: %w", err)
	}
	_ = sc.notify("notifications/initialized", map[string]any{})

	rawTools, err := sc.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, nil, fmt.Errorf("tools/list failed: %w", err)
	}

	var parsed struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(rawTools, &parsed); err != nil {
		_ = cmd.Process.Kill()
		return nil, nil, err
	}

	out := make([]ToolInfo, 0, len(parsed.Tools))
	for _, t := range parsed.Tools {
		out = append(out, ToolInfo{
			Server:      name,
			Name:        t.Name,
			FullName:    fmt.Sprintf("mcp__%s__%s", name, t.Name),
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return sc, out, nil
}

func (sc *stdioClient) notify(method string, params any) error {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	b, err := json.Marshal(rpcReq{JSONRPC: "2.0", Method: method, Params: params})
	if err != nil {
		return err
	}
	_, err = sc.stdin.Write(append(b, '\n'))
	return err
}

func (sc *stdioClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	id := sc.nextID.Add(1)
	b, err := json.Marshal(rpcReq{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	if err != nil {
		return nil, err
	}
	if _, err := sc.stdin.Write(append(b, '\n')); err != nil {
		return nil, err
	}

	type readRes struct {
		resp rpcResp
		err  error
	}
	ch := make(chan readRes, 1)
	go func() {
		for {
			line, err := sc.stdout.ReadBytes('\n')
			if err != nil {
				ch <- readRes{err: err}
				return
			}
			var r rpcResp
			if err := json.Unmarshal(line, &r); err != nil {
				continue
			}
			if r.ID == id {
				ch <- readRes{resp: r}
				return
			}
		}
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case rr := <-ch:
		if rr.err != nil {
			return nil, rr.err
		}
		if rr.resp.Error != nil {
			return nil, fmt.Errorf("rpc error %d: %s", rr.resp.Error.Code, rr.resp.Error.Message)
		}
		return rr.resp.Result, nil
	}
}
