package applock

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fakeVerifier struct{ results []error }

func (f *fakeVerifier) Method() string { return "password" }
func (f *fakeVerifier) Verify(uintptr, string) error {
	r := f.results[0]
	f.results = f.results[1:]
	return r
}

func TestUnlockAndThrottle(t *testing.T) {
	wrong := errors.New("falsch")
	v := &fakeVerifier{results: []error{ErrCancelled, wrong, wrong, wrong, nil}}
	var changes []State
	l := &Lock{Verifier: v, OnChange: func(s State) { changes = append(changes, s) }}
	l.Engage(ReasonStart)
	if !l.Locked() || l.State().Reason != ReasonStart {
		t.Fatal("must start locked")
	}
	if err := l.Unlock("x"); !errors.Is(err, ErrCancelled) || !l.Locked() {
		t.Fatal("cancel keeps it locked and does not count")
	}
	l.Unlock("x")
	l.Unlock("x")
	if l.State().WaitSecs != 0 {
		t.Fatal("no throttling before the third failure")
	}
	l.Unlock("x")
	if w := l.State().WaitSecs; w < 29 || w > 31 {
		t.Fatalf("third failure must block ~30 s, got %d", w)
	}
	if err := l.Unlock("x"); err == nil || !l.Locked() {
		t.Fatal("blocked attempts must not reach the verifier")
	}
	l.blockTil = time.Time{} // time passes
	if err := l.Unlock("x"); err != nil || l.Locked() {
		t.Fatalf("correct verification must unlock: %v", err)
	}
	if len(changes) == 0 || changes[len(changes)-1].Locked {
		t.Fatal("OnChange must report the unlock")
	}
}

func TestUnavailableDoesNotCount(t *testing.T) {
	unavail := fmt.Errorf("Hello: DeviceNotPresent: %w", ErrUnavailable)
	l := &Lock{Verifier: &fakeVerifier{results: []error{unavail, unavail, unavail, unavail}}}
	l.Engage(ReasonSession)
	for range 4 {
		l.Unlock("x")
	}
	if l.State().WaitSecs != 0 {
		t.Fatal("an unavailable method must not count as a failed attempt")
	}
	if err := l.UnlockWith(&fakeVerifier{results: []error{nil}}, "x"); err != nil || l.Locked() {
		t.Fatalf("UnlockWith must use the given verifier: %v", err)
	}
}

func TestWatch(t *testing.T) {
	l := &Lock{Verifier: &fakeVerifier{}, IdleAfter: func() time.Duration { return time.Minute }}
	stop := make(chan struct{})
	sessionLocked := false
	idle := 10 * time.Second
	done := make(chan struct{})
	go func() {
		l.Watch(stop, func() bool { return sessionLocked }, func() time.Duration { return idle })
		close(done)
	}()
	time.Sleep(2500 * time.Millisecond)
	if l.Locked() {
		t.Fatal("must not lock while active")
	}
	idle = 2 * time.Minute
	time.Sleep(2500 * time.Millisecond)
	if !l.Locked() || l.State().Reason != ReasonIdle {
		t.Fatalf("must lock after inactivity: %+v", l.State())
	}
	close(stop)
	<-done
}

// Only a clean "Verified" unlocks; a crashed helper leads to the sign-in dialog.
func TestHelloResult(t *testing.T) {
	crash := errors.New("exit status 0xc0000005")
	for _, c := range []struct {
		out  string
		run  error
		want error
	}{
		{"Verified\r\n", nil, nil},
		{"Canceled", nil, ErrCancelled},
		{"DeviceBusy", nil, ErrUnavailable},
		{"", crash, ErrHelper},
		{"", nil, ErrHelper},
		{"Verified", crash, ErrHelper},
		{"Error 0x80070057 falscher Parameter", crash, ErrHelper},
		{"NotVerified", nil, ErrHelper},
	} {
		if got := helloResult(c.out, c.run); !errors.Is(got, c.want) || (c.want == nil) != (got == nil) {
			t.Errorf("%q/%v: %v, want %v", c.out, c.run, got, c.want)
		}
	}
	if err := helloResult("RetriesExhausted", nil); err == nil || errors.Is(err, ErrUnavailable) {
		t.Errorf("RetriesExhausted must count as a failed attempt: %v", err)
	}
	if !errors.Is(ErrHelper, ErrUnavailable) {
		t.Error("ErrHelper must lead to the sign-in dialog")
	}
}

type panicVerifier struct{}

func (panicVerifier) Method() string               { return "hello" }
func (panicVerifier) Verify(uintptr, string) error { panic("kaputt") }

func TestPanicKeepsLocked(t *testing.T) {
	l := &Lock{Verifier: panicVerifier{}}
	l.Engage(ReasonStart)
	for i := 0; i < 2; i++ { // the second try must not say "läuft bereits"
		if err := l.Unlock("x"); err == nil || !strings.Contains(err.Error(), "kaputt") || !l.Locked() {
			t.Fatalf("%v, locked %v", err, l.Locked())
		}
	}
}
