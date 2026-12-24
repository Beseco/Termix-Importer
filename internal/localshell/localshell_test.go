package localshell

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func fakeEnv(vars map[string]string, files []string, path map[string]string) Env {
	have := map[string]bool{}
	for _, f := range files {
		have[strings.ToLower(f)] = true
	}
	return Env{
		Getenv: func(k string) string { return vars[k] },
		LookPath: func(name string) (string, error) {
			if p, ok := path[name]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		},
		Exists: func(p string) bool { return have[strings.ToLower(p)] },
	}
}

func ids(sh []Shell) string {
	var s []string
	for _, x := range sh {
		s = append(s, x.ID+"="+x.Path)
	}
	return strings.Join(s, " | ")
}

func TestDetectWithoutPowerShell7(t *testing.T) {
	env := fakeEnv(map[string]string{
		"SystemRoot":   `C:\Windows`,
		"ComSpec":      `C:\Windows\system32\cmd.exe`,
		"ProgramFiles": `C:\Program Files`,
	}, []string{
		`C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
		`C:\Windows\system32\cmd.exe`,
	}, nil)
	got := ids(Detect(env))
	want := `powershell=C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe | cmd=C:\Windows\system32\cmd.exe`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestDetectPowerShell7FromProgramFiles(t *testing.T) {
	env := fakeEnv(map[string]string{
		"SystemRoot":   `D:\Win`,
		"ProgramFiles": `C:\Program Files\`,
	}, []string{`C:\Program Files\PowerShell\7\pwsh.exe`}, nil)
	sh := Detect(env)
	// PowerShell 5 und cmd nicht gefunden: nicht mit bloßem Namen anbieten
	if len(sh) != 1 || sh[0].ID != PowerShell7 || sh[0].Path != `C:\Program Files\PowerShell\7\pwsh.exe` {
		t.Fatalf("got %s", ids(sh))
	}
	if sh[0].Name != "PowerShell 7" {
		t.Fatalf("names: %+v", sh)
	}
}

func TestDetectNothingFoundOffersNothing(t *testing.T) {
	if sh := Detect(fakeEnv(map[string]string{}, nil, nil)); len(sh) != 0 {
		t.Fatalf("bare names must not be offered: %s", ids(sh))
	}
}

func TestDetectPowerShell7OnPathWins(t *testing.T) {
	env := fakeEnv(map[string]string{"ProgramFiles": `C:\Program Files`, "ProgramW6432": `C:\Program Files`},
		[]string{`C:\Program Files\PowerShell\7\pwsh.exe`},
		map[string]string{"pwsh.exe": `C:\Tools\pwsh\pwsh.exe`, "powershell.exe": `C:\X\powershell.exe`})
	got := ids(Detect(env))
	want := `powershell=C:\X\powershell.exe | pwsh=C:\Tools\pwsh\pwsh.exe`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestDetectComSpecMissingFallsBackToSystem32(t *testing.T) {
	env := fakeEnv(map[string]string{"windir": `C:\Windows`, "ComSpec": `C:\gone\cmd.exe`},
		[]string{`C:\Windows\System32\cmd.exe`}, nil)
	sh := Detect(env)
	if sh[len(sh)-1].Path != `C:\Windows\System32\cmd.exe` {
		t.Fatalf("got %s", ids(sh))
	}
}

func TestAvailableOutsideWindows(t *testing.T) {
	if !supported && Available() != nil {
		t.Fatal("outside Windows there are no local shells")
	}
}

// fakeProc behaves like a console: Write echoes, "exit N\r" ends with code N.
type fakeProc struct {
	mu      sync.Mutex
	out     chan []byte
	done    chan struct{}
	code    int
	once    sync.Once
	closes  int
	size    [2]int
	written []string
}

func newFakeProc(cols, rows int) *fakeProc {
	f := &fakeProc{out: make(chan []byte, 16), done: make(chan struct{}), size: [2]int{cols, rows}}
	f.out <- []byte("PS C:\\Users\\test> ")
	return f
}

func (f *fakeProc) Read(p []byte) (int, error) {
	select {
	case b := <-f.out:
		return copy(p, b), nil
	case <-f.done:
		select { // drain what is left before EOF
		case b := <-f.out:
			return copy(p, b), nil
		default:
			return 0, io.EOF
		}
	}
}

func (f *fakeProc) Write(p []byte) (int, error) {
	f.mu.Lock()
	f.written = append(f.written, string(p))
	f.mu.Unlock()
	s := string(p)
	if strings.HasPrefix(s, "exit ") {
		var code int
		for _, r := range strings.TrimSpace(strings.TrimPrefix(s, "exit ")) {
			code = code*10 + int(r-'0')
		}
		f.out <- []byte("bye\r\n")
		f.end(code)
		return len(p), nil
	}
	f.out <- p
	return len(p), nil
}

func (f *fakeProc) end(code int) {
	f.once.Do(func() {
		f.mu.Lock()
		f.code = code
		f.mu.Unlock()
		close(f.done)
	})
}

func (f *fakeProc) Resize(cols, rows int) error {
	f.mu.Lock()
	f.size = [2]int{cols, rows}
	f.mu.Unlock()
	return nil
}

func (f *fakeProc) Wait() (int, error) {
	<-f.done
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.code, nil
}

func (f *fakeProc) Close() error {
	f.mu.Lock()
	f.closes++
	f.mu.Unlock()
	f.end(1) // like TerminateProcess
	return nil
}

type harness struct {
	m       *Manager
	mu      sync.Mutex
	started []struct {
		sh         Shell
		dir        string
		cols, rows int
	}
	procs  []*fakeProc
	output strings.Builder
	closed chan int
}

func newHarness() *harness {
	h := &harness{closed: make(chan int, 4)}
	shells := func() []Shell {
		return []Shell{{ID: PowerShell, Name: "PowerShell", Path: "powershell.exe"}, {ID: Cmd, Name: "Eingabeaufforderung", Path: "cmd.exe"}}
	}
	h.m = newManager(func(sh Shell, dir string, cols, rows int) (Proc, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.started = append(h.started, struct {
			sh         Shell
			dir        string
			cols, rows int
		}{sh, dir, cols, rows})
		p := newFakeProc(cols, rows)
		h.procs = append(h.procs, p)
		return p, nil
	}, shells, func() string { return `C:\Users\test` })
	return h
}

func (h *harness) open(t *testing.T, sid, shell string, cols, rows int) {
	t.Helper()
	err := h.m.Open(sid, shell, cols, rows, func(b []byte) {
		h.mu.Lock()
		h.output.Write(b)
		h.mu.Unlock()
	}, func(code int) { h.closed <- code })
	if err != nil {
		t.Fatal(err)
	}
}

func (h *harness) waitClosed(t *testing.T) int {
	t.Helper()
	select {
	case c := <-h.closed:
		return c
	case <-time.After(2 * time.Second):
		t.Fatal("closed was not reported")
		return 0
	}
}

func (h *harness) text() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.output.String()
}

func TestSessionExitReportsCodeAfterLastOutput(t *testing.T) {
	h := newHarness()
	h.open(t, "t1", PowerShell, 100, 30)
	if s := h.started[0]; s.dir != `C:\Users\test` || s.cols != 100 || s.rows != 30 || s.sh.Path != "powershell.exe" {
		t.Fatalf("started with %+v", s)
	}
	if err := h.m.Write("t1", []byte("dir\r")); err != nil {
		t.Fatal(err)
	}
	if err := h.m.Resize("t1", 80, 24); err != nil {
		t.Fatal(err)
	}
	if err := h.m.Write("t1", []byte("exit 3\r")); err != nil {
		t.Fatal(err)
	}
	if code := h.waitClosed(t); code != 3 {
		t.Fatalf("exit code %d", code)
	}
	if got := h.text(); !strings.HasSuffix(got, "bye\r\n") || !strings.Contains(got, "dir\r") {
		t.Fatalf("output %q", got)
	}
	p := h.procs[0]
	if p.size != [2]int{80, 24} {
		t.Fatalf("size %v", p.size)
	}
	if p.closes == 0 {
		t.Fatal("pseudo console was not closed after the shell ended")
	}
	if h.m.Has("t1") {
		t.Fatal("ended session is still listed")
	}
	if err := h.m.Write("t1", []byte("x")); err == nil {
		t.Fatal("write to an ended session must fail")
	}
}

func TestCloseEndsSession(t *testing.T) {
	h := newHarness()
	h.open(t, "a", Cmd, 0, 0)
	h.open(t, "b", PowerShell, 80, 25)
	if s := h.started[0]; s.cols != 120 || s.rows != 32 {
		t.Fatalf("default size %+v", s)
	}
	h.m.Close("a")
	h.waitClosed(t)
	if h.m.Has("a") || !h.m.Has("b") {
		t.Fatal("only a should be gone")
	}
	h.m.CloseAll()
	h.waitClosed(t)
	if h.m.Has("b") {
		t.Fatal("CloseAll left b open")
	}
	h.m.Close("a") // closing again does nothing
}

func TestOpenErrors(t *testing.T) {
	h := newHarness()
	if err := h.m.Open("x", PowerShell7, 80, 25, func([]byte) {}, func(int) {}); err == nil {
		t.Fatal("unknown shell must fail")
	} else if supported && !strings.Contains(err.Error(), "nicht vorhanden") {
		t.Fatal(err)
	}
	h.open(t, "x", Cmd, 80, 25)
	if err := h.m.Open("x", Cmd, 80, 25, func([]byte) {}, func(int) {}); err == nil {
		t.Fatal("same terminal twice must fail")
	}
	h.m.CloseAll()
	h.waitClosed(t)

	m := newManager(func(Shell, string, int, int) (Proc, error) { return nil, errors.New("Zugriff verweigert") },
		func() []Shell { return []Shell{{ID: Cmd, Name: "Eingabeaufforderung"}} }, func() string { return "" })
	err := m.Open("y", Cmd, 80, 25, func([]byte) {}, func(int) { t.Error("closed after failed start") })
	if err == nil || !strings.Contains(err.Error(), "Eingabeaufforderung ließ sich nicht starten") {
		t.Fatalf("got %v", err)
	}
	if m.Has("y") {
		t.Fatal("failed start is listed")
	}
}

func TestRealManagerOutsideWindows(t *testing.T) {
	if supported {
		t.Skip("Windows")
	}
	err := NewManager().Open("z", PowerShell, 80, 25, func([]byte) {}, func(int) {})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
}

func TestWinJoin(t *testing.T) {
	if got := winJoin(`C:\Program Files\`, `\PowerShell\7\pwsh.exe`); got != `C:\Program Files\PowerShell\7\pwsh.exe` {
		t.Fatal(got)
	}
}
