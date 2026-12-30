package vnc

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"termix-explorer/internal/sshterm"
)

// Against real servers, see tools/test-vnc.sh (skipped without RAXOON_VNC_TEST=<host>).
func realHost(t *testing.T) string {
	h := os.Getenv("RAXOON_VNC_TEST")
	if h == "" {
		t.Skip("RAXOON_VNC_TEST nicht gesetzt")
	}
	return h
}

func realCfg(t *testing.T) sshterm.Config {
	c := cfg(t)
	c.Limits = nil
	return c
}

// picture reads until the server has sent more than n bytes.
func picture(t *testing.T, s *Session, n int) {
	t.Helper()
	defer s.Close()
	got := make(chan int, 1000)
	go s.Run(func(b []byte) { got <- len(b) }) //nolint:errcheck
	if err := s.Write(append(append([]byte(nil), viewerHello...), 3, 0, 0, 0, 0, 0, 0, 200, 0, 200)); err != nil {
		t.Fatal(err)
	}
	end := time.After(10 * time.Second)
	for sum := 0; sum < n; {
		select {
		case k := <-got:
			sum += k
		case <-end:
			t.Fatalf("nur %d Bytes Bild", sum)
		}
	}
}

func TestRealServers(t *testing.T) {
	host := realHost(t)
	for port, name := range map[int]string{5901: "TigerVNC", 5902: "TigerVNC ohne Passwort", 5903: "x11vnc"} {
		t.Run(name, func(t *testing.T) {
			tgt := sshterm.Target{Address: host, Port: port}
			if port != 5902 {
				_, err := Connect(realCfg(t), tgt, "", nil)
				wantError(t, err, sshterm.CodeAuth, "verlangt")
				_, err = Connect(realCfg(t), tgt, "falsch", nil)
				wantError(t, err, sshterm.CodeAuth, "Passwort falsch")
			}
			s, err := Connect(realCfg(t), tgt, pw, nil)
			if err != nil {
				t.Fatal(err)
			}
			picture(t, s, 200*200*4) // raw pixels
		})
	}
	_, err := Connect(realCfg(t), sshterm.Target{Address: host, Port: 5904}, pw, nil)
	wantError(t, err, "error", "nicht unterstützt")
	_, err = Connect(realCfg(t), sshterm.Target{Address: host, Port: 5909}, pw, nil)
	wantError(t, err, "error", "nimmt keine VNC-Verbindung an")
}

// Port 5905 only listens on the jump host itself.
func TestRealJumpHost(t *testing.T) {
	host := realHost(t)
	if _, err := net.DialTimeout("tcp", host+":5905", 2*time.Second); err == nil {
		t.Fatal("5905 ist auch ohne Sprung-Host erreichbar")
	}
	c := realCfg(t)
	tgt := sshterm.Target{Address: "127.0.0.1", Port: 5905,
		Jumps: []sshterm.Hop{{Name: "Sprung", Address: host, Port: 22, User: "sprung", Password: "sprung-geheim"}}}
	_, err := Connect(c, tgt, pw, nil)
	var e *sshterm.Error
	if !errors.As(err, &e) || e.Code != sshterm.CodeHostUnknown {
		t.Fatalf("unbekannter Sprung-Host: %v", err)
	}
	tgt.TrustKey = e.Fingerprint
	s, err := Connect(c, tgt, pw, nil)
	if err != nil {
		t.Fatal(err)
	}
	picture(t, s, 200*200*4)
	_, err = Connect(c, tgt, "falsch", nil)
	wantError(t, err, sshterm.CodeAuth, "Passwort falsch")
	tgt.Port = 5909
	_, err = Connect(c, tgt, pw, nil)
	wantError(t, err, "error", "Sprung-Host hat die Verbindung dorthin abgelehnt")
	tgt.Jumps[0].Password = "falsch"
	_, err = Connect(c, tgt, pw, nil)
	wantError(t, err, "error", "Sprunghost Sprung")
}

// TestBridge serves frontend/tests/vnc.cjs: each connection names a port and a
// password in its first line and is then connected to that real server.
func TestBridge(t *testing.T) {
	host, addr := realHost(t), os.Getenv("RAXOON_VNC_BRIDGE")
	if addr == "" {
		t.Skip("RAXOON_VNC_BRIDGE nicht gesetzt")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(3*time.Minute, func() { ln.Close() })
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			line := make([]byte, 64) // port 4 digits, space, password, padded with spaces
			io.ReadFull(c, line)
			port := int(line[0]-'0')*1000 + int(line[1]-'0')*100 + int(line[2]-'0')*10 + int(line[3]-'0')
			s, err := Connect(realCfg(t), sshterm.Target{Address: host, Port: port}, string(bytes.TrimSpace(line[5:])), nil)
			if err != nil {
				t.Log(err)
				return
			}
			go func() {
				buf := make([]byte, 1000)
				for {
					n, err := c.Read(buf)
					if err != nil || s.Write(buf[:n]) != nil {
						s.Close()
						return
					}
				}
			}()
			s.Run(func(b []byte) { c.Write(b) }) //nolint:errcheck
		}()
	}
}
