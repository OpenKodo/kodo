package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	DefaultBaseURL         = "https://api.openkodo.ai/v1"
	DefaultPublicModelsURL = "https://api.openkodo.ai/api/public/models"
	DefaultUsageURL        = "https://api.openkodo.ai/api/plugin/usage"
	DefaultPrimaryModelID  = "auto"
)

// ModelSpec describes a single selectable model (chat, image, or video) returned directly by a provider's /models endpoint.
type ModelSpec struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Kind              string   `json:"kind,omitempty"` // "chat" (default) | "image" | "video"
	Desc              string   `json:"desc,omitempty"`
	Tag               string   `json:"tag,omitempty"`
	ContextWindow     int      `json:"context_window,omitempty"`
	MaxOutputTokens   int      `json:"max_output_tokens,omitempty"`
	SupportsTools     bool     `json:"supports_tools"`
	SupportsVision    bool     `json:"supports_vision"`
	SupportsReasoning bool     `json:"supports_reasoning"`
	ReasoningEfforts  []string `json:"reasoning_efforts,omitempty"`
}

func (m ModelSpec) EffectiveKind() string {
	switch strings.ToLower(strings.TrimSpace(m.Kind)) {
	case "image":
		return "image"
	case "video":
		return "video"
	default:
		return "chat"
	}
}

func (m ModelSpec) IsMedia() bool {
	k := m.EffectiveKind()
	return k == "image" || k == "video"
}

// ProviderConfig describes either a built-in provider (OpenKodo, Anthropic, OpenAI,
// Gemini, DeepSeek, OpenRouter, Ollama) or a user-created custom OpenAI/Anthropic endpoint.
type ProviderConfig struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Type          string      `json:"type"`       // openkodo | anthropic | openai | gemini | deepseek | openrouter | ollama | custom
	APIFormat     string      `json:"api_format"` // openai-chat | anthropic-messages
	BaseURL       string      `json:"base_url"`
	APIKey        string      `json:"api_key"`
	Enabled       bool        `json:"enabled"`
	Custom        bool        `json:"custom,omitempty"`
	Models        []ModelSpec `json:"models"`
	EnabledModels []string    `json:"enabled_models,omitempty"` // if empty, all Models are enabled
}

func (p ProviderConfig) IsModelEnabled(modelID string) bool {
	if len(p.EnabledModels) == 0 {
		return true
	}
	return slices.Contains(p.EnabledModels, modelID)
}

func (p ProviderConfig) ActiveModels() []ModelSpec {
	var out []ModelSpec
	for _, m := range p.Models {
		if p.IsModelEnabled(m.ID) {
			out = append(out, m)
		}
	}
	return out
}

// ProviderModelGroup is used by the Composer's grouped model picker popover.
type ProviderModelGroup struct {
	Provider ProviderConfig
	Models   []ModelSpec
}

type PromptTemplate struct {
	ID          string `json:"id"`
	Name        string `json:"name"` // invoked via /prompts:<Name>
	Description string `json:"description,omitempty"`
	Content     string `json:"content"`
}

type AgentProfile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	ModelRef     string `json:"model_ref"`
	MaxSteps     int    `json:"max_steps"`
	SystemPrompt string `json:"system_prompt"`
}

type SSHHostConfig struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Host      string `json:"host"`
	RemoteDir string `json:"remote_dir"`
}

type SkillSourceConfig struct {
	ProjectDir     bool     `json:"project_dir"`
	AgentsDir      bool     `json:"agents_dir"`
	ClaudeDir      bool     `json:"claude_dir"`
	CodexDir       bool     `json:"codex_dir"`
	DisabledSkills []string `json:"disabled_skills,omitempty"`
}

type UISettings struct {
	FontSize    float32 `json:"font_size"`             // 12..16 (default 14.0)
	UIFont      string  `json:"ui_font,omitempty"`     // system | editorial | developer
	CodeFont    string  `json:"code_font,omitempty"`   // sf-mono | jetbrains | menlo
	ChatWidth   string  `json:"chat_width"`            // compact | standard | wide | full
	ToolExpand  string  `json:"tool_expand"`           // auto | expanded | folded
	SidebarMode string  `json:"sidebar_mode"`          // projects | simple | triage
	DockWidth   float32 `json:"dock_width"`            // default 460
	Language    string  `json:"language"`              // en | zh | id
}

