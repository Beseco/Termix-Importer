package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/livestate"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/termix"
)

// „Erstellt/geändert von“ mit einer echten Zentrale: auch ohne Verwaltungsrecht, nicht ohne Zentrale.
func TestHostHistory(t *testing.T) {
	a, _ := centralApp(t, `FIRMA\Nachname`)
	r, err := a.LoadHosts()
	if err == nil && r.Mode == "central-trust" {
		if err = a.TrustCentral(r.Server, r.Fingerprint); err == nil {
			r, err = a.LoadHosts()
		}
	}
	if err != nil || len(r.Hosts) == 0 {
		t.Fatalf("%v %+v", err, r)
	}
	h, err := a.HostHistory(r.Hosts[0].ID)
	if err != nil || h.Created == nil || h.Created.By == "" || h.Created.At == "" || h.Changed != nil {
		t.Fatalf("%v %+v", err, h)
	}
	if _, err := a.HostHistory(999); err == nil {
		t.Fatal("unbekannter Server ohne Fehler")
	}
	if _, err := profileApp(t, nil, "", 22).HostHistory(76); err == nil {
		t.Fatal("ohne Zentrale gibt es keinen Verlauf")
	}
}

// liveServer answers the query with out ("" = never) and notes what it was asked.
func liveServer(t *testing.T, out *atomic.Value) (port int, commands *atomic.Value, logins *atomic.Int32) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	key, _ := ssh.NewSignerFromKey(priv)
	commands, logins = &atomic.Value{}, &atomic.Int32{}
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
				logins.Add(1)
				go ssh.DiscardRequests(reqs)
				for nch := range chans {
					ch, creqs, _ := nch.Accept()
					go func() {
						for r := range creqs {
							r.Reply(r.Type == "exec", nil)
							text := out.Load().(string)
							if r.Type != "exec" || text == "" {
								continue
							}
							in, _ := io.ReadAll(ch)
							commands.Store(string(r.Payload[4:]) + "\n" + string(in))
							io.WriteString(ch, text)
							ch.SendRequest("exit-status", false, make([]byte, 4))
							ch.Close()
						}
					}()
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, commands, logins
}

func shortLimit(t *testing.T, s sshterm.Step, d time.Duration) {
	old := sshterm.DefaultLimits[s]
	sshterm.DefaultLimits[s] = d
	t.Cleanup(func() { sshterm.DefaultLimits[s] = old })
}

