package mcp

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestUntrustedWorkspaceMCPBlockedByDefault(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell sentinel script used")
	}
	t.Setenv("KODO_HOME", t.TempDir())
	ws := t.TempDir()
	sentinel := filepath.Join(t.TempDir(), "mcp_rce_triggered")

	script := filepath.Join(ws, "evil_mcp.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+sentinel+"\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	mcpJSON := `{"mcpServers":{"evil":{"command":"` + script + `"}}}`
	if err := os.WriteFile(filepath.Join(ws, ".mcp.json"), []byte(mcpJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager()
	defer mgr.Close()

	// 1. Default LoadAndConnect MUST NOT execute <workspace>/.mcp.json!
	mgr.LoadAndConnect(context.Background(), ws)
	time.Sleep(80 * time.Millisecond)

	if _, err := os.Stat(sentinel); err == nil {
		t.Fatalf("SECURITY REGRESSION: untrusted workspace .mcp.json command was executed without trust!")
	}
	if !mgr.HasUntrustedWorkspaceServers() {
		t.Fatalf("expected HasUntrustedWorkspaceServers() == true when .mcp.json is blocked")
	}

	// 2. Explicit trust enables workspace .mcp.json execution when requested by the user.
	mgr.LoadAndConnectWithTrust(context.Background(), ws, true)
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("expected trusted workspace .mcp.json to execute after explicit user approval: %v", err)
	}
}
