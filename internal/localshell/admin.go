package localshell

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// Consoles with administrator rights. Raxoon itself stays without them: it
// starts its own EXE once more through the Windows prompt (UAC), and this
// helper only holds the pseudo console. Both talk through a named pipe:
//
//   - Raxoon creates the pipe (random name, one instance, not reachable over the
//     network). Only administrators may open it, not even Raxoon's own user.
//   - Raxoon accepts exactly the process it has just started.
//   - The helper accepts only a Raxoon running from the same EXE in the same
//     Windows session, and only if it knows the one-time secret: the command
//     line carries just its SHA-256, the secret itself comes through the pipe.
//   - The helper gets the ID of a console, never a path or a command.

// AdminArg is the first argument of the helper mode.
const AdminArg = "admin-konsole"

// ErrDeclined: the user said no to the Windows prompt.
var ErrDeclined = errors.New("Die Windows-Nachfrage wurde abgelehnt")

// AdminStep is what starting an administrator console waits for.
type AdminStep int

const (
	StepConsent AdminStep = iota // the user answers the Windows prompt
	StepStart                    // the helper connects and starts the console
)

// AdminLimits bounds each step. Windows itself withdraws its prompt after two minutes.
var AdminLimits = map[AdminStep]time.Duration{StepConsent: 150 * time.Second, StepStart: 20 * time.Second}

// Exit codes of the helper before it can talk to Raxoon.
const (
	exitUsage       = 2
	exitNotElevated = 3
	exitForeign     = 4
	exitNoPipe      = 5
	exitStuck       = 6
)

func exitText(code int) string {
	switch code {
	case exitNotElevated:
		return "Windows hat keine Administratorrechte vergeben"
	case exitForeign:
		return "Die Sicherheitsprüfung ist fehlgeschlagen. Wurde Raxoon gerade aktualisiert? Dann bitte neu starten"
	}
	return fmt.Sprintf("Der Administrator-Teil von Raxoon wurde sofort beendet (Code %d)", code)
}

// ── Protocol ──────────────────────────────────────────────────────

// A frame is one type byte, the length (4 bytes, big endian) and the payload.
const (
	frameHello  byte = 1 // to helper: secret, cols, rows, shell ID
	frameInput  byte = 2 // to helper
	frameResize byte = 3 // to helper: cols, rows
	frameReady  byte = 4 // from helper: the console runs
	frameError  byte = 5 // from helper: why it does not
	frameOutput byte = 6 // from helper
	frameExit   byte = 7 // from helper: exit code, after the last output
)

const (
	maxFrame  = 64 * 1024
	secretLen = 32
)

func writeFrame(w io.Writer, typ byte, payload []byte) error {
	b := make([]byte, 5, 5+len(payload))
	b[0] = typ
	binary.BigEndian.PutUint32(b[1:], uint32(len(payload)))
	_, err := w.Write(append(b, payload...))
	return err
}

func readFrame(r io.Reader) (byte, []byte, error) {
	var h [5]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[1:])
	if n > maxFrame {
		return 0, nil, errors.New("Nachricht zu lang")
	}
	p := make([]byte, n)
	_, err := io.ReadFull(r, p)
	return h[0], p, err
}

func sizeBytes(cols, rows int) []byte {
	c := func(v int) uint16 { return uint16(min(max(v, 1), 32767)) }
	return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, c(cols)), c(rows))
}

func readSize(b []byte) (cols, rows int) {
	return int(binary.BigEndian.Uint16(b)), int(binary.BigEndian.Uint16(b[2:]))
}

func commitment(secret []byte) string {
	s := sha256.Sum256(secret)
	return hex.EncodeToString(s[:])
}

// ── Consoles ──────────────────────────────────────────────────────

// adminShells are the consoles offered with administrator rights: only from
// folders that need administrator rights to write to, never from PATH or
// environment variables.
func adminShells(system32, programFiles string, exists func(string) bool) []Shell {
	var out []Shell
	add := func(s Shell) {
		if exists(s.Path) {
			out = append(out, s)
		}
	}
	if system32 != "" {
		add(Shell{ID: PowerShell, Name: "PowerShell", Path: winJoin(system32, `WindowsPowerShell\v1.0\powershell.exe`), Args: []string{"-NoLogo"}})
	}
	if programFiles != "" {
		add(Shell{ID: PowerShell7, Name: "PowerShell 7", Path: winJoin(programFiles, `PowerShell\7\pwsh.exe`), Args: []string{"-NoLogo"}})
	}
	if system32 != "" {
		add(Shell{ID: Cmd, Name: "Eingabeaufforderung", Path: winJoin(system32, "cmd.exe")})
	}
	return out
}

