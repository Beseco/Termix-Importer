//go:build !windows

package sshterm

import (
	"errors"
	"io"
)

func openPipe(string) (io.ReadWriteCloser, error) {
	return nil, errors.New("Pipes gibt es nur unter Windows")
}

func letForward(io.ReadWriteCloser) string { return "" }
