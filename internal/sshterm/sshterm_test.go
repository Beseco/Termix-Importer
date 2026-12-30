package sshterm

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// testServer is a minimal SSH server: password "geheim" for user "admin",
// gives a PTY shell that echoes input and reports window changes.
// clientKey is accepted for user "deploy" (public key auth).
var clientPub, clientPriv, _ = ed25519.GenerateKey(rand.Reader)

func testServer(t *testing.T) (addr string, hostKey ssh.Signer) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	authorized, _ := ssh.NewPublicKey(clientPub)
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() == "deploy" && bytes.Equal(k.Marshal(), authorized.Marshal()) {
				return nil, nil
			}
			return nil, fmt.Errorf("denied")
		},
		PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if c.User() == "admin" && string(pw) == "geheim" {
				return nil, nil
			}
			return nil, fmt.Errorf("denied")
		},
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(nc, cfg)
		}
	}()
	return ln.Addr().String(), signer
}

func serve(nc net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		if nch.ChannelType() == "direct-tcpip" { // act as jump host
			var req struct {
				Host     string
				Port     uint32
				OrigHost string
				OrigPort uint32
			}
			if err := ssh.Unmarshal(nch.ExtraData(), &req); err != nil {
				nch.Reject(ssh.ConnectionFailed, "bad request")
				continue
			}
			up, err := net.Dial("tcp", net.JoinHostPort(req.Host, fmt.Sprint(req.Port)))
			if err != nil {
				nch.Reject(ssh.ConnectionFailed, err.Error())
				continue
			}
			ch, creqs, _ := nch.Accept()
			go ssh.DiscardRequests(creqs)
			go func() { io.Copy(ch, up); ch.Close() }()
			go func() { io.Copy(up, ch); up.Close() }()
			continue
		}
		ch, creqs, _ := nch.Accept()
		go func() {
			for r := range creqs {
				switch r.Type {
				case "pty-req", "shell":
					r.Reply(true, nil)
					if r.Type == "shell" {
						io.WriteString(ch, "willkommen\r\n")
						go func() {
							buf := make([]byte, 256)
							for {
								n, err := ch.Read(buf)
								if err != nil {
									return
								}
								if strings.Contains(string(buf[:n]), "exit") {
									ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{0}))
									ch.Close()
									return
								}
								ch.Write(buf[:n])
							}
						}()
					}
				case "window-change":
					io.WriteString(ch, "[resized]")
				case "exec": // answers with the command
					r.Reply(true, nil)
					io.WriteString(ch, string(r.Payload[4:]))
					ch.SendRequest("exit-status", false, make([]byte, 4))
					ch.Close()
				case "subsystem":
					r.Reply(true, nil)
					if srv, err := sftp.NewServer(ch, sftp.ReadOnly()); err == nil {
						go func() { srv.Serve(); ch.Close() }()
					}
				default:
					r.Reply(false, nil)
				}
			}
		}()
	}
}

func cfgFor(t *testing.T) Config {
	dir := t.TempDir()
	return Config{KnownHostsFile: filepath.Join(dir, "known_hosts"), Dial: net.DialTimeout}
}

func split(addr string) (string, int) {
	h, p, _ := net.SplitHostPort(addr)
	var n int
	fmt.Sscan(p, &n)
	return h, n
}

