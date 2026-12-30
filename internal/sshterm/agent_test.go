package sshterm

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// A program of its own plays Bitwarden: it lists its key at once, says when a
// request to sign has arrived completely, and answers when it is told to. As in
// Bitwarden the question stays open when the other side has gone. Under Windows
// it sits behind a real pipe (tools/test-bitwarden.sh runs this in Wine).

// TestAgentProcess is that program.
func TestAgentProcess(t *testing.T) {
	at := os.Getenv("RAXOON_TEST_AGENT")
	if at == "" {
		return // started by startAskingAgent only
	}
	seed, err := hex.DecodeString(os.Getenv("RAXOON_TEST_AGENT_SEED"))
	if err != nil {
		t.Fatal(err)
	}
	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{PrivateKey: ed25519.NewKeyFromSeed(seed)}); err != nil {
		t.Fatal(err)
	}
	accept, err := listenAgent(at)
	if err != nil {
		t.Fatal(err)
	}
	a := &askingAgent{Agent: kr, open: map[string]chan bool{}}
	go func() {
		for {
			c, err := accept()
			if err != nil {
				fmt.Println("fehler", err)
				return
			}
			go func() { defer c.Close(); agent.ServeAgent(a, c) }()
		}
	}()
	fmt.Println("bereit")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		n, answer, _ := strings.Cut(strings.TrimSpace(in.Text()), " ")
		a.mu.Lock()
		if ch := a.open[n]; ch != nil {
			ch <- answer == "ja"
			delete(a.open, n)
		}
		a.mu.Unlock()
	}
	os.Exit(0)
}

type askingAgent struct {
	agent.Agent
	mu   sync.Mutex
	n    int
	open map[string]chan bool
}

func (a *askingAgent) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	a.mu.Lock()
	a.n++
	ch := make(chan bool, 1)
	a.open[fmt.Sprint(a.n)] = ch
	fmt.Println("frage", a.n)
	a.mu.Unlock()
	if !<-ch {
		return nil, errors.New("abgelehnt")
	}
	return a.Agent.Sign(key, data)
}

type agentProcess struct {
	t     *testing.T
	pipe  string
	in    io.Writer
	lines chan string
	asked int
}

func startAskingAgent(t *testing.T) *agentProcess {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := &agentProcess{t: t, pipe: agentAddress(t), lines: make(chan string, 20)}
	cmd := exec.Command(exe, "-test.run=^TestAgentProcess$")
	cmd.Env = append(os.Environ(), "RAXOON_TEST_AGENT="+p.pipe, "RAXOON_TEST_AGENT_SEED="+hex.EncodeToString(clientPriv.Seed()))
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); cmd.Process.Kill(); cmd.Wait() })
	p.in = in
	go func() {
		s := bufio.NewScanner(out)
		for s.Scan() {
			p.lines <- strings.TrimSpace(s.Text())
		}
	}()
	select {
	case l := <-p.lines:
		if l != "bereit" {
			t.Fatal(l)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Der nachgebaute Agent startet nicht")
	}
	return p
}

// question waits for the next request to sign and returns its number.
func (p *agentProcess) question() string {
	p.t.Helper()
	p.asked++
	want := fmt.Sprint(p.asked)
	select {
	case l := <-p.lines:
		if l != "frage "+want {
			p.t.Fatalf("Frage %s erwartet, kam: %s", want, l)
		}
	case <-time.After(5 * time.Second):
		p.t.Fatalf("Frage %s kommt nicht an, während Raxoon wartet", want)
	}
	return want
}

func (p *agentProcess) noQuestion(d time.Duration) {
	p.t.Helper()
	select {
	case l := <-p.lines:
		p.t.Fatalf("unerwartet: %s", l)
	case <-time.After(d):
	}
}

func (p *agentProcess) answer(n, yesNo string) { fmt.Fprintln(p.in, n, yesNo) }

// try runs f and hands over its result.
func try(f func() error) chan error {
	ch := make(chan error, 1)
	go func() { ch <- f() }()
	return ch
}

