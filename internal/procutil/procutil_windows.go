//go:build windows

package procutil

import (
	"os/exec"
	"syscall"
)

// CreateNoWindow is the Win32 CREATE_NO_WINDOW process creation flag.
const CreateNoWindow = 0x08000000

// HideWindow configures cmd on Windows so console child processes do not
// allocate or flash a visible console window when launched from a GUI app.
// Existing SysProcAttr fields (such as process-group CreationFlags) are preserved.
func HideWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= CreateNoWindow
}
