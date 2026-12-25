package sshterm

import (
	"fmt"
	"io"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func agentAddress(*testing.T) string {
	return fmt.Sprintf(`\\.\pipe\raxoon-test-agent-%d-%d`, os.Getpid(), time.Now().UnixNano())
}

// listenAgent opens the pipe the way Bitwarden does (tokio): bytes, overlapped,
// and the next connection is offered before the current one is served.
func listenAgent(at string) (func() (io.ReadWriteCloser, error), error) {
	name, err := windows.UTF16PtrFromString(at)
	if err != nil {
		return nil, err
	}
	create := func() (windows.Handle, error) {
		return windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
			windows.PIPE_UNLIMITED_INSTANCES, 65536, 65536, 0, nil)
	}
	next, err := create()
	if err != nil {
		return nil, err
	}
	return func() (io.ReadWriteCloser, error) {
		ev, err := windows.CreateEvent(nil, 1, 0, nil)
		if err != nil {
			return nil, err
		}
		defer windows.CloseHandle(ev)
		ov := &windows.Overlapped{HEvent: ev}
		switch err := windows.ConnectNamedPipe(next, ov); err {
		case nil, windows.ERROR_PIPE_CONNECTED:
		case windows.ERROR_IO_PENDING:
			var n uint32
			if err := windows.GetOverlappedResult(next, ov, &n, true); err != nil {
				return nil, err
			}
		default:
			return nil, err
		}
		h := next
		if next, err = create(); err != nil {
			return nil, err
		}
		return os.NewFile(uintptr(h), at), nil
	}, nil
}