func within(t *testing.T, ch chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("Verbindungsaufbau hängt")
		return nil
	}
}

func waiting(t *testing.T, ch chan error, d time.Duration) {
	t.Helper()
	select {
	case err := <-ch:
		t.Fatalf("wartet nicht auf die Zustimmung: %v", err)
	case <-time.After(d):
	}
}

// Todo #2582: the question must arrive while Raxoon waits, not after "Abbrechen".
func TestAskingAgent(t *testing.T) {
	p := startAskingAgent(t)
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	cfg.AgentPipe = p.pipe
	tgt := Target{Address: host, Port: port, User: "deploy", NeedAgent: true, TrustKey: ssh.FingerprintSHA256(hk.PublicKey())}
	shell := func(cfg Config, tgt Target) func() error {
		return func() error {
			s, err := Connect(cfg, tgt, func([]byte) {}, func(error) {})
			if err == nil {
				s.Close()
			}
			return err
		}
	}
	code := func(err error) string {
		var e *Error
		if errors.As(err, &e) {
			return e.Code
		}
		return fmt.Sprint(err)
	}

	// "Autorisieren" after a while: connected.
	r := try(shell(cfg, tgt))
	n := p.question()
	waiting(t, r, time.Second)
	p.answer(n, "ja")
	if err := within(t, r); err != nil {
		t.Fatalf("nach Zustimmung: %v", err)
	}

	// "Ablehnen".
	r = try(shell(cfg, tgt))
	p.answer(p.question(), "nein")
	if err := within(t, r); code(err) != CodeAgentRejected {
		t.Fatalf("nach Ablehnung: %v", err)
	}

	// "Abbrechen": over at once, the next attempt works although the old question is still open.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := cfg
	c.Ctx = ctx
	r = try(shell(c, tgt))
	old := p.question()
	waiting(t, r, 300*time.Millisecond)
	cancel()
	start := time.Now()
	if err := within(t, r); code(err) != CodeCancelled || time.Since(start) > 2*time.Second {
		t.Fatalf("Abbrechen nach %v: %v", time.Since(start), err)
	}
	p.noQuestion(300 * time.Millisecond) // nothing slips through when the pipe is closed
	r = try(shell(cfg, tgt))
	p.answer(p.question(), "ja")
	if err := within(t, r); err != nil {
		t.Fatalf("nächster Versuch: %v", err)
	}
	p.answer(old, "ja") // too late, must not harm anything

	// Through a jump host: one question per server, one after the other.
	jaddr, _ := testServer(t)
	jh, jp := split(jaddr)
	jump := tgt
	jump.TrustKey = ""
	jump.Jumps = []Hop{{Name: "sprung", Address: jh, Port: jp, User: "deploy", NeedAgent: true}}
	c = cfg
	c.KnownHostsFile = cfgFor(t).KnownHostsFile
	for range 2 { // trust both servers first
		var e *Error
		r = try(shell(c, jump))
		select {
		case err := <-r:
			if !errors.As(err, &e) || e.Code != CodeHostUnknown {
				t.Fatalf("Sprung-Host: %v", err)
			}
			jump.TrustKey = e.Fingerprint
			continue
		case l := <-p.lines:
			p.asked++
			p.answer(strings.TrimPrefix(l, "frage "), "ja")
		}
		if err := within(t, r); !errors.As(err, &e) || e.Code != CodeHostUnknown {
			t.Fatalf("Ziel: %v", err)
		}
		jump.TrustKey = e.Fingerprint
	}
	r = try(shell(c, jump))
	p.answer(p.question(), "ja")
	n = p.question()
	waiting(t, r, 300*time.Millisecond)
	p.answer(n, "ja")
	if err := within(t, r); err != nil {
		t.Fatalf("Sprung-Host: %v", err)
	}

	// File transfer and live state.
	for step, use := range map[Step]func(*Conn) error{
		StepFiles: func(c *Conn) error {
			f, err := sftp.NewClient(c.Client)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = f.Getwd()
			return err
		},
		StepState: func(c *Conn) error {
			out, err := c.Output("zustand", "", 100)
			if err == nil && out != "zustand" {
				err = fmt.Errorf("Antwort %q", out)
			}
			return err
		},
	} {
		r = try(func() error {
			conn, err := DialWith(cfg, tgt, step, use)
			if err == nil {
				conn.Close()
			}
			return err
		})
		p.answer(p.question(), "ja")
		if err := within(t, r); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}

	// Two connections at once: the second question comes after the first answer.
	r1, r2 := try(shell(cfg, tgt)), try(shell(cfg, tgt))
	n = p.question()
	p.noQuestion(500 * time.Millisecond)
	p.answer(n, "ja")
	p.answer(p.question(), "ja")
	if err := errors.Join(within(t, r1), within(t, r2)); err != nil {
		t.Fatalf("gleichzeitig: %v", err)
	}
}

