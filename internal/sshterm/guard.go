package sshterm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Step is one part of building a connection. Each has a time limit of its own:
// a connection never waits forever, and the log can say what it was waiting for.
type Step string

const (
	StepConnect   Step = "connect"    // TCP connection to the server
	StepHandshake Step = "handshake"  // SSH greeting and host key
	StepLogin     Step = "login"      // the server checks the login
	StepAgentList Step = "agent-list" // the SSH agent (Bitwarden) lists its keys
	StepAgentSign Step = "agent-sign" // the user confirms the use of the key in Bitwarden
	StepShell     Step = "shell"      // the server opens the console
	StepFiles     Step = "files"      // the server opens the file transfer
	StepState     Step = "state"      // the server answers the query of its state
	StepVNCHello  Step = "vnc-hello"  // a VNC server says which version and logins it offers
	StepVNCLogin  Step = "vnc-login"  // a VNC server checks the password
	StepVNCScreen Step = "vnc-screen" // a VNC server announces its screen
)

const (
	CodeTimeout   = "timeout"   // no answer within the time limit
	CodeCancelled = "cancelled" // the user closed or cancelled the tab
)

// Limits are the longest waits per step.
type Limits map[Step]time.Duration

// DefaultLimits: 20 s for answers of the server. Checking a login may take a
// little longer (slow directory service), unlocking and confirming in
// Bitwarden is done by a human.
var DefaultLimits = Limits{
	StepConnect: 20 * time.Second, StepHandshake: 20 * time.Second, StepLogin: 30 * time.Second,
	StepAgentList: 30 * time.Second, StepAgentSign: 60 * time.Second,
	StepShell: 20 * time.Second, StepFiles: 20 * time.Second, StepState: 20 * time.Second,
	StepVNCHello: 20 * time.Second, StepVNCLogin: 30 * time.Second, StepVNCScreen: 20 * time.Second,
}

// optionalAgentWait is how long an agent may take that is only tried in passing.
const optionalAgentWait = 5 * time.Second

func (c Config) limit(s Step) time.Duration {
	if d := c.Limits[s]; d > 0 {
		return d
	}
	return DefaultLimits[s]
}

// guard watches one connection attempt. When a step takes too long or the
// attempt is cancelled, everything opened so far is closed, which ends any
// call still waiting for it; err then names the step instead of the closed socket.
type guard struct {
	cfg  Config
	dead chan struct{} // closed when the attempt was ended

	mu      sync.Mutex
	timer   *time.Timer
	gen     int
	step    Step
	addr    string
	closers []io.Closer
	reason  *Error
	stopped bool
	unhook  func() bool
}

func newGuard(cfg Config) *guard {
	g := &guard{cfg: cfg, dead: make(chan struct{})}
	ctx := cfg.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	g.unhook = context.AfterFunc(ctx, func() {
		g.end(-1, &Error{Code: CodeCancelled, Message: "Verbindung abgebrochen"})
	})
	return g
}

// enter starts a step at addr and its time limit.
func (g *guard) enter(s Step, addr string) {
	d := g.cfg.limit(s)
	g.mu.Lock()
	if g.stopped || g.reason != nil {
		g.mu.Unlock()
		return
	}
	if g.timer != nil {
		g.timer.Stop()
	}
	g.gen++
	gen := g.gen
	g.step, g.addr = s, addr
	g.timer = time.AfterFunc(d, func() { g.end(gen, timeoutError(s, addr, d)) })
	g.mu.Unlock()
	if g.cfg.OnStep != nil {
		g.cfg.OnStep(s, addr, d)
	}
}

// end closes everything. gen is the step the time limit belongs to (-1: any).
func (g *guard) end(gen int, why *Error) {
	g.mu.Lock()
	if g.stopped || g.reason != nil || gen >= 0 && gen != g.gen {
		g.mu.Unlock()
		return
	}
	g.reason = why
	cs := g.closers
	g.closers = nil
	close(g.dead)
	g.mu.Unlock()
	for i := len(cs) - 1; i >= 0; i-- {
		go cs[i].Close() //nolint:errcheck // must never block the others
	}
}

// add registers something to close when the attempt ends early.
func (g *guard) add(c io.Closer) {
	g.mu.Lock()
	ended := g.reason != nil
	if !ended {
		g.closers = append(g.closers, c)
	}
	g.mu.Unlock()
	if ended {
		c.Close()
	}
}

// stop ends the watch: the connection stands or has failed by itself.
// It returns the reason if the guard was faster.
func (g *guard) stop() *Error {
	g.unhook()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopped = true
	if g.timer != nil {
		g.timer.Stop()
	}
	return g.reason
}

