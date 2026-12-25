//go:build windows

package localshell

import (
	"errors"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const supported = true

// Empty standard handles: the shell must use the pseudo console, not handles
// Raxoon itself may have inherited. (Tests in Wine: there it would end at once.)
var startupFlags uint32 = windows.STARTF_USESTDHANDLES

// conpty is a program attached to a Windows pseudo console (ConPTY). The
// console host runs without a window; output and keystrokes go through two
// pipes, so no console window ever shows up.
type conpty struct {
	mu      sync.Mutex
	hpc     windows.Handle // pseudo console, 0 once closed
	process windows.Handle // 0 once waited for
	in      *os.File       // our end of the input pipe
	out     *os.File       // our end of the output pipe
	once    sync.Once
}

func coord(cols, rows int) windows.Coord {
	clamp := func(v int) int16 {
		if v < 1 {
			return 1
		}
		if v > 32767 {
			return 32767
		}
		return int16(v)
	}
	return windows.Coord{X: clamp(cols), Y: clamp(rows)}
}

func startProc(sh Shell, dir string, cols, rows int) (Proc, error) {
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		windows.CloseHandle(inR)
		windows.CloseHandle(inW)
		return nil, err
	}
	var hpc windows.Handle
	err := windows.CreatePseudoConsole(coord(cols, rows), inR, outW, 0, &hpc)
	// The console host has its own copies of these two ends now.
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	if err != nil {
		windows.CloseHandle(inW)
		windows.CloseHandle(outR)
		return nil, err
	}
	c := &conpty{hpc: hpc, in: os.NewFile(uintptr(inW), "conpty-in"), out: os.NewFile(uintptr(outR), "conpty-out")}

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		c.abort()
		return nil, err
	}
	defer attrs.Delete()
	// The attribute value is the HPCON itself, not a pointer to it.
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&hpc)), unsafe.Sizeof(hpc)); err != nil {
		c.abort()
		return nil, err
	}
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = startupFlags
	si.ProcThreadAttributeList = attrs.List()

	cmdline, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{sh.Path}, sh.Args...)))
	if err != nil {
		c.abort()
		return nil, err
	}
	var wdir *uint16
	if dir != "" {
		if wdir, err = windows.UTF16PtrFromString(dir); err != nil {
			wdir = nil
		}
	}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(nil, cmdline, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT,
		nil, wdir, &si.StartupInfo, &pi)
	if err != nil {
		c.abort()
		return nil, err
	}
	windows.CloseHandle(pi.Thread)
	c.mu.Lock()
	c.process = pi.Process
	c.mu.Unlock()
	return c, nil
}

// Read returns console output. Once the output has ended (EOF or broken pipe)
// it closes our end of the pipe itself: closing it from Close could block
// behind a pending read.
func (c *conpty) Read(p []byte) (int, error) {
	n, err := c.out.Read(p)
	if err != nil {
		_ = c.out.Close()
	}
	return n, err
}

func (c *conpty) Write(p []byte) (int, error) { return c.in.Write(p) }

func (c *conpty) Resize(cols, rows int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hpc == 0 {
		return errors.New("Konsole ist beendet")
	}
	return windows.ResizePseudoConsole(c.hpc, coord(cols, rows))
}

func (c *conpty) Wait() (int, error) {
	c.mu.Lock()
	h := c.process
	c.mu.Unlock()
	if h == 0 {
		return -1, errors.New("kein Prozess")
	}
	if _, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil {
		return -1, err
	}
	var code uint32
	err := windows.GetExitCodeProcess(h, &code)
	c.mu.Lock()
	windows.CloseHandle(c.process)
	c.process = 0
	c.mu.Unlock()
	if err != nil {
		return -1, err
	}
	return int(code), nil
}

// Close ends the program and the pseudo console. Closing the pseudo console
// lets the console host close its end of the output pipe, so the reader sees
// EOF after the last output; our output end is closed by Read.
func (c *conpty) Close() error {
	c.once.Do(func() {
		c.mu.Lock()
		if c.process != 0 {
			_ = windows.TerminateProcess(c.process, 1)
		}
		hpc := c.hpc
		c.hpc = 0
		c.mu.Unlock()
		_ = c.in.Close()
		if hpc != 0 {
			// May wait until the output is drained; the reader keeps reading.
			windows.ClosePseudoConsole(hpc)
		}
	})
	return nil
}

// abort undoes a half-started console. Nobody reads the output yet, so it is
// closed first: ClosePseudoConsole must not wait for a reader.
func (c *conpty) abort() {
	_ = c.out.Close()
	c.Close()
}
