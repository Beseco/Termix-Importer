package sshterm

import (
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Use runs use on a standing connection as step s with its time limit. If it
// takes too long or cfg.Ctx ends, the connection is closed.
func (c *Conn) Use(cfg Config, s Step, addr string, use func(*Conn) error) error {
	g := newGuard(cfg)
	g.add(closerFunc(c.Close))
	g.enter(s, addr)
	err := use(c)
	if why := g.stop(); why != nil {
		return why
	}
	return err
}

type closerFunc func()

func (f closerFunc) Close() error { f(); return nil }

// Output runs a command without a terminal, passes input and returns at most
// max bytes of what it prints. The exit status does not matter: the caller
// judges the output. It has no time limit of its own – call it in DialWith or Use.
func (c *Conn) Output(command, input string, max int) (string, error) {
	sess, err := c.Client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	out := &limitedBuffer{max: max}
	sess.Stdin = strings.NewReader(input)
	sess.Stdout = out
	err = sess.Run(command)
	var exit *ssh.ExitError
	var gone *ssh.ExitMissingError
	if errors.As(err, &exit) || errors.As(err, &gone) && out.b.Len() > 0 { // without any output the connection broke
		err = nil
	}
	return out.b.String(), err
}

// limitedBuffer keeps the first max bytes and swallows the rest.
type limitedBuffer struct {
	b   strings.Builder
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if free := l.max - l.b.Len(); free > 0 {
		l.b.Write(p[:min(free, len(p))])
	}
	return len(p), nil
}