type Config struct {
	// Primary OpenKodo fields (kept synced with Providers["openkodo"] for backward compatibility)
	APIKey       string `json:"api_key"`
	BaseURL      string `json:"base_url"`
	UsageURL     string `json:"usage_url"`
	Workspace    string `json:"workspace"`
	RouterMode   string `json:"router_mode"`   // "providerID:modelID" resolved against live /models
	AutonomyMode string `json:"autonomy_mode"` // ask | auto | turbo
	DarkTheme    bool   `json:"dark_theme"`
	AutoApprove  bool   `json:"auto_approve"`
	AutoUpdate   bool   `json:"auto_update"`

	// 30-Day OpenKodo Browser Sign-In Session State
	AuthEmail         string    `json:"auth_email,omitempty"`
	AuthPlan          string    `json:"auth_plan,omitempty"`
	AuthSignedInAt    time.Time `json:"auth_signed_in_at,omitempty"`
	AuthExpiresAt     time.Time `json:"auth_expires_at,omitempty"`
	AuthExpiredNotice bool      `json:"-"`

	// Multi-provider & Model Picker preferences
	Providers          []ProviderConfig `json:"providers,omitempty"`
	FavoriteModels     []string         `json:"favorite_models,omitempty"`
	CollapsedProviders []string         `json:"collapsed_providers,omitempty"`
	ReasoningEffort    string           `json:"reasoning_effort,omitempty"`     // none | low | medium | high | max
	ArchitectMode      bool             `json:"architect_mode,omitempty"`       // Plan with ArchitectModelRef -> Execute with RouterMode
	ArchitectModelRef  string           `json:"architect_model_ref,omitempty"`  // Optional "providerID:modelID" for Turn 1 architecture planning

	// Chat & Context Cache behavior
	SendShortcut         string `json:"send_shortcut,omitempty"`  // enter | cmd_enter
	FollowUpMode         string `json:"follow_up_mode,omitempty"` // queue | steer
	AutoCompactEnabled   bool   `json:"auto_compact_enabled"`
	AutoCompactThreshold int    `json:"auto_compact_threshold"` // percent 50..95, default 80
	ReadCacheDedup       bool   `json:"read_cache_dedup"`
	ProEscalationFails   int    `json:"pro_escalation_fails"`

	// Projects, Worktrees & SSH
	AutoWorktree         bool                `json:"auto_worktree"`
	RecentWorkspaces     []string            `json:"recent_workspaces,omitempty"`
	TrustedWorkspaces    []string            `json:"trusted_workspaces,omitempty"`
	SSHHosts             []SSHHostConfig     `json:"ssh_hosts,omitempty"`
	SafeCommandAllowlist []string            `json:"safe_command_allowlist,omitempty"`
	WorkspaceAllowlist   map[string][]string `json:"workspace_allowlist,omitempty"`

	// Prompts, Agents, Skills, Memory & UI
	Prompts            []PromptTemplate  `json:"prompts,omitempty"`
	AgentProfiles      []AgentProfile    `json:"agent_profiles,omitempty"`
	SkillSources       SkillSourceConfig `json:"skill_sources"`
	MemoryAutoRetrieve bool              `json:"memory_auto_retrieve"`
	MemoryAutoSave     bool              `json:"memory_auto_save"`
	MemoryMaxItems     int               `json:"memory_max_items"`
	UI                 UISettings        `json:"ui"`
}

