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
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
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
	for i := 0; i < 100; i++ {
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
