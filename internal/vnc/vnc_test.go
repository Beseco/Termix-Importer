package vnc

import (
	"bytes"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"termix-explorer/internal/sshterm"
)

const pw = "geheim12"

var screen = append(binary.BigEndian.AppendUint32(append([]byte{4, 0, 3, 0}, make([]byte, 16)...), 4), "Test"...)

// serve runs f for every connection to a new server.
func serve(t *testing.T, f func(c net.Conn)) sshterm.Target {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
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
			go func() { defer c.Close(); f(c) }()
		}
	}()
	return sshterm.Target{Address: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}
}

// fake is a VNC server up to its screen; then it hands the connection to rest.
func fake(version string, types []byte, rest func(net.Conn)) func(net.Conn) {
	return func(c net.Conn) {
		io.WriteString(c, version)
		v := make([]byte, 12)
		io.ReadFull(c, v)
		var sec byte
		if string(v) == "RFB 003.003\n" {
			sec = types[0]
			c.Write([]byte{0, 0, 0, sec})
		} else {
			c.Write(append([]byte{byte(len(types))}, types...))
			b := make([]byte, 1)
			io.ReadFull(c, b)
			sec = b[0]
		}
		if sec == secVNC {
			ch := [16]byte{1, 2, 3, 4, 5}
			c.Write(ch[:])
			got := make([]byte, 16)
			io.ReadFull(c, got)
			if subtle.ConstantTimeCompare(got, answer(ch, pw)) == 0 {
				c.Write([]byte{0, 0, 0, 1})
				if string(v) == "RFB 003.008\n" {
					c.Write(append([]byte{0, 0, 0, 6}, "falsch"...))
				}
				return
			}
			c.Write([]byte{0, 0, 0, 0})
		} else if string(v) == "RFB 003.008\n" {
			c.Write([]byte{0, 0, 0, 0})
		}
		io.ReadFull(c, make([]byte, 1))
		c.Write(screen)
		if rest != nil {
			rest(c)
		}
	}
}

func cfg(t *testing.T) sshterm.Config {
	l := sshterm.Limits{}
	for s := range sshterm.DefaultLimits {
		l[s] = 300 * time.Millisecond
	}
	return sshterm.Config{KnownHostsFile: filepath.Join(t.TempDir(), "known_hosts"), Dial: net.DialTimeout, Limits: l}
}

func wantError(t *testing.T, err error, code, text string) {
	t.Helper()
	var e *sshterm.Error
	if !errors.As(err, &e) || e.Code != code || !strings.Contains(e.Message, text) {
		t.Fatalf("%v, erwartet %s: …%s…", err, code, text)
	}
}