func DefaultProviders(openkodoKey, openkodoURL string) []ProviderConfig {
	if strings.TrimSpace(openkodoURL) == "" {
		openkodoURL = DefaultBaseURL
	}
	return []ProviderConfig{
		{
			ID:        "openkodo",
			Name:      "OpenKodo",
			Type:      "openkodo",
			APIFormat: "openai-chat",
			BaseURL:   openkodoURL,
			APIKey:    openkodoKey,
			Enabled:   true,
			// Models are fetched dynamically from GET /v1/models (or /api/public/models); nothing is hardcoded.
			Models: nil,
		},
		{
			ID:        "deepseek",
			Name:      "DeepSeek",
			Type:      "deepseek",
			APIFormat: "openai-chat",
			BaseURL:   "https://api.deepseek.com/v1",
			APIKey:    os.Getenv("DEEPSEEK_API_KEY"),
			Enabled:   os.Getenv("DEEPSEEK_API_KEY") != "",
			Models: []ModelSpec{
				{ID: "deepseek-chat", Name: "deepseek-chat", ContextWindow: 128000, SupportsTools: true},
				{ID: "deepseek-reasoner", Name: "deepseek-reasoner", ContextWindow: 128000, SupportsTools: true, SupportsReasoning: true},
			},
		},
		{
			ID:        "anthropic",
			Name:      "Anthropic",
			Type:      "anthropic",
			APIFormat: "anthropic-messages",
			BaseURL:   "https://api.anthropic.com/v1",
			APIKey:    os.Getenv("ANTHROPIC_API_KEY"),
			Enabled:   os.Getenv("ANTHROPIC_API_KEY") != "",
			Models: []ModelSpec{
				{ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.6", ContextWindow: 200000, SupportsTools: true, SupportsVision: true, SupportsReasoning: true, ReasoningEfforts: []string{"low", "medium", "high"}},
				{ID: "claude-opus-4-6", Name: "Claude Opus 4.6", ContextWindow: 200000, SupportsTools: true, SupportsVision: true, SupportsReasoning: true, ReasoningEfforts: []string{"low", "medium", "high"}},
				{ID: "claude-haiku-4-5", Name: "Claude Haiku 4.5", ContextWindow: 200000, SupportsTools: true, SupportsVision: true},
			},
		},
		{
			ID:        "openai",
			Name:      "OpenAI",
			Type:      "openai",
			APIFormat: "openai-chat",
			BaseURL:   "https://api.openai.com/v1",
			APIKey:    os.Getenv("OPENAI_API_KEY"),
			Enabled:   os.Getenv("OPENAI_API_KEY") != "",
			Models: []ModelSpec{
				{ID: "gpt-5.2", Name: "gpt-5.2", ContextWindow: 256000, SupportsTools: true, SupportsVision: true, SupportsReasoning: true, ReasoningEfforts: []string{"low", "medium", "high"}},
				{ID: "gpt-5.2-codex", Name: "gpt-5.2-codex", ContextWindow: 256000, SupportsTools: true, SupportsVision: true, SupportsReasoning: true, ReasoningEfforts: []string{"low", "medium", "high"}},
				{ID: "gpt-4.1-mini", Name: "gpt-4.1-mini", ContextWindow: 128000, SupportsTools: true, SupportsVision: true},
			},
		},
		{
			ID:        "gemini",
			Name:      "Google Gemini",
			Type:      "gemini",
			APIFormat: "openai-chat",
			BaseURL:   "https://generativelanguage.googleapis.com/v1beta/openai",
			APIKey:    os.Getenv("GEMINI_API_KEY"),
			Enabled:   os.Getenv("GEMINI_API_KEY") != "",
			Models: []ModelSpec{
				{ID: "gemini-2.5-pro", Name: "gemini-2.5-pro", ContextWindow: 1000000, SupportsTools: true, SupportsVision: true, SupportsReasoning: true},
				{ID: "gemini-2.5-flash", Name: "gemini-2.5-flash", ContextWindow: 1000000, SupportsTools: true, SupportsVision: true, SupportsReasoning: true},
			},
		},
		{
			ID:        "openrouter",
			Name:      "OpenRouter",
			Type:      "openrouter",
			APIFormat: "openai-chat",
			BaseURL:   "https://openrouter.ai/api/v1",
			APIKey:    os.Getenv("OPENROUTER_API_KEY"),
			Enabled:   os.Getenv("OPENROUTER_API_KEY") != "",
			Models:    nil,
		},
		{
			ID:        "ollama",
			Name:      "Ollama (Local)",
			Type:      "ollama",
			APIFormat: "openai-chat",
			BaseURL:   "http://127.0.0.1:11434/v1",
			APIKey:    "ollama",
			Enabled:   false,
			Models:    nil,
		},
	}
}

func DefaultPrompts() []PromptTemplate {
	return []PromptTemplate{
		{
			ID:          "review",
			Name:        "review",
			Description: "Deep architectural, security, and concurrency review of unstaged git changes",
			Content:     "Review all current git changes in this workspace. Identify concrete bugs, race conditions, edge cases, or architectural regressions, ordered by severity with exact file and line references.",
		},
		{
			ID:          "commit-plan",
			Name:        "commit-plan",
			Description: "Verify build/tests and prepare atomic conventional commits",
			Content:     "Run the project's build and unit tests, summarize the current diff, and propose clean atomic commit messages.",
		},
		{
			ID:          "perf-audit",
			Name:        "perf-audit",
			Description: "Measure baseline performance, eliminate hot-path bottlenecks, and report delta",
			Content:     "Measure current hot-path latency/allocations with a real benchmark, optimize the bottleneck, and re-run the benchmark to prove the before/after delta.",
		},
	}
}

func DefaultAgentProfiles() []AgentProfile {
	return []AgentProfile{
		{
			ID:           "architect",
			Name:         "Systems Architect",
			Role:         "Architecture & Module Boundaries",
			ModelRef:     "",
			MaxSteps:     10,
			SystemPrompt: "Focus on clean module boundaries, minimal surface area, data invariants, and zero backwards-incompatible breakage.",
		},
		{
			ID:           "debugger",
			Name:         "Root-Cause Debugger",
			Role:         "Reproduce, Isolate & Regression-Test",
			ModelRef:     "",
			MaxSteps:     12,
			SystemPrompt: "Reproduce the bug with a command first, trace the exact failing invariant, apply a minimal surgical fix, and verify exit 0.",
		},
		{
			ID:           "reviewer",
			Name:         "Code & Security Reviewer",
			Role:         "Security, Concurrency & Edge-Case Audit",
			ModelRef:     "",
			MaxSteps:     8,
			SystemPrompt: "Audit diffs rigorously for race conditions, nil dereferences, injection vectors, resource leaks, and missing error checks.",
		},
		{
			ID:           "explorer",
			Name:         "Fast Codebase Explorer",
			Role:         "Parallel Read-Only Search & Synthesis",
			ModelRef:     "",
			MaxSteps:     6,
			SystemPrompt: "Rapidly locate symbols, callers, and file structures using grep_search and read_file, returning a concise factual summary.",
		},
	}
}

func Default() *Config {
	cwd, _ := os.Getwd()
	key := os.Getenv("OPENKODO_API_KEY")
	cfg := &Config{
		APIKey:               key,
		BaseURL:              DefaultBaseURL,
		UsageURL:             DefaultUsageURL,
		Workspace:            cwd,
		RouterMode:           "openkodo:" + DefaultPrimaryModelID,
		AutonomyMode:         "auto",
		DarkTheme:            false,
		AutoUpdate:           true,
		Providers:            DefaultProviders(key, DefaultBaseURL),
		FavoriteModels:       []string{},
		ReasoningEffort:      "high",
		ArchitectMode:        false,
		ArchitectModelRef:    "",
		SendShortcut:         "enter",
		FollowUpMode:         "queue",
		AutoCompactEnabled:   true,
		AutoCompactThreshold: 80,
		ReadCacheDedup:       true,
		ProEscalationFails:   2,
		RecentWorkspaces:     []string{},
		SafeCommandAllowlist: []string{"go test", "go vet", "go build", "git status", "git diff", "npm test", "pnpm test"},
		WorkspaceAllowlist:   map[string][]string{},
		Prompts:              DefaultPrompts(),
		AgentProfiles:        DefaultAgentProfiles(),
		SkillSources: SkillSourceConfig{
			ProjectDir: true,
			AgentsDir:  true,
			ClaudeDir:  true,
			CodexDir:   true,
		},
		MemoryAutoRetrieve: true,
		MemoryAutoSave:     true,
		MemoryMaxItems:     8,
		UI: UISettings{
			FontSize:    14.0,
			UIFont:      "system",
			CodeFont:    "sf-mono",
			ChatWidth:   "standard",
			ToolExpand:  "auto",
			SidebarMode: "projects",
			DockWidth:   460,
			Language:    "en",
		},
	}
	if cwd != "" {
		cfg.RecentWorkspaces = []string{cwd}
	}
	return cfg
}

// DataDir returns Kodo's persistent local config directory (~/.kodo), while strictly
// sandboxing `go test` binaries (*.test) if HOME was not explicitly redirected to a temp dir,
// guaranteeing unit tests can NEVER pollute a user's real ~/.kodo/config.json!
func DataDir() string {
	if custom := strings.TrimSpace(os.Getenv("KODO_HOME")); custom != "" {
		return custom
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ".kodo"
	}
	arg0 := os.Args[0]
	isTestBin := strings.HasSuffix(arg0, ".test") || strings.HasSuffix(arg0, ".test.exe") || strings.Contains(arg0, "/_test/")
	if isTestBin {
		tmpBase := filepath.Clean(os.TempDir())
		cleanHome := filepath.Clean(home)
		// If test did NOT call t.Setenv("HOME", t.TempDir()), isolate automatically!
		if !strings.HasPrefix(cleanHome, tmpBase) && !strings.Contains(cleanHome, "/T/Test") && !strings.Contains(cleanHome, "\\Temp\\Test") {
			return filepath.Join(tmpBase, fmt.Sprintf("kodo-test-sandbox-%d", os.Getpid()))
		}
	}
	return filepath.Join(home, ".kodo")
}

func configPath() string {
	return filepath.Join(DataDir(), "config.json")
}

func isDeadLoopbackURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return false
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	conn, dialErr := net.DialTimeout("tcp", net.JoinHostPort(host, port), 150*time.Millisecond)
	if dialErr != nil {
		return true
	}
	_ = conn.Close()
	return false
}

