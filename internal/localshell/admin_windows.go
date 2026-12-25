//go:build windows

package localshell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procShellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

const pipePrefix = `\\.\pipe\raxoon-admin-`

// Only elevated administrators may open the pipe, whichever account the user
// picks in the prompt. Raxoon uses the handle it got when creating it. "OW"
// takes from the owner the implicit right to change this list.
const pipeSDDL = "D:P(A;;GRGW;;;BA)(A;;RC;;;OW)"

// systemAdminShells asks Windows for its folders, not the environment.
func systemAdminShells() []Shell {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return nil
	}
	prog, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		prog = ""
	}
	return adminShells(sys, prog, SystemEnv().Exists)
}

func startAdmin(ctx context.Context, sh Shell, cols, rows int, owner uintptr, onStep StepFunc) (Proc, error) {
	e := elevator{self: selfPeer, listen: listenPipe, limits: AdminLimits,
		launch: func(args []string) (helperProc, error) {
			exe, err := os.Executable()
			if err != nil {
				return nil, err
			}
			return runas(owner, exe, args)
		}}
	return e.start(ctx, sh, cols, rows, onStep)
}

// ── Who is who ────────────────────────────────────────────────────

const processNameNative = 1

func handlePeer(h windows.Handle, pid uint32) (peer, error) {
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, processNameNative, &buf[0], &n); err != nil {
		return peer{}, err
	}
	p := peer{PID: pid, Path: windows.UTF16ToString(buf[:n])}
	return p, windows.ProcessIdToSessionId(pid, &p.Session)
}

func selfPeer() (peer, error) {
	return handlePeer(windows.CurrentProcess(), windows.GetCurrentProcessId())
}

// pidPeer looks at another process. If the prompt was answered with another
// administrator account, Raxoon belongs to someone else: then the debug
// privilege is needed, for this one call only (the console would inherit it).
func pidPeer(pid uint32) (peer, error) {
	open := func() (windows.Handle, error) {
		return windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	}
	h, err := open()
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		restore, perr := debugPrivilege()
		if perr != nil {
			return peer{}, err
		}
		h, err = open()
		if rerr := restore(); rerr != nil {
			if err == nil {
				windows.CloseHandle(h)
			}
			return peer{}, rerr
		}
	}
	if err != nil {
		return peer{}, err
	}
	defer windows.CloseHandle(h)
	return handlePeer(h, pid)
}

func debugPrivilege() (restore func() error, err error) {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return nil, err
	}
	name, _ := windows.UTF16PtrFromString("SeDebugPrivilege")
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	if err := windows.LookupPrivilegeValue(nil, name, &tp.Privileges[0].Luid); err != nil {
		tok.Close()
		return nil, err
	}
	tp.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil); err != nil {
		tok.Close()
		return nil, err
	}
	return func() error {
		defer tok.Close()
		tp.Privileges[0].Attributes = 0
		return windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil)
	}, nil
}

// ── Raxoon's side ─────────────────────────────────────────────────

type winPipe struct {
	mu     sync.Mutex
	h      windows.Handle // until Accept hands it over to f
	f      *os.File
	closed windows.Handle // event: Close was called
	once   sync.Once
}

