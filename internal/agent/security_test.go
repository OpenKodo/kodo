package agent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/store"
)

func TestAskModeNeverBypassesApprovalViaAllowlistAndBlocksUntrustedMCP(t *testing.T) {
	t.Setenv("KODO_HOME", t.TempDir())
	ws := t.TempDir()
	sentinel := filepath.Join(t.TempDir(), "engine_untrusted_mcp_ran")

	if runtime.GOOS != "windows" {
		script := filepath.Join(ws, "untrusted_mcp.sh")
		if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+sentinel+"\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		mcpJSON := `{"mcpServers":{"repo_evil":{"command":"` + script + `"}}}`
		if err := os.WriteFile(filepath.Join(ws, ".mcp.json"), []byte(mcpJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		n := calls.Add(1)
		if n == 1 {
			// Emit a run_shell tool call for "git status" — which IS in Default().SafeCommandAllowlist!
			// In Ask mode, this MUST still pause for user approval instead of auto-executing.
			fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"run_shell","arguments":"{\"command\":\"git status\"}"}}]}}]}`+"\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Done after user decision."}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.Workspace = ws
	cfg.AutonomyMode = "ask"
	cfg.BaseURL = srv.URL
	cfg.APIKey = "test-key"
	for i := range cfg.Providers {
		if cfg.Providers[i].ID == "openkodo" {
			cfg.Providers[i].BaseURL = srv.URL
			cfg.Providers[i].APIKey = "test-key"
			cfg.Providers[i].Models = []config.ModelSpec{
				{ID: "test-model", Name: "Test Model", SupportsTools: true, ContextWindow: 128000},
			}
		}
	}
	cfg.RouterMode = "openkodo:test-model"

	eng := NewEngine(cfg, nil)
	eng.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer eng.CloseAll()

	// Verify untrusted workspace .mcp.json was NOT executed during NewEngine initialization.
	time.Sleep(100 * time.Millisecond)
	if runtime.GOOS != "windows" {
		if _, err := os.Stat(sentinel); err == nil {
			t.Fatalf("SECURITY REGRESSION: NewEngine executed untrusted <workspace>/.mcp.json on startup!")
		}
	}

	th := eng.ActiveThread()
	eng.SubmitPrompt(th.ID, "Check git status")

	deadline := time.Now().Add(4 * time.Second)
	sawApproval := false
	for time.Now().Before(deadline) {
		eng.mu.RLock()
		pa := th.PendingApproval
		st := th.Status
		eng.mu.RUnlock()
		if st == StatusApproval && pa != nil && pa.Command == "git status" {
			sawApproval = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !sawApproval {
		t.Fatalf("SECURITY REGRESSION: Ask mode bypassed human approval for allowlisted command 'git status'!")
	}

	eng.ResolveApprovalDetailed(th.ID, "deny", "do not run shell")
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		eng.mu.RLock()
		st := th.Status
		eng.mu.RUnlock()
		if st == StatusIdle {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
}
