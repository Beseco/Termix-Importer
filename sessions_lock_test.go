package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/sshterm"
)

// inputServer is an SSH server that passes on everything typed into the shell.
func inputServer(t *testing.T) (*net.TCPAddr, ssh.PublicKey, <-chan string) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil }}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got := make(chan string, 16)
	go func() {
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		for nch := range chans {
			ch, creqs, err := nch.Accept()
			if err != nil {
				return
			}
			go func() {
				for r := range creqs {
					_ = r.Reply(true, nil)
				}
			}()
			go func() {
				buf := make([]byte, 256)
				for {
					n, err := ch.Read(buf)
					if err != nil {
						return
					}
					got <- string(buf[:n])
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr), signer.PublicKey(), got
}

// A locked Raxoon must not pass keystrokes on to an open session; the session
// itself stays open and works again after unlocking.
func TestLockedDropsTerminalInput(t *testing.T) {
	addr, key, got := inputServer(t)
	sess, err := sshterm.Connect(
		sshterm.Config{KnownHostsFile: filepath.Join(t.TempDir(), "known_hosts"), Dial: net.DialTimeout},
		sshterm.Target{Address: "127.0.0.1", Port: addr.Port, User: "u", Password: "p", TrustKey: ssh.FingerprintSHA256(key), Cols: 80, Rows: 25},
		func([]byte) {}, func(error) {})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	a := &App{sess: newSessions(), lock: &applock.Lock{Verifier: &fakeVerifier{}}}
	a.sess.ssh["s"] = sess
	expect := func(want string) {
		t.Helper()
		select {
		case s := <-got:
			if s != want {
				t.Fatalf("angekommen: %q, erwartet %q", s, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%q kam nicht an", want)
		}
	}

	a.SSHWrite("s", "vorher")
	expect("vorher")
	a.lock.Engage(applock.ReasonIdle)
	a.SSHWrite("s", "gesperrt")
	select {
	case s := <-got:
		t.Fatalf("trotz Sperre angekommen: %q", s)
	case <-time.After(300 * time.Millisecond):
	}
	if err := a.lock.Unlock("x"); err != nil {
		t.Fatal(err)
	}
	a.SSHWrite("s", "nachher") // also proves that nothing was queued
	expect("nachher")
}
