package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenKodo/kodo/internal/config"
)

func runGitForTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestRollbackRestoresStagedIndexState(t *testing.T) {
	dir := t.TempDir()
	runGitForTest(t, dir, "init", "-q")
	runGitForTest(t, dir, "config", "user.email", "test@example.com")
	runGitForTest(t, dir, "config", "user.name", "test")
	mainPath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainPath, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitForTest(t, dir, "add", "-A")
	runGitForTest(t, dir, "commit", "-q", "-m", "init")

	// The user has a staged change before the turn.
	if err := os.WriteFile(mainPath, []byte("package main\n// staged edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitForTest(t, dir, "add", "main.go")
	before := strings.TrimSpace(runGitForTest(t, dir, "diff", "--cached", "--name-only"))
	if before != "main.go" {
		t.Fatalf("expected main.go staged before snapshot, got %q", before)
	}

	cp, err := CreatePreTurnSnapshot(dir, "thread-index", "turn 1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	// During the turn another file is staged and the working tree changes.
	if err := os.WriteFile(filepath.Join(dir, "staged_during_turn.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitForTest(t, dir, "add", "staged_during_turn.go")

	if err := RollbackCheckpoint(dir, cp); err != nil {
		t.Fatal(err)
	}

	after := strings.TrimSpace(runGitForTest(t, dir, "diff", "--cached", "--name-only"))
	if after != before {
		t.Fatalf("rollback must restore the pre-turn staged index: before=%q after=%q", before, after)
	}
	if _, err := os.Stat(filepath.Join(dir, "staged_during_turn.go")); !os.IsNotExist(err) {
		t.Fatalf("file staged during the turn should be removed by rollback, err=%v", err)
	}
}

func TestRollbackIndexRestoreIsIdempotentAndStoredInDataDir(t *testing.T) {
	dir := t.TempDir()
	runGitForTest(t, dir, "init", "-q")
	runGitForTest(t, dir, "config", "user.email", "test@example.com")
	runGitForTest(t, dir, "config", "user.name", "test")
	mainPath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainPath, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitForTest(t, dir, "add", "-A")
	runGitForTest(t, dir, "commit", "-q", "-m", "init")
	if err := os.WriteFile(mainPath, []byte("package main\n// staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitForTest(t, dir, "add", "main.go")

	cp, err := CreatePreTurnSnapshot(dir, "thread-idem", "turn 1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if cp.IndexBackup == "" {
		t.Fatal("expected an index backup path")
	}
	wantPrefix := filepath.Join(config.DataDir(), "snapshots")
	if !strings.HasPrefix(cp.IndexBackup, wantPrefix) {
		t.Fatalf("index backup should live under %s, got %s", wantPrefix, cp.IndexBackup)
	}

	for i := 0; i < 2; i++ {
		if err := RollbackCheckpoint(dir, cp); err != nil {
			t.Fatalf("rollback %d failed: %v", i+1, err)
		}
		if got := strings.TrimSpace(runGitForTest(t, dir, "diff", "--cached", "--name-only")); got != "main.go" {
			t.Fatalf("rollback %d lost staged index state: %q", i+1, got)
		}
		if _, err := os.Stat(cp.IndexBackup); err != nil {
			t.Fatalf("index backup must be kept for repeated rollbacks: %v", err)
		}
	}
}

func TestRollbackOnUnbornHeadWithoutPreTurnIndex(t *testing.T) {
	dir := t.TempDir()
	runGitForTest(t, dir, "init", "-q")
	runGitForTest(t, dir, "config", "user.email", "test@example.com")
	runGitForTest(t, dir, "config", "user.name", "test")

	cp, err := CreatePreTurnSnapshot(dir, "thread-unborn", "turn 1", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if cp.IndexBackup != "" {
		t.Fatalf("expected no index backup before any file is staged, got %q", cp.IndexBackup)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitForTest(t, dir, "add", "new.go")
	if err := RollbackCheckpoint(dir, cp); err != nil {
		t.Fatalf("rollback failed on unborn HEAD: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "index")); !os.IsNotExist(err) {
		t.Fatalf("expected unborn-HEAD fallback to drop .git/index, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.go")); !os.IsNotExist(err) {
		t.Fatalf("file added during the turn should be removed, err=%v", err)
	}
}
