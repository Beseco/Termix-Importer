package localshell

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

var raxoon = peer{PID: 10, Session: 1, Path: `\Device\HarddiskVolume3\Raxoon\Raxoon.exe`}

// fakePipe is Raxoon's end; the helper gets the other end by connect.
type fakePipe struct {
	net.Conn
	far    net.Conn
	pid    chan uint32
	closed chan struct{}
	once   sync.Once
}

func newFakePipe() *fakePipe {
	a, b := net.Pipe()
	return &fakePipe{Conn: a, far: b, pid: make(chan uint32, 1), closed: make(chan struct{})}
}

func (p *fakePipe) Accept() (uint32, error) {
	select {
	case pid := <-p.pid:
		return pid, nil
	case <-p.closed:
		return 0, errors.New("closed")
	}
}

func (p *fakePipe) Close() error {
	p.once.Do(func() { close(p.closed) })
	return p.Conn.Close()
}

type fakeHelper struct {
	who    peer
	exited chan int
	closed chan struct{}
}

func (h *fakeHelper) Peer() (peer, error) { return h.who, nil }
func (h *fakeHelper) Exited() <-chan int  { return h.exited }
func (h *fakeHelper) Close()              { close(h.closed) }

// rig plays Windows: launch starts the helper code against the fake pipe.
type rig struct {
	e      elevator
	pipe   *fakePipe
	helper *fakeHelper
	proc   *fakeProc
	args   []string
	served chan struct{}
	pid    uint32 // process that connects
	quiet  bool   // the helper never connects
}

func newRig() *rig {
	r := &rig{pipe: newFakePipe(), served: make(chan struct{}), pid: 77,
		helper: &fakeHelper{who: peer{PID: 77, Session: 1, Path: raxoon.Path}, exited: make(chan int, 1), closed: make(chan struct{})}}
	r.e = elevator{
		self:   func() (peer, error) { return raxoon, nil },
		listen: func(string) (adminPipe, error) { return r.pipe, nil },
		limits: map[AdminStep]time.Duration{StepConsent: 2 * time.Second, StepStart: 2 * time.Second},
		launch: func(args []string) (helperProc, error) {
			r.args = args
			if r.quiet {
				return r.helper, nil
			}
			_, commit, ok := helperArgs(args[1:])
			if !ok {
				return nil, errors.New("bad args")
			}
			go func() {
				defer close(r.served)
				serve(r.pipe.far, commit, r.console, time.Second, func() { panic("stuck") })
			}()
			r.pipe.pid <- r.pid
			return r.helper, nil
		},
	}
	return r
}

func (r *rig) console(id string, cols, rows int) (Proc, error) {
	if _, ok := find(adminShells(`C:\W\System32`, `C:\P`, func(string) bool { return true }), id); !ok {
		return nil, errors.New("Konsole unbekannt: " + id)
	}
	r.proc = newFakeProc(cols, rows)
	return r.proc, nil
}

func wait(t *testing.T, c <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(3 * time.Second):
		t.Fatal("nicht eingetreten: " + what)
	}
}

func readUntil(t *testing.T, p io.Reader, want string) {
	t.Helper()
	got, buf := "", make([]byte, 4096)
	for !strings.Contains(got, want) {
		n, err := p.Read(buf)
		got += string(buf[:n])
		if err != nil {
			t.Fatalf("%q fehlt in %q: %v", want, got, err)
		}
	}
}

