//go:build windows

package connect

import (
	"os/exec"
	"syscall"
)

// start launches a detached program. Console programs get their own visible
// console window (the explorer itself has none).
func start(cmd *exec.Cmd, newConsole bool) error {
	if newConsole {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010} // CREATE_NEW_CONSOLE
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() //nolint:errcheck // reap the process, result not needed
	return nil
}
