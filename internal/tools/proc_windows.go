//go:build windows

package tools

import (
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"github.com/OpenKodo/kodo/internal/procutil"
)

const createNewProcessGroup = 0x00000200

// configureProcessGroup places the Windows shell in a new process group and terminates
// the entire descendant process tree via `taskkill /T /F` on context timeout/cancellation.
func configureProcessGroup(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
	procutil.HideWindow(cmd)
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		killCmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		procutil.HideWindow(killCmd)
		_ = killCmd.Run()
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 500 * time.Millisecond
}