func isDeletedOrTestTempDir(dir string) bool {
	d := strings.TrimSpace(dir)
	if d == "" {
		return true
	}
	if strings.Contains(d, "/T/Test") || strings.Contains(d, "\\Temp\\Test") {
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			return true
		}
	}
	info, err := os.Stat(d)
	return err != nil || !info.IsDir()
}

func Load() *Config {
	return LoadFromPath(configPath())
}

// LoadFromPath loads, normalizes, and self-heals a Config JSON file.
func LoadFromPath(path string) *Config {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err == nil {
		_ = os.Chmod(path, 0o600)
		_ = json.Unmarshal(data, cfg)
		cfg.resolveSecretsFromKeychain()
	}
	healed := cfg.healDeadLoopbackAndTempPaths()
	cfg.Normalize()
	if healed && err == nil {
		_ = cfg.SaveToPath(path)
	}
	return cfg
}

func (c *Config) healDeadLoopbackAndTempPaths() bool {
	healed := false
	defaultURLs := map[string]string{}
	for _, dp := range DefaultProviders("", DefaultBaseURL) {
		defaultURLs[dp.ID] = dp.BaseURL
	}

	if os.Getenv("OPENKODO_BASE_URL") == "" {
		if isDeadLoopbackURL(c.BaseURL) {
			c.BaseURL = DefaultBaseURL
			healed = true
		}
		for i := range c.Providers {
			p := &c.Providers[i]
			if p.Custom || p.Type == "ollama" {
				continue
			}
			if defURL, ok := defaultURLs[p.ID]; ok && defURL != "" && isDeadLoopbackURL(p.BaseURL) {
				p.BaseURL = defURL
				if p.ID == "openkodo" && strings.Contains(strings.ToLower(p.APIKey), "test") {
					p.APIKey = ""
					c.APIKey = ""
				}
				healed = true
			}
		}
		if strings.Contains(strings.ToLower(c.APIKey), "test") && isDeadLoopbackURL(c.BaseURL) {
			c.APIKey = ""
			healed = true
		}
	}

	// Clean any deleted /T/Test... workspace directories from RecentWorkspaces & active Workspace
	var validRecents []string
	for _, rw := range c.RecentWorkspaces {
		if !isDeletedOrTestTempDir(rw) {
			validRecents = append(validRecents, rw)
		} else {
			healed = true
		}
	}
	c.RecentWorkspaces = validRecents

	if isDeletedOrTestTempDir(c.Workspace) {
		if len(validRecents) > 0 {
			c.Workspace = validRecents[0]
		} else if cwd, err := os.Getwd(); err == nil && cwd != "" && cwd != "/" {
			c.Workspace = cwd
		} else if home, err := os.UserHomeDir(); err == nil && home != "" {
			c.Workspace = home
		}
		healed = true
	}
	return healed
}

