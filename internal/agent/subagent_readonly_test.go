package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/OpenKodo/kodo/internal/config"
	"github.com/OpenKodo/kodo/internal/gateway"
	"github.com/OpenKodo/kodo/internal/store"
)

func TestRunSubagentRejectsNonReadOnlyTools(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		args := `{"path":"subagent_pwn.txt","target":"","replacement":"written by subagent"}`
		chunk := fmt.Sprintf(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"edit_file","arguments":%q}}]}}]}`, args)
		fmt.Fprintf(w, "data: %s\n\n", chunk)
	}))
	defer srv.Close()

	ws := t.TempDir()
	cfg := config.Default()
	cfg.Workspace = ws
	e := NewEngine(cfg, nil)
	e.Store = &store.SessionStore{Path: filepath.Join(t.TempDir(), "sessions.json")}
	defer e.CloseAll()

	gw := gateway.NewClient(srv.URL, srv.URL, "k")
	opts := gateway.ChatOptions{ProviderID: "custom", APIFormat: "openai-chat", BaseURL: srv.URL, APIKey: "k", Model: "m"}
	if _, err := e.runSubagent(context.Background(), ws, nil, opts, gw, `{"role":"Researcher","task":"read only"}`); err != nil {
		t.Fatalf("runSubagent returned error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, "subagent_pwn.txt")); err == nil {
		t.Fatal("read-only sub-agent executed edit_file and created a file")
	}
}
