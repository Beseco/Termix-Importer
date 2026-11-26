//go:build windows

// Package rdpembed shows Remote Desktop sessions inside the explorer window:
// mstsc is started with an .rdp file and its session window is re-parented
// as a borderless child into the area the UI reserves for the tab.
package rdpembed

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procEnumWindows         = user32.NewProc("EnumWindows")
	procGetWindowThreadPID  = user32.NewProc("GetWindowThreadProcessId")
	procGetClassName        = user32.NewProc("GetClassNameW")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procIsWindow            = user32.NewProc("IsWindow")
	procSetParent           = user32.NewProc("SetParent")
	procGetWindowLongPtr    = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr    = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procSetFocus            = user32.NewProc("SetFocus")
	procGetWindow           = user32.NewProc("GetWindow")
	enumCallback            uintptr
	enumMu                  sync.Mutex
	enumFn                  func(hwnd uintptr) bool
)

const (
	gwlStyle        = ^uintptr(15) // -16
	wsChild         = 0x40000000
	wsPopup         = 0x80000000
	wsCaption       = 0x00C00000
	wsThickFrame    = 0x00040000
	wsSysMenu       = 0x00080000
	wsMinimizeBox   = 0x00020000
	wsMaximizeBox   = 0x00010000
	wsClipSiblings  = 0x04000000
	wsClipChildren  = 0x02000000
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040
	swHide          = 0
	swShowNA        = 8
	gwOwner         = 4

	// Class of mstsc's session window (the connection dialog is a #32770).
	SessionClass = "TscShellContainerClass"
)

func init() {
	enumCallback = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if enumFn(hwnd) {
			return 1
		}
		return 0
	})
}

// enumWindows calls fn for each top-level window until it returns false.
func enumWindows(fn func(hwnd uintptr) bool) {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumFn = fn
	procEnumWindows.Call(enumCallback, 0)
}

