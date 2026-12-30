package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"termix-explorer/internal/applock"
)

type fakeVerifier struct {
	err   error
	calls int
	msg   string
}

func (f *fakeVerifier) Method() string { return "hello" }
func (f *fakeVerifier) Verify(_ uintptr, msg string) error {
	f.calls++
	f.msg = msg
	return f.err
}

func autoWith(hello, pw *fakeVerifier) *autoVerifier {
	v := &autoVerifier{pw: pw}
	v.once.Do(func() { v.inner = hello })
	return v
}

// When the Hello helper fails, the sign-in dialog takes over; Raxoon only
// opens if that one succeeds.
func TestUnlockFallsBackToPassword(t *testing.T) {
	if applock.RemoteSession() {
		t.Skip("remote session always uses the password")
	}
	broken := fmt.Errorf("%w (Absturz)", applock.ErrHelper)
	for _, c := range []struct {
		name            string
		hello, password error
		pwCalls         int
		locked          bool
	}{
		{"Hello in Ordnung", nil, nil, 0, false},
		{"Hilfsprogramm abgestürzt, Kennwort richtig", broken, nil, 1, false},
		{"Hilfsprogramm abgestürzt, Kennwort falsch", broken, errors.New("falsch"), 1, true},
		{"Hilfsprogramm abgestürzt, abgebrochen", broken, applock.ErrCancelled, 1, true},
		{"Hello abgebrochen", applock.ErrCancelled, nil, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			hello, pw := &fakeVerifier{err: c.hello}, &fakeVerifier{err: c.password}
			l := &applock.Lock{Verifier: autoWith(hello, pw)}
			l.Engage(applock.ReasonStart)
			_ = l.Unlock("x")
			if pw.calls != c.pwCalls || l.Locked() != c.locked {
				t.Fatalf("Kennwortfenster %d-mal, gesperrt %v", pw.calls, l.Locked())
			}
			if pw.calls > 0 && !strings.Contains(pw.msg, "Windows Hello hat nicht funktioniert") {
				t.Fatalf("Meldung: %q", pw.msg)
			}
		})
	}
}

func TestOpenLog(t *testing.T) {
	old := log.Writer()
	defer log.SetOutput(old)
	dir := t.TempDir()
	path := filepath.Join(dir, logName)
	if err := os.WriteFile(path, make([]byte, maxLogSize+1), 0o600); err != nil {
		t.Fatal(err)
	}
	done := openLog(dir)
	_ = unlockResult(errors.New("Testfehler"))
	done()
	if log.Writer() != io.Discard {
		t.Error("log still points to the closed file")
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "gestartet") || !strings.Contains(string(b), "Testfehler") {
		t.Fatalf("%v %q", err, b)
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Error("big log not rotated")
	}
	openLog(filepath.Join(dir, "fehlt"))() // must not fail
}
