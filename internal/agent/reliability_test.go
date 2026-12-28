package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/store"
	"github.com/OpenKodo/kodo/internal/tools"
)

func TestSafeCompactionTailStartNeverOrphansToolMessages(t *testing.T) {
	msgs := []gateway.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "u1"},
		{Role: "assistant", ToolCalls: []gateway.ToolCall{{ID: "c1", Type: "function", Function: gateway.FunctionCall{Name: "read_file", Arguments: `{}`}}}},
		{Role: "tool", ToolCallID: "c1", Name: "read_file", Content: "r1"},
		{Role: "tool", ToolCallID: "c2", Name: "read_file", Content: "r2"},
		{Role: "assistant", Content: "a1"},
		{Role: "user", Content: "u2"},
	}
	if got := safeCompactionTailStart(msgs, 4); got != 2 {
		t.Fatalf("expected tailStart=2 so tool messages are never orphaned, got %d", got)
	}
}

func TestPruneInvalidatesReadCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ws := t.TempDir()
	sample := filepath.Join(ws, "main.go")
	if err := os.WriteFile(sample, []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Workspace = ws
	e := NewEngine(cfg, nil)
	e.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer e.CloseAll()

	th := e.ActiveThread()
	if _, err := tools.Execute(context.Background(), ws, th.readCache, "read_file", `{"path":"main.go"}`); err != nil {
		t.Fatal(err)
	}
	r2, err := tools.Execute(context.Background(), ws, th.readCache, "read_file", `{"path":"main.go"}`)
	if err != nil || !r2.DedupHit {
		t.Fatalf("expected dedup hit before pruning, got %+v err=%v", r2, err)
	}

	th.Messages = append(th.Messages,
		gateway.Message{Role: "assistant", ToolCalls: []gateway.ToolCall{{ID: "call_1", Type: "function", Function: gateway.FunctionCall{Name: "read_file", Arguments: `{"path":"main.go"}`}}}},
		gateway.Message{Role: "tool", ToolCallID: "call_1", Name: "read_file", Content: strings.Repeat("verbose tool output line\n", 80)},
	)

	freed := e.PruneLargeToolOutputs(th.ID)
	if freed <= 0 {
		t.Fatalf("expected PruneLargeToolOutputs to free tokens, got %d", freed)
	}

	r3, err := tools.Execute(context.Background(), ws, th.readCache, "read_file", `{"path":"main.go"}`)
	if err != nil || r3.DedupHit {
		t.Fatalf("expected fresh read after pruning invalidated ReadCache, got %+v err=%v", r3, err)
	}
}
