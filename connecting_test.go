package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// Tests run without a Wails window: events go nowhere.
func init() { emitEvent = func(context.Context, string, ...any) {} }

// sshServer accepts user "tux" with password "geheim" and opens a shell.
func sshServer(t *testing.T) (port int, fingerprint string) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	key, _ := ssh.NewSignerFromKey(priv)
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		if c.User() == "tux" && string(pw) == "geheim" {
			return nil, nil
		}
		return nil, fmt.Errorf("denied")
	}}
	cfg.AddHostKey(key)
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
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nch := range chans {
					_, creqs, _ := nch.Accept()
					go func() {
						for r := range creqs {
							r.Reply(true, nil)
						}
					}()
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, ssh.FingerprintSHA256(key.PublicKey())
}

// profileApp has one host that names the profile p (nil: a profile this user does not have).
func profileApp(t *testing.T, p *logins.Profile, hostUser string, port int) *App {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	st := &store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()}
	a := NewApp(st)
	a.ctx = context.Background()
	if p != nil {
		if _, err := a.SaveLoginProfiles([]logins.Profile{*p}); err != nil {
			t.Fatal(err)
		}
	}
	a.hosts = map[int]termix.Host{76: {ID: 76, Name: "termix", IP: "127.0.0.1", Port: port, Username: hostUser,
		ConnectionType: termix.SSH, Tags: []string{logins.Tag("Supertux")}}}
	t.Cleanup(a.sess.closeAll)
	return a
}

// Todo #2521: every kind of profile ends in a connection, a prompt or an error – never in silence.
func TestConnectWithProfile(t *testing.T) {
	port, fp := sshServer(t)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	old := askTrust
	defer func() { askTrust = old }()
	asked := 0
	askTrust = func(context.Context, string, string) bool { asked++; return true }

	for _, c := range []struct {
		name     string
		p        *logins.Profile
		hostUser string
		wantUser string
	}{
		{"immer fragen", &logins.Profile{Name: "Supertux", User: "tux", Method: logins.MethodAsk}, "", "tux"},
		{"Speichern verboten", &logins.Profile{Name: "Supertux", User: "tux", Method: logins.MethodPassword}, "", "tux"},
		{"ohne Benutzer", &logins.Profile{Name: "Supertux", Method: logins.MethodAsk}, "", ""},
		{"Benutzer vom Host", &logins.Profile{Name: "Supertux", Method: logins.MethodAsk}, "tux", "tux"},
		{"noch nichts gespeichert", &logins.Profile{Name: "Supertux", User: "tux", Method: logins.MethodPassword, AllowSave: true}, "", "tux"},
		{"Profil fehlt", nil, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := profileApp(t, c.p, c.hostUser, port)
			r := a.SSHOpen("s", 76, "", "", "", 80, 24, false)
			if r.OK || r.Code != "auth-required" || r.User != c.wantUser {
				t.Fatalf("ohne Passwort: %+v", r)
			}
			r = a.SSHOpen("s", 76, "tux", "geheim", "", 80, 24, false)
			if r.Code != "hostkey-unknown" || r.Fingerprint != fp {
				t.Fatalf("neuer Server: %+v", r)
			}
			r = a.SSHOpen("s", 76, "tux", "falsch", fp, 80, 24, false)
			if r.Code != "auth-required" || r.Message != "Benutzer oder Passwort falsch" {
				t.Fatalf("falsches Passwort: %+v", r)
			}
			if r = a.SSHOpen("s", 76, "tux", "geheim", "", 80, 24, false); !r.OK {
				t.Fatalf("richtiges Passwort: %+v", r)
			}
		})
	}

	t.Run("gespeichertes Passwort", func(t *testing.T) {
		a := profileApp(t, &logins.Profile{Name: "Supertux", User: "tux", Method: logins.MethodPassword, AllowSave: true}, "", port)
		if err := a.store.Secrets.Set(logins.SecretKey("Supertux"), "geheim"); err != nil {
			t.Fatal(err)
		}
		asked = 0
		for range 2 {
			if r := a.SSHOpen("s", 76, "", "", fp, 80, 24, false); !r.OK {
				t.Fatalf("%+v", r)
			}
		}
		if asked != 1 {
			t.Fatalf("Rückfrage kam %d-mal statt einmal", asked)
		}
	})

	if s := logged.String(); strings.Contains(s, "geheim") || strings.Contains(strings.ReplaceAll(s, "Supertux", ""), "tux") {
		t.Fatal("Passwort oder Benutzer im Protokoll")
	}
	for _, want := range []string{"Verbindungsaufbau, Anmeldeprofil Art=", "Art=ask", "handshake 127.0.0.1", "nicht verbunden (auth-required)", "SSH Host 76: verbunden"} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("Protokoll ohne %q", want)
		}
	}
}

// Closing the tab ends an attempt that still waits for the server.
func TestCloseWhileConnecting(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	a := profileApp(t, &logins.Profile{Name: "Supertux", User: "tux", Method: logins.MethodAsk}, "", ln.Addr().(*net.TCPAddr).Port)
	done := make(chan SSHResult, 1)
	go func() { done <- a.SSHOpen("s", 76, "tux", "geheim", "", 80, 24, false) }()
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	a.SSHClose("s")
	select {
	case r := <-done:
		if r.Code != "cancelled" {
			t.Fatalf("%+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("hängt")
	}
}

// Windows answers a question with "Yes" or "No", whatever the buttons should be called.
func TestDialogYes(t *testing.T) {
	if !dialogYes("Yes") || dialogYes("No") || dialogYes("") || dialogYes("Error") {
		t.Fatal("Antwort falsch gedeutet")
	}
}

func TestRDPWatch(t *testing.T) {
	old := rdpStartLimit
	defer func() { rdpStartLimit = old }()
	rdpStartLimit = 10 * time.Millisecond
	ended := make(chan struct{})
	w := watchRDP(func() { close(ended) })
	<-ended
	if !strings.Contains(w.message(""), "nicht gestartet") {
		t.Fatal(w.message(""))
	}
	rdpStartLimit = time.Hour
	w = watchRDP(func() { t.Error("zu früh") })
	w.stop()
	if got := w.message("Verbindung nicht möglich (Code 2)"); !strings.Contains(got, "erreichbar") || w.message("") != "" {
		t.Fatal(got)
	}
}