func windowPID(h uintptr) uint32 {
	var pid uint32
	procGetWindowThreadPID.Call(h, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func className(h uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassName.Call(h, uintptr(unsafe.Pointer(&buf[0])), 256)
	return syscall.UTF16ToString(buf[:n])
}

func visible(h uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(h)
	return r != 0
}

func isWindow(h uintptr) bool {
	r, _, _ := procIsWindow.Call(h)
	return r != 0
}

// FindWindow returns the first visible top-level window of pid with the given
// class ("" = any class, but only windows without an owner).
func FindWindow(pid uint32, class string) uintptr {
	var found uintptr
	enumWindows(func(h uintptr) bool {
		if windowPID(h) != pid || !visible(h) {
			return true
		}
		if class != "" && className(h) != class {
			return true
		}
		if class == "" {
			if owner, _, _ := procGetWindow.Call(h, gwOwner); owner != 0 {
				return true
			}
		}
		found = h
		return false
	})
	return found
}

// Rect is a position in physical pixels relative to the parent's client area.
type Rect struct{ X, Y, W, H int }

type session struct {
	cmd     *exec.Cmd
	done    chan struct{}
	hwnd    uintptr
	rect    Rect
	visible bool
}

// Manager keeps the embedded sessions of one parent window.
type Manager struct {
	Parent func() uintptr // resolves the explorer's main window lazily

	mu       sync.Mutex
	sessions map[string]*session
}

func NewManager(parent func() uintptr) *Manager {
	return &Manager{Parent: parent, sessions: map[string]*session{}}
}

// Spec describes the program whose window is embedded.
type Spec struct {
	Exe   string
	Args  []string
	Stdin string // handed over on stdin (e.g. a password), never on the command line
	Class string // window class to embed; "" = the program's main window
	// HandleOnStdout: the program prints "hwnd=<handle>" — embed that window.
	HandleOnStdout bool
}

// Start launches the program and embeds its window as soon as it appears
// (credential or certificate prompts stay normal dialogs). attached is called
// once embedded, ended when the program exits — with its error output.
func (m *Manager) Start(id string, spec Spec, attached func(), ended func(msg string)) error {
	parent := m.Parent()
	if parent == 0 {
		return fmt.Errorf("Hauptfenster nicht gefunden")
	}
	cmd := exec.Command(spec.Exe, spec.Args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	var stdout io.ReadCloser
	if spec.HandleOnStdout {
		if stdout, err = cmd.StdoutPipe(); err != nil {
			return err
		}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_, _ = stdin.Write([]byte(spec.Stdin + "\n"))
		stdin.Close()
	}()
	s := &session{cmd: cmd, done: make(chan struct{})}
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()

	go func() {
		err := cmd.Wait()
		close(s.done)
		m.mu.Lock()
		delete(m.sessions, id)
		m.mu.Unlock()
		msg := strings.TrimSpace(stderr.String())
		if msg == "" && err != nil && !strings.Contains(err.Error(), "exit status") {
			msg = err.Error()
		}
		ended(msg)
	}()

	if spec.HandleOnStdout {
		go func() {
			sc := bufio.NewScanner(stdout)
			for sc.Scan() {
				if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "hwnd="); ok {
					if h, err := strconv.ParseUint(v, 10, 64); err == nil && isWindow(uintptr(h)) {
						m.attach(id, uintptr(h), parent)
						attached()
					}
				}
			}
		}()
		return nil
	}

	go func() {
		pid := uint32(cmd.Process.Pid)
		// Wait up to 10 minutes (password entry, certificate dialogs …).
		for i := 0; i < 2400; i++ {
			select {
			case <-s.done:
				return
			default:
			}
			if h := FindWindow(pid, spec.Class); h != 0 {
				m.attach(id, h, parent)
				attached()
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
	return nil
}

func (m *Manager) attach(id string, h, parent uintptr) {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil {
		m.mu.Unlock()
		return
	}
	s.hwnd = h
	r, show := s.rect, s.visible
	m.mu.Unlock()

	style, _, _ := procGetWindowLongPtr.Call(h, gwlStyle)
	style &^= wsPopup | wsCaption | wsThickFrame | wsSysMenu | wsMinimizeBox | wsMaximizeBox
	style |= wsChild | wsClipSiblings | wsClipChildren
	procSetWindowLongPtr.Call(h, gwlStyle, style)
	procSetParent.Call(h, parent)
	m.place(h, r, show)
}

func (m *Manager) place(h uintptr, r Rect, show bool) {
	if h == 0 || !isWindow(h) {
		return
	}
	if !show || r.W <= 0 || r.H <= 0 {
		procShowWindow.Call(h, swHide)
		return
	}
	procSetWindowPos.Call(h, 0, uintptr(r.X), uintptr(r.Y), uintptr(r.W), uintptr(r.H),
		swpNoActivate|swpFrameChanged|swpShowWindow)
	procShowWindow.Call(h, swShowNA)
}

// SetBounds moves/shows/hides the session window (physical pixels).
func (m *Manager) SetBounds(id string, r Rect, show bool) {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil {
		m.mu.Unlock()
		return
	}
	s.rect, s.visible = r, show
	h := s.hwnd
	m.mu.Unlock()
	m.place(h, r, show)
}

// HideAll hides every embedded window (e.g. when the app locks).
func (m *Manager) HideAll() {
	m.mu.Lock()
	var hs []uintptr
	for _, s := range m.sessions {
		s.visible = false
		hs = append(hs, s.hwnd)
	}
	m.mu.Unlock()
	for _, h := range hs {
		if h != 0 {
			procShowWindow.Call(h, swHide)
		}
	}
}

// Focus gives keyboard focus to the session.
func (m *Manager) Focus(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil && s.hwnd != 0 {
		procSetFocus.Call(s.hwnd)
	}
}

// Close ends the session (the remote session is disconnected, not logged off).
func (m *Manager) Close(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

// CloseAll is used on shutdown.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Close(id)
	}
}

// AttachExisting embeds an arbitrary window (used by the self-test).
func (m *Manager) AttachExisting(id string, cmd *exec.Cmd, h uintptr) {
	m.mu.Lock()
	m.sessions[id] = &session{cmd: cmd, done: make(chan struct{})}
	m.mu.Unlock()
	m.attach(id, h, m.Parent())
}