func (c *Config) Normalize() {
	// Enforce 30-day local browser login TTL if an OpenKodo browser session was persisted
	if !c.AuthExpiresAt.IsZero() && time.Now().After(c.AuthExpiresAt) {
		c.SignOutOpenKodo()
		c.AuthExpiredNotice = true
	}
	if c.APIKey == "" && !c.AuthExpiredNotice {
		c.APIKey = os.Getenv("OPENKODO_API_KEY")
	}
	if c.UI.FontSize < 11.5 || c.UI.FontSize > 18 {
		c.UI.FontSize = 14.5
	}
	if c.UI.UIFont == "" {
		c.UI.UIFont = "system"
	}
	if c.UI.CodeFont == "" {
		c.UI.CodeFont = "menlo"
	}
	if c.BaseURL == "" {
		c.BaseURL = DefaultBaseURL
	}
	if c.UsageURL == "" {
		c.UsageURL = DefaultUsageURL
	}
	if c.RouterMode == "" || c.RouterMode == "auto" || c.RouterMode == "openkodo:auto" {
		c.RouterMode = "openkodo:" + DefaultPrimaryModelID
	}
	if c.AutonomyMode == "" {
		if c.AutoApprove {
			c.AutonomyMode = "turbo"
		} else {
			c.AutonomyMode = "auto"
		}
	}
	if c.Workspace == "" {
		c.Workspace, _ = os.Getwd()
	}
	if c.ReasoningEffort == "" {
		c.ReasoningEffort = "medium"
	}
	if c.SendShortcut == "" {
		c.SendShortcut = "enter"
	}
	if c.FollowUpMode == "" {
		c.FollowUpMode = "queue"
	}
	if c.AutoCompactThreshold < 40 || c.AutoCompactThreshold > 98 {
		c.AutoCompactThreshold = 80
	}
	if c.ProEscalationFails <= 0 {
		c.ProEscalationFails = 2
	}
	if c.MemoryMaxItems <= 0 {
		c.MemoryMaxItems = 8
	}
	if c.WorkspaceAllowlist == nil {
		c.WorkspaceAllowlist = map[string][]string{}
	}
	if c.UI.ChatWidth == "" {
		c.UI.ChatWidth = "standard"
	}
	if c.UI.ToolExpand == "" {
		c.UI.ToolExpand = "auto"
	}
	if c.UI.SidebarMode == "" {
		c.UI.SidebarMode = "projects"
	}
	if c.UI.DockWidth < 300 || c.UI.DockWidth > 960 {
		c.UI.DockWidth = 460
	}
	switch strings.ToLower(strings.TrimSpace(c.UI.Language)) {
	case "zh":
		c.UI.Language = "zh"
	case "id":
		c.UI.Language = "id"
	default:
		c.UI.Language = "en"
	}
	if len(c.Prompts) == 0 {
		c.Prompts = DefaultPrompts()
	}
	if len(c.AgentProfiles) == 0 {
		c.AgentProfiles = DefaultAgentProfiles()
	}
	if !c.SkillSources.ProjectDir && !c.SkillSources.AgentsDir && !c.SkillSources.ClaudeDir && !c.SkillSources.CodexDir {
		c.SkillSources.ProjectDir = true
		c.SkillSources.AgentsDir = true
		c.SkillSources.ClaudeDir = true
		c.SkillSources.CodexDir = true
	}
	c.EnsureProviders()
	c.AddRecentWorkspace(c.Workspace)
}

func (c *Config) EnsureProviders() {
	defaults := DefaultProviders(c.APIKey, c.BaseURL)
	if len(c.Providers) == 0 {
		c.Providers = defaults
		return
	}
	existing := map[string]int{}
	for i, p := range c.Providers {
		existing[p.ID] = i
	}
	// Sync OpenKodo top-level APIKey/BaseURL bidirectional and purge any legacy pseudo-models
	if idx, ok := existing["openkodo"]; ok {
		if c.Providers[idx].Name == "OpenKodo Gateway" {
			c.Providers[idx].Name = "OpenKodo"
		}
		if c.Providers[idx].BaseURL == "" {
			c.Providers[idx].BaseURL = c.BaseURL
		} else {
			c.BaseURL = c.Providers[idx].BaseURL
		}
		if c.Providers[idx].APIKey == "" && c.APIKey != "" {
			c.Providers[idx].APIKey = c.APIKey
		} else if c.Providers[idx].APIKey != "" {
			c.APIKey = c.Providers[idx].APIKey
		}
		// Strip any legacy synthetic router entries from older saved configs
		var cleanModels []ModelSpec
		for _, m := range c.Providers[idx].Models {
			if m.ID == "auto" || m.ID == "" {
				continue
			}
			m.Tag = ""
			cleanModels = append(cleanModels, m)
		}
		c.Providers[idx].Models = cleanModels
	}
	// Strip Tag badges across all saved providers
	for i := range c.Providers {
		for j := range c.Providers[i].Models {
			c.Providers[i].Models[j].Tag = ""
		}
	}
	// Filter legacy synthetic entries from FavoriteModels
	var cleanFavs []string
	for _, fav := range c.FavoriteModels {
		if strings.HasSuffix(fav, ":auto") || fav == "auto" {
			continue
		}
		if !slices.Contains(cleanFavs, fav) {
			cleanFavs = append(cleanFavs, fav)
		}
	}
	c.FavoriteModels = cleanFavs
	// Append any new built-in provider templates missing from older config.json files
	for _, dp := range defaults {
		if _, ok := existing[dp.ID]; !ok {
			c.Providers = append(c.Providers, dp)
		}
	}
}

