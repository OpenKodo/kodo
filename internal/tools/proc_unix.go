//go:build !windows

package tools

import (
	"os/exec"
	"syscall"
	"time"
)

// configureProcessGroup isolates the shell in its own Unix process group and ensures
// context timeout/cancellation kills the entire descendant tree (pipelines, subshells, background children).
func configureProcessGroup(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = 500 * time.Millisecond
}
