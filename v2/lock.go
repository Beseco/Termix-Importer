package main

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/rdpembed"
	"termix-explorer/internal/rdphost"
)

var errLocked = errors.New("Termix Explorer ist gesperrt")

// autoVerifier uses Windows Hello when it is set up, otherwise the Windows
// sign-in dialog. Availability is checked once. In a remote desktop session,
// or when Hello reports its device missing, it uses the sign-in dialog.
type autoVerifier struct {
	once  sync.Once
	inner applock.Verifier
}

func (v *autoVerifier) pick() applock.Verifier {
	v.once.Do(func() {
		v.inner = applock.PasswordVerifier{}
		if exe, err := rdphost.Path(); err == nil && applock.HelloAvailable(exe) {
			v.inner = applock.HelloVerifier{Helper: exe}
		}
	})
	return v.inner
}

func (v *autoVerifier) Method() string {
	if applock.RemoteSession() {
		return applock.PasswordVerifier{}.Method()
	}
	return v.pick().Method()
}

func (v *autoVerifier) Verify(parent uintptr, msg string) error {
	if applock.RemoteSession() {
		return applock.PasswordVerifier{}.Verify(parent, msg)
	}
	err := v.pick().Verify(parent, msg)
	if errors.Is(err, applock.ErrUnavailable) {
		return applock.PasswordVerifier{}.Verify(parent, msg)
	}
	return err
}

// lockDisabledForTests: only in the isolated test mode (own data directory
// and secret namespace), so it can never open the real profile unlocked.
func lockDisabledForTests() bool {
	return os.Getenv("TERMIX_EXPLORER_NOLOCK") == "1" && os.Getenv("TERMIX_EXPLORER_HOME") != ""
}

func (a *App) initLock() {
	s, _ := a.store.Settings()
	a.lock = &applock.Lock{
		Verifier: &autoVerifier{},
		Parent:   func() uintptr { return rdpembed.FindWindow(uint32(os.Getpid()), "") },
		IdleAfter: func() time.Duration {
			st, err := a.store.Settings()
			if err != nil || !st.AppLock || st.AutoLockMinutes <= 0 {
				return 0
			}
			return time.Duration(st.AutoLockMinutes) * time.Minute
		},
		OnChange: func(st applock.State) {
			if st.Locked {
				a.sess.rdp.HideAll() // native windows sit above the lock screen otherwise
			}
			runtime.EventsEmit(a.ctx, "lock:changed", st)
		},
	}
	testMode := os.Getenv("TERMIX_EXPLORER_HOME") != ""
	if testMode && os.Getenv("TERMIX_EXPLORER_LOCKPREVIEW") == "1" {
		a.lock.Engage(applock.ReasonManual) // lock screen without opening the sign-in dialog
		return
	}
	if !s.AppLock || lockDisabledForTests() {
		return
	}
	a.lock.Engage(applock.ReasonStart)
	a.lockStop = make(chan struct{})
	go a.lock.Watch(a.lockStop, func() bool {
		st, err := a.store.Settings()
		return err == nil && st.AppLock && applock.SessionLocked()
	}, applock.IdleTime)
	go a.lock.Verifier.Method() // pick the method early (helper start takes a moment)
}

func (a *App) locked() bool { return a.lock != nil && a.lock.Locked() }

// LockState is shown by the lock screen.
func (a *App) LockState() applock.State { return a.lock.State() }

// Unlock shows Windows Hello or the Windows sign-in dialog.
func (a *App) Unlock() error {
	err := a.lock.Unlock("Bestätigen Sie Ihre Identität, um Termix Explorer zu entsperren.")
	if errors.Is(err, applock.ErrCancelled) {
		return nil
	}
	return err
}

// UnlockWithPassword uses the Windows sign-in dialog even when Windows Hello
// is set up (e.g. no fingerprint reader at hand).
func (a *App) UnlockWithPassword() error {
	err := a.lock.UnlockWith(applock.PasswordVerifier{}, "Bestätigen Sie Ihre Identität, um Termix Explorer zu entsperren.")
	if errors.Is(err, applock.ErrCancelled) {
		return nil
	}
	return err
}

// LockNow locks immediately (button in the navigation).
func (a *App) LockNow() {
	if s, err := a.store.Settings(); err == nil && s.AppLock && !lockDisabledForTests() {
		a.lock.Engage(applock.ReasonManual)
	}
}
