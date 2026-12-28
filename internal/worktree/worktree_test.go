package worktree

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDirBackupRollbackPreservesFilesBeyondBackupCap(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()

	for i := 0; i < 415; i++ {
		p := filepath.Join(dir, fmt.Sprintf("file_%03d.txt", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("orig-%03d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cp, err := CreatePreTurnSnapshot(dir, "th-nongit", "baseline", 0, 1)
	if err != nil {
		t.Fatalf("CreatePreTurnSnapshot failed: %v", err)
	}
	if cp.BackupDir == "" {
		t.Fatal("expected BackupDir for non-git workspace")
	}

	first := filepath.Join(dir, "file_000.txt")
	if err := os.WriteFile(first, []byte("modified"), 0o644); err != nil {
		t.Fatal(err)
	}
	created := filepath.Join(dir, "created_later.txt")
	if err := os.WriteFile(created, []byte("remove me"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RollbackCheckpoint(dir, cp); err != nil {
		t.Fatalf("RollbackCheckpoint failed: %v", err)
	}

	gotFirst, err := os.ReadFile(first)
	if err != nil || string(gotFirst) != "orig-000" {
		t.Fatalf("expected file_000.txt restored to orig-000, got %q err=%v", string(gotFirst), err)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Fatalf("expected created_later.txt removed on rollback, err=%v", err)
	}
	for i := 400; i < 415; i++ {
		p := filepath.Join(dir, fmt.Sprintf("file_%03d.txt", i))
		got, err := os.ReadFile(p)
		want := fmt.Sprintf("orig-%03d", i)
		if err != nil || string(got) != want {
			t.Fatalf("expected %s preserved (%q), got %q err=%v", filepath.Base(p), want, string(got), err)
		}
	}
}