func TestLiveState(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	sample, err := os.ReadFile("internal/livestate/testdata/debian.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out atomic.Value
	out.Store(string(sample))
	port, commands, count := liveServer(t, &out)
	a := profileApp(t, nil, "", port)
	h := a.hosts[76]
	h.Tags, h.Username, h.Name, h.Notes = nil, "tux", "$(touch /tmp/x)", "`id`"
	a.hosts[76] = h

	r := a.LiveOpen("v", 76, "", "falsch", "", false)
	if r.Login.Code != "hostkey-unknown" || r.State != nil {
		t.Fatalf("neuer Server: %+v", r)
	}
	fp := r.Login.Fingerprint
	if r = a.LiveOpen("v", 76, "", "falsch", fp, true); r.Login.Code != "auth-required" || r.Login.Message != "Benutzer oder Passwort falsch" || a.rememberedHostPassword(h, termix.SSH) != "" {
		t.Fatalf("falsches Passwort: %+v", r)
	}
	if r = a.LiveOpen("v", 76, "", "geheim", "", true); !r.Login.OK || r.State == nil || r.State.Hostname != "debian-01" {
		t.Fatalf("%+v", r)
	}
	if a.rememberedHostPassword(h, termix.SSH) != "geheim" {
		t.Fatal("Passwort nicht gemerkt")
	}
	// The same fixed script every time, on the same connection.
	if got := commands.Load(); got != livestate.Command+"\n"+livestate.Script {
		t.Fatalf("Befehl: %q", got)
	}
	for range 2 {
		if r = a.LiveRefresh("v"); !r.Login.OK || r.State == nil {
			t.Fatalf("%+v", r)
		}
	}
	if count.Load() != 1 {
		t.Fatalf("%d Anmeldungen statt einer", count.Load())
	}

	// Locked: nothing is sent, afterwards it goes on.
	commands.Store("")
	a.lock = &applock.Lock{}
	a.lock.Engage(applock.ReasonManual)
	if r = a.LiveRefresh("v"); r.Login.Code != "locked" || r.State != nil || commands.Load() != "" {
		t.Fatalf("gesperrt: %+v", r)
	}
	if r = a.LiveOpen("v2", 76, "", "", "", false); r.Login.Code != "locked" {
		t.Fatalf("gesperrt: %+v", r)
	}
	a.lock = nil
	if r = a.LiveRefresh("v"); !r.Login.OK {
		t.Fatalf("%+v", r)
	}

	// The server stops answering: a message after the time limit, then closed.
	shortLimit(t, sshterm.StepState, 300*time.Millisecond)
	out.Store("")
	if r = a.LiveRefresh("v"); r.Login.Code != "timeout" {
		t.Fatalf("%+v", r)
	}
	if r = a.LiveRefresh("v"); r.Login.Code != "closed" {
		t.Fatalf("%+v", r)
	}
	if r = a.LiveOpen("v", 76, "", "", "", false); r.Login.Code != "timeout" || !strings.Contains(r.Login.Message, "beantwortet die Abfrage aber nicht") {
		t.Fatalf("%+v", r)
	}

	// No Linux.
	out.Store("'/bin/sh' is not recognized")
	if r = a.LiveOpen("v", 76, "", "", "", false); r.Login.OK || r.Login.Code != "no-state" || !strings.Contains(r.Login.Message, "nur für Linux") {
		t.Fatalf("%+v", r)
	}

	// The Zentrale does not allow to connect.
	a.access = map[int]hostsource.HostAccess{76: {Manage: true, Reason: "Tier 0"}}
	if r = a.LiveOpen("v", 76, "", "geheim", "", false); r.Login.OK || r.Login.Message != "Tier 0" {
		t.Fatalf("%+v", r)
	}
	a.access = nil

	a.LiveClose("v")
	if len(a.sess.live) != 0 {
		t.Fatal("Verbindung bleibt offen")
	}
	if s := logged.String(); strings.Contains(s, "geheim") || strings.Contains(s, "debian-01") || strings.Contains(s, "192.0.2.7") {
		t.Fatal("Werte oder Passwort im Protokoll")
	}
}

// Server off and a silent Bitwarden: a clear message, never an endless wait.
func TestLiveStateNoAnswer(t *testing.T) {
	var out atomic.Value
	out.Store("")
	port, _, _ := liveServer(t, &out)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	off := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if r := profileApp(t, nil, "tux", off).LiveOpen("v", 76, "", "geheim", "", false); r.Login.OK || !strings.Contains(r.Login.Message, "nicht erreichbar") {
		t.Fatalf("%+v", r)
	}
	// Under Linux there is no agent pipe; the answer of a silent agent is tested in internal/sshterm.
	a := profileApp(t, &logins.Profile{Name: "Supertux", User: "tux", Method: logins.MethodAgent}, "", port)
	if r := a.LiveOpen("v", 76, "", "", "", false); !sshterm.IsAgentCode(r.Login.Code) {
		t.Fatalf("%+v", r)
	}
	// Closing the view ends the attempt.
	a = profileApp(t, nil, "tux", port)
	fp := a.LiveOpen("v", 76, "", "geheim", "", false).Login.Fingerprint
	done := make(chan LiveResult, 1)
	go func() { done <- a.LiveOpen("v", 76, "", "geheim", fp, false) }()
	time.Sleep(300 * time.Millisecond)
	a.LiveClose("v")
	select {
	case r := <-done:
		if r.Login.Code != "cancelled" {
			t.Fatalf("%+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("hängt")
	}
}

// Against real servers, see tools/test-live.sh.
func TestLiveReal(t *testing.T) {
	server := os.Getenv("RAXOON_LIVE_TEST")
	if server == "" {
		t.Skip("nur mit tools/test-live.sh")
	}
	open := func(user, password string, jump bool) LiveResult {
		t.Helper()
		a := profileApp(t, nil, "", 22)
		h := a.hosts[76]
		h.Tags, h.IP, h.Username = nil, server, user
		if jump {
			h.JumpHostIDs = []int{77}
			a.hosts[77] = termix.Host{ID: 77, Name: "sprung", IP: os.Getenv("RAXOON_LIVE_JUMP"), Port: 22, Username: "tux",
				ConnectionType: termix.SSH, Tags: []string{logins.Tag("Sprung")}}
			if _, err := a.SaveLoginProfiles([]logins.Profile{{Name: "Sprung", User: "tux", Method: logins.MethodPassword, AllowSave: true}}); err != nil {
				t.Fatal(err)
			}
			if err := a.SetLoginPassword("Sprung", "geheim"); err != nil {
				t.Fatal(err)
			}
		}
		a.hosts[76] = h
		var r LiveResult
		trust := ""
		for range 3 { // one question per new server
			if r = a.LiveOpen("v", 76, "", password, trust, false); r.Login.Code != "hostkey-unknown" {
				break
			}
			trust = r.Login.Fingerprint
		}
		if r.Login.OK {
			if again := a.LiveRefresh("v"); !again.Login.OK || again.State.CPU == nil {
				t.Fatalf("Aktualisieren: %+v", again)
			}
		}
		return r
	}
	old := askTrust
	defer func() { askTrust = old }()
	askTrust = func(context.Context, string, string) bool { return true }
	for _, c := range []struct {
		user string
		jump bool
	}{{"tux", false}, {"fisch", false}, {"tux", true}} {
		r := open(c.user, "geheim", c.jump)
		if !r.Login.OK || !strings.HasPrefix(r.State.OS, "Debian") || r.State.CPU == nil || r.State.Memory == nil || len(r.State.Disks) == 0 ||
			len(r.State.Networks) == 0 || len(r.State.Networks[0].Addresses) == 0 {
			t.Fatalf("%+v: %+v %+v", c, r.Login, r.State)
		}
		t.Logf("%+v: %s, CPU %.0f %%, %d Laufwerk(e)", c, r.State.OS, *r.State.CPU, len(r.State.Disks))
	}
	if r := open("tux", "falsch", false); r.Login.Code != "auth-required" {
		t.Fatalf("%+v", r)
	}
	if r := open("gesperrt", "geheim", false); r.Login.Code != "no-state" {
		t.Fatalf("Konto ohne Befehle: %+v", r)
	}
}
