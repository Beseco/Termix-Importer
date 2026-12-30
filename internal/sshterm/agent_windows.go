package sshterm

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

var procAllowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// openPipe opens the pipe overlapped: only then can Windows read and write at
// the same time, and Close ends a call that is still waiting.
func openPipe(name string) (io.ReadWriteCloser, error) {
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		f, err := os.OpenFile(name, os.O_RDWR|windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return f, nil
		}
		// Busy: the agent has not offered the next connection yet.
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || time.Now().After(end) {
			return nil, err
		}
	}
}

// letForward allows the program behind the pipe to bring its window to the
// front. Windows refuses that to programs in the background. It returns a line
// for the log.
func letForward(c io.ReadWriteCloser) string {
	f, ok := c.(*os.File)
	if !ok {
		return ""
	}
	var pid uint32
	rc, err := f.SyscallConn()
	if err == nil {
		if cerr := rc.Control(func(h uintptr) { err = windows.GetNamedPipeServerProcessId(windows.Handle(h), &pid) }); cerr != nil {
			err = cerr
		}
	}
	if err != nil {
		return fmt.Sprintf("Programm des Agenten nicht ermittelt: %v", err)
	}
	r, _, e := procAllowSetForegroundWindow.Call(uintptr(pid))
	if r == 0 {
		return fmt.Sprintf("Agent %s darf nicht in den Vordergrund: %v", processName(pid), e)
	}
	return fmt.Sprintf("Agent %s darf in den Vordergrund", processName(pid))
}

func processName(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return fmt.Sprintf("(Prozess %d)", pid)
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return fmt.Sprintf("(Prozess %d)", pid)
	}
	return filepath.Base(windows.UTF16ToString(buf[:n]))
}
