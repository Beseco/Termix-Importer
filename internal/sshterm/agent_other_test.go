//go:build !windows

package sshterm

import (
	"io"
	"net"
	"path/filepath"
	"testing"
)

func agentAddress(t *testing.T) string { return filepath.Join(t.TempDir(), "agent.sock") }

func listenAgent(at string) (func() (io.ReadWriteCloser, error), error) {
	ln, err := net.Listen("unix", at)
	if err != nil {
		return nil, err
	}
	return func() (io.ReadWriteCloser, error) { return ln.Accept() }, nil
}