func (c *Config) SyncOpenKodoFromProvider() {
	for i := range c.Providers {
		if c.Providers[i].ID == "openkodo" {
			c.APIKey = c.Providers[i].APIKey
			if c.Providers[i].BaseURL != "" {
				c.BaseURL = c.Providers[i].BaseURL
			}
			return
		}
	}
}

// ProbeLocalOllama checks whether a local Ollama daemon is listening on 127.0.0.1:11434.
func ProbeLocalOllama() bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:11434", 180*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// DetectedEnvProviders returns provider names whose API keys exist in environment variables or local Ollama.
func (c *Config) DetectedEnvProviders() []string {
	var out []string
	pairs := []struct{ env, label string }{
		{"OPENKODO_API_KEY", "OpenKodo"},
		{"DEEPSEEK_API_KEY", "DeepSeek"},
		{"ANTHROPIC_API_KEY", "Anthropic"},
		{"OPENAI_API_KEY", "OpenAI"},
		{"GEMINI_API_KEY", "Google Gemini"},
		{"OPENROUTER_API_KEY", "OpenRouter"},
	}
	for _, pr := range pairs {
		if strings.TrimSpace(os.Getenv(pr.env)) != "" {
			out = append(out, pr.label)
		}
	}
	if ProbeLocalOllama() {
		out = append(out, "Ollama (127.0.0.1:11434)")
	}
	return out
}

func (c *Config) ProviderByID(id string) (*ProviderConfig, bool) {
	for i := range c.Providers {
		if c.Providers[i].ID == id {
			return &c.Providers[i], true
		}
	}
	return nil, false
}

// EnabledProviderGroups returns all enabled providers and their active models.
func (c *Config) EnabledProviderGroups() []ProviderModelGroup {
	c.EnsureProviders()
	var groups []ProviderModelGroup
	for _, p := range c.Providers {
		if !p.Enabled {
			continue
		}
		models := p.ActiveModels()
		if len(models) == 0 && p.ID != "openkodo" {
			continue
		}
		groups = append(groups, ProviderModelGroup{
			Provider: p,
			Models:   models,
		})
	}
	return groups
}

// ApplyDesktopSignIn persists a browser-authenticated OpenKodo session with a 30-day local TTL.
func (c *Config) ApplyDesktopSignIn(apiKey, baseURL, email, plan string) {
	now := time.Now()
	c.APIKey = strings.TrimSpace(apiKey)
	if strings.TrimSpace(baseURL) != "" {
		c.BaseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	}
	c.AuthEmail = strings.TrimSpace(email)
	if strings.TrimSpace(plan) != "" {
		c.AuthPlan = strings.TrimSpace(plan)
	}
	c.AuthSignedInAt = now
	c.AuthExpiresAt = now.Add(30 * 24 * time.Hour)
	c.AuthExpiredNotice = false
	c.EnsureProviders()
	if p, ok := c.ProviderByID("openkodo"); ok {
		p.APIKey = c.APIKey
		if c.BaseURL != "" {
			p.BaseURL = c.BaseURL
		}
		p.Enabled = true
	}
}

// SignOutOpenKodo clears the local OpenKodo session and API key.
func (c *Config) SignOutOpenKodo() {
	c.APIKey = ""
	c.AuthEmail = ""
	c.AuthPlan = ""
	c.AuthSignedInAt = time.Time{}
	c.AuthExpiresAt = time.Time{}
	for i := range c.Providers {
		if c.Providers[i].ID == "openkodo" {
			c.Providers[i].APIKey = ""
		}
	}
	st := activeSecretStore()
	if st.Available() {
		_ = st.Delete("primary")
		_ = st.Delete("provider:openkodo")
	}
}

// IsOpenKodoSignedIn reports whether an active non-expired OpenKodo credential is present.
func (c *Config) IsOpenKodoSignedIn() bool {
	if !c.AuthExpiresAt.IsZero() && time.Now().After(c.AuthExpiresAt) {
		return false
	}
	if strings.TrimSpace(c.APIKey) != "" {
		return true
	}
	if p, ok := c.ProviderByID("openkodo"); ok && strings.TrimSpace(p.APIKey) != "" {
		return true
	}
	return false
}

// AuthDaysRemaining returns remaining days on the 30-day browser login session (or 30 if manual key).
func (c *Config) AuthDaysRemaining() int {
	if c.AuthExpiresAt.IsZero() {
		if c.IsOpenKodoSignedIn() {
			return 30
		}
		return 0
	}
	rem := time.Until(c.AuthExpiresAt)
	if rem <= 0 {
		return 0
	}
	days := int((rem + 23*time.Hour) / (24 * time.Hour))
	if days > 30 {
		days = 30
	}
	return days
}