func TestAdminConsole(t *testing.T) {
	r := newRig()
	var steps []AdminStep
	p, err := r.e.start(context.Background(), Shell{ID: Cmd}, 90, 20, func(s AdminStep, d time.Duration) {
		if d <= 0 {
			t.Errorf("Schritt %d ohne Zeitgrenze", s)
		}
		steps = append(steps, s)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || r.proc.size != [2]int{90, 20} {
		t.Fatalf("%v %v", steps, r.proc.size)
	}
	readUntil(t, p, "PS C:")
	go p.Write([]byte("dir\r"))
	readUntil(t, p, "dir\r")
	if err := p.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	go p.Write([]byte("exit 3\r"))
	readUntil(t, p, "bye\r\n")
	if _, err := p.Read(make([]byte, 9)); err != io.EOF {
		t.Fatalf("Ende der Ausgabe: %v", err)
	}
	if code, err := p.Wait(); code != 3 || err != nil {
		t.Fatalf("%d %v", code, err)
	}
	if r.proc.size != [2]int{80, 24} {
		t.Fatal(r.proc.size)
	}
	_ = p.Close()
	wait(t, r.served, "Helfer beendet")
	wait(t, r.helper.closed, "Handle freigegeben")
}

// Large input arrives complete and in order, in several frames.
func TestAdminLargeInput(t *testing.T) {
	r := newRig()
	p, err := r.e.start(context.Background(), Shell{ID: Cmd}, 80, 25, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	go io.Copy(io.Discard, p)
	big := strings.Repeat("0123456789", 20000)
	if n, err := p.Write([]byte(big)); n != len(big) || err != nil {
		t.Fatal(n, err)
	}
	_ = p.Resize(1, 1) // handled after the input
	for i := 0; i < 100; i++ {
		r.proc.mu.Lock()
		got := strings.Join(r.proc.written, "")
		r.proc.mu.Unlock()
		if got == big {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("Eingabe unvollständig")
}

// Closing the tab, and the end of Raxoon, end the console with it.
func TestAdminConsoleEndsWithConnection(t *testing.T) {
	r := newRig()
	p, err := r.e.start(context.Background(), Shell{ID: PowerShell}, 80, 25, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = p.Close()
	wait(t, r.proc.done, "Konsole beendet")
	wait(t, r.served, "Helfer beendet")
	if _, err := p.Wait(); err == nil {
		t.Fatal("abgebrochene Verbindung gilt als normales Ende")
	}
}

func TestAdminCommandLineHasNoSecret(t *testing.T) {
	r := newRig()
	p, err := r.e.start(context.Background(), Shell{ID: Cmd}, 80, 25, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if len(r.args) != 3 || r.args[0] != AdminArg {
		t.Fatal(r.args)
	}
	if strings.Contains(strings.Join(r.args, " "), Cmd) {
		t.Fatal("Konsole steht in der Befehlszeile")
	}
	// Who knows only the command line cannot pass for Raxoon.
	a, b := net.Pipe()
	started := false
	go func() {
		_ = writeFrame(a, frameHello, append(append([]byte(r.args[2])[:secretLen], 0, 80, 0, 25), Cmd...))
	}()
	serve(b, r.args[2], func(string, int, int) (Proc, error) { started = true; return nil, errors.New("x") }, time.Second, func() {})
	if started {
		t.Fatal("falsches Geheimnis angenommen")
	}
}

func TestAdminForeignPeers(t *testing.T) {
	for name, change := range map[string]func(*rig){
		"anderer Prozess":  func(r *rig) { r.pid = 78 },
		"anderes Programm": func(r *rig) { r.helper.who.Path = `\Device\HarddiskVolume3\Temp\Raxoon.exe` },
		"andere Sitzung":   func(r *rig) { r.helper.who.Session = 2 },
	} {
		r := newRig()
		change(r)
		if _, err := r.e.start(context.Background(), Shell{ID: Cmd}, 80, 25, nil); err == nil || !strings.Contains(err.Error(), "fremdes Programm") {
			t.Errorf("%s: %v", name, err)
		}
		wait(t, r.served, "Helfer beendet")
		if r.proc != nil {
			t.Errorf("%s: Konsole gestartet", name)
		}
	}
	for name, p := range map[string]peer{"PID 0": {Session: 1, Path: raxoon.Path}, "Pfad": {PID: 5, Session: 1, Path: `x`}, "Sitzung": {PID: 5, Path: raxoon.Path}} {
		if samePeer(p, peer{Session: 1, Path: raxoon.Path}) {
			t.Errorf("%s angenommen", name)
		}
	}
	if samePeer(peer{PID: 5}, peer{}) {
		t.Error("leerer Pfad angenommen")
	}
	if !samePeer(peer{PID: 5, Session: 1, Path: strings.ToUpper(raxoon.Path)}, peer{Session: 1, Path: raxoon.Path}) {
		t.Error("Groß- und Kleinschreibung des Pfads zählt nicht")
	}
}

func TestAdminUnknownConsole(t *testing.T) {
	for _, id := range []string{"", "bash", `C:\Windows\System32\cmd.exe`, "cmd.exe /c calc", "CMD"} {
		r := newRig()
		if _, err := r.e.start(context.Background(), Shell{ID: id}, 80, 25, nil); err == nil || !strings.Contains(err.Error(), "Konsole unbekannt") {
			t.Errorf("%q: %v", id, err)
		}
		wait(t, r.served, "Helfer beendet")
	}
}

// Fixed folders only: nothing from PATH, and only what exists.
func TestAdminShells(t *testing.T) {
	got := ids(adminShells(`C:\Windows\system32`, `C:\Program Files`, func(p string) bool { return !strings.Contains(p, "pwsh") }))
	want := `powershell=C:\Windows\system32\WindowsPowerShell\v1.0\powershell.exe | cmd=C:\Windows\system32\cmd.exe`
	if got != want {
		t.Fatal(got)
	}
	if got := ids(adminShells("", `C:\Program Files`, func(string) bool { return true })); got != `pwsh=C:\Program Files\PowerShell\7\pwsh.exe` {
		t.Fatal(got)
	}
}

func TestAdminDeclined(t *testing.T) {
	r := newRig()
	r.e.launch = func([]string) (helperProc, error) { return nil, ErrDeclined }
	if _, err := r.e.start(context.Background(), Shell{ID: Cmd}, 80, 25, nil); !errors.Is(err, ErrDeclined) {
		t.Fatal(err)
	}
	wait(t, r.pipe.closed, "Pipe geschlossen")
}

// Unanswered prompt: the time limit or closing the tab ends the wait. If the
// user says yes later, the pipe is gone and the handle is released.
func TestAdminPromptUnanswered(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		r := newRig()
		answer := make(chan struct{})
		r.e.launch = func([]string) (helperProc, error) { <-answer; return r.helper, nil }
		ctx, cancel := context.WithCancel(context.Background())
		if cancelled {
			time.AfterFunc(30*time.Millisecond, cancel)
		} else {
			r.e.limits[StepConsent] = 50 * time.Millisecond
		}
		begin := time.Now()
		_, err := r.e.start(ctx, Shell{ID: Cmd}, 80, 25, nil)
		if cancelled != errors.Is(err, context.Canceled) || err == nil || time.Since(begin) > time.Second {
			t.Fatalf("%v nach %v", err, time.Since(begin))
		}
		wait(t, r.pipe.closed, "Pipe geschlossen")
		close(answer)
		wait(t, r.helper.closed, "später Helfer freigegeben")
		cancel()
	}
}

func TestAdminHelperNeverConnects(t *testing.T) {
	r := newRig()
	r.quiet = true
	r.e.limits[StepStart] = 50 * time.Millisecond
	if _, err := r.e.start(context.Background(), Shell{ID: Cmd}, 80, 25, nil); err == nil || !strings.Contains(err.Error(), "keine Antwort") {
		t.Fatal(err)
	}
	wait(t, r.pipe.closed, "Pipe geschlossen")
	wait(t, r.helper.closed, "Handle freigegeben")

	r = newRig()
	r.quiet = true
	r.helper.exited <- exitNotElevated
	if _, err := r.e.start(context.Background(), Shell{ID: Cmd}, 80, 25, nil); err == nil || !strings.Contains(err.Error(), "keine Administratorrechte") {
		t.Fatal(err)
	}
}

func TestAdminHelperWithoutHello(t *testing.T) {
	_, b := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		serve(b, "", func(string, int, int) (Proc, error) { t.Error("gestartet"); return nil, errors.New("x") }, 50*time.Millisecond, func() {})
	}()
	wait(t, done, "Helfer gibt auf")
}

func TestReadFrameLimit(t *testing.T) {
	if _, _, err := readFrame(strings.NewReader("\x06\xff\xff\xff\xff")); err == nil {
		t.Fatal("4 GB angenommen")
	}
}

func TestHelperArgs(t *testing.T) {
	good := []string{strings.Repeat("ab", 16), strings.Repeat("cd", 32)}
	if _, _, ok := helperArgs(good); !ok {
		t.Fatal("gültige Angaben abgelehnt")
	}
	for _, a := range [][]string{nil, good[:1], {good[0], good[1], "cmd"}, {`..\` + good[0][3:], good[1]}, {strings.ToUpper(good[0]), good[1]}, {good[1], good[0]}} {
		if _, _, ok := helperArgs(a); ok {
			t.Errorf("%q angenommen", a)
		}
	}
	if RunAdminHelper([]string{"cmd"}) != exitUsage {
		t.Error("Helfer läuft mit falschen Angaben")
	}
}

func TestManagerOpenAdmin(t *testing.T) {
	var p *fakeProc
	admin := func(ctx context.Context, sh Shell, cols, rows int, owner uintptr, _ StepFunc) (Proc, error) {
		if owner != 5 {
			t.Error("Fenster fehlt")
		}
		if err := ctx.Err(); err != nil && sh.ID == Cmd {
			return nil, err
		}
		p = newFakeProc(cols, rows)
		return p, nil
	}
	start := func(Shell, string, int, int) (Proc, error) {
		t.Error("ohne Rechte gestartet")
		return nil, errors.New("x")
	}
	m := NewManagerWith([]Shell{{ID: Cmd, Admin: true}, {ID: PowerShell, Admin: true}, {ID: PowerShell7}}, start, admin)
	open := func(ctx context.Context, sid, id string) (chan int, error) {
		closed := make(chan int, 1)
		return closed, m.OpenAdmin(ctx, sid, id, 80, 25, 5, nil, func([]byte) {}, func(c int) { closed <- c })
	}
	bg := context.Background()
	closed, err := open(bg, "a", Cmd)
	if err != nil || !m.Has("a") {
		t.Fatal(err)
	}
	if _, err := open(bg, "a", Cmd); err == nil {
		t.Fatal("zweimal derselbe Tab")
	}
	if _, err := open(bg, "b", PowerShell7); err == nil {
		t.Fatal("PowerShell 7 außerhalb des Programme-Ordners")
	}
	m.CloseAll()
	if c := <-closed; c != 1 || m.Has("a") {
		t.Fatal(c)
	}
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := open(ctx, "c", Cmd); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	// Tab closed while the console was just coming up: it must not stay behind.
	if _, err := open(ctx, "d", PowerShell); !errors.Is(err, context.Canceled) || m.Has("d") || p.closes == 0 {
		t.Fatal(err, p.closes)
	}
}