// err replaces the follow-up error of a closed connection by the real reason.
func (g *guard) err(err error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.reason != nil {
		e := *g.reason
		return &e
	}
	return err
}

// await runs f, which cannot be interrupted itself, but waits no longer than
// the guard allows. A result that comes too late goes to late.
func await[T any](g *guard, f func() (T, error), late func(T)) (T, error) {
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := f()
		ch <- result{v, err}
	}()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-g.dead:
		go func() {
			if r := <-ch; r.err == nil && late != nil {
				late(r.v)
			}
		}()
		var zero T
		return zero, g.err(errors.New("abgebrochen"))
	}
}

func timeoutError(s Step, addr string, d time.Duration) *Error {
	sec := fmt.Sprintf("%d Sekunden", max(1, int(d.Round(time.Second)/time.Second)))
	e := &Error{Code: CodeTimeout}
	switch s {
	case StepConnect:
		e.Message = addr + " antwortet nicht (" + sec + " gewartet). Ist der Server eingeschaltet und aus diesem Netz erreichbar?"
	case StepHandshake:
		e.Message = addr + " nimmt die Verbindung an, meldet sich dann aber nicht (" + sec + " gewartet). Läuft dort wirklich SSH?"
	case StepLogin, StepVNCLogin:
		e.Message = addr + " hat die Anmeldung nicht beantwortet (" + sec + " gewartet)."
	case StepAgentList:
		e.Code = CodeAgentLocked
		e.Message = "Der SSH-Agent (z. B. Bitwarden) hat " + sec + " lang nicht geantwortet. Vermutlich ist Bitwarden gesperrt und wartet auf das Entsperren. Bitte Bitwarden öffnen, entsperren und nochmal versuchen."
	case StepAgentSign:
		e.Code = CodeAgentLocked
		e.Message = "Die Verwendung des SSH-Schlüssels wurde nicht bestätigt (" + sec + " gewartet). Bitwarden fragt dafür in einem eigenen Fenster nach, das hinter Raxoon liegen kann."
	case StepShell:
		e.Message = "Die Anmeldung an " + addr + " hat geklappt, der Server öffnet aber keine Konsole (" + sec + " gewartet)."
	case StepFiles:
		e.Message = "Die Anmeldung an " + addr + " hat geklappt, der Server startet aber die Dateiübertragung nicht (" + sec + " gewartet)."
	case StepState:
		e.Message = "Die Anmeldung an " + addr + " hat geklappt, der Server beantwortet die Abfrage aber nicht (" + sec + " gewartet)."
	case StepVNCHello:
		e.Message = addr + " nimmt die Verbindung an, meldet sich dann aber nicht (" + sec + " gewartet). Läuft dort wirklich VNC?"
	case StepVNCScreen:
		e.Message = "Die Anmeldung an " + addr + " hat geklappt, der Server schickt aber kein Bild (" + sec + " gewartet). Wartet dort jemand auf die Zustimmung zur Verbindung?"
	default:
		e.Message = addr + " antwortet nicht (" + sec + " gewartet)."
	}
	return e
}

// dialError names a server that cannot be reached.
func dialError(addr string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return &Error{Code: CodeTimeout, Message: addr + " antwortet nicht. Ist der Server eingeschaltet und aus diesem Netz erreichbar?"}
	}
	return fmt.Errorf("%s nicht erreichbar: %w", addr, err)
}

// tooManyAttempts: the server hung up after refusing every login it was offered.
func tooManyAttempts(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "too many authentication failures")
}

// agentSigner signs with a key of the agent. Bitwarden may ask the user first,
// so signing is a step of its own.
type agentSigner struct {
	ssh.AlgorithmSigner
	g    *guard
	addr string
	fail *error // why signing failed (refused in Bitwarden)
}

func (s agentSigner) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	return s.sign(func() (*ssh.Signature, error) { return s.AlgorithmSigner.Sign(rand, data) })
}

func (s agentSigner) SignWithAlgorithm(rand io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	return s.sign(func() (*ssh.Signature, error) { return s.AlgorithmSigner.SignWithAlgorithm(rand, data, algorithm) })
}

func (s agentSigner) sign(f func() (*ssh.Signature, error)) (*ssh.Signature, error) {
	s.g.enter(StepAgentSign, s.addr)
	sig, err := await(s.g, f, nil)
	if err != nil {
		*s.fail = err
		return nil, err
	}
	s.g.enter(StepLogin, s.addr)
	return sig, nil
}