func listenPipe(name string) (adminPipe, error) {
	sd, err := windows.SecurityDescriptorFromString(pipeSDDL)
	if err != nil {
		return nil, err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	n, err := windows.UTF16PtrFromString(pipePrefix + name)
	if err != nil {
		return nil, err
	}
	closed, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateNamedPipe(n,
		windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE|windows.FILE_FLAG_OVERLAPPED,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
		1, maxFrame, maxFrame, 0, &sa)
	if err != nil {
		windows.CloseHandle(closed)
		return nil, err
	}
	return &winPipe{h: h, closed: closed}, nil
}

// Accept owns the raw handle while it runs; Close only wakes it up.
func (p *winPipe) Accept() (uint32, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.h == 0 {
		return 0, os.ErrClosed
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(ev)
	ov := new(windows.Overlapped)
	ov.HEvent = ev
	switch err := windows.ConnectNamedPipe(p.h, ov); err {
	case nil, windows.ERROR_PIPE_CONNECTED:
	case windows.ERROR_IO_PENDING:
		i, werr := windows.WaitForMultipleObjects([]windows.Handle{p.closed, ev}, false, windows.INFINITE)
		var n uint32
		if werr != nil || i == windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(p.h, ov)
			_ = windows.GetOverlappedResult(p.h, ov, &n, true)
			return 0, os.ErrClosed
		}
		if err := windows.GetOverlappedResult(p.h, ov, &n, false); err != nil {
			return 0, err
		}
	default:
		return 0, err
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(p.h, &pid); err != nil {
		return 0, err
	}
	p.f, p.h = os.NewFile(uintptr(p.h), "raxoon-admin"), 0
	return pid, nil
}

func (p *winPipe) file() *os.File {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.f
}

func (p *winPipe) Read(b []byte) (int, error) {
	if f := p.file(); f != nil {
		return f.Read(b)
	}
	return 0, os.ErrClosed
}

func (p *winPipe) Write(b []byte) (int, error) {
	if f := p.file(); f != nil {
		return f.Write(b)
	}
	return 0, os.ErrClosed
}

func (p *winPipe) Close() error {
	p.once.Do(func() {
		_ = windows.SetEvent(p.closed) // a waiting Accept lets go of the lock
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.f != nil {
			_ = p.f.Close()
		} else if p.h != 0 {
			windows.CloseHandle(p.h)
			p.h = 0
		}
		windows.CloseHandle(p.closed)
	})
	return nil
}

type winHelper struct {
	h      windows.Handle
	stop   windows.Handle
	exited chan int
}

func newWinHelper(h windows.Handle) (*winHelper, error) {
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	w := &winHelper{h: h, stop: stop, exited: make(chan int, 1)}
	go func() {
		defer windows.CloseHandle(h)
		defer windows.CloseHandle(stop)
		i, err := windows.WaitForMultipleObjects([]windows.Handle{stop, h}, false, windows.INFINITE)
		if err != nil || i == windows.WAIT_OBJECT_0 {
			return
		}
		var code uint32
		_ = windows.GetExitCodeProcess(h, &code)
		w.exited <- int(code)
		_, _ = windows.WaitForSingleObject(stop, windows.INFINITE) // h stays valid until Close
	}()
	return w, nil
}

func (w *winHelper) Peer() (peer, error) {
	pid, err := windows.GetProcessId(w.h)
	if err != nil {
		return peer{}, err
	}
	return handlePeer(w.h, pid)
}

func (w *winHelper) Exited() <-chan int { return w.exited }
func (w *winHelper) Close()             { _ = windows.SetEvent(w.stop) }

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       uintptr
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instApp    uintptr
	idList     uintptr
	class      *uint16
	keyClass   uintptr
	hotKey     uint32
	icon       uintptr
	process    windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x40
	seeMaskNoAsync        = 0x100
	seeMaskNoUI           = 0x400
)

// runas starts exe with administrator rights. Windows asks the user first
// (in front of the window owner); the call blocks meanwhile.
func runas(owner uintptr, exe string, args []string) (helperProc, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil || err == windows.Errno(windows.S_FALSE) {
		defer windows.CoUninitialize()
	}
	info := shellExecuteInfo{mask: seeMaskNoCloseProcess | seeMaskNoAsync | seeMaskNoUI, hwnd: owner, show: windows.SW_HIDE}
	info.size = uint32(unsafe.Sizeof(info))
	for _, s := range []struct {
		p **uint16
		v string
	}{{&info.verb, "runas"}, {&info.file, exe}, {&info.parameters, windows.ComposeCommandLine(args)}, {&info.directory, dir}} {
		if *s.p, err = windows.UTF16PtrFromString(s.v); err != nil {
			return nil, err
		}
	}
	if r, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return nil, ErrDeclined
		}
		return nil, err
	}
	if info.process == 0 {
		return nil, errors.New("Windows hat keinen Prozess gestartet")
	}
	return newWinHelper(info.process)
}

// ── The helper's side ─────────────────────────────────────────────

// RunAdminHelper is the helper mode: Raxoon.exe admin-konsole <pipe> <hash>.
// It must run before anything else of Raxoon: no settings, no log, no window.
func RunAdminHelper(args []string) int {
	name, commit, ok := helperArgs(args)
	if !ok {
		return exitUsage
	}
	// The folder of the EXE may be writable without administrator rights.
	if err := windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32); err != nil {
		return exitUsage
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return exitNotElevated
	}
	n, err := windows.UTF16PtrFromString(pipePrefix + name)
	if err != nil {
		return exitUsage
	}
	// SECURITY_ANONYMOUS: the other end cannot act with the rights of this process.
	h, err := windows.CreateFile(n, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
	if err != nil {
		return exitNoPipe // Raxoon has given up meanwhile
	}
	if !raxoonAt(h) {
		windows.CloseHandle(h)
		return exitForeign
	}
	serve(os.NewFile(uintptr(h), "raxoon-admin"), commit, startFixed, 20*time.Second, func() { os.Exit(exitStuck) })
	return 0
}

// raxoonAt checks that the pipe belongs to a Raxoon like this one.
func raxoonAt(pipe windows.Handle) bool {
	self, err := selfPeer()
	if err != nil {
		return false
	}
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(pipe, &pid); err != nil {
		return false
	}
	p, err := pidPeer(pid)
	return err == nil && samePeer(p, peer{Session: self.Session, Path: self.Path})
}

// startFixed starts one of the known consoles in System32, like Windows does for
// administrator consoles: that folder exists for every account, and no program
// placed in the user's own folder can be run there by accident.
func startFixed(id string, cols, rows int) (Proc, error) {
	sh, ok := find(systemAdminShells(), id)
	if !ok {
		return nil, fmt.Errorf("Die Konsole %s gibt es hier nicht mit Administratorrechten", strconv.Quote(id))
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	p, err := startProc(sh, dir, cols, rows)
	if err != nil {
		return nil, fmt.Errorf("%s ließ sich nicht starten: %w", sh.Name, err)
	}
	if err := p.(*conpty).dieWithParent(); err != nil {
		_ = p.Close()
		return nil, err
	}
	return p, nil
}

// dieWithParent makes Windows end the console when this process ends, however
// that happens. Programs started from the console are not affected.
func (c *conpty) dieWithParent() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := windows.AssignProcessToJobObject(job, c.process); err != nil {
		windows.CloseHandle(job)
		return err
	}
	return nil // job stays open until this process ends
}