// ActiveModelsByKind returns all enabled models matching kind ("chat", "image", or "video") across enabled providers.
func (c *Config) ActiveModelsByKind(kind string) []struct {
	Provider ProviderConfig
	Model    ModelSpec
} {
	c.EnsureProviders()
	var out []struct {
		Provider ProviderConfig
		Model    ModelSpec
	}
	for _, p := range c.Providers {
		if !p.Enabled {
			continue
		}
		for _, m := range p.ActiveModels() {
			if m.EffectiveKind() == kind {
				out = append(out, struct {
					Provider ProviderConfig
					Model    ModelSpec
				}{Provider: p, Model: m})
			}
		}
	}
	return out
}

// HasAnyConfiguredAPIKey returns true if at least one enabled provider has a key (or local Ollama is enabled).
func (c *Config) HasAnyConfiguredAPIKey() bool {
	if strings.TrimSpace(c.APIKey) != "" {
		return true
	}
	for _, p := range c.Providers {
		if !p.Enabled {
			continue
		}
		if p.Type == "ollama" || strings.TrimSpace(p.APIKey) != "" {
			return true
		}
	}
	return false
}

// CanonicalModelRef normalizes a model reference into "providerID:modelID".
func CanonicalModelRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.EqualFold(ref, "auto") {
		return "openkodo:" + DefaultPrimaryModelID
	}
	if strings.Contains(ref, ":") {
		return ref
	}
	return "openkodo:" + ref
}

// ResolveModelRef resolves a "providerID:modelID" to its ProviderConfig and ModelSpec.
// When a provider's /models catalog is populated, stale model IDs not present in /models
// automatically reconcile to the provider's first active API model so UI & requests never desync.
func (c *Config) ResolveModelRef(ref string) (ProviderConfig, ModelSpec, string) {
	c.EnsureProviders()
	canon := CanonicalModelRef(ref)
	parts := strings.SplitN(canon, ":", 2)
	pid, mid := parts[0], parts[1]

	for _, p := range c.Providers {
		if p.ID == pid {
			for _, m := range p.Models {
				if m.ID == mid || strings.EqualFold(m.ID, mid) {
					return p, m, p.ID + ":" + m.ID
				}
			}
			// Provider has synced /models, and mid is no longer in the API catalog: reconcile cleanly (preferring chat models for default agent router)!
			if active := p.ActiveModels(); len(active) > 0 {
				for _, am := range active {
					if am.EffectiveKind() == "chat" {
						return p, am, p.ID + ":" + am.ID
					}
				}
				return p, active[0], p.ID + ":" + active[0].ID
			}
			if len(p.Models) > 0 {
				return p, p.Models[0], p.ID + ":" + p.Models[0].ID
			}
			return p, ModelSpec{
				ID:            mid,
				Name:          mid,
				ContextWindow: 128000,
				SupportsTools: true,
			}, p.ID + ":" + mid
		}
	}
	// Fallback to first enabled provider's first active model
	for _, p := range c.Providers {
		if p.Enabled {
			if active := p.ActiveModels(); len(active) > 0 {
				return p, active[0], p.ID + ":" + active[0].ID
			}
			if len(p.Models) > 0 {
				return p, p.Models[0], p.ID + ":" + p.Models[0].ID
			}
		}
	}
	okProv := c.Providers[0]
	if len(okProv.Models) > 0 {
		return okProv, okProv.Models[0], okProv.ID + ":" + okProv.Models[0].ID
	}
	return okProv, ModelSpec{ID: DefaultPrimaryModelID, Name: DefaultPrimaryModelID, ContextWindow: 128000, SupportsTools: true}, "openkodo:" + DefaultPrimaryModelID
}

// ReconcileModelRefs ensures RouterMode, ArchitectModelRef, and FavoriteModels point to valid synced /models entries.
func (c *Config) ReconcileModelRefs() {
	_, _, c.RouterMode = c.ResolveModelRef(c.RouterMode)
	if c.ArchitectModelRef != "" {
		_, _, c.ArchitectModelRef = c.ResolveModelRef(c.ArchitectModelRef)
	}
	var nextFavs []string
	for _, fav := range c.FavoriteModels {
		_, _, resolved := c.ResolveModelRef(fav)
		if !slices.Contains(nextFavs, resolved) {
			nextFavs = append(nextFavs, resolved)
		}
	}
	c.FavoriteModels = nextFavs
}

func (c *Config) IsFavoriteModel(ref string) bool {
	canon := CanonicalModelRef(ref)
	return slices.Contains(c.FavoriteModels, canon)
}

func (c *Config) ToggleFavoriteModel(ref string) {
	canon := CanonicalModelRef(ref)
	if idx := slices.Index(c.FavoriteModels, canon); idx >= 0 {
		c.FavoriteModels = slices.Delete(c.FavoriteModels, idx, idx+1)
		return
	}
	c.FavoriteModels = append(c.FavoriteModels, canon)
}

func (c *Config) IsProviderCollapsed(pid string) bool {
	return slices.Contains(c.CollapsedProviders, pid)
}

func (c *Config) ToggleProviderCollapsed(pid string) {
	if idx := slices.Index(c.CollapsedProviders, pid); idx >= 0 {
		c.CollapsedProviders = slices.Delete(c.CollapsedProviders, idx, idx+1)
		return
	}
	c.CollapsedProviders = append(c.CollapsedProviders, pid)
}

