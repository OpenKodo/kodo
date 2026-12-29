//go:build windows

package main

import (
	"os"
	"syscall"
)

const attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole = kernel32.NewProc("AttachConsole")
	procGetFileType   = kernel32.NewProc("GetFileType")
)

func handleNeedsConsole(stdHandle int) bool {
	h, err := syscall.GetStdHandle(stdHandle)
	if err != nil || h == 0 || h == syscall.InvalidHandle {
		return true
	}
	t, _, _ := procGetFileType.Call(uintptr(h))
	return t == 0 // FILE_TYPE_UNKNOWN
}

// attachParentConsole attaches a -H=windowsgui binary to its parent console
// when invoked for CLI subcommands without redirected stdout/stderr.
func attachParentConsole() {
	needOut := handleNeedsConsole(syscall.STD_OUTPUT_HANDLE)
	needErr := handleNeedsConsole(syscall.STD_ERROR_HANDLE)
	if !needOut && !needErr {
		return
	}
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	if r == 0 {
		return
	}
	conOut, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	if needOut {
		os.Stdout = conOut
	}
	if needErr {
		os.Stderr = conOut
	}
}
