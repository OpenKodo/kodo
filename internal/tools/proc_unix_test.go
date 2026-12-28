//go:build !windows

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestShellCommandKillsGrandchildProcessGroupOnCancel(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Millisecond)
	defer cancel()

	// Spawn a background grandchild `sleep 30` that would outlive `sh -c` without process-group termination.
	script := "sleep 30 >/dev/null 2>&1 & echo $! > " + pidFile + "; wait"
	cmd := ShellCommand(ctx, script)
	_ = cmd.Run()

	rawPID, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("expected grandchild pid file written before timeout: %v", err)
	}
	childPID, err := strconv.Atoi(strings.TrimSpace(string(rawPID)))
	if err != nil || childPID <= 0 {
		t.Fatalf("invalid grandchild pid %q: %v", string(rawPID), err)
	}

	dead := false
	for i := 0; i < 20; i++ {
		if err := syscall.Kill(childPID, 0); err != nil {
			dead = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !dead {
		_ = syscall.Kill(childPID, syscall.SIGKILL)
		t.Fatalf("expected grandchild process %d to be killed when ShellCommand context expired", childPID)
	}
}