func (c *Config) AddRecentWorkspace(ws string) {
	ws = strings.TrimSpace(ws)
	if ws == "" {
		return
	}
	var next []string
	next = append(next, ws)
	for _, existing := range c.RecentWorkspaces {
		if existing != "" && existing != ws {
			next = append(next, existing)
		}
		if len(next) >= 12 {
			break
		}
	}
	c.RecentWorkspaces = next
}

// CanonicalWorkspacePath resolves workspace paths consistently (including symlinks where present)
// so workspace trust and allowlist lookups cannot be confused by path aliases.
func CanonicalWorkspacePath(ws string) string {
	ws = strings.TrimSpace(ws)
	if ws == "" {
		return ""
	}
	abs, err := filepath.Abs(ws)
	if err != nil {
		return filepath.Clean(ws)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil && real != "" {
		return real
	}
	return abs
}

// IsWorkspaceTrusted reports whether the user has explicitly trusted workspace-scoped executables (such as .mcp.json).
func (c *Config) IsWorkspaceTrusted(workspace string) bool {
	canon := CanonicalWorkspacePath(workspace)
	if canon == "" {
		return false
	}
	for _, entry := range c.TrustedWorkspaces {
		if CanonicalWorkspacePath(entry) == canon {
			return true
		}
	}
	return false
}

// TrustWorkspace records explicit user approval to load workspace-scoped .mcp.json servers for workspace.
func (c *Config) TrustWorkspace(workspace string) {
	canon := CanonicalWorkspacePath(workspace)
	if canon == "" || c.IsWorkspaceTrusted(canon) {
		return
	}
	c.TrustedWorkspaces = append(c.TrustedWorkspaces, canon)
}

// UntrustWorkspace revokes workspace trust for workspace-scoped .mcp.json servers.
func (c *Config) UntrustWorkspace(workspace string) {
	canon := CanonicalWorkspacePath(workspace)
	if canon == "" {
		return
	}
	var kept []string
	for _, entry := range c.TrustedWorkspaces {
		if CanonicalWorkspacePath(entry) != canon {
			kept = append(kept, entry)
		}
	}
	c.TrustedWorkspaces = kept
}

func (c *Config) IsCommandAllowed(workspace, cmd string) bool {
	if IsSafeAllowlistedCommand(cmd, c.SafeCommandAllowlist) {
		return true
	}
	if workspace != "" && c.WorkspaceAllowlist != nil {
		if IsSafeAllowlistedCommand(cmd, c.WorkspaceAllowlist[workspace]) {
			return true
		}
		if canon := CanonicalWorkspacePath(workspace); canon != "" && canon != workspace {
			if IsSafeAllowlistedCommand(cmd, c.WorkspaceAllowlist[canon]) {
				return true
			}
		}
	}
	return false
}

func (c *Config) AllowCommandPrefix(workspace, prefix string) {
	prefix = strings.TrimSpace(prefix)
	if !IsValidAllowlistPrefix(prefix) {
		return
	}
	if workspace == "" {
		if !slices.Contains(c.SafeCommandAllowlist, prefix) {
			c.SafeCommandAllowlist = append(c.SafeCommandAllowlist, prefix)
		}
		return
	}
	if c.WorkspaceAllowlist == nil {
		c.WorkspaceAllowlist = map[string][]string{}
	}
	if !slices.Contains(c.WorkspaceAllowlist[workspace], prefix) {
		c.WorkspaceAllowlist[workspace] = append(c.WorkspaceAllowlist[workspace], prefix)
	}
}

func (c *Config) resolveSecretsFromKeychain() {
	st := activeSecretStore()
	resolve := func(val string) string {
		if !strings.HasPrefix(val, KeychainRefPrefix) {
			return val
		}
		acct := strings.TrimPrefix(val, KeychainRefPrefix)
		if !st.Available() {
			return ""
		}
		secret, err := st.Get(acct)
		if err != nil {
			return ""
		}
		return secret
	}
	c.APIKey = resolve(c.APIKey)
	for i := range c.Providers {
		c.Providers[i].APIKey = resolve(c.Providers[i].APIKey)
	}
}

func (c *Config) Save() error {
	return c.SaveToPath(configPath())
}

func (c *Config) SaveToPath(p string) error {
	c.SyncOpenKodoFromProvider()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	_ = os.Chmod(filepath.Dir(p), 0o700)

	diskCfg := *c
	if len(c.Providers) > 0 {
		diskCfg.Providers = make([]ProviderConfig, len(c.Providers))
		copy(diskCfg.Providers, c.Providers)
	}

	st := activeSecretStore()
	if st.Available() {
		persistSecret := func(account, val string) string {
			trimmed := strings.TrimSpace(val)
			if trimmed == "" {
				_ = st.Delete(account)
				return ""
			}
			if strings.HasPrefix(trimmed, KeychainRefPrefix) {
				return trimmed
			}
			if err := st.Put(account, trimmed); err != nil {
				// Graceful fallback to 0600 file if keychain is locked or headless.
				return trimmed
			}
			return KeychainRefPrefix + account
		}
		diskCfg.APIKey = persistSecret("primary", diskCfg.APIKey)
		for i := range diskCfg.Providers {
			acct := "provider:" + diskCfg.Providers[i].ID
			diskCfg.Providers[i].APIKey = persistSecret(acct, diskCfg.Providers[i].APIKey)
		}
	}

	data, err := json.MarshalIndent(&diskCfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	_ = os.Chmod(p, 0o600)
	return nil
}
