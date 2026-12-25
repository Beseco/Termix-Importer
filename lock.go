package main

import (
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/rdpembed"
	"termix-explorer/internal/rdphost"
	"termix-explorer/internal/store"
)

var errLocked = errors.New("Raxoon ist gesperrt")

// autoVerifier uses Windows Hello when it is set up, otherwise the Windows
// sign-in dialog. Availability is checked once. In a remote desktop session,
// or when Hello reports its device missing, it uses the sign-in dialog.
type autoVerifier struct {
	once  sync.Once
	inner applock.Verifier
	pw    applock.Verifier // sign-in dialog (tests replace it)
}

// password is the Windows sign-in dialog, the way in when Hello fails.
func (v *autoVerifier) password() applock.Verifier {
	if v.pw != nil {
		return v.pw
	}
	return applock.PasswordVerifier{}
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
		return v.password().Verify(parent, msg)
	}
	err := v.pick().Verify(parent, msg)
	if errors.Is(err, applock.ErrUnavailable) {
		log.Printf("Entsperren: weiter mit Windows-Kennwort, weil: %v", err)
		if errors.Is(err, applock.ErrHelper) {
			msg = "Windows Hello hat nicht funktioniert. Bitte mit dem Windows-Kennwort entsperren."
		}
		return v.password().Verify(parent, msg)
	}
	return err
}

// lockDisabledForTests: only in the isolated test mode (own data directory
// and secret namespace), so it can never open the real profile unlocked.
func lockDisabledForTests() bool {
	return store.Env("NOLOCK") == "1" && store.Env("HOME") != ""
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
				a.sess.releaseInput()
				a.sess.rdp.HideAll() // native windows sit above the lock screen otherwise
			}
			runtime.EventsEmit(a.ctx, "lock:changed", st)
		},
	}
	testMode := store.Env("HOME") != ""
	if testMode && store.Env("LOCKPREVIEW") == "1" {
		a.lock.Engage(applock.ReasonManual) // lock screen without opening the sign-in dialog
		return
	}
	if !s.AppLock || lockDisabledForTests() {
		return
	}
	a.lock.Engage(applock.ReasonStart)
	a.startLockWatch()
	go a.lock.Verifier.Method() // pick the method early (helper start takes a moment)
}

// startLockWatch starts the watcher (Windows lock, idle time) once. It reads the settings on
// every round, so it also works when the lock is switched on later (e.g. by a policy of the
// Zentrale that arrives while Raxoon is running).
func (a *App) startLockWatch() {
	if a.lock == nil || lockDisabledForTests() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lockStop != nil {
		return
	}
	a.lockStop = make(chan struct{})
	go a.lock.Watch(a.lockStop, func() bool {
		st, err := a.store.Settings()
		return err == nil && st.AppLock && applock.SessionLocked()
	}, applock.IdleTime)
}

func (a *App) locked() bool { return a.lock != nil && a.lock.Locked() }

// LockState is shown by the lock screen.
func (a *App) LockState() applock.State { return a.lock.State() }

// Unlock shows Windows Hello or the Windows sign-in dialog.
func (a *App) Unlock() error {
	log.Printf("Entsperren: Anfrage (%s)", a.lock.Verifier.Method())
	err := a.lock.Unlock("Bestätigen Sie Ihre Identität, um Raxoon zu entsperren.")
	return unlockResult(err)
}

// UnlockWithPassword uses the Windows sign-in dialog even when Windows Hello
// is set up (e.g. no fingerprint reader at hand).
func (a *App) UnlockWithPassword() error {
	log.Print("Entsperren: Anfrage (Windows-Kennwort gewählt)")
	err := a.lock.UnlockWith(applock.PasswordVerifier{}, "Bestätigen Sie Ihre Identität, um Raxoon zu entsperren.")
	return unlockResult(err)
}

// LockNow locks immediately (button in the navigation).
func (a *App) LockNow() {
	if s, err := a.store.Settings(); err == nil && s.AppLock && !lockDisabledForTests() {
		a.lock.Engage(applock.ReasonManual)
	}
}

// unlockResult writes the outcome to the log; a closed dialog is not an error.
func unlockResult(err error) error {
	switch {
	case err == nil:
		log.Print("Entsperren: erfolgreich")
	case errors.Is(err, applock.ErrCancelled):
		log.Print("Entsperren: abgebrochen")
		return nil
	default:
		log.Printf("Entsperren: fehlgeschlagen: %v", err)
	}
	return err
}
