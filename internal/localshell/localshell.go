// Package localshell runs a local Windows console (PowerShell, PowerShell 7,
// Command Prompt) hidden behind a pseudo console and hands its input and
// output to the embedded terminal — the local counterpart of sshterm.
//
// The pseudo console itself is Windows-only (conpty_windows.go); everything
// else here (shell detection, session bookkeeping) is platform independent
// and tested with fakes.
package localshell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// Shell is a console program Raxoon can start.
type Shell struct {
	ID   string   `json:"id"`   // powershell | pwsh | cmd
	Name string   `json:"name"` // shown in the menu
	Path string   `json:"path"`
	Args []string `json:"-"`
}

// IDs of the known shells.
const (
	PowerShell  = "powershell"
	PowerShell7 = "pwsh"
	Cmd         = "cmd"
)

// ErrUnsupported is returned outside Windows.
var ErrUnsupported = errors.New("Die lokale Konsole gibt es nur unter Windows")

// Env is what shell detection looks at; tests pass a fake.
type Env struct {
	Getenv   func(string) string
	LookPath func(string) (string, error)
	Exists   func(string) bool
}

// SystemEnv is the real environment.
func SystemEnv() Env {
	return Env{
		Getenv:   os.Getenv,
		LookPath: exec.LookPath,
		Exists: func(p string) bool {
			fi, err := os.Stat(p)
			return err == nil && !fi.IsDir()
		},
	}
}