func TestFlow(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	tgt := Target{Address: host, Port: port, User: "admin"}

	// 1. unknown host key → code + fingerprint
	_, err := Connect(cfg, tgt, func([]byte) {}, func(error) {})
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeHostUnknown || e.Fingerprint != ssh.FingerprintSHA256(hk.PublicKey()) {
		t.Fatalf("want hostkey-unknown, got %v", err)
	}
	// 2. trusted, but no password → auth required
	tgt.TrustKey = e.Fingerprint
	_, err = Connect(cfg, tgt, func([]byte) {}, func(error) {})
	if !errors.As(err, &e) || e.Code != CodeAuth {
		t.Fatalf("want auth-required, got %v", err)
	}
	// 3. key now remembered; wrong password → auth required
	tgt.TrustKey, tgt.Password = "", "falsch"
	_, err = Connect(cfg, tgt, func([]byte) {}, func(error) {})
	if !errors.As(err, &e) || e.Code != CodeAuth {
		t.Fatalf("want auth-required for wrong password, got %v", err)
	}
	// 4. correct password → shell
	tgt.Password = "geheim"
	var mu sync.Mutex
	var got strings.Builder
	closed := make(chan error, 1)
	s, err := Connect(cfg, tgt, func(b []byte) { mu.Lock(); got.Write(b); mu.Unlock() }, func(err error) { closed <- err })
	if err != nil {
		t.Fatal(err)
	}
	s.Write([]byte("hallo"))
	s.Resize(100, 30)
	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(got.String(), "hallo") && strings.Contains(got.String(), "[resized]")
	})
	s.Write([]byte("exit"))
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("normal exit reported as error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("session did not close")
	}
}

func TestChangedHostKeyIsRefused(t *testing.T) {
	addr, _ := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	// Remember a different key for this host.
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	os, _ := ssh.NewSignerFromKey(other)
	if err := remember(cfg.KnownHostsFile, addr, nil, os.PublicKey()); err != nil {
		t.Fatal(err)
	}
	_, err := Connect(cfg, Target{Address: host, Port: port, User: "admin", Password: "geheim", TrustKey: "SHA256:egal"}, func([]byte) {}, func(error) {})
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeHostChanged {
		t.Fatalf("want hostkey-changed, got %v", err)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ { // bis 12 s: langsame Windows-Runner
		if cond() {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("timeout")
}

func TestKeyFromTermix(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	block, err := ssh.MarshalPrivateKeyWithPassphrase(clientPriv, "", []byte("phrase"))
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := string(pem.EncodeToMemory(block))
	tgt := Target{Address: host, Port: port, User: "deploy", Key: keyPEM, KeyPass: "phrase",
		TrustKey: ssh.FingerprintSHA256(hk.PublicKey())}
	s, err := Connect(cfg, tgt, func([]byte) {}, func(error) {})
	if err != nil {
		t.Fatalf("key login failed: %v", err)
	}
	s.Close()
	tgt.KeyPass = "falsch"
	if _, err := Connect(cfg, tgt, func([]byte) {}, func(error) {}); err == nil {
		t.Fatal("wrong passphrase must not log in")
	}
}

func TestJumpHost(t *testing.T) {
	jumpAddr, jumpKey := testServer(t)
	targetAddr, targetKey := testServer(t)
	jh, jp := split(jumpAddr)
	th, tp := split(targetAddr)
	cfg := cfgFor(t)
	tgt := Target{Address: th, Port: tp, User: "admin", Password: "geheim",
		Jumps: []Hop{{Name: "bastion", Address: jh, Port: jp, User: "admin", Password: "geheim"}}}

	// 1. the jump host is unknown first
	_, err := Connect(cfg, tgt, func([]byte) {}, func(error) {})
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeHostUnknown || e.Fingerprint != ssh.FingerprintSHA256(jumpKey.PublicKey()) ||
		!strings.Contains(e.Message, "bastion") {
		t.Fatalf("want unknown jump host key, got %v", err)
	}
	// 2. trusted → now the target is unknown
	tgt.TrustKey = e.Fingerprint
	_, err = Connect(cfg, tgt, func([]byte) {}, func(error) {})
	if !errors.As(err, &e) || e.Code != CodeHostUnknown || e.Fingerprint != ssh.FingerprintSHA256(targetKey.PublicKey()) {
		t.Fatalf("want unknown target key, got %v", err)
	}
	// 3. both trusted → shell through the jump host
	tgt.TrustKey = e.Fingerprint
	var mu sync.Mutex
	var got strings.Builder
	s, err := Connect(cfg, tgt, func(b []byte) { mu.Lock(); got.Write(b); mu.Unlock() }, func(error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Write([]byte("ueber-bastion"))
	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return strings.Contains(got.String(), "ueber-bastion") })

	// wrong password on the jump host is reported as a jump host problem, not as a target prompt
	tgt.TrustKey = ""
	tgt.Jumps[0].Password = "falsch"
	_, err = Connect(cfg, tgt, func([]byte) {}, func(error) {})
	if !errors.As(err, &e) || e.Code != "error" || !strings.Contains(e.Message, "bastion") {
		t.Fatalf("want jump host login error, got %v", err)
	}
}

func TestJumpHostAuthHint(t *testing.T) {
	jumpAddr, jumpKey := testServer(t)
	targetAddr, _ := testServer(t)
	jh, jp := split(jumpAddr)
	th, tp := split(targetAddr)
	tgt := Target{Address: th, Port: tp, User: "admin", Password: "geheim", TrustKey: ssh.FingerprintSHA256(jumpKey.PublicKey()),
		Jumps: []Hop{{Name: "bastion", Address: jh, Port: jp, User: "admin", Password: "falsch",
			AuthHint: "Anmeldung offline nur mit SSH-Schlüssel möglich"}}}
	_, err := Connect(cfgFor(t), tgt, func([]byte) {}, func(error) {})
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Message, "Sprunghost bastion") ||
		!strings.Contains(e.Message, "Anmeldung offline nur mit SSH-Schlüssel möglich") || strings.Contains(e.Message, "in Termix prüfen") {
		t.Fatalf("want the hop's own hint, got %v", err)
	}
}

// agentSocket starts an SSH agent on a Unix socket holding keys (like
// Bitwarden's agent on the Windows pipe). No keys = a locked Bitwarden.
func agentSocket(t *testing.T, keys ...any) string {
	t.Helper()
	kr := agent.NewKeyring()
	for _, k := range keys {
		if err := kr.Add(agent.AddedKey{PrivateKey: k}); err != nil {
			t.Fatal(err)
		}
	}
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); agent.ServeAgent(kr, c) }()
		}
	}()
	return sock
}

