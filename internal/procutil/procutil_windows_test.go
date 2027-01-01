//go:build windows

package procutil

import (
	"os/exec"
	"syscall"
	"testing"
)

func TestHideWindowPreservesExistingFlags(t *testing.T) {
	const existingFlag = 0x00000200
	cmd := exec.Command("cmd.exe", "/C", "echo ok")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: existingFlag}

	HideWindow(cmd)

	if !cmd.SysProcAttr.HideWindow {
		t.Fatalf("expected HideWindow=true")
	}
	if cmd.SysProcAttr.CreationFlags&CreateNoWindow == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW flag to be set, got 0x%x", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.SysProcAttr.CreationFlags&existingFlag == 0 {
		t.Fatalf("expected existing CreationFlags to be preserved, got 0x%x", cmd.SysProcAttr.CreationFlags)
	}
}
