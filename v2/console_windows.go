//go:build windows

package main

import (
	"os"
	"syscall"
)

// attachConsole connects the GUI-subsystem exe to the calling console so
// CLI output is visible when started from cmd/PowerShell or a scheduled task.
func attachConsole() {
	// Output already redirected (file, pipe, scheduled task log) — keep it.
	if _, err := os.Stdout.Stat(); err == nil {
		return
	}
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole")
	if r, _, _ := proc.Call(attachParentProcess); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}