func TestAgentMissingAndLocked(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	tgt := Target{Address: host, Port: port, User: "deploy", NeedAgent: true, TrustKey: ssh.FingerprintSHA256(hk.PublicKey())}
	var e *Error

	cfg.AgentPipe = filepath.Join(t.TempDir(), "gibt-es-nicht.sock") // Bitwarden not running
	if _, err := Dial(cfg, tgt); !errors.As(err, &e) || e.Code != CodeAgentMissing || !strings.Contains(e.Message, "Bitwarden starten") {
		t.Fatalf("missing agent: %v", err)
	}
	if e := CheckAgent(cfg); e == nil || e.Code != CodeAgentMissing {
		t.Fatalf("CheckAgent missing: %v", e)
	}

	cfg.AgentPipe = agentSocket(t) // reachable, but no keys: locked
	e = nil
	if _, err := Dial(cfg, tgt); !errors.As(err, &e) || e.Code != CodeAgentLocked || !strings.Contains(e.Message, "gesperrt") {
		t.Fatalf("locked agent: %v", err)
	}
	if e := CheckAgent(cfg); e == nil || e.Code != CodeAgentLocked {
		t.Fatalf("CheckAgent locked: %v", e)
	}
}

func TestAgentRetryWithoutRestart(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	tgt := Target{Address: host, Port: port, User: "deploy", NeedAgent: true, TrustKey: ssh.FingerprintSHA256(hk.PublicKey())}
	cfg.AgentPipe = filepath.Join(t.TempDir(), "agent.sock")
	if _, err := Dial(cfg, tgt); err == nil {
		t.Fatal("no agent yet")
	}
	// Bitwarden is started and unlocked: same config, second try works.
	kr := agent.NewKeyring()
	kr.Add(agent.AddedKey{PrivateKey: clientPriv})
	ln, err := net.Listen("unix", cfg.AgentPipe)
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
			go func() { defer c.Close(); agent.ServeAgent(kr, c) }()
		}
	}()
	conn, err := Dial(cfg, tgt)
	if err != nil {
		t.Fatalf("second try: %v", err)
	}
	conn.Close()
	if CheckAgent(cfg) != nil {
		t.Fatal("CheckAgent should pass")
	}
}