func find(list []Shell, id string) (Shell, bool) {
	for _, s := range list {
		if s.ID == id {
			return s, true
		}
	}
	return Shell{}, false
}

// ── Raxoon's side ─────────────────────────────────────────────────

// peer is a process at the other end of the pipe.
type peer struct {
	PID     uint32
	Session uint32
	Path    string // \Device\… form: the same in every logon session
}

// samePeer reports whether got is want (PID 0 in want: any process).
func samePeer(got, want peer) bool {
	return got.PID != 0 && (want.PID == 0 || got.PID == want.PID) && got.Session == want.Session &&
		want.Path != "" && strings.EqualFold(got.Path, want.Path)
}

// adminPipe is Raxoon's end of the pipe. Close ends every pending call.
type adminPipe interface {
	io.ReadWriteCloser
	// Accept waits for the one connection and returns the process behind it.
	Accept() (pid uint32, err error)
}

// helperProc is the helper as Raxoon started it.
type helperProc interface {
	Peer() (peer, error)
	Exited() <-chan int // exit code, once
	Close()             // releases the handle; the helper ends with the pipe
}

// elevator starts helpers; tests replace the parts that need Windows.
type elevator struct {
	self   func() (peer, error)
	listen func(name string) (adminPipe, error)
	launch func(args []string) (helperProc, error) // blocks while Windows asks
	limits map[AdminStep]time.Duration
}

// start opens console sh with administrator rights. It returns as soon as ctx
// ends, even while the Windows prompt is still open: a late helper finds no pipe
// and ends by itself.
func (e elevator) start(ctx context.Context, sh Shell, cols, rows int, onStep func(AdminStep, time.Duration)) (Proc, error) {
	self, err := e.self()
	if err != nil {
		return nil, err
	}
	name, secret := make([]byte, 16), make([]byte, secretLen)
	if _, err := rand.Read(name); err != nil {
		return nil, err
	}
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	pipeName := hex.EncodeToString(name)
	pipe, err := e.listen(pipeName)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			_ = pipe.Close()
		}
	}()

	step := func(s AdminStep) <-chan time.Time {
		if onStep != nil {
			onStep(s, e.limits[s])
		}
		return time.After(e.limits[s])
	}

	type launched struct {
		h   helperProc
		err error
	}
	started := make(chan launched, 1)
	late := step(StepConsent)
	go func() {
		h, err := e.launch([]string{AdminArg, pipeName, commitment(secret)})
		started <- launched{h, err}
	}()
	giveUp := func() {
		go func() {
			if l := <-started; l.h != nil {
				l.h.Close()
			}
		}()
	}
	var helper helperProc
	select {
	case l := <-started:
		if l.err != nil {
			return nil, l.err
		}
		helper = l.h
	case <-ctx.Done():
		giveUp()
		return nil, ctx.Err()
	case <-late:
		giveUp()
		return nil, errors.New("Die Windows-Nachfrage wurde nicht beantwortet")
	}
	type result struct {
		p   Proc
		err error
	}
	connected := make(chan result, 1)
	late = step(StepStart)
	go func() {
		p, err := e.connect(pipe, helper, self, secret, sh.ID, cols, rows)
		connected <- result{p, err}
		close(connected)
	}()
	defer func() {
		go func() { // the check may still be using it
			<-connected
			helper.Close()
		}()
	}()
	finish := func(r result) (Proc, error) {
		ok = r.err == nil
		return r.p, r.err
	}
	select {
	case r := <-connected:
		return finish(r)
	case code := <-helper.Exited():
		// Its last message may still be on the way.
		select {
		case r := <-connected:
			return finish(r)
		case <-time.After(300 * time.Millisecond):
		}
		return nil, errors.New(exitText(code))
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-late:
		return nil, fmt.Errorf("keine Antwort nach %d Sekunden", int(e.limits[StepStart]/time.Second))
	}
}

// connect checks who is at the other end before anything is sent.
func (e elevator) connect(pipe adminPipe, helper helperProc, self peer, secret []byte, id string, cols, rows int) (Proc, error) {
	pid, err := pipe.Accept()
	if err != nil {
		return nil, err
	}
	want, err := helper.Peer()
	if err != nil {
		return nil, fmt.Errorf("Der Administrator-Teil von Raxoon ließ sich nicht prüfen: %w", err)
	}
	if pid != want.PID || !samePeer(want, peer{Session: self.Session, Path: self.Path}) {
		return nil, errors.New("Ein fremdes Programm wollte sich mit der Administrator-Konsole verbinden. Der Start wurde abgebrochen")
	}
	hello := append(append(append([]byte(nil), secret...), sizeBytes(cols, rows)...), id...)
	if err := writeFrame(pipe, frameHello, hello); err != nil {
		return nil, err
	}
	typ, p, err := readFrame(pipe)
	switch {
	case err != nil:
		return nil, fmt.Errorf("Der Administrator-Teil von Raxoon hat die Verbindung beendet: %w", err)
	case typ == frameError:
		return nil, errors.New(string(p))
	case typ != frameReady:
		return nil, errors.New("Unerwartete Antwort des Administrator-Teils von Raxoon")
	}
	return newAdminProc(pipe), nil
}

