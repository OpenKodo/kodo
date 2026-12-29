//go:build !windows

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestStageBundlePostExitSwap(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "Kodo.app")
	newBundle := filepath.Join(root, "new", "Kodo.app")
	if err := os.MkdirAll(filepath.Join(target, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "Contents", "MacOS", "kodo"), []byte("old-app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(newBundle, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newBundle, "Contents", "MacOS", "kodo"), []byte("new-app"), 0o755); err != nil {
		t.Fatal(err)
	}

	sleeper := exec.Command("sleep", "0.25")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	if err := stageBundleForPID(target, newBundle, sleeper.Process.Pid); err != nil {
		_ = sleeper.Process.Kill()
		_ = sleeper.Wait()
		t.Fatalf("stageBundleForPID: %v", err)
	}
	t.Cleanup(func() {
		if old := pendingStagedBundle.Swap(nil); old != nil {
			_ = old.helper.Process.Kill()
			_ = old.helper.Wait()
			_ = os.RemoveAll(old.work)
		}
	})

	// While sleeper is alive, target must still hold old-app.
	before, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "kodo"))
	if err != nil || string(before) != "old-app" {
		t.Fatalf("target changed before PID exit: %q, %v", before, err)
	}
	if err := sleeper.Wait(); err != nil {
		t.Fatalf("sleeper wait: %v", err)
	}

	p := pendingStagedBundle.Swap(nil)
	if p == nil {
		t.Fatal("expected pendingStagedBundle to be set")
	}
	if err := p.helper.Wait(); err != nil {
		t.Fatalf("swap helper failed: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "kodo"))
	if err != nil || string(after) != "new-app" {
		t.Fatalf("target after swap = %q, %v; want new-app", after, err)
	}
	if _, err := os.Stat(p.work); !os.IsNotExist(err) {
		t.Fatalf("expected staging workdir %s cleaned up, stat err = %v", p.work, err)
	}
}