// winJoin joins Windows path parts (also when tests run on Linux).
func winJoin(parts ...string) string {
	for i, p := range parts {
		if i > 0 {
			p = strings.TrimLeft(p, `\/`)
		}
		if i < len(parts)-1 {
			p = strings.TrimRight(p, `\/`)
		}
		parts[i] = p
	}
	return strings.Join(parts, `\`)
}

// first returns the first candidate that exists, else the first one found
// on PATH, else "".
func (e Env) first(candidates []string, onPath string) string {
	for _, c := range candidates {
		if c != "" && e.Exists(c) {
			return c
		}
	}
	if onPath != "" && e.LookPath != nil {
		if p, err := e.LookPath(onPath); err == nil && p != "" {
			return p
		}
	}
	return ""
}

// Detect lists the shells available in env: Windows PowerShell always,
// PowerShell 7 only when installed, the Command Prompt always.
func Detect(e Env) []Shell {
	root := e.Getenv("SystemRoot")
	if root == "" {
		root = e.Getenv("windir")
	}
	if root == "" {
		root = `C:\Windows`
	}
	sys32 := winJoin(root, "System32")

	ps := e.first([]string{winJoin(sys32, `WindowsPowerShell\v1.0\powershell.exe`)}, "powershell.exe")
	// Ohne gefundenen vollständigen Pfad wird die Konsole nicht angeboten: ein bloßer
	// Programmname würde von CreateProcess zuerst im Ordner der EXE gesucht.
	var out []Shell
	if ps != "" {
		out = append(out, Shell{ID: PowerShell, Name: "PowerShell", Path: ps, Args: []string{"-NoLogo"}})
	}

	var pwshDirs []string
	for _, v := range []string{"ProgramFiles", "ProgramW6432"} {
		if d := e.Getenv(v); d != "" {
			pwshDirs = append(pwshDirs, winJoin(d, `PowerShell\7\pwsh.exe`))
		}
	}
	// PATH first: a user who put another pwsh there wants that one.
	pwsh := ""
	if e.LookPath != nil {
		if p, err := e.LookPath("pwsh.exe"); err == nil && p != "" {
			pwsh = p
		}
	}
	if pwsh == "" {
		pwsh = e.first(pwshDirs, "")
	}
	if pwsh != "" {
		out = append(out, Shell{ID: PowerShell7, Name: "PowerShell 7", Path: pwsh, Args: []string{"-NoLogo"}})
	}

	cmd := e.first([]string{e.Getenv("ComSpec"), winJoin(sys32, "cmd.exe")}, "cmd.exe")
	if cmd != "" {
		out = append(out, Shell{ID: Cmd, Name: "Eingabeaufforderung", Path: cmd})
	}
	return out
}

// Available lists the shells on this PC (empty outside Windows).
func Available() []Shell {
	if !supported {
		return nil
	}
	return Detect(SystemEnv())
}

// Proc is a running console behind a pseudo console.
type Proc interface {
	io.Reader // console output; EOF once the console is gone
	io.Writer // keystrokes
	Resize(cols, rows int) error
	// Wait blocks until the program ends and returns its exit code.
	Wait() (int, error)
	// Close ends the program and the pseudo console (safe to call twice).
	Close() error
}

// StartFunc starts sh in dir with a terminal of cols×rows.
type StartFunc func(sh Shell, dir string, cols, rows int) (Proc, error)

// Manager keeps the open local consoles by terminal id.
type Manager struct {
	mu       sync.Mutex
	procs    map[string]Proc
	start    StartFunc
	shells   func() []Shell
	startDir func() string
}

// NewManager uses the real pseudo console and shell list.
func NewManager() *Manager {
	return newManager(startProc, Available, homeDir)
}

func newManager(start StartFunc, shells func() []Shell, dir func() string) *Manager {
	return &Manager{procs: map[string]Proc{}, start: start, shells: shells, startDir: dir}
}

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return ""
}

// Open starts the shell shellID for terminal sid. out receives the console
// output; closed is called once after the last output when the console has
// ended (exit code of the shell, or -1 when it could not be read).
func (m *Manager) Open(sid, shellID string, cols, rows int, out func([]byte), closed func(code int)) error {
	var sh *Shell
	for _, s := range m.shells() {
		if s.ID == shellID {
			s := s
			sh = &s
			break
		}
	}
	if sh == nil {
		if !supported {
			return ErrUnsupported
		}
		return fmt.Errorf("Die Konsole „%s“ ist auf diesem PC nicht vorhanden", shellID)
	}
	if cols <= 0 || rows <= 0 {
		cols, rows = 120, 32
	}
	m.mu.Lock()
	if _, ok := m.procs[sid]; ok {
		m.mu.Unlock()
		return fmt.Errorf("Terminal %s ist schon geöffnet", sid)
	}
	m.mu.Unlock()

	p, err := m.start(*sh, m.startDir(), cols, rows)
	if err != nil {
		return fmt.Errorf("%s ließ sich nicht starten: %w", sh.Name, err)
	}
	m.mu.Lock()
	m.procs[sid] = p
	m.mu.Unlock()

	waited := make(chan int, 1)
	go func() {
		code, err := p.Wait()
		if err != nil {
			code = -1
		}
		// The program is gone: closing the pseudo console ends the output.
		_ = p.Close()
		waited <- code
	}()
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := p.Read(buf)
			if n > 0 {
				out(append([]byte(nil), buf[:n]...))
			}
			if err != nil {
				break
			}
		}
		// Output broke off first (e.g. tab closed): make sure the program ends.
		_ = p.Close()
		code := <-waited
		m.mu.Lock()
		if m.procs[sid] == p {
			delete(m.procs, sid)
		}
		m.mu.Unlock()
		closed(code)
	}()
	return nil
}

func (m *Manager) get(sid string) Proc {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.procs[sid]
}

// Has reports whether sid is an open local console.
func (m *Manager) Has(sid string) bool { return m.get(sid) != nil }

// Write sends keystrokes to terminal sid.
func (m *Manager) Write(sid string, b []byte) error {
	p := m.get(sid)
	if p == nil {
		return fmt.Errorf("Terminal %s ist nicht geöffnet", sid)
	}
	_, err := p.Write(b)
	return err
}

// Resize changes the console size of terminal sid.
func (m *Manager) Resize(sid string, cols, rows int) error {
	p := m.get(sid)
	if p == nil || cols <= 0 || rows <= 0 {
		return nil
	}
	return p.Resize(cols, rows)
}

// Close ends terminal sid (closed is still reported by Open's callback).
func (m *Manager) Close(sid string) {
	if p := m.get(sid); p != nil {
		_ = p.Close()
	}
}

// CloseAll ends every local console (when Raxoon quits or locks).
func (m *Manager) CloseAll() {
	m.mu.Lock()
	ps := make([]Proc, 0, len(m.procs))
	for _, p := range m.procs {
		ps = append(ps, p)
	}
	m.mu.Unlock()
	for _, p := range ps {
		_ = p.Close()
	}
}