// adminProc is the console in the helper, seen from Raxoon.
type adminProc struct {
	conn io.ReadWriteCloser
	wmu  sync.Mutex
	out  *io.PipeReader
	done chan struct{}
	code int
	err  error
}

func newAdminProc(conn io.ReadWriteCloser) *adminProc {
	r, w := io.Pipe()
	a := &adminProc{conn: conn, out: r, done: make(chan struct{}), code: -1}
	go func() {
		defer close(a.done)
		defer w.Close()
		for {
			typ, p, err := readFrame(conn)
			switch {
			case err != nil:
				a.err = err
				return
			case typ == frameOutput:
				if _, err := w.Write(p); err != nil {
					a.err = err
					return
				}
			case typ == frameExit && len(p) == 4:
				a.code = int(binary.BigEndian.Uint32(p))
				return
			}
		}
	}()
	return a
}

func (a *adminProc) Read(p []byte) (int, error) { return a.out.Read(p) }

func (a *adminProc) Write(p []byte) (int, error) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	n := 0
	for len(p) > 0 {
		k := min(len(p), maxFrame/2)
		if err := writeFrame(a.conn, frameInput, p[:k]); err != nil {
			return n, err
		}
		n, p = n+k, p[k:]
	}
	return n, nil
}

func (a *adminProc) Resize(cols, rows int) error {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	return writeFrame(a.conn, frameResize, sizeBytes(cols, rows))
}

func (a *adminProc) Wait() (int, error) {
	<-a.done
	return a.code, a.err
}

// Close breaks the pipe; the helper then ends the console and itself.
func (a *adminProc) Close() error {
	_ = a.out.Close()
	return a.conn.Close()
}

// ── The helper's side ─────────────────────────────────────────────

// helperArgs checks the command line of the helper.
func helperArgs(args []string) (pipeName, commit string, ok bool) {
	if len(args) != 2 {
		return "", "", false
	}
	for i, n := range []int{16, sha256.Size} {
		b, err := hex.DecodeString(args[i])
		if err != nil || len(b) != n || hex.EncodeToString(b) != args[i] {
			return "", "", false
		}
	}
	return args[0], args[1], true
}

// serve runs one console for the Raxoon at the other end of conn, which has
// been checked already. It returns when the console has ended or the
// connection is gone. stuck ends the process if the console does not go away.
func serve(conn io.ReadWriteCloser, commit string, start func(id string, cols, rows int) (Proc, error), limit time.Duration, stuck func()) {
	defer conn.Close()
	timer := time.AfterFunc(limit, func() { _ = conn.Close() })
	typ, p, err := readFrame(conn)
	if !timer.Stop() || err != nil {
		return
	}
	if typ != frameHello || len(p) < secretLen+4 ||
		subtle.ConstantTimeCompare([]byte(commitment(p[:secretLen])), []byte(commit)) != 1 {
		return // not the Raxoon that started this helper: no answer
	}
	cols, rows := readSize(p[secretLen:])
	proc, err := start(string(p[secretLen+4:]), cols, rows)
	if err != nil {
		_ = writeFrame(conn, frameError, []byte(err.Error()))
		return
	}
	// Whatever happens from here on: the console does not outlive the connection.
	end := sync.OnceFunc(func() {
		time.AfterFunc(5*time.Second, stuck)
		_ = proc.Close()
	})
	defer end()
	if err := writeFrame(conn, frameReady, nil); err != nil {
		return
	}
	go func() {
		defer end()
		for {
			typ, p, err := readFrame(conn)
			switch {
			case err != nil:
				return
			case typ == frameInput:
				if _, err := proc.Write(p); err != nil {
					return
				}
			case typ == frameResize && len(p) == 4:
				_ = proc.Resize(readSize(p))
			default:
				return
			}
		}
	}()
	code := make(chan int, 1)
	go func() {
		c, err := proc.Wait()
		if err != nil {
			c = 1
		}
		end() // ends the output
		code <- c
	}()
	buf := make([]byte, maxFrame/2)
	for {
		n, err := proc.Read(buf)
		if n > 0 && writeFrame(conn, frameOutput, buf[:n]) != nil {
			go end() // keep reading: closing may wait for the output to drain
		}
		if err != nil {
			break
		}
	}
	end()
	_ = writeFrame(conn, frameExit, binary.BigEndian.AppendUint32(nil, uint32(<-code)))
}
