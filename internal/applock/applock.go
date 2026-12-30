// Package applock locks Raxoon: at start, when Windows locks the
// session and after inactivity. Unlocking proves the Windows user is present
// — with Windows Hello when set up, otherwise with the Windows sign-in
// dialog (password checked by Windows, never stored).
package applock

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Reasons for a lock.
const (
	ReasonStart   = "start"
	ReasonSession = "session" // Windows locked the screen
	ReasonIdle    = "idle"
	ReasonManual  = "manual"
)

// ErrCancelled: the user closed the dialog.
var ErrCancelled = errors.New("abgebrochen")

// ErrUnavailable: the method cannot be used right now (e.g. Windows Hello in
// a remote desktop session). Not counted as a failed attempt.
var ErrUnavailable = errors.New("Anmeldeverfahren hier nicht verfügbar")

// ErrHelper: the Windows Hello helper crashed or answered something unexpected.
// It wraps ErrUnavailable, so the sign-in dialog takes over.
var ErrHelper = fmt.Errorf("Windows Hello hat nicht funktioniert: %w", ErrUnavailable)

// helloResult judges the helper's answer. Only a clean "Verified" unlocks;
// everything unknown (crash, empty or garbled output) counts as "not available".
func helloResult(out string, runErr error) error {
	res := strings.TrimSpace(out)
	switch res {
	case "Verified":
		if runErr == nil {
			return nil
		}
	case "Canceled":
		return ErrCancelled
	case "RetriesExhausted":
		return errors.New("Windows Hello: zu viele Fehlversuche")
	case "DeviceNotPresent", "NotConfiguredForUser", "DisabledByPolicy", "DeviceBusy":
		return fmt.Errorf("Windows Hello: %s: %w", res, ErrUnavailable)
	}
	if len(res) > 200 {
		res = res[:200]
	}
	return fmt.Errorf("%w (Antwort %q, Ende: %v)", ErrHelper, res, runErr)
}

// safeVerify turns a panic of a verifier into an error: Raxoon stays open and locked.
func safeVerify(v Verifier, parent uintptr, message string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Entsperren fehlgeschlagen: %v", r)
		}
	}()
	return v.Verify(parent, message)
}

// State is shown by the lock screen.
type State struct {
	Locked   bool   `json:"locked"`
	Reason   string `json:"reason"`
	Since    string `json:"since"`
	Method   string `json:"method"`   // hello | password
	WaitSecs int    `json:"waitSecs"` // throttling after failed attempts
}

// Verifier proves the Windows user is present.
type Verifier interface {
	Method() string // hello | password
	Verify(parent uintptr, message string) error
}

// Lock is the app's lock state machine.
type Lock struct {
	Verifier  Verifier
	OnChange  func(State)
	IdleAfter func() time.Duration // 0 = never
	Parent    func() uintptr

	mu       sync.Mutex
	locked   bool
	reason   string
	since    time.Time
	failures int
	blockTil time.Time
	busy     bool
}

func (l *Lock) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stateLocked()
}

func (l *Lock) stateLocked() State {
	st := State{Locked: l.locked, Reason: l.reason}
	if l.Verifier != nil {
		st.Method = l.Verifier.Method()
	}
	if l.locked {
		st.Since = l.since.Format(time.RFC3339)
	}
	if w := time.Until(l.blockTil); w > 0 {
		st.WaitSecs = int(w.Seconds()) + 1
	}
	return st
}

// Locked reports whether sensitive actions must be refused.
func (l *Lock) Locked() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.locked
}

// Engage locks (no-op when already locked).
func (l *Lock) Engage(reason string) {
	l.mu.Lock()
	if l.locked {
		l.mu.Unlock()
		return
	}
	l.locked, l.reason, l.since = true, reason, time.Now()
	st := l.stateLocked()
	l.mu.Unlock()
	if l.OnChange != nil {
		l.OnChange(st)
	}
}

// Unlock asks the verifier. After 3 failed attempts further tries are
// blocked for 30 s (60 s, 120 s …) to protect the Windows account from lockout.
func (l *Lock) Unlock(message string) error { return l.UnlockWith(l.Verifier, message) }

// UnlockWith is Unlock with a specific verifier (e.g. password instead of Hello).
func (l *Lock) UnlockWith(v Verifier, message string) error {
	l.mu.Lock()
	if !l.locked {
		l.mu.Unlock()
		return nil
	}
	if l.busy {
		l.mu.Unlock()
		return errors.New("Anmeldung läuft bereits")
	}
	if w := time.Until(l.blockTil); w > 0 {
		l.mu.Unlock()
		return errors.New("zu viele Fehlversuche — bitte warten")
	}
	l.busy = true
	l.mu.Unlock()

	var parent uintptr
	if l.Parent != nil {
		parent = l.Parent()
	}
	err := safeVerify(v, parent, message)

	l.mu.Lock()
	l.busy = false
	switch {
	case err == nil:
		l.locked, l.failures, l.blockTil = false, 0, time.Time{}
	case errors.Is(err, ErrCancelled), errors.Is(err, ErrUnavailable):
	default:
		l.failures++
		if l.failures >= 3 {
			l.blockTil = time.Now().Add(time.Duration(30<<uint(min(l.failures-3, 4))) * time.Second)
		}
	}
	st := l.stateLocked()
	l.mu.Unlock()
	if l.OnChange != nil {
		l.OnChange(st)
	}
	return err
}

// Watch locks on Windows session lock and inactivity until stop is closed.
func (l *Lock) Watch(stop <-chan struct{}, sessionLocked func() bool, idle func() time.Duration) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if sessionLocked != nil && sessionLocked() {
				l.Engage(ReasonSession)
				continue
			}
			if l.IdleAfter != nil && idle != nil {
				if max := l.IdleAfter(); max > 0 && idle() >= max {
					l.Engage(ReasonIdle)
				}
			}
		}
	}
}
