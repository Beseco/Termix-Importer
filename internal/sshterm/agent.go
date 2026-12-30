package sshterm

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// The way to the SSH agent (Bitwarden, Windows OpenSSH).
//
// Todo #2582: agent.NewClient keeps a read running in the background when the
// connection has a Close method. Windows runs only one operation at a time on a
// pipe opened without FILE_FLAG_OVERLAPPED: the request to sign then waited for
// that read and reached Bitwarden only when "Abbrechen" ended it. Therefore the
// pipe is opened overlapped (openPipe), and the client only gets to see Read and
// Write, so it reads only after it has written.

// openAgent connects to the SSH agent: the Windows pipe, or (for tests and
// Unix) a socket path. Replaced in tests.
var openAgent = func(pipe string) (io.ReadWriteCloser, error) {
	if strings.HasPrefix(pipe, `\\`) {
		return openPipe(pipe)
	}
	return net.DialTimeout("unix", pipe, 3*time.Second)
}

// agentLink is the connection of one attempt to the agent. Every request to
// sign gets a fresh one; Close ends a call that is still waiting.
type agentLink struct {
	pipe string
	note func(string) // for the log; never keys or signatures

	mu     sync.Mutex
	conn   io.ReadWriteCloser
	closed bool
}

// open replaces the connection by a fresh one.
func (l *agentLink) open() error {
	l.mu.Lock()
	old := l.conn
	l.conn = nil
	l.mu.Unlock()
	if old != nil {
		old.Close()
	}
	c, err := openAgent(l.pipe)
	if err != nil {
		return errAgentMissing
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed { // the attempt has ended meanwhile
		c.Close()
		return os.ErrClosed
	}
	l.conn = c
	return nil
}

func (l *agentLink) Close() error {
	l.mu.Lock()
	c := l.conn
	l.conn, l.closed = nil, true
	l.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.Close()
}

func (l *agentLink) current() (io.ReadWriteCloser, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.conn == nil {
		return nil, os.ErrClosed
	}
	return l.conn, nil
}

func (l *agentLink) Read(p []byte) (int, error) {
	c, err := l.current()
	if err != nil {
		return 0, err
	}
	return c.Read(p)
}

// Write passes on one whole request (agent.NewClient writes each in one piece).
func (l *agentLink) Write(p []byte) (int, error) {
	c, err := l.current()
	if err != nil {
		return 0, err
	}
	n, err := c.Write(p)
	if err == nil {
		l.note(fmt.Sprintf("Anfrage vollständig gesendet (%d Bytes)", n))
	}
	return n, err
}

// client speaks the agent protocol over the link, one request at a time.
// Close stays hidden on purpose, see above.
func (l *agentLink) client() agent.ExtendedAgent {
	return agent.NewClient(struct{ io.ReadWriter }{l})
}

// agentTurn lets only one request to sign at a time ask the user: Bitwarden
// shows its questions one after the other, but the time for all of them runs
// from the start.
var agentTurn = make(chan struct{}, 1)

// agentSigner signs with a key of the agent. Bitwarden may ask the user first,
// so signing is a step of its own.
type agentSigner struct {
	ssh.AlgorithmSigner
	g    *guard
	link *agentLink
	addr string
	fail *error // why signing failed (refused in Bitwarden)
}

func (s agentSigner) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	return s.sign(func() (*ssh.Signature, error) { return s.AlgorithmSigner.Sign(rand, data) })
}

func (s agentSigner) SignWithAlgorithm(rand io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	return s.sign(func() (*ssh.Signature, error) { return s.AlgorithmSigner.SignWithAlgorithm(rand, data, algorithm) })
}

func (s agentSigner) sign(f func() (*ssh.Signature, error)) (sig *ssh.Signature, err error) {
	defer func() {
		if err != nil {
			*s.fail = err
		}
	}()
	select {
	case agentTurn <- struct{}{}:
	default:
		s.g.enter(StepAgentTurn, s.addr)
		select {
		case agentTurn <- struct{}{}:
		case <-s.g.dead:
			return nil, s.g.err(errors.New("abgebrochen"))
		}
	}
	defer func() { <-agentTurn }()

	s.g.enter(StepAgentSign, s.addr)
	start := time.Now()
	sig, err = await(s.g, func() (*ssh.Signature, error) {
		if err := s.link.open(); err != nil {
			return nil, err
		}
		if c, err := s.link.current(); err == nil {
			// Raxoon is in front now and may pass that on, so that Bitwarden can show its window.
			if who := letForward(c); who != "" {
				s.link.note(who)
			}
		}
		return f()
	}, nil)
	took := time.Since(start).Round(time.Millisecond)
	var e *Error
	switch {
	case errors.As(err, &e): // time limit or cancelled
		s.link.note(fmt.Sprintf("Signieren nach %v beendet, ohne Antwort (%s)", took, e.Code))
		go s.link.Close() //nolint:errcheck
		return nil, err
	case err != nil:
		s.link.note(fmt.Sprintf("Signieren nach %v fehlgeschlagen oder abgelehnt: %v", took, err))
		return nil, err
	}
	s.link.note(fmt.Sprintf("Signatur nach %v erhalten", took))
	s.g.enter(StepLogin, s.addr)
	return sig, nil
}
