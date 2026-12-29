//go:build !windows

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
)

type stagedBundle struct {
	work   string
	bundle string
	target string
	helper *exec.Cmd
}

var pendingStagedBundle atomic.Pointer[stagedBundle]

const installAfterExitScript = `pid=$1 target=$2 new=$3 work=$4
trap '' HUP
while kill -0 "$pid" 2>/dev/null; do sleep 0.05; done
if mv "$target" "$work/old"; then
	mv "$new" "$target" || mv "$work/old" "$target"
fi
relaunch=
if [ -e "$work/relaunch" ]; then relaunch=1; fi
rm -rf "$work"
if [ -n "$relaunch" ]; then exec /usr/bin/open "$target"; fi
`

func stageBundle(target, newBundle string) error {
	return stageBundleForPID(target, newBundle, os.Getpid())
}

func stageBundleForPID(target, newBundle string, waitPID int) error {
	parent := filepath.Dir(target)
	work, err := os.MkdirTemp(parent, ".kodo-update-")
	if err != nil {
		return fmt.Errorf("update: cannot write to %s: %w", parent, err)
	}
	staged := filepath.Join(work, filepath.Base(target))
	if err := copyTree(newBundle, staged); err != nil {
		_ = os.RemoveAll(work)
		return fmt.Errorf("update: stage app bundle: %w", err)
	}
	helper := exec.Command("/bin/sh", "-c", installAfterExitScript, "kodo-update", strconv.Itoa(waitPID), target, staged, work)
	if err := helper.Start(); err != nil {
		_ = os.RemoveAll(work)
		return fmt.Errorf("update: start bundle swap helper: %w", err)
	}
	p := &stagedBundle{
		work:   work,
		bundle: staged,
		target: target,
		helper: helper,
	}
	if old := pendingStagedBundle.Swap(p); old != nil {
		_ = old.helper.Process.Kill()
		_ = old.helper.Wait()
		_ = os.RemoveAll(old.work)
	}
	return nil
}

// PrepareStagedRelaunch signals a staged macOS app bundle helper to relaunch
// Kodo once the current process exits and the bundle swap finishes. Returns
// false when no staged bundle update is pending.
func PrepareStagedRelaunch() bool {
	p := pendingStagedBundle.Load()
	if p == nil {
		return false
	}
	return os.WriteFile(filepath.Join(p.work, "relaunch"), []byte("1\n"), 0o644) == nil
}
