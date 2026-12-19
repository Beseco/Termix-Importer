package applock

import (
	"errors"
	"fmt"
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
