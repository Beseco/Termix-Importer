//go:build !windows

package connect

import "os/exec"

func start(cmd *exec.Cmd, _ bool) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() //nolint:errcheck
	return nil
}
