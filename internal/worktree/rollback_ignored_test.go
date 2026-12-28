package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return string(out)
}

func newIgnoredFileRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "config", "user.email", "test@example.com")
	gitRun(t, dir, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRollbackPreservesIgnoredFileWhenGitignoreChanges(t *testing.T) {
	dir := newIgnoredFileRepo(t)
	cp, err := CreatePreTurnSnapshot(dir, "thread-1", "turn 1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// During the turn the agent edits .gitignore so .env stops being ignored, and creates a new file.
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("# cleaned\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "created.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RollbackCheckpoint(dir, cp); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, ".env")); err != nil || string(data) != "SECRET=1\n" {
		t.Fatalf("pre-existing ignored .env must survive rollback, got %q err=%v", string(data), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "created.go")); !os.IsNotExist(err) {
		t.Fatal("new file created during the turn should still be removed by rollback")
	}
	if data, err := os.ReadFile(filepath.Join(dir, ".gitignore")); err != nil || strings.TrimSpace(string(data)) != ".env" {
		t.Fatalf("tracked .gitignore must be restored, got %q err=%v", string(data), err)
	}
}

func TestRollbackPreservesIgnoredFileForceAddedDuringTurn(t *testing.T) {
	dir := newIgnoredFileRepo(t)
	cp, err := CreatePreTurnSnapshot(dir, "thread-2", "turn 1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "-f", ".env")
	if err := RollbackCheckpoint(dir, cp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); err != nil {
		t.Fatalf("force-added pre-existing ignored .env must survive rollback: %v", err)
	}
}

func TestRollbackStillRestoresModifiedTrackedFile(t *testing.T) {
	dir := newIgnoredFileRepo(t)
	cp, err := CreatePreTurnSnapshot(dir, "thread-3", "turn 1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n// modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RollbackCheckpoint(dir, cp); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "main.go")); strings.Contains(string(data), "modified") {
		t.Fatalf("modified tracked file should be restored, got %q", string(data))
	}
}

func TestRollbackPreservesIgnoredDirectoriesAndSpacedNames(t *testing.T) {
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "config", "user.email", "test@example.com")
	gitRun(t, dir, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("node_modules/\nmy secret.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "init")

	modulesDir := filepath.Join(dir, "node_modules", "left-pad")
	if err := os.MkdirAll(modulesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	depFile := filepath.Join(modulesDir, "index.js")
	if err := os.WriteFile(depFile, []byte("module.exports = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	spaced := filepath.Join(dir, "my secret.txt")
	if err := os.WriteFile(spaced, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cp, err := CreatePreTurnSnapshot(dir, "thread-4", "turn 1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// During the turn the ignore rules are wiped entirely.
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("# wiped\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RollbackCheckpoint(dir, cp); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(depFile); err != nil || string(data) != "module.exports = 1\n" {
		t.Fatalf("files inside a pre-existing ignored directory must survive rollback, got %q err=%v", string(data), err)
	}
	if data, err := os.ReadFile(spaced); err != nil || string(data) != "keep me\n" {
		t.Fatalf("pre-existing ignored file with a space in its name must survive rollback, got %q err=%v", string(data), err)
	}
}