// oneAtATime behaves like a Windows pipe opened without FILE_FLAG_OVERLAPPED:
// a write waits for a read that is still running. Close first cancels the read
// (CancelIoEx), and then the waiting write still gets through. Wine does not
// imitate this, therefore this test.
type oneAtATime struct {
	io.ReadWriteCloser
	mu     sync.Mutex
	cancel chan struct{}
	once   sync.Once
	data   chan []byte
	rest   []byte
}

func newOneAtATime(c io.ReadWriteCloser) *oneAtATime {
	o := &oneAtATime{ReadWriteCloser: c, cancel: make(chan struct{}), data: make(chan []byte, 100)}
	go func() {
		defer close(o.data)
		for {
			b := make([]byte, 4096)
			n, err := c.Read(b)
			if err != nil {
				return
			}
			o.data <- b[:n]
		}
	}()
	return o
}

func (o *oneAtATime) Read(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.rest) == 0 {
		select {
		case b, ok := <-o.data:
			if !ok {
				return 0, io.EOF
			}
			o.rest = b
		case <-o.cancel:
			return 0, os.ErrClosed
		}
	}
	n := copy(p, o.rest)
	o.rest = o.rest[n:]
	return n, nil
}

func (o *oneAtATime) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.ReadWriteCloser.Write(p)
}

func (o *oneAtATime) Close() error {
	o.once.Do(func() { close(o.cancel) })
	time.AfterFunc(200*time.Millisecond, func() { o.ReadWriteCloser.Close() })
	return nil
}

// The cause of todo #2582: a read in the background must never hold up the request to sign.
func TestAgentWriteNeverWaitsForRead(t *testing.T) {
	real := openAgent
	defer func() { openAgent = real }()
	openAgent = func(pipe string) (io.ReadWriteCloser, error) {
		c, err := real(pipe)
		if err != nil {
			return nil, err
		}
		return newOneAtATime(c), nil
	}
	p := startAskingAgent(t)
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	cfg.AgentPipe = p.pipe
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg.Ctx = ctx
	var step Step
	cfg.OnStep = func(s Step, _ string, _ time.Duration) { step = s }
	r := try(func() error {
		s, err := Connect(cfg, Target{Address: host, Port: port, User: "deploy", NeedAgent: true, TrustKey: ssh.FingerprintSHA256(hk.PublicKey())},
			func([]byte) {}, func(error) {})
		if err == nil {
			s.Close()
		}
		return err
	})
	select {
	case <-p.lines:
	case <-time.After(3 * time.Second):
		cancel()
		err := within(t, r)
		select {
		case l := <-p.lines:
			t.Fatalf("Schritt %s: Die Anfrage kommt erst nach dem Abbrechen an (%s; %v)", step, l, err)
		case <-time.After(2 * time.Second):
			t.Fatalf("Schritt %s: Die Anfrage kommt nie an (%v)", step, err)
		}
	}
	p.answer("1", "ja")
	if err := within(t, r); err != nil {
		t.Fatal(err)
	}
}