func TestAgentKeyRejected(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	cfg := cfgFor(t)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	cfg.AgentPipe = agentSocket(t, other)
	tgt := Target{Address: host, Port: port, User: "deploy", NeedAgent: true, TrustKey: ssh.FingerprintSHA256(hk.PublicKey())}
	var e *Error
	if _, err := Dial(cfg, tgt); !errors.As(err, &e) || e.Code != CodeAgentRejected || !strings.Contains(e.Message, "abgelehnt") {
		t.Fatalf("rejected: %v", err)
	}
	// Without the agent login the old message stays.
	tgt.NeedAgent = false
	e = nil
	if _, err := Dial(cfg, tgt); !errors.As(err, &e) || e.Code != CodeAuth {
		t.Fatalf("plain: %v", err)
	}
}

func TestAgentJumpHost(t *testing.T) {
	jaddr, jhk := testServer(t)
	taddr, thk := testServer(t)
	jh, jp := split(jaddr)
	th, tp := split(taddr)
	cfg := cfgFor(t)
	cfg.AgentPipe = filepath.Join(t.TempDir(), "weg.sock")
	tgt := Target{Address: th, Port: tp, User: "deploy", TrustKey: ssh.FingerprintSHA256(thk.PublicKey()),
		Jumps: []Hop{{Name: "sprung", Address: jh, Port: jp, User: "deploy", NeedAgent: true}}}
	_ = jhk
	var e *Error
	if _, err := Dial(cfg, tgt); !errors.As(err, &e) || e.Code != CodeAgentMissing || !strings.HasPrefix(e.Message, "Sprunghost sprung:") {
		t.Fatalf("jump: %v", err)
	}
}

// A key stored in Raxoon: the agent is not even opened, and other keys are not tried.
func TestKeyOnly(t *testing.T) {
	addr, hk := testServer(t)
	host, port := split(addr)
	block, err := ssh.MarshalPrivateKey(clientPriv, "")
	if err != nil {
		t.Fatal(err)
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	wrong, _ := ssh.MarshalPrivateKey(other, "")
	good := string(pem.EncodeToMemory(block))

	cfg := cfgFor(t)
	sock := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	asked := make(chan struct{}, 9)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			asked <- struct{}{}
			c.Close()
		}
	}()
	cfg.AgentPipe = sock
	kf := filepath.Join(t.TempDir(), "id_ed25519") // would be accepted, but is not the chosen key
	if err := os.WriteFile(kf, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.KeyFiles = []string{kf}
	tgt := Target{Address: host, Port: port, User: "deploy", KeyOnly: true, Key: good, TrustKey: ssh.FingerprintSHA256(hk.PublicKey())}
	c, err := Dial(cfg, tgt)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	for key, code := range map[string]string{string(pem.EncodeToMemory(wrong)): CodeKeyRejected, "kaputt": CodeKeyMissing, "": CodeKeyMissing} {
		tgt.Key = key
		var e *Error
		if _, err := Dial(cfg, tgt); !errors.As(err, &e) || e.Code != code {
			t.Fatalf("want %s, got %v", code, err)
		}
		hop := Target{Address: host, Port: port, User: "deploy", Key: good, KeyOnly: true,
			Jumps: []Hop{{Name: "sprung", Address: host, Port: port, User: "deploy", Key: key, KeyOnly: true}}}
		e = nil
		if _, err := Dial(cfg, hop); !errors.As(err, &e) || e.Code != code || !strings.HasPrefix(e.Message, "Sprunghost sprung: ") {
			t.Fatalf("jump host: want %s, got %v", code, err)
		}
	}
	if len(asked) > 0 {
		t.Fatal("agent was asked")
	}
}
