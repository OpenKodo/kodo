package tools

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEditFilePreservesPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX execute bit check is Unix-only")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho old\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}

	rc := NewReadCache()
	if _, err := Execute(context.Background(), dir, rc, "edit_file", `{"path":"run.sh","target":"echo old","replacement":"echo new"}`); err != nil {
		t.Fatalf("edit_file failed: %v", err)
	}
	info, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("expected mode 0755 preserved, got %o", info.Mode().Perm())
	}
}

func TestShellCommandBuildsPlatformCmd(t *testing.T) {
	cmd := ShellCommand(context.Background(), "echo ok")
	if cmd == nil || len(cmd.Args) < 3 {
		t.Fatalf("expected valid shell command with args, got %+v", cmd)
	}
	if runtime.GOOS == "windows" {
		if cmd.Args[1] != "/C" {
			t.Fatalf("expected /C flag on Windows, got %v", cmd.Args)
		}
		return
	}
	if cmd.Args[0] != "/bin/sh" || cmd.Args[1] != "-c" {
		t.Fatalf("expected /bin/sh -c on Unix, got %v", cmd.Args)
	}
}