func TestAnswerKey(t *testing.T) {
	// Value from OpenSSL: enc -des-ecb -nopad with the bits of each key byte reversed.
	ref := [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	if got := hex.EncodeToString(answer(ref, pw)); got != "443b3fb6adf1941f7c9ae9be9dc6e1ad" {
		t.Fatal(got)
	}
	var ch [16]byte
	a, b := answer(ch, "geheim12"), answer(ch, "geheim12-länger")
	if !bytes.Equal(a, b) {
		t.Fatal("nur die ersten 8 Zeichen zählen")
	}
	if bytes.Equal(a, answer(ch, "geheim1")) || !bytes.Equal(answer(ch, "ü"), answer(ch, "\u00fc")) || len(latin1("ü")) != 1 {
		t.Fatal("Schlüssel falsch gebildet")
	}
}

func TestLogin(t *testing.T) {
	want := append(append([]byte("RFB 003.008\n"), 1, 1, 0, 0, 0, 0), screen...)
	for _, v := range []string{"RFB 003.003\n", "RFB 003.005\n", "RFB 003.007\n", "RFB 003.008\n", "RFB 003.889\n", "RFB 004.001\n"} {
		for _, types := range [][]byte{{secNone}, {secVNC}, {secVNC, 19, secNone}} {
			tgt := serve(t, fake(v, types, nil))
			s, err := Connect(cfg(t), tgt, pw, nil)
			if err != nil {
				t.Fatalf("%q %v: %v", v, types, err)
			}
			var got bytes.Buffer
			parts := 0
			if err := s.Run(func(b []byte) {
				if got.Write(b); parts == 0 && len(b) != 12 {
					t.Error("Die Version muss allein ankommen, sonst bleibt noVNC stehen")
				}
				parts++
			}); err != errLost {
				t.Fatalf("Ende durch den Server: %v", err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("%q %v: Begrüßung %q", v, types, got.Bytes())
			}
		}
		_, err := Connect(cfg(t), serve(t, fake(v, []byte{secVNC}, nil)), "falsch", nil)
		wantError(t, err, sshterm.CodeAuth, "Passwort falsch")
		_, err = Connect(cfg(t), serve(t, fake(v, []byte{secVNC}, nil)), "", nil)
		wantError(t, err, sshterm.CodeAuth, "verlangt ein VNC-Passwort")
	}
}

func TestRefusals(t *testing.T) {
	text := func(s string) string { return string(binary.BigEndian.AppendUint32(nil, uint32(len(s)))) + s }
	say := func(parts ...string) func(net.Conn) {
		return func(c net.Conn) {
			for _, p := range parts {
				io.WriteString(c, p)
			}
			io.Copy(io.Discard, c)
		}
	}
	for _, c := range []struct {
		name  string
		serve func(net.Conn)
		text  string
	}{
		{"kein VNC", say("SSH-2.0-OpenSSH_9.6\r\n"), "spricht aber kein VNC"},
		{"Repeater", say("RFB 000.000\n"), "Repeater"},
		{"gesperrt", say("RFB 003.008\n", "\x00", text("Too many security failures")), "zu vielen falschen Passwörtern"},
		{"abgelehnt", say("RFB 003.008\n", "\x00", text("Nur\x1b[31m\n intern")), "abgelehnt: Nur [31m  intern"},
		{"andere Anmeldung", say("RFB 003.008\n", "\x02\x13\x05"), "TLS (VeNCrypt), RealVNC"},
		{"unbekannte Anmeldung", say("RFB 003.008\n", "\x01\x63"), "nicht unterstützt. Bitte"},
		{"legt auf", func(c net.Conn) { io.WriteString(c, "RFB 003.008\n") }, "während der Anmeldung geschlossen"},
		{"riesiger Name", say("RFB 003.008\n", "\x01\x01", "\x00\x00\x00\x00", string(make([]byte, 20)), "\xff\xff\xff\xff"), "ungültige Angaben"},
		{"riesiger Grund", func(c net.Conn) {
			io.WriteString(c, "RFB 003.008\n\x00\xff\xff\xff\xff"+strings.Repeat("x", 9000))
			time.Sleep(time.Second)
		}, "abgelehnt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Connect(cfg(t), serve(t, c.serve), pw, nil)
			wantError(t, err, "error", c.text)
		})
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	_, err := Connect(cfg(t), sshterm.Target{Address: "127.0.0.1", Port: port}, pw, nil)
	wantError(t, err, "error", "nimmt keine VNC-Verbindung an")
}

// No step waits forever.
func TestSilentServer(t *testing.T) {
	for _, c := range []struct{ says, text string }{
		{"", "Läuft dort wirklich VNC?"},
		{"RFB 003.008\n", "Läuft dort wirklich VNC?"},
		{"RFB 003.008\n\x01\x02", "Anmeldung nicht beantwortet"},
		{"RFB 003.008\n\x01\x01\x00\x00\x00\x00", "schickt aber kein Bild"},
	} {
		start := time.Now()
		_, err := Connect(cfg(t), serve(t, func(n net.Conn) { io.WriteString(n, c.says); io.Copy(io.Discard, n) }), pw, nil)
		wantError(t, err, sshterm.CodeTimeout, c.text)
		if time.Since(start) > 3*time.Second {
			t.Fatal("zu lange gewartet")
		}
	}
}

// hello is what the viewer sends before its first message.
var viewerHello = []byte("RFB 003.008\n\x01\x01")

var (
	keyA       = []byte{4, 1, 0, 0, 0, 0, 0, 'a'}
	keyAUp     = []byte{4, 0, 0, 0, 0, 0, 0, 'a'}
	qemu       = []byte{255, 0, 0, 1, 0, 0, 0, 'b', 0, 0, 0, 48}
	qemuUp     = []byte{255, 0, 0, 0, 0, 0, 0, 'b', 0, 0, 0, 48}
	click      = []byte{5, 1, 0, 10, 0, 20}
	clickUp    = []byte{5, 0, 0, 10, 0, 20}
	clickExt   = []byte{5, 0x80, 0, 10, 0, 20, 1}
	clickExtUp = []byte{5, 0x80, 0, 10, 0, 20, 0}
	clip       = []byte{6, 0, 0, 0, 0, 0, 0, 3, 'a', 'b', 'c'}
	clipExt    = []byte{6, 0, 0, 0, 0xff, 0xff, 0xff, 0xfc, 8, 0, 0, 1}
	resize     = append([]byte{251, 0, 4, 0, 3, 0, 1, 0}, make([]byte, 16)...)
	power      = []byte{250, 0, 1, 2}
	update     = []byte{3, 1, 0, 0, 0, 0, 4, 0, 3, 0}
	encs       = []byte{2, 0, 0, 2, 0, 0, 0, 7, 0, 0, 0, 0}
	format     = make([]byte, 20)
	cont       = []byte{150, 1, 0, 0, 0, 0, 4, 0, 3, 0}
	fence      = []byte{248, 0, 0, 0, 0, 0, 0, 1, 2, 'x', 'y'}
)

type wire struct{ bytes.Buffer }

func (*wire) Close() error { return nil }

// While locked no input reaches the server, but the connection stays in step.
func TestLockDropsInput(t *testing.T) {
	all := [][]byte{format, encs, keyA, update, keyAUp, qemu, qemuUp, click, clickUp, clickExt, clickExtUp, clip, cont, clipExt, fence, resize, power, update}
	stream := bytes.Join(all, nil)
	quiet := bytes.Join([][]byte{format, encs, update, cont, fence, update}, nil)
	for _, c := range []struct {
		locked bool
		want   []byte
	}{{false, stream}, {true, quiet}} {
		for _, size := range []int{1, 7, 1000} { // any split of the data
			w := &wire{}
			s := newSession(w, nil, func() bool { return c.locked })
			for d := append(append([]byte(nil), viewerHello...), stream...); len(d) > 0; {
				n := min(size, len(d))
				if err := s.Write(d[:n]); err != nil {
					t.Fatal(err)
				}
				d = d[n:]
			}
			if !bytes.Equal(w.Bytes(), c.want) {
				t.Fatalf("gesperrt=%v, Stücke zu %d: %x", c.locked, size, w.Bytes())
			}
		}
	}
}

// A key or button held while the lock engages does not stay pressed.
func TestRelease(t *testing.T) {
	var locked atomic.Bool
	w := &wire{}
	s := newSession(w, nil, locked.Load)
	s.Write(bytes.Join([][]byte{viewerHello, qemu, clickExt}, nil))
	locked.Store(true)
	w.Reset()
	s.Release()
	if want := append(append([]byte(nil), qemuUp...), clickExtUp...); !bytes.Equal(w.Bytes(), want) {
		t.Fatalf("%x", w.Bytes())
	}
	w.Reset()
	s.Release()
	locked.Store(false)
	s.Write(bytes.Join([][]byte{keyA, keyAUp, click, clickUp}, nil))
	w.Reset()
	if s.Release(); w.Len() != 0 {
		t.Fatalf("schon losgelassen: %x", w.Bytes())
	}
}

func TestBrokenViewer(t *testing.T) {
	for _, b := range [][]byte{{99}, {6, 0, 0, 0, 0x7f, 0xff, 0xff, 0xff}, {6, 0, 0, 0, 0x80, 0, 0, 0}} {
		s := newSession(&wire{}, nil, nil)
		if s.Write(append(append([]byte(nil), viewerHello...), b...)) == nil {
			t.Fatalf("%x angenommen", b)
		}
	}
}

func TestCloseAndStuckServer(t *testing.T) {
	old := writeLimit
	defer func() { writeLimit = old }()
	writeLimit = 200 * time.Millisecond
	hold := make(chan struct{})
	defer close(hold)
	tgt := serve(t, fake("RFB 003.008\n", []byte{secNone}, func(net.Conn) { <-hold }))
	open := func() (*Session, chan error) {
		s, err := Connect(cfg(t), tgt, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- s.Run(func([]byte) {}) }()
		return s, done
	}
	ended := func(done chan error, want error) {
		t.Helper()
		select {
		case err := <-done:
			if err != want {
				t.Fatalf("%v, erwartet %v", err, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("hängt")
		}
	}
	s, done := open()
	s.Close()
	ended(done, nil)
	s, done = open() // the server does not read any more
	s.Write(viewerHello)
	big := append([]byte{6, 0, 0, 0, 0, 0x7f, 0, 0}, make([]byte, 0x7f0000)...)
	for range 5 {
		if s.Write(big) != nil {
			break
		}
	}
	ended(done, errStuck)
}
