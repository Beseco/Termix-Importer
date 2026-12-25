package sshterm

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// silent accepts connections and never says a word (a locked Bitwarden, a stuck server).
func silent(t *testing.T, network, addr string) string {
	t.Helper()
	ln, err := net.Listen(network, addr)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
	})
	return ln.Addr().String()
}

const short = 200 * time.Millisecond

// connectWithin fails the test when Connect does not come back.
func connectWithin(t *testing.T, cfg Config, tgt Target, max time.Duration) (*Session, *Error) {
	t.Helper()
	type res struct {
		s   *Session
		err error
	}
	ch := make(chan res, 1)
	go func() {
		s, err := Connect(cfg, tgt, func([]byte) {}, func(error) {})
		ch <- res{s, err}
	}()
	select {
	case r := <-ch:
		if r.err == nil {
			t.Cleanup(r.s.Close)
			return r.s, nil
		}
		var e *Error
		if !errors.As(r.err, &e) {
			t.Fatalf("Fehler ohne Code: %v", r.err)
		}
		return nil, e
	case <-time.After(max):
		t.Fatalf("Verbindungsaufbau hängt noch nach %v", max)
		return nil, nil
	}
}

// Todo #2521: a locked Bitwarden accepts the question for its keys but does not
// answer. A login with a key says so after its time limit, a login with a
// password does not need the agent at all.
func TestSilentAgent(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	cfg.AgentPipe = silent(t, "unix", filepath.Join(t.TempDir(), "a.sock"))
	cfg.Limits = Limits{StepAgentList: short}
	tgt := Target{Address: host, Port: port, User: "deploy", TrustKey: ssh.FingerprintSHA256(hk.PublicKey()), NeedAgent: true}

	if _, e := connectWithin(t, cfg, tgt, 5*time.Second); e == nil || e.Code != CodeAgentLocked || !strings.Contains(e.Message, "Bitwarden") {
		t.Fatalf("Schlüssel-Anmeldung: %v", e)
	}
	if e := CheckAgent(cfg); e == nil || e.Code != CodeAgentLocked {
		t.Fatalf("CheckAgent: %v", e)
	}
	start := time.Now()
	pw := Target{Address: host, Port: port, User: "admin", Password: "geheim", TrustKey: tgt.TrustKey}
	if _, e := connectWithin(t, cfg, pw, 5*time.Second); e != nil {
		t.Fatalf("Passwort-Anmeldung: %v", e)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Passwort-Anmeldung wartet auf den Agenten: %v", d)
	}
	pw.Password = "falsch"
	if _, e := connectWithin(t, cfg, pw, optionalAgentWait+5*time.Second); e == nil || e.Code != CodeAuth || e.Message != "Benutzer oder Passwort falsch" {
		t.Fatalf("falsches Passwort: %v", e)
	}
}

// slowAgent lists its keys at once, but the use of a key is never confirmed.
type slowAgent struct {
	agent.Agent
	block chan struct{}
}

func (a slowAgent) Sign(ssh.PublicKey, []byte) (*ssh.Signature, error) {
	<-a.block
	return nil, errors.New("abgelehnt")
}

func TestAgentConfirmation(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: clientPriv}); err != nil {
		t.Fatal(err)
	}
	block := make(chan struct{})
	sock := filepath.Join(t.TempDir(), "a.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go agent.ServeAgent(slowAgent{keyring, block}, c)
		}
	}()
	cfg := cfgFor(t)
	cfg.AgentPipe = sock
	cfg.Limits = Limits{StepAgentSign: short}
	tgt := Target{Address: host, Port: port, User: "deploy", TrustKey: ssh.FingerprintSHA256(hk.PublicKey()), NeedAgent: true}
	if _, e := connectWithin(t, cfg, tgt, 5*time.Second); e == nil || e.Code != CodeAgentLocked || !strings.Contains(e.Message, "nicht bestätigt") {
		t.Fatalf("nicht bestätigt: %v", e)
	}
	close(block)
	if _, e := connectWithin(t, cfg, tgt, 5*time.Second); e == nil || e.Code != CodeAgentRejected || !strings.Contains(e.Message, "abgelehnt") {
		t.Fatalf("abgelehnt: %v", e)
	}
}

func TestSilentServer(t *testing.T) {
	addr := silent(t, "tcp", "127.0.0.1:0")
	host, port := split(addr)
	cfg := cfgFor(t)
	cfg.Limits = Limits{StepHandshake: short, StepConnect: short}
	tgt := Target{Address: host, Port: port, User: "admin", Password: "geheim"}
	if _, e := connectWithin(t, cfg, tgt, 5*time.Second); e == nil || e.Code != CodeTimeout || !strings.Contains(e.Message, addr) {
		t.Fatalf("stummer Server: %v", e)
	}
	// Unreachable: packets disappear, the dial itself never returns.
	cfg.Dial = func(string, string, time.Duration) (net.Conn, error) { select {} }
	if _, e := connectWithin(t, cfg, tgt, 5*time.Second); e == nil || e.Code != CodeTimeout || !strings.Contains(e.Message, "antwortet nicht") {
		t.Fatalf("nicht erreichbar: %v", e)
	}
	tgt.Jumps = []Hop{{Name: "sprung", Address: host, Port: port, User: "admin"}}
	if _, e := connectWithin(t, cfg, tgt, 5*time.Second); e == nil || e.Code != CodeTimeout || !strings.HasPrefix(e.Message, "Sprunghost sprung:") {
		t.Fatalf("Sprunghost: %v", e)
	}
}

func TestCancelAttempt(t *testing.T) {
	host, port := split(silent(t, "tcp", "127.0.0.1:0"))
	cfg := cfgFor(t)
	ctx, cancel := context.WithCancel(context.Background())
	cfg.Ctx = ctx
	cfg.OnStep = func(s Step, _ string, _ time.Duration) {
		if s == StepHandshake {
			cancel()
		}
	}
	if _, e := connectWithin(t, cfg, Target{Address: host, Port: port, User: "admin"}, 5*time.Second); e == nil || e.Code != CodeCancelled {
		t.Fatalf("Abbrechen: %v", e)
	}
}

// A shell that is open must not be closed by a late time limit.
func TestSessionOutlivesLimits(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	cfg.Limits = Limits{StepShell: 500 * time.Millisecond, StepLogin: 500 * time.Millisecond}
	closed := make(chan error, 1)
	s, err := Connect(cfg, Target{Address: host, Port: port, User: "admin", Password: "geheim", TrustKey: ssh.FingerprintSHA256(hk.PublicKey())},
		func([]byte) {}, func(err error) { closed <- err })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	select {
	case err := <-closed:
		t.Fatalf("Sitzung wurde beendet: %v", err)
	case <-time.After(800 * time.Millisecond):
	}
}
