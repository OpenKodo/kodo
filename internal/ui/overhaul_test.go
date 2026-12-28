package kodoui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpenKodo/kodo/internal/agent"
	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/mcp"
	"github.com/OpenKodo/kodo/internal/store"
	"github.com/OpenKodo/kodo/internal/tools"
	"github.com/OpenKodo/kodo/internal/worktree"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func runTestGit(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func TestPreTurnSnapshotAndDualModeRollback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// 1. Git repository pre-turn snapshot & atomic rollback (including dirty + untracked files!)
	repo := t.TempDir()
	mustGit := func(args ...string) {
		t.Helper()
		if err := runTestGit(repo, args...); err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
	}
	mustGit("init")
	mustGit("config", "user.email", "ci@example.com")
	mustGit("config", "user.name", "Kodo Test")

	mainFile := filepath.Join(repo, "main.go")
	if err := os.WriteFile(mainFile, []byte("package main\n// committed v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit("add", ".")
	mustGit("commit", "-m", "initial")

	// User has pre-existing dirty edit + pre-existing untracked file BEFORE Turn 1!
	if err := os.WriteFile(mainFile, []byte("package main\n// user dirty before turn 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	preUntracked := filepath.Join(repo, "notes.md")
	if err := os.WriteFile(preUntracked, []byte("# keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Workspace = repo
	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()
	th := engine.ActiveThread()
	th.Workspace = repo
	th.Turns = nil
	th.Messages = []gateway.Message{{Role: "system", Content: "frozen"}}

	snap1, err := worktree.CreatePreTurnSnapshot(repo, th.ID, "Pre-Turn 1", 0, 1)
	if err != nil || snap1.TreeHash == "" {
		t.Fatalf("expected valid git tree snapshot, got %+v err=%v", snap1, err)
	}

	// Simulate Turn 1 mutating main.go, deleting notes.md, and creating untracked agent_bug.go
	_ = os.WriteFile(mainFile, []byte("package main\n// mutated by agent in turn 1\n"), 0o644)
	_ = os.Remove(preUntracked)
	agentCreated := filepath.Join(repo, "pkg", "agent_bug.go")
	_ = os.MkdirAll(filepath.Dir(agentCreated), 0o755)
	_ = os.WriteFile(agentCreated, []byte("package pkg\n// should disappear on rollback\n"), 0o644)

	th.Turns = []*agent.Turn{
		{
			UserPrompt:      "Turn 1 prompt",
			AssistantText:   "Turn 1 answer",
			Snapshot:        snap1,
			PreMessageCount: 1,
		},
	}
	th.Messages = append(th.Messages,
		gateway.Message{Role: "user", Content: "Turn 1 prompt"},
		gateway.Message{Role: "assistant", Content: "Turn 1 answer"},
	)

	// Verify untracked agent_bug.go appears in DiffSummary & ParseSideBySideDiff before rollback
	diffs := worktree.ParseSideBySideDiff(repo)
	foundUntrackedDiff := false
	for _, d := range diffs {
		if d.Path == "pkg/agent_bug.go" && d.Status == "A" {
			foundUntrackedDiff = true
		}
	}
	if !foundUntrackedDiff {
		t.Fatalf("expected newly created untracked file pkg/agent_bug.go in ParseSideBySideDiff, got %+v", diffs)
	}

	// Mode A: Rollback files ONLY -> files restored, post-snapshot untracked file deleted, turns preserved!
	if err := engine.RollbackToTurn(th.ID, 0, false); err != nil {
		t.Fatalf("files-only rollback failed: %v", err)
	}
	gotMain, _ := os.ReadFile(mainFile)
	if !strings.Contains(string(gotMain), "user dirty before turn 1") {
		t.Fatalf("expected main.go restored to pre-turn dirty content, got %q", string(gotMain))
	}
	if _, err := os.Stat(preUntracked); err != nil {
		t.Fatalf("expected pre-turn untracked notes.md restored: %v", err)
	}
	if _, err := os.Stat(agentCreated); !os.IsNotExist(err) {
		t.Fatalf("expected post-snapshot untracked pkg/agent_bug.go to be deleted on rollback")
	}
	if len(th.Turns) != 1 {
		t.Fatalf("expected files-only rollback to keep 1 turn, got %d", len(th.Turns))
	}

	// Mutate again, then test Mode B: Rollback files AND messages!
	_ = os.WriteFile(agentCreated, []byte("package pkg\n"), 0o644)
	if err := engine.RollbackToTurn(th.ID, 0, true); err != nil {
		t.Fatalf("files-and-messages rollback failed: %v", err)
	}
	if _, err := os.Stat(agentCreated); !os.IsNotExist(err) {
		t.Fatalf("expected post-snapshot file deleted in files-and-messages rollback")
	}
	if len(th.Turns) != 0 || len(th.Messages) != 1 {
		t.Fatalf("expected turns=0 and messages=1 after full rollback, got turns=%d msgs=%d", len(th.Turns), len(th.Messages))
	}

	// 2. Non-Git workspace directory fallback snapshot & rollback
	plainDir := t.TempDir()
	plainFile := filepath.Join(plainDir, "hello.txt")
	_ = os.WriteFile(plainFile, []byte("before"), 0o644)
	dirSnap, err := worktree.CreatePreTurnSnapshot(plainDir, "plain-th", "Plain baseline", 0, 1)
	if err != nil || dirSnap.BackupDir == "" {
		t.Fatalf("expected directory backup snapshot for non-git dir, got %+v err=%v", dirSnap, err)
	}
	_ = os.WriteFile(plainFile, []byte("after"), 0o644)
	extraFile := filepath.Join(plainDir, "extra.txt")
	_ = os.WriteFile(extraFile, []byte("extra"), 0o644)
	if err := worktree.RollbackCheckpoint(plainDir, dirSnap); err != nil {
		t.Fatalf("non-git rollback failed: %v", err)
	}
	restoredPlain, _ := os.ReadFile(plainFile)
	if string(restoredPlain) != "before" {
		t.Fatalf("expected 'before', got %q", string(restoredPlain))
	}
	if _, err := os.Stat(extraFile); !os.IsNotExist(err) {
		t.Fatalf("expected extra.txt removed on non-git rollback")
	}
}

func TestMultiProviderGroupingAndAnthropicSSE(t *testing.T) {
	cfg := config.Default()
	// Enable Anthropic, DeepSeek, and add a Custom Provider
	if p, ok := cfg.ProviderByID("anthropic"); ok {
		p.Enabled = true
		p.APIKey = "test-anthropic-key"
	}
	if p, ok := cfg.ProviderByID("deepseek"); ok {
		p.Enabled = true
		p.APIKey = "test-deepseek-key"
	}
	cfg.Providers = append(cfg.Providers, config.ProviderConfig{
		ID:        "custom-vllm",
		Name:      "Internal vLLM Cluster",
		Type:      "custom",
		APIFormat: "openai-chat",
		BaseURL:   "http://127.0.0.1:8000/v1",
		Enabled:   true,
		Custom:    true,
		Models: []config.ModelSpec{
			{ID: "qwen3-coder-32b", Name: "Qwen3 Coder 32B", SupportsTools: true, SupportsReasoning: true},
		},
	})

	groups := cfg.EnabledProviderGroups()
	if len(groups) != 4 {
		t.Fatalf("expected 4 enabled provider groups (OpenKodo, DeepSeek, Anthropic, Custom), got %d", len(groups))
	}
	cfg.ToggleFavoriteModel("custom-vllm:qwen3-coder-32b")
	if !cfg.IsFavoriteModel("custom-vllm:qwen3-coder-32b") {
		t.Fatal("expected custom model to be starred in FavoriteModels")
	}

	// Verify Anthropic Messages SSE streaming (thinking + text + tool_use) end-to-end
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-anthropic-key" {
			t.Errorf("missing x-api-key header")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		events := []string{
			`{"type":"message_start","message":{"usage":{"input_tokens":100,"cache_read_input_tokens":400,"output_tokens":0}}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Checking invariants..."}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Let me read main.go."}}`,
			`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_01","name":"read_file"}}`,
			`{"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"main.go\"}"}}`,
			`{"type":"message_delta","usage":{"output_tokens":28}}`,
		}
		for _, ev := range events {
			fmt.Fprintf(w, "data: %s\n\n", ev)
		}
	}))
	defer srv.Close()

	gw := gateway.NewClient(srv.URL, srv.URL, "")
	res, err := gw.StreamChatWithOptions(context.Background(), gateway.ChatOptions{
		ProviderID:        "anthropic",
		ProviderName:      "Anthropic",
		APIFormat:         "anthropic-messages",
		BaseURL:           srv.URL,
		APIKey:            "test-anthropic-key",
		Model:             "claude-sonnet-4-6",
		ReasoningEffort:   "medium",
		SupportsReasoning: true,
	}, []gateway.Message{
		{Role: "system", Content: "System prompt"},
		{Role: "user", Content: "Inspect main.go"},
	}, tools.ReadOnlyDefinitions(), gateway.StreamCallbacks{})
	if err != nil {
		t.Fatalf("anthropic stream failed: %v", err)
	}
	if res.Reasoning != "Checking invariants..." || res.Content != "Let me read main.go." {
		t.Fatalf("unexpected anthropic content/reasoning: %+v", res)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0].Function.Name != "read_file" || res.Usage.CachedTokens != 400 {
		t.Fatalf("unexpected anthropic tool calls or cached usage: %+v", res)
	}
}

func TestQueueSteerVersionPagerAndAllowlist(t *testing.T) {
	if got := tools.ExtractCommandPrefix("pnpm exec vitest run src/foo.test.ts"); got != "pnpm exec vitest" {
		t.Fatalf("expected 'pnpm exec vitest', got %q", got)
	}
	if got := tools.ExtractCommandPrefix("cargo build --release"); got != "cargo build" {
		t.Fatalf("expected 'cargo build', got %q", got)
	}

	cfg := config.Default()
	ws := t.TempDir()
	cfg.Workspace = ws
	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()
	th := engine.ActiveThread()
	th.Turns = nil
	th.Messages = nil
	th.Status = agent.StatusWorking

	// Submitting while working queues follow-up instead of aborting!
	engine.SubmitOrQueuePrompt(th.ID, "Follow-up task 1", nil, nil)
	if len(th.Queue) != 1 || th.Queue[0].Text != "Follow-up task 1" {
		t.Fatalf("expected 1 queued prompt while working, got %+v", th.Queue)
	}
	qid := th.Queue[0].ID
	engine.PromoteQueuedToSteer(th.ID, qid)
	if len(th.Queue) != 0 {
		t.Fatalf("expected queue emptied after promoting to live steer")
	}

	// Multi-version `< 1/2 >` pager switching
	th.Status = agent.StatusDone
	th.Turns = []*agent.Turn{
		{
			UserPrompt:    "Explain architecture",
			AssistantText: "Version 2 response",
			Model:         "kodo-architect",
			ActiveVersion: 1,
			Versions: []agent.TurnVersion{
				{Model: "kodo-coder", AssistantText: "Version 1 response"},
				{Model: "kodo-architect", AssistantText: "Version 2 response"},
			},
		},
	}
	engine.SwitchTurnVersion(th.ID, 0, -1)
	if th.Turns[0].ActiveVersion != 0 || th.Turns[0].AssistantText != "Version 1 response" {
		t.Fatalf("expected version 1 active after -1 switch, got %+v", th.Turns[0])
	}

	// Fork conversation branch
	forked := engine.ForkThreadFromTurn(th.ID, 0)
	if forked == nil || len(forked.Turns) != 1 || !strings.HasPrefix(forked.Title, "Fork ·") {
		t.Fatalf("unexpected forked thread: %+v", forked)
	}

	// Persistent workspace allowlist via Option 2 ("allow_always")
	cfg.AllowCommandPrefix(ws, "pnpm exec vitest")
	if !cfg.IsCommandAllowed(ws, "pnpm exec vitest run tests/app.test.ts") {
		t.Fatal("expected workspace allowlist to permit matching command prefix")
	}
}

func TestSideBySideDockAndAnchoredPopoversUI(t *testing.T) {
	cfg := config.Default()
	ws := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, "app.go"), []byte("package main\nfunc main() {}\n"), 0o644)
	cfg.Workspace = ws
	if p, ok := cfg.ProviderByID("anthropic"); ok {
		p.Enabled = true
		p.APIKey = "test-provider-key"
	}

	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()
	th := engine.ActiveThread()
	th.Messages = nil
	th.Turns = []*agent.Turn{
		{
			UserPrompt:    "Add webhook handler",
			AssistantText: "Added `HandleWebhook` in `app.go`.",
			Model:         "kodo-coder",
			TierLabel:     "Kodo Coder",
		},
	}

	app := NewApp(engine)
	tt := ui.NewTester(app.Render, 1360, 840)
	tt.Frame()

	// Open Side-by-Side Dock across all 6 tabs while verifying Center Chat turn remains visible!
	for _, tab := range []DockTabKind{DockFiles, DockChanges, DockCommit, DockTerminal, DockPreview, DockSwarm} {
		app.OpenDock(tab)
		tt.Frame()
		if !tt.HasText("Add webhook handler") {
			t.Fatalf("Center Chat disappeared when Side-by-Side Dock tab %s opened!", tab)
		}
	}

	// Open Provider-Grouped Model Picker and verify both OpenKodo and Anthropic groups appear!
	app.ModelPopover = true
	tt.Frame()
	if !tt.HasText("OpenKodo") || !tt.HasText("Anthropic") {
		t.Fatalf("expected grouped model picker to render both OpenKodo and Anthropic sections")
	}
	if tt.HasText("Smart Auto Router") {
		t.Fatalf("invented pseudo-models must NOT appear in model picker!")
	}
	app.ModelPopover = false

	// Iterate through all 10 Settings Center sections without panic or layout error
	app.SettingsOpen = true
	for _, sec := range settingsSections {
		app.SettingsSection = sec.ID
		tt.Frame()
	}
	app.SettingsOpen = false

	// Verify 5-in-1 Command Palette renders categories
	app.CmdOpen = true
	tt.Frame()
	if !tt.HasText("QUICK ACTIONS") || !tt.HasText("MODELS") {
		t.Fatalf("expected 5-in-1 command palette categories to render")
	}
}

func TestPureAPIFetchedModelsAndDiffConsistency(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// 1. Live GET /v1/models server returning exact remote models (no custom pseudo-models)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"object":"list","data":[
				{"id":"kodo-coder-fast","name":"Kodo Coder Fast","context_length":1000000,"max_output_tokens":65536,"architecture":{"input_modalities":["text","image"]},"supported_parameters":["tools","reasoning_effort"],"reasoning_efforts":["none","low","high","max"]},
				{"id":"kodo-coder-pro","name":"Kodo Coder Pro","context_length":1000000,"max_output_tokens":131072,"supported_parameters":["tools","reasoning_effort"],"reasoning_efforts":["low","medium","high"]}
			]}`)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	cfg := config.Default()
	ws := t.TempDir()
	cfg.Workspace = ws
	if okProv, ok := cfg.ProviderByID("openkodo"); ok {
		okProv.BaseURL = srv.URL + "/v1"
		okProv.APIKey = "test-openkodo-token"
	}
	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()
	th := engine.ActiveThread()
	th.Turns = nil
	th.Messages = nil

	doneCh := make(chan error, 1)
	engine.SyncProviderModels("openkodo", func(n int, err error) {
		if err != nil {
			doneCh <- err
			return
		}
		if n != 2 {
			doneCh <- fmt.Errorf("expected exactly 2 API models, got %d", n)
			return
		}
		doneCh <- nil
	})
	if err := <-doneCh; err != nil {
		t.Fatalf("SyncProviderModels failed: %v", err)
	}
	okProv, _ := cfg.ProviderByID("openkodo")
	if len(okProv.Models) != 2 || okProv.Models[0].ID != "kodo-coder-fast" || okProv.Models[1].ID != "kodo-coder-pro" {
		t.Fatalf("expected verbatim /v1/models list, got %+v", okProv.Models)
	}

	// 2. Verify DiffSummary and ParseSideBySideDiff report identical insertion counts on untracked files with trailing newline
	_ = runTestGit(ws, "init")
	_ = runTestGit(ws, "config", "user.email", "ci@example.com")
	_ = runTestGit(ws, "config", "user.name", "Test")
	_ = os.WriteFile(filepath.Join(ws, "a.go"), []byte("package a\n"), 0o644)
	_ = runTestGit(ws, "add", ".")
	_ = runTestGit(ws, "commit", "-m", "init")
	_ = os.WriteFile(filepath.Join(ws, "b_test.go"), []byte("package a\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {\n\t// line 6\n}\n"), 0o644)

	stats, _, _ := worktree.DiffSummary(ws)
	diffs := worktree.ParseSideBySideDiff(ws)
	if len(stats) != 1 || len(diffs) != 1 || stats[0].Insertions != diffs[0].Insertions || stats[0].Insertions != 7 {
		t.Fatalf("diff insertion mismatch: DiffSummary=%+v vs ParseSideBySideDiff=%+v", stats, diffs)
	}
}

func TestComposerSubmissionAndPickersEndToEnd(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// Mock SSE LLM endpoint so pressing Enter in the Composer performs a real round-trip!
	sseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Received via Enter shortcut.\"}}],\"usage\":{\"prompt_tokens\":120,\"completion_tokens\":8,\"prompt_tokens_details\":{\"cached_tokens\":96}}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer sseSrv.Close()

	cfg := config.Default()
	ws := t.TempDir()
	imgFile := filepath.Join(ws, "diagram.png")
	_ = os.WriteFile(imgFile, []byte("fake-png-bytes"), 0o644)
	pickedFolder := filepath.Join(t.TempDir(), "chosen-repo")
	_ = os.MkdirAll(pickedFolder, 0o755)

	cfg.Workspace = ws
	cfg.SendShortcut = "enter"
	if okProv, ok := cfg.ProviderByID("openkodo"); ok {
		okProv.BaseURL = sseSrv.URL
		okProv.APIKey = "test-openkodo-token"
	}

	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()
	th := engine.ActiveThread()
	th.Turns = nil
	th.Messages = nil

	app := NewApp(engine)
	app.FileDialogHook = func() ([]string, error) {
		return []string{imgFile}, nil
	}
	app.DirDialogHook = func() (string, error) {
		return pickedFolder, nil
	}

	tt := ui.NewTester(app.Render, 1360, 840)
	tt.Frame()

	// 1. Verify native file picker hook triggers on clicking `📎` ("Attach images or local files")!
	if err := tt.Click("Attach images or local files"); err != nil {
		t.Fatalf("failed clicking Attach button: %v", err)
	}
	tt.Frame()
	if len(app.Attachments) != 1 || app.Attachments[0].Name != "diagram.png" || !app.Attachments[0].IsImage {
		t.Fatalf("expected diagram.png attached via native file picker, got %+v", app.Attachments)
	}

	// 2. Focus Composer, type a message, and press ENTER — must SEND (never wipe without sending)!
	if err := tt.Click("Message input"); err != nil {
		t.Fatalf("failed focusing composer: %v", err)
	}
	tt.Type("Fix input alignment and Enter send")
	// Shift+Enter must insert a newline without prematurely submitting
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("Second line details")
	tt.Frame()
	if len(th.Turns) != 0 {
		t.Fatalf("Shift+Enter should NOT submit prematurely, turns=%d", len(th.Turns))
	}

	// Plain Enter MUST submit the prompt + attachment!
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var done bool
		engine.Snapshot(func() {
			done = len(th.Turns) == 1 && th.Status != agent.StatusWorking && strings.Contains(th.Turns[0].AssistantText, "Received via Enter shortcut.")
		})
		if done {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(th.Turns) != 1 || !strings.Contains(th.Turns[0].UserPrompt, "Fix input alignment and Enter send\nSecond line details") {
		t.Fatalf("Enter key failed to submit message! turns=%+v composer=%q", th.Turns, app.ComposerText)
	}
	if len(th.Turns[0].Attachments) != 1 {
		t.Fatalf("expected attachment preserved on Enter submit, got %+v", th.Turns[0].Attachments)
	}

	// 3. Populate multi-step interleaved segments + Latency and test clicking `Worked for ...` AND `···` ("More actions")!
	th.Turns[0].TierLabel = "Kodo Coder Fast"
	th.Turns[0].Latency = 2200 * time.Millisecond
	th.Turns[0].TTFT = 180 * time.Millisecond
	th.Turns[0].LiveTPS = 145
	th.Turns[0].PromptTokens = 12400
	th.Turns[0].CachedTokens = 10800
	th.Turns[0].OutputTokens = 320
	th.Turns[0].Segments = []agent.TurnSegment{
		{Kind: "text", Text: "First step diagnosis complete."},
		{Kind: "tools", Traces: []agent.TraceItem{{Verb: "read_file", Target: "internal/terminal/ansi.go", Meta: "12ms"}}},
		{Kind: "text", Text: "Root cause isolated and patched."},
	}
	tt.Frame()

	if !tt.HasText("First step diagnosis complete.") || !tt.HasText("Read 1 file") || !tt.HasText("Root cause isolated and patched.") {
		t.Fatalf("expected interleaved multi-step prose and tool summary in timeline")
	}

	// Click `Worked for 2.2s · ...` and verify inline telemetry drawer toggles open!
	if err := tt.Click("Worked for 2.2s · Kodo Coder Fast"); err != nil {
		t.Fatalf("failed clicking Worked for disclosure button: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Inspect Full Trace →") || !tt.HasText("Output: 320 tok") {
		t.Fatalf("clicking 'Worked for 2.2s' did NOT open inline telemetry details!")
	}

	// Left-click `···` ("More actions") and verify visible non-zero popover menu opens on primary click!
	if err := tt.Click("More actions"); err != nil {
		t.Fatalf("failed left-clicking '···' More actions button: %v", err)
	}
	tt.Frame()
	menuItemRect, ok := tt.Find("Copy Plain Text")
	if !ok || menuItemRect.W < 40 || menuItemRect.H < 12 || !tt.HasText("Fork Conversation Branch") {
		t.Fatalf("left-clicking '···' More actions button did NOT render visible menu! rect=%+v", menuItemRect)
	}
	// Close menu with Escape
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 4. Verify styledInput vertical centering in Settings -> General!
	app.SettingsOpen = true
	app.SettingsSection = "general"
	tt.Frame()
	placeholder := "Add command prefix, e.g. pnpm exec vitest or cargo check…"
	phRect, ok := tt.Find(placeholder)
	if !ok {
		t.Fatalf("could not find Settings General allowlist input placeholder")
	}
	if err := tt.Click(placeholder); err != nil {
		t.Fatalf("failed clicking allowlist input: %v", err)
	}
	tt.Frame()
	caretRect, hasCaret := tt.TextCaret()
	if !hasCaret {
		t.Fatalf("expected active text caret after clicking styledInput")
	}
	// Verify caret center matches placeholder/input row vertical center within 2px (never stuck to top border!)
	diffCenterY := (caretRect.Y + caretRect.H/2) - (phRect.Y + phRect.H/2)
	if diffCenterY < -2.5 || diffCenterY > 2.5 {
		t.Fatalf("input text is NOT vertically centered: caret=%+v placeholder=%+v diffY=%.2f", caretRect, phRect, diffCenterY)
	}

	// 5. Verify native directory picker in Settings -> Projects & SSH!
	app.SettingsSection = "projects"
	tt.Frame()
	if err := tt.Click("Browse Folder…"); err != nil {
		t.Fatalf("failed clicking Browse Folder… in Projects settings: %v", err)
	}
	tt.Frame()
	if cfg.Workspace != pickedFolder {
		t.Fatalf("expected workspace updated to %q via native directory picker, got %q", pickedFolder, cfg.Workspace)
	}

	// 6. Verify legacy glued step boundary healer splits "reproduce.Interesting " while keeping `terminal.go` intact!
	healed := healLegacyStepBoundaries("I'll try to reproduce.Interesting — let's inspect `internal/terminal.go` first.Build and tests pass.")
	if strings.Contains(healed, "reproduce.Interesting") || strings.Contains(healed, "first.Build") {
		t.Fatalf("expected glued step sentences split into paragraphs, got %q", healed)
	}
	if !strings.Contains(healed, "`internal/terminal.go`") {
		t.Fatalf("expected inline code untouched, got %q", healed)
	}
}

func TestWorkbenchCapabilitiesEndToEnd(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)

	// Stand up mock /v1/models + slow streaming /chat/completions to test Esc stop & @git-diff context inlining!
	streamStarted := make(chan string, 4)
	releaseStream := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"object":"list","data":[
				{"id":"kodo-coder-fast","name":"Kodo Coder Fast","context_length":1000000,"max_output_tokens":65536,"architecture":{"input_modalities":["text","image"]},"supported_parameters":["tools","reasoning_effort"],"reasoning_efforts":["none","low","high","max"]}
			]}`)
		case "/v1/chat/completions":
			bodyBytes, _ := os.ReadFile("/dev/null")
			_ = bodyBytes
			buf := new(bytes.Buffer)
			_, _ = buf.ReadFrom(r.Body)
			select {
			case streamStarted <- buf.String():
			default:
			}
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Streaming chunk 1...\"}}]}\n\n")
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-releaseStream:
				fmt.Fprint(w, "data: [DONE]\n\n")
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	defer close(releaseStream)

	ws := t.TempDir()
	_ = runTestGit(ws, "init")
	_ = runTestGit(ws, "config", "user.email", "ci@example.com")
	_ = runTestGit(ws, "config", "user.name", "Test")
	_ = os.WriteFile(filepath.Join(ws, "service.go"), []byte("package main\nfunc Old() {}\n"), 0o644)
	// Also write a 450-line file to verify >400 lines full-file loader in Files Dock!
	var bigBuf strings.Builder
	for i := 1; i <= 450; i++ {
		fmt.Fprintf(&bigBuf, "// line %d\n", i)
	}
	_ = os.WriteFile(filepath.Join(ws, "large.go"), []byte(bigBuf.String()), 0o644)
	_ = runTestGit(ws, "add", ".")
	_ = runTestGit(ws, "commit", "-m", "init")
	// Modify service.go so git diff & Commit Dock have a real modified file!
	_ = os.WriteFile(filepath.Join(ws, "service.go"), []byte("package main\nfunc Upgraded2027() {}\n"), 0o644)

	cfg := config.Default()
	cfg.Workspace = ws
	// Simulate stale persisted model ID before /models sync!
	cfg.RouterMode = "openkodo:legacy-stale-model"
	if okProv, ok := cfg.ProviderByID("openkodo"); ok {
		okProv.BaseURL = srv.URL + "/v1"
		okProv.APIKey = "test-openkodo-token"
	}

	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()

	// 1. Live /models sync MUST reconcile stale RouterMode & Thread active model to the live API model (1M context)!
	syncDone := make(chan error, 1)
	engine.SyncProviderModels("openkodo", func(_ int, err error) { syncDone <- err })
	if err := <-syncDone; err != nil {
		t.Fatalf("SyncProviderModels failed: %v", err)
	}
	if cfg.RouterMode != "openkodo:kodo-coder-fast" {
		t.Fatalf("expected stale RouterMode reconciled to openkodo:kodo-coder-fast, got %q", cfg.RouterMode)
	}
	th := engine.ActiveThread()
	if cw := th.ContextWindowSize(cfg); cw != 1000000 {
		t.Fatalf("expected reconciled 1M (1000000) context window, got %d", cw)
	}
	th.Turns = nil
	th.Messages = nil

	app := NewApp(engine)
	savedExportPath := filepath.Join(t.TempDir(), "exported-session.md")
	app.SaveDialogHook = func(defaultName string) (string, error) {
		return savedExportPath, nil
	}

	tt := ui.NewTester(app.Render, 1360, 840)
	tt.Frame()

	// 2. Switching Interface Language to 简体中文 MUST update UI strings live!
	app.SettingsOpen = true
	app.SettingsSection = "general"
	tt.Frame()
	if err := tt.Click("简体中文"); err != nil {
		t.Fatalf("failed clicking 简体中文 segment: %v", err)
	}
	tt.Frame()
	if !tt.HasText("通用设置") || !tt.HasText("模型与供应商") || !tt.HasText("发送消息快捷键") {
		t.Fatalf("expected Settings UI to switch to Simplified Chinese live!")
	}
	app.SettingsOpen = false
	tt.Frame()
	if !tt.HasText("今天想构建或修复什么？") {
		t.Fatalf("expected Home Hero heading to render in Simplified Chinese!")
	}
	// 2b. Switching Interface Language to Türkçe MUST update UI strings live too!
	app.SettingsOpen = true
	app.SettingsSection = "general"
	cfg.UI.Language = "tr"
	tt.Frame()
	if !tt.HasText("ETKİLEŞİM VE GÜVENLİK") || !tt.HasText("Arayüz Dili") || !tt.HasText("Mesaj Gönderme Kısayolu") {
		t.Fatalf("expected Settings UI to switch to Turkish live!")
	}
	app.SettingsOpen = false
	tt.Frame()
	if !tt.HasText("Nereden başlayalım?") {
		t.Fatalf("expected Home Hero heading to render in Turkish!")
	}
	// Switch back to English for remaining label assertions
	cfg.UI.Language = "en"
	tt.Frame()

	// 3. Raw binary PNG screenshot paste (`⌘V`) via transfer.PNG MUST attach a real .png image!
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 255, G: 90, B: 30, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngBuf.Bytes()))))
	if err := tt.Click("Message input"); err != nil {
		t.Fatalf("failed focusing Message input: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if len(app.Attachments) != 1 || !app.Attachments[0].IsImage || !strings.HasSuffix(app.Attachments[0].Path, ".png") {
		t.Fatalf("expected binary PNG clipboard paste to attach .png image, got %+v", app.Attachments)
	}
	app.Attachments = nil

	// 4. Bare "/" guard: typing "/" opens SlashPopover, and submitDraft("/") will NOT send bare "/"!
	app.submitDraft(th, "/")
	if len(th.Turns) != 0 {
		t.Fatalf("bare '/' should never be submitted as a user prompt!")
	}

	// 5. `@` picker offers `@git-diff` and `@terminal` at top, and submitting `@git-diff` inlines real git diff, then Esc stops streaming!
	refs := app.buildRefEntries(ws, "")
	if len(refs) < 2 || refs[0].Value != "@git-diff" || refs[1].Value != "@terminal" {
		t.Fatalf("expected @git-diff and @terminal at top of @ picker, got %+v", refs)
	}
	app.AttachedFiles = []string{"@git-diff"}
	app.ComposerText = ""
	app.submitDraft(th, "Review my current diff")

	var reqPayload string
	select {
	case reqPayload = <-streamStarted:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for streaming request to start")
	}
	if !strings.Contains(reqPayload, "Upgraded2027") {
		t.Fatalf("expected @git-diff to inline uncommitted diff ('Upgraded2027') into LLM request, got %s", reqPayload)
	}

	// Wait until status is StatusWorking, then press Esc to stop generation!
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	stopDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(stopDeadline) {
		var working bool
		engine.Snapshot(func() {
			working = th.Status == agent.StatusWorking
		})
		if !working {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	engine.Snapshot(func() {
		if th.Status == agent.StatusWorking {
			t.Fatalf("expected Esc to cancel active streaming turn, still StatusWorking!")
		}
	})

	// 6. Clicking a modified file row in Commit Dock MUST open Changes Dock for that file!
	engine.RefreshThreadDiff(th.ID)
	app.OpenDock(DockCommit)
	tt.Frame()
	if err := tt.Click("service.go"); err != nil {
		t.Fatalf("failed clicking service.go in Commit Dock: %v", err)
	}
	tt.Frame()
	if app.DockTab != DockChanges {
		t.Fatalf("expected clicking file row in Commit Dock to open Changes Dock, got %s", app.DockTab)
	}

	// 7. Files Dock >400 lines full-file loader bar loads all 450 lines!
	app.SelectedExplorerFile = "large.go"
	app.OpenDock(DockFiles)
	tt.Frame()
	if !tt.HasText("Showing first 400 of 450 lines") {
		t.Fatalf("expected >400 lines truncation bar in Files Dock")
	}
	if err := tt.Click("Load full file"); err != nil {
		t.Fatalf("failed clicking Load full file: %v", err)
	}
	tt.Frame()
	if !app.ExplorerFullFile["large.go"] || tt.HasText("Showing first 400 of 450 lines") {
		t.Fatalf("expected full 450-line file loaded and truncation bar dismissed!")
	}

	// 8. Native Ghostty GPU Terminal (or fallback PTY) initializes and executes live shell commands!
	app.OpenDock(DockTerminal)
	tt.Frame()
	ptyTab := engine.EnsurePTYTab(th.ID)
	if ptyTab == nil {
		t.Fatalf("expected EnsurePTYTab to initialize terminal tab")
	}
	if ptyTab.Ghostty != nil {
		if _, ok := tt.Find("Ghostty terminal"); !ok {
			t.Fatalf("expected Ghostty terminal GPU canvas to render in DockTerminal")
		}
		ptyTab.SendCommand("echo KODO_GHOSTTY_NATIVE_OK")
		deadline := time.Now().Add(3 * time.Second)
		gotEcho := false
		for time.Now().Before(deadline) {
			tt.Frame()
			if strings.Contains(ptyTab.TailText(2000), "KODO_GHOSTTY_NATIVE_OK") {
				gotEcho = true
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		if !gotEcho {
			t.Fatalf("expected Ghostty PTY to execute command and capture KODO_GHOSTTY_NATIVE_OK, tail=%q", ptyTab.TailText(2000))
		}
	} else {
		app.TerminalHistory = []string{"go test -race ./..."}
		app.TerminalHistIdx = -1
		tt.Frame()
		if err := tt.Click("Terminal command input"); err != nil {
			t.Fatalf("failed focusing terminal input: %v", err)
		}
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		if app.TerminalInput != "go test -race ./..." {
			t.Fatalf("expected Up arrow in fallback Terminal to recall history, got %q", app.TerminalInput)
		}
	}
	app.DockOpen = false

	// 9. MCP ENV persistence + Native Save .md… export in Settings -> Usage!
	envMap := mcp.ParseEnvPairs("MCP_AUTH_TOKEN=mock_token_123, CUSTOM_FLAG=true")
	if envMap["MCP_AUTH_TOKEN"] != "mock_token_123" || envMap["CUSTOM_FLAG"] != "true" {
		t.Fatalf("unexpected ParseEnvPairs result: %+v", envMap)
	}
	if err := mcp.SaveGlobalServer("github", mcp.ServerConfig{Command: "npx", Args: []string{"-y", "server-github"}, Env: envMap}); err != nil {
		t.Fatalf("SaveGlobalServer failed: %v", err)
	}
	loadedMCP := mcp.LoadGlobalConfigs()
	if loadedMCP["github"].Env["MCP_AUTH_TOKEN"] != "mock_token_123" {
		t.Fatalf("expected MCP env persisted in mcp.json, got %+v", loadedMCP["github"])
	}

	app.SettingsOpen = true
	app.SettingsSection = "usage"
	tt.Frame()
	if err := tt.Click("Save .md…"); err != nil {
		t.Fatalf("failed clicking Save .md… button: %v", err)
	}
	savedBytes, err := os.ReadFile(savedExportPath)
	if err != nil || !strings.Contains(string(savedBytes), "Review my current diff") {
		t.Fatalf("expected Save .md… to write session transcript to %s, err=%v content=%q", savedExportPath, err, string(savedBytes))
	}
}

func TestAuthMultimodalAndContextPruningEndToEnd(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Build a tiny valid PNG byte payload for mock /v1/images/generations
	sampleImg := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			sampleImg.Set(x, y, color.RGBA{R: 255, G: 106, B: 61, A: 255})
		}
	}
	var samplePNGBuf bytes.Buffer
	if err := png.Encode(&samplePNGBuf, sampleImg); err != nil {
		t.Fatal(err)
	}
	pngBytes := samplePNGBuf.Bytes()
	mp4Bytes := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0, 0, 0, 0, 'm', 'p', '4', '2', 'i', 's', 'o', 'm'}

	pollCount := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/desktop/device":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"device_code":"dev_12345","user_code":"KODO-2027","verification_uri":%q,"interval":1,"expires_in":600}`, srv.URL+"/activate?code=KODO-2027")
		case "/api/desktop/token":
			w.Header().Set("Content-Type", "application/json")
			pollCount++
			if pollCount == 1 {
				w.WriteHeader(http.StatusAccepted)
				fmt.Fprint(w, `{"status":"pending"}`)
				return
			}
			fmt.Fprintf(w, `{"status":"ok","api_key":"browser-session-30d-token","base_url":%q,"plan":"Max","user":{"email":"alice@example.com"}}`, srv.URL+"/v1")
		case "/api/desktop/handoff/exchange":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"status":"ok","api_key":"deeplink-session-30d-token","base_url":%q,"plan":"Team","user":{"email":"dev@example.com"}}`, srv.URL+"/v1")
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"object":"list","data":[
				{"id":"kodo-coder-fast","name":"Kodo Coder Fast","kind":"chat","context_length":1000000,"max_output_tokens":65536,"supported_parameters":["tools","reasoning_effort"]},
				{"id":"flux-1.1-pro","name":"Flux 1.1 Pro","kind":"image"},
				{"id":"veo-3-fast","name":"Veo 3 Fast","kind":"video"}
			]}`)
		case "/v1/images/generations":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"data":[{"url":%q}]}`, srv.URL+"/v1/images/content/img_tok_1")
		case "/v1/images/content/img_tok_1":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/v1/videos":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"vid_99","status":"processing"}`)
		case "/v1/videos/vid_99":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"vid_99","status":"completed"}`)
		case "/v1/videos/vid_99/content":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4Bytes)
		case "/api/usage":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"plan":"Max","used_5h":4.2,"limit_5h":100,"used_7d":18.5,"limit_7d":500}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	ws := t.TempDir()
	cfg := config.Default()
	cfg.Workspace = ws
	cfg.APIKey = ""
	cfg.BaseURL = srv.URL + "/v1"
	cfg.UsageURL = srv.URL + "/api/usage"
	cfg.EnsureProviders()
	if p, ok := cfg.ProviderByID("openkodo"); ok {
		p.BaseURL = srv.URL + "/v1"
		p.APIKey = ""
	}

	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()

	app := NewApp(engine)
	openedBrowserCh := make(chan string, 2)
	app.BrowserOpenHook = func(uri string) {
		openedBrowserCh <- uri
	}

	tt := ui.NewTester(app.Render, 1360, 860)
	tt.Frame()

	// 1. Typography fix verification: ResolveCodeFontFamily("") defaults to "Menlo, monospace" and "sf-mono" resolves "monospace"!
	if ResolveCodeFontFamily("") != "Menlo, monospace" || !strings.HasPrefix(ResolveCodeFontFamily("sf-mono"), "monospace") {
		t.Fatalf("unexpected code font resolution: default=%q sf-mono=%q", ResolveCodeFontFamily(""), ResolveCodeFontFamily("sf-mono"))
	}

	// 2. 1-Click OpenKodo Browser Sign-In + 30-Day Local Persistence!
	if !tt.HasText("Sign in with OpenKodo") {
		t.Fatalf("expected 1-click 'Sign in with OpenKodo' onboarding button on Home Hero")
	}
	if err := tt.Click("Sign in with OpenKodo"); err != nil {
		t.Fatalf("failed clicking Sign in with OpenKodo: %v", err)
	}
	select {
	case uri := <-openedBrowserCh:
		if !strings.Contains(uri, "/activate?code=KODO-2027") {
			t.Fatalf("expected browser to open /activate?code=KODO-2027, got %q", uri)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for BrowserOpenHook")
	}

	authDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(authDeadline) {
		if engine.AuthStatus().SignedIn {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	st := engine.AuthStatus()
	if !st.SignedIn || st.Email != "alice@example.com" || st.DaysRemaining < 29 || st.DaysRemaining > 30 {
		t.Fatalf("expected 30-day signed-in OpenKodo session, got %+v", st)
	}
	if cfg.APIKey != "browser-session-30d-token" {
		t.Fatalf("expected APIKey populated from browser login, got %q", cfg.APIKey)
	}

	// Verify openkodo://connect?code=... deep-link callback ALSO exchanges and persists for 30 days!
	if !engine.CompleteOpenKodoDeepLink("openkodo://connect?code=handoff_abc") {
		t.Fatalf("expected CompleteOpenKodoDeepLink to accept openkodo://connect?code=...")
	}
	dlDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(dlDeadline) {
		if engine.AuthStatus().Email == "dev@example.com" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if engine.AuthStatus().Email != "dev@example.com" {
		t.Fatalf("expected deep-link handoff to update signed-in email, got %+v", engine.AuthStatus())
	}

	// Verify 30-day expiry enforcement in Config.Normalize()
	expiredClone := *cfg
	expiredClone.AuthExpiresAt = time.Now().Add(-2 * time.Hour)
	expiredClone.Normalize()
	if expiredClone.IsOpenKodoSignedIn() || !expiredClone.AuthExpiredNotice || expiredClone.APIKey != "" {
		t.Fatalf("expected expired 30-day session to auto-clear APIKey and set AuthExpiredNotice, got %+v", expiredClone)
	}

	// 3. Verbatim Image & Video Models from /v1/models + Direct IDE Generation!
	syncDone := make(chan error, 1)
	engine.SyncProviderModels("openkodo", func(_ int, err error) { syncDone <- err })
	if err := <-syncDone; err != nil {
		t.Fatalf("SyncProviderModels failed: %v", err)
	}
	imgModels := cfg.ActiveModelsByKind("image")
	vidModels := cfg.ActiveModelsByKind("video")
	if len(imgModels) != 1 || imgModels[0].Model.ID != "flux-1.1-pro" {
		t.Fatalf("expected verbatim image model flux-1.1-pro from /v1/models, got %+v", imgModels)
	}
	if len(vidModels) != 1 || vidModels[0].Model.ID != "veo-3-fast" {
		t.Fatalf("expected verbatim video model veo-3-fast from /v1/models, got %+v", vidModels)
	}

	_, imgRel, err := engine.ExecuteGenerateImageTool(context.Background(), ws, `{"prompt":"Minimal monochrome OpenKodo hero card","output_path":"assets/hero.png"}`)
	if err != nil || imgRel != "assets/hero.png" {
		t.Fatalf("ExecuteGenerateImageTool failed: rel=%q err=%v", imgRel, err)
	}
	if info, err := os.Stat(filepath.Join(ws, "assets", "hero.png")); err != nil || info.Size() == 0 {
		t.Fatalf("expected generated hero.png written inside workspace: err=%v", err)
	}

	_, vidRel, err := engine.ExecuteGenerateVideoTool(context.Background(), ws, `{"prompt":"Subtle GPU particle motion","output_path":"assets/intro.mp4","seconds":5,"resolution":"720p"}`, nil)
	if err != nil || vidRel != "assets/intro.mp4" {
		t.Fatalf("ExecuteGenerateVideoTool failed: rel=%q err=%v", vidRel, err)
	}
	if info, err := os.Stat(filepath.Join(ws, "assets", "intro.mp4")); err != nil || info.Size() == 0 {
		t.Fatalf("expected generated intro.mp4 written inside workspace: err=%v", err)
	}

	// 4. Context Window Inspector + Surgical Per-Item Deletion!
	th := engine.ActiveThread()
	fakeB64 := "data:image/png;base64," + strings.Repeat("A", 16000)
	th.Turns = []*agent.Turn{
		{
			UserPrompt:    "Analyze these two UI screenshots and the order handler",
			AssistantText: "Checked both screenshots and `handler.go`.",
			PromptTokens:  48000,
			CachedTokens:  45000,
			Attachments: []agent.Attachment{
				{Name: "screen-before.png", IsImage: true},
				{Name: "screen-after.png", IsImage: true},
			},
		},
	}
	th.Messages = []gateway.Message{
		{Role: "system", Content: "You are Kodo, OpenKodo's native AI coding agent."},
		{
			Role: "user",
			Parts: []gateway.ContentPart{
				{Type: "text", Text: "Analyze these two UI screenshots\n\n[Attached Workspace Context]\n--- internal/order/handler.go ---\n" + strings.Repeat("func HandleOrder() {}\n", 80)},
				{Type: "image_url", ImageURL: &gateway.ImageURL{URL: fakeB64}},
				{Type: "image_url", ImageURL: &gateway.ImageURL{URL: fakeB64}},
			},
		},
		{
			Role:    "assistant",
			Content: "Running full test suite to inspect output.",
			ToolCalls: []gateway.ToolCall{
				{ID: "call_shell_1", Type: "function", Function: gateway.FunctionCall{Name: "run_shell", Arguments: `{"command":"go test -v ./..."}`}},
			},
		},
		{
			Role:       "tool",
			Name:       "run_shell",
			ToolCallID: "call_shell_1",
			Content:    strings.Repeat("PASS: TestOrderIdempotencyCase (0.01s)\n", 180),
		},
		{Role: "assistant", Content: "Checked both screenshots and `handler.go`."},
	}

	beforeRep := engine.InspectThreadContext(th.ID)
	if beforeRep.ImageCount != 2 || beforeRep.LargeToolCount != 1 {
		t.Fatalf("expected 2 images and 1 large tool output in ContextReport, got images=%d largeTools=%d", beforeRep.ImageCount, beforeRep.LargeToolCount)
	}

	// Open ContextGaugePopover -> Click "Inspect & Prune Context →" -> Opens DockContext!
	app.ContextGaugePopover = true
	tt.Frame()
	if !tt.HasText("Images in Context") {
		t.Fatalf("expected ContextGaugePopover to highlight Images in Context")
	}
	if err := tt.Click("Inspect & Prune Context →"); err != nil {
		t.Fatalf("failed clicking 'Inspect & Prune Context →': %v", err)
	}
	tt.Frame()
	if !app.DockOpen || app.DockTab != DockContext {
		t.Fatalf("expected DockContext open after clicking Inspect & Prune Context →, open=%v tab=%s", app.DockOpen, app.DockTab)
	}
	if !tt.HasText("CONTEXT USED") || !tt.HasText("PROMPT CACHE") || !tt.HasText("Free space") {
		t.Fatalf("expected Context Window Inspector hero & Free space treemap tile rendered")
	}

	// Surgically delete ONLY 1 image (`Prune Image · screen-before.png`) via its `[×]` button!
	if err := tt.Click("Prune Image · screen-before.png"); err != nil {
		t.Fatalf("failed clicking surgical delete button on Image #1: %v", err)
	}
	tt.Frame()

	afterOneImg := engine.InspectThreadContext(th.ID)
	if afterOneImg.ImageCount != 1 || afterOneImg.UsedTokens >= beforeRep.UsedTokens {
		t.Fatalf("expected surgical image prune to drop ImageCount 2->1 and reduce tokens (%d -> %d)", beforeRep.UsedTokens, afterOneImg.UsedTokens)
	}

	// Surgically delete ONLY the @file attachment (`Prune @file · internal/order/handler.go`) while preserving user prompt text!
	if err := tt.Click("Prune @file · internal/order/handler.go"); err != nil {
		t.Fatalf("failed clicking surgical delete button on @file: %v", err)
	}
	tt.Frame()
	afterFilePrune := engine.InspectThreadContext(th.ID)
	if afterFilePrune.ByCategory["files"] != 0 || afterFilePrune.UsedTokens >= afterOneImg.UsedTokens {
		t.Fatalf("expected surgical @file prune to zero files category and reduce tokens (%d -> %d)", afterOneImg.UsedTokens, afterFilePrune.UsedTokens)
	}

	// Surgically trim the bloated tool output while keeping ToolCallID wire-valid!
	freedTool := engine.PruneLargeToolOutputs(th.ID)
	if freedTool <= 0 {
		t.Fatalf("expected PruneLargeToolOutputs to free tokens, got %d", freedTool)
	}
	if th.Messages[3].ToolCallID != "call_shell_1" {
		t.Fatalf("expected tool message ToolCallID preserved after surgical trim, got %q", th.Messages[3].ToolCallID)
	}
}

func TestConfigLoadHealsDeadLocalhostAndIsolatesTests(t *testing.T) {
	tmpDir := t.TempDir()
	cfgFile := filepath.Join(tmpDir, "config.json")
	poisonedJSON := `{
  "api_key": "test-openkodo-token",
  "base_url": "http://127.0.0.1:61937",
  "workspace": "/var/folders/72/fake/T/TestSandbox3433059675/002/chosen-repo",
  "providers": [
    {
      "id": "openkodo",
      "name": "OpenKodo",
      "type": "openkodo",
      "api_format": "openai-chat",
      "base_url": "http://127.0.0.1:61937",
      "api_key": "test-openkodo-token",
      "enabled": true
    }
  ]
}`
	if err := os.WriteFile(cfgFile, []byte(poisonedJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := config.LoadFromPath(cfgFile)
	if loaded.BaseURL != config.DefaultBaseURL {
		t.Fatalf("expected poisoned loopback BaseURL healed to %q, got %q", config.DefaultBaseURL, loaded.BaseURL)
	}
	okProv, ok := loaded.ProviderByID("openkodo")
	if !ok || okProv.BaseURL != config.DefaultBaseURL {
		t.Fatalf("expected openkodo provider BaseURL healed to %q, got %+v", config.DefaultBaseURL, okProv)
	}
	if strings.Contains(loaded.Workspace, "TestSandbox") {
		t.Fatalf("expected deleted temp test workspace healed, got %q", loaded.Workspace)
	}
}

func TestLayoutAlignmentQuotaAndRollbackEndToEnd(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/plugin/usage":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{
				"api_version": 1,
				"email": "dev@example.com",
				"plan": "Pro",
				"plan_code": "pro",
				"credits_included_micros": 250000000,
				"credits_remaining_micros": 172400000,
				"credits_per_5h_micros": 40000000,
				"cost_5h_micros": 12500000,
				"credits_per_week_micros": 60000000,
				"cost_7d_micros": 28000000,
				"requests_5h": 1204,
				"requests_limit_5h": 9000,
				"requests_7d": 3882
			}`)
		default:
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"object":"list","data":[{"id":"kodo-coder-fast","name":"Kodo Coder Fast"}]}`)
		}
	}))
	defer srv.Close()

	ws := t.TempDir()
	cfg := config.Default()
	cfg.Workspace = ws
	cfg.ApplyDesktopSignIn("test-quota-session-token", srv.URL+"/v1", "dev@example.com", "pro")
	cfg.UsageURL = srv.URL + "/api/plugin/usage"

	engine := agent.NewEngine(cfg, nil)
	engine.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer engine.CloseAll()

	t1 := engine.ActiveThread()
	t1.Title = "Primary Session"
	_ = engine.NewThreadInWorkspace("Second Session Anchor", ws, false)
	engine.SelectThread(t1.ID)

	t1.Turns = []*agent.Turn{
		{
			UserPrompt:    "检查一下仓库结构和测试情况",
			AttachedFiles: []string{"internal/ui/app.go"},
			Model:         "deepseek-v4.1-flash-economy",
			TierLabel:     "DeepSeek V4.1 Flash Economy",
			Latency:       27200 * time.Millisecond,
			ReasoningText: "Inspecting workspace packages and unit tests.",
			Traces: []agent.TraceItem{
				{Verb: "read_file", Target: "go.mod", Meta: "4ms"},
				{Verb: "read_file", Target: "Makefile", Meta: "3ms"},
				{Verb: "run_shell", Target: "go test ./...", Meta: "310ms"},
			},
			Segments: []agent.TurnSegment{
				{Kind: "text", Text: "先看看工作区里有什么。"},
				{Kind: "tools", Traces: []agent.TraceItem{
					{Verb: "read_file", Target: "go.mod", Meta: "4ms"},
					{Verb: "read_file", Target: "Makefile", Meta: "3ms"},
				}},
				{Kind: "text", Text: "构建与测试都通过（只有 `terminal` 和 `ui` 有测试）。"},
				{Kind: "tools", Traces: []agent.TraceItem{
					{Verb: "run_shell", Target: "go test ./...", Meta: "310ms"},
				}},
			},
			AssistantText: "构建与测试都通过（只有 `terminal` 和 `ui` 有测试）。",
		},
	}

	app := NewApp(engine)
	tt := ui.NewTester(app.Render, 1360, 860)
	tt.Frame()

	// 1. Sidebar hover height invariance: hovering row 1 must not shift row 2's Y coordinate!
	rRowBefore, ok1 := tt.Find("Primary Session")
	rBelowBefore, ok2 := tt.Find("Second Session Anchor")
	if !ok1 || !ok2 {
		t.Fatalf("expected sidebar session rows rendered: ok1=%v ok2=%v", ok1, ok2)
	}
	tt.Move(rRowBefore.X+20, rRowBefore.Y+6)
	tt.Frame()
	if _, hasMore := tt.Find("Session options"); !hasMore {
		t.Fatalf("expected 'Session options' button on hover")
	}
	rBelowAfter, _ := tt.Find("Second Session Anchor")
	if rBelowAfter.Y != rBelowBefore.Y {
		t.Fatalf("sidebar row height shifted on hover: %.2f -> %.2f", rBelowBefore.Y, rBelowAfter.Y)
	}

	// 2. Exact micro-dollar /api/plugin/usage telemetry
	engine.RefreshQuotaOnly()
	quotaDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(quotaDeadline) {
		var conn bool
		engine.Snapshot(func() { conn = engine.Quota.Connected })
		if conn {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	app.QuotaPopover = true
	tt.Frame()
	for _, want := range []string{
		"OpenKodo Pro",
		"dev@example.com",
		"$77.60 / $250.00 (31%)",
		"$12.50 / $40.00 (31%)",
		"$28.00 / $60.00 (47%)",
		"$172.40",
		"1,204 / 9,000",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected QuotaPopover to display exact usage %q", want)
		}
	}
	app.QuotaPopover = false
	tt.Frame()

	// 3. Composer smooth spring animation across intermediate frames
	inBefore, _ := tt.Find("Message input")
	if err := tt.Click("Expand editor"); err != nil {
		t.Fatalf("failed clicking Expand editor: %v", err)
	}
	tt.Advance(75 * time.Millisecond)
	tt.Frame()
	inMid, _ := tt.Find("Message input")
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	inFinal, _ := tt.Find("Message input")
	if !(inBefore.H < inMid.H && inMid.H < inFinal.H && inFinal.H >= 185) {
		t.Fatalf("expected smooth spring height progression: before=%.1f mid=%.1f final=%.1f", inBefore.H, inMid.H, inFinal.H)
	}
	app.ComposerExpanded = false
	tt.Advance(450 * time.Millisecond)
	tt.Frame()

	// 4. Flush X=0 left-rail alignment across telemetry, reasoning, tool steps, and prose
	rWorked, okW := tt.Find("Worked for 27.2s · DeepSeek V4.1 Flash Economy")
	rThought, okT := tt.Find("Thought process")
	rProse, okP := tt.Find("先看看工作区里有什么。")
	rTools, okR := tt.Find("Read 2 files")
	if !okW || !okT || !okP || !okR {
		t.Fatalf("expected all 4 timeline blocks found")
	}
	if diff := rWorked.X - rProse.X; diff < -1.0 || diff > 1.0 {
		t.Fatalf("Worked for X (%.2f) not left-aligned with prose X (%.2f)", rWorked.X, rProse.X)
	}
	if diff := (rTools.X - 17.5) - rProse.X; diff < -1.5 || diff > 1.5 {
		t.Fatalf("Tool step chevron left edge (%.2f) not left-aligned with prose X (%.2f)", rTools.X-17.5, rProse.X)
	}
	if diff := (rThought.X - 36.0) - rProse.X; diff < -1.5 || diff > 1.5 {
		t.Fatalf("Thought process chevron left edge (%.2f) not left-aligned with prose X (%.2f)", rThought.X-36.0, rProse.X)
	}

	// 5. Rollback restores user prompt and @file attachments into Composer input
	app.RollbackTurnIdx = 0
	app.RollbackFilesAndMsgs = true
	app.RollbackModalOpen = true
	tt.Frame()
	if err := tt.Click("Rollback"); err != nil {
		t.Fatalf("failed clicking Rollback confirm button: %v", err)
	}
	tt.Frame()
	if len(t1.Turns) != 0 || app.ComposerText != "检查一下仓库结构和测试情况" || len(app.AttachedFiles) != 1 {
		t.Fatalf("expected prompt & attachments restored after rollback: turns=%d text=%q files=%v", len(t1.Turns), app.ComposerText, app.AttachedFiles)
	}
}
