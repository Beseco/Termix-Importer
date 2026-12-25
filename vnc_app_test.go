package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"log"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/termixmock"
)

// vncServer offers one login (1 none, 2 password: every answer except the
// first "deny" ones is accepted) and reports what it receives after that.
func vncServer(t *testing.T, sec byte, deny int) (port int, got <-chan byte, logins *int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	in := make(chan byte, 1000)
	n := new(int)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			func() {
				io.WriteString(c, "RFB 003.008\n\x01"+string([]byte{sec}))
				if _, err := io.ReadFull(c, make([]byte, 13)); err != nil {
					return
				}
				if sec == 2 {
					c.Write(make([]byte, 16))
					if _, err := io.ReadFull(c, make([]byte, 16)); err != nil {
						return
					}
					if *n++; *n <= deny {
						c.Write([]byte{0, 0, 0, 1, 0, 0, 0, 0})
						c.Close()
						return
					}
				}
				c.Write(make([]byte, 4))
				io.ReadFull(c, make([]byte, 1))
				c.Write(make([]byte, 24))
				go func() {
					b := make([]byte, 1)
					for {
						if _, err := c.Read(b); err != nil {
							return
						}
						in <- b[0]
					}
				}()
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, in, n
}

// vncApp has one VNC host; without a profile when p is nil and tag is empty.
func vncApp(t *testing.T, p *logins.Profile, tag string, port int) *App {
	a := profileApp(t, p, "", port)
	h := a.hosts[76]
	h.ConnectionType, h.Tags = termix.VNC, nil
	if tag != "" {
		h.Tags = []string{logins.Tag(tag)}
	}
	a.hosts[76] = h
	return a
}

func TestVNCOpen(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	old := askTrust
	defer func() { askTrust = old }()
	question, allow := "", true
	askTrust = func(_ context.Context, _, msg string) bool { question = msg; return allow }

	t.Run("Server ohne Passwort", func(t *testing.T) {
		port, _, _ := vncServer(t, 1, 0)
		if r := vncApp(t, nil, "", port).VNCOpen("s", 76, "", "", false, false); !r.OK {
			t.Fatalf("%+v", r)
		}
		// A profile this user does not have: asked once, an empty answer is fine.
		a := vncApp(t, nil, "Fehlt", port)
		if r := a.VNCOpen("s", 76, "", "", false, false); r.Code != "auth-required" {
			t.Fatalf("%+v", r)
		}
		if r := a.VNCOpen("s", 76, "", "", true, false); !r.OK {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("merken erst nach Erfolg", func(t *testing.T) {
		port, _, n := vncServer(t, 2, 1)
		a := vncApp(t, nil, "", port)
		if r := a.VNCOpen("s", 76, "", "", false, false); r.Code != "auth-required" || *n != 0 {
			t.Fatalf("%+v", r)
		}
		h, _ := a.cached(76)
		if r := a.VNCOpen("s", 76, "streng1", "", true, true); r.Code != "auth-required" || a.rememberedHostPassword(h, termix.VNC) != "" {
			t.Fatalf("%+v", r)
		}
		if r := a.VNCOpen("s", 76, "streng2", "", true, true); !r.OK {
			t.Fatalf("%+v", r)
		}
		if a.rememberedHostPassword(h, termix.VNC) != "streng2" {
			t.Fatal("nicht gemerkt")
		}
		if r := a.VNCOpen("s", 76, "", "", false, false); !r.OK {
			t.Fatalf("gemerktes Passwort: %+v", r)
		}
	})
	t.Run("Passwort aus dem Profil", func(t *testing.T) {
		port, _, n := vncServer(t, 2, 0)
		a := vncApp(t, &logins.Profile{Name: "Geräte", Method: logins.MethodPassword, AllowSave: true}, "Geräte", port)
		if err := a.store.Secrets.Set(logins.SecretKey("Geräte"), "streng3"); err != nil {
			t.Fatal(err)
		}
		allow = false
		if r := a.VNCOpen("s", 76, "", "", false, false); r.Code != "auth-required" || *n != 0 {
			t.Fatalf("ohne Freigabe: %+v", r)
		}
		if !strings.Contains(question, "schwach geschützt") {
			t.Fatal("Rückfrage warnt nicht vor VNC")
		}
		allow = true
		trustDenyMu.Lock()
		clear(trustDeny)
		trustDenyMu.Unlock()
		if r := a.VNCOpen("s", 76, "", "", false, false); !r.OK {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("SSH-Schlüssel gilt nicht", func(t *testing.T) {
		port, _, _ := vncServer(t, 2, 0)
		a := vncApp(t, &logins.Profile{Name: "Key", User: "tux", Method: logins.MethodAgent}, "Key", port)
		if r := a.VNCOpen("s", 76, "", "", false, false); r.Code != "auth-required" || !strings.Contains(r.Message, "VNC-Passwort") {
			t.Fatalf("%+v", r)
		}
	})
	if strings.Contains(logged.String(), "streng") {
		t.Fatal("Passwort im Protokoll")
	}
	if !strings.Contains(logged.String(), "VNC Host 76: verbunden") {
		t.Fatal("Verbindung fehlt im Protokoll")
	}
}

// With Termix the VNC password saved there is used, also for a real connection.
func TestVNCFromTermix(t *testing.T) {
	port, _, n := vncServer(t, 2, 0)
	m := termixmock.New("tmx_test")
	id := m.Add(map[string]any{"name": "Leitstand", "ip": "127.0.0.1", "port": port, "connectionType": "vnc", "vncPassword": "streng4"})
	srv := httptest.NewServer(m)
	defer srv.Close()
	st := &store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()}
	if err := st.SaveSettings(store.Settings{TermixURL: srv.URL, APIKey: "tmx_test", HostSource: "termix"}); err != nil {
		t.Fatal(err)
	}
	a := NewApp(st)
	a.ctx = context.Background()
	defer a.sess.closeAll()
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	h, _ := a.cached(id)
	if pw, _ := a.vncPassword(h, "", false); pw != "streng4" {
		t.Fatalf("Passwort aus Termix: %q", pw)
	}
	if r := a.VNCOpen("s", id, "", "", false, false); !r.OK || *n != 1 {
		t.Fatalf("%+v", r)
	}
	if k := a.SessionKind(id); k != "vnc" {
		t.Fatal(k)
	}
}

// With the Zentrale: its permission counts, and the password of the tier
// account (a Windows account) never goes to a VNC server.
func TestVNCWithCentral(t *testing.T) {
	port, _, n := vncServer(t, 2, 0)
	a := vncApp(t, &logins.Profile{Name: "T2-Muster", User: "T2-Muster", Method: logins.MethodPassword, AllowSave: true}, "", port)
	if err := a.store.Secrets.Set(logins.SecretKey("T2-Muster"), "streng5"); err != nil {
		t.Fatal(err)
	}
	a.access = map[int]hostsource.HostAccess{76: {Connect: true, Account: "T2-Muster"}}
	if r := a.VNCOpen("s", 76, "", "", false, false); r.Code != "auth-required" || *n != 0 {
		t.Fatalf("Passwort des Tier-Kontos verwendet: %+v", r)
	}
	if r := a.VNCOpen("s", 76, "eigenes", "", true, false); !r.OK {
		t.Fatalf("%+v", r)
	}
	a.access[76] = hostsource.HostAccess{Reason: "nicht erlaubt"}
	if r := a.VNCOpen("t", 76, "eigenes", "", true, false); r.OK || r.Message != "nicht erlaubt" {
		t.Fatalf("%+v", r)
	}
}

// A locked Raxoon opens nothing and passes no keys on; a held key is let go.
func TestVNCLocked(t *testing.T) {
	port, got, _ := vncServer(t, 1, 0)
	a := vncApp(t, nil, "", port)
	if r := a.VNCOpen("s", 76, "", "", false, false); !r.OK {
		t.Fatalf("%+v", r)
	}
	a.lock = &applock.Lock{OnChange: func(applock.State) { a.sess.releaseInput() }}
	write := func(b ...byte) {
		if err := a.VNCWrite("s", base64.StdEncoding.EncodeToString(b)); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(want ...byte) {
		t.Helper()
		for i, w := range want {
			select {
			case b := <-got:
				if b != w {
					t.Fatalf("Byte %d: %d statt %d", i, b, w)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("nichts angekommen")
			}
		}
	}
	write([]byte("RFB 003.008\n\x01\x01")...)
	write(4, 1, 0, 0, 0, 0, 0, 'a')
	expect(4, 1, 0, 0, 0, 0, 0, 'a')
	a.lock.Engage(applock.ReasonManual)
	expect(4, 0, 0, 0, 0, 0, 0, 'a')
	write(4, 1, 0, 0, 0, 0, 0, 'b')
	write(3, 1, 0, 0, 0, 0, 0, 9, 0, 9) // asking for the picture goes on
	expect(3, 1, 0, 0, 0, 0, 0, 9, 0, 9)
	if r := a.VNCOpen("t", 76, "", "", false, false); r.OK || r.Message != errLocked.Error() {
		t.Fatalf("%+v", r)
	}
}

// The end of a session reaches the tab once; closing the tab says nothing more.
func TestVNCEnd(t *testing.T) {
	old := emitEvent
	defer func() { emitEvent = old }()
	var mu sync.Mutex
	closed := []string{}
	emitEvent = func(_ context.Context, name string, data ...any) {
		if name == "vnc:closed" {
			mu.Lock()
			closed = append(closed, data[0].(string)+":"+data[1].(string))
			mu.Unlock()
		}
	}
	port, _, _ := vncServer(t, 1, 0)
	a := vncApp(t, nil, "", port)
	a.VNCOpen("s", 76, "", "", false, false)
	a.VNCOpen("s", 76, "", "", false, false) // connected again: only the new session counts
	a.VNCClose("s")
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(closed) != 0 || a.vncSession("s") != nil {
		t.Fatalf("%v", closed)
	}
}
