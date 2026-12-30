package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/localshell"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/store"
)

type fakeAdmin struct {
	*io.PipeReader
	w     *io.PipeWriter
	mu    sync.Mutex
	input string
	done  chan struct{}
	once  sync.Once
}

func (f *fakeAdmin) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input += string(p)
	return len(p), nil
}
func (f *fakeAdmin) Resize(int, int) error { return nil }
func (f *fakeAdmin) Wait() (int, error)    { <-f.done; return 0, nil }
func (f *fakeAdmin) Close() error {
	f.once.Do(func() { close(f.done); f.w.Close() })
	return nil
}

func adminApp(t *testing.T, start func(context.Context, localshell.StepFunc) (localshell.Proc, error)) (*App, chan string) {
	t.Helper()
	events := make(chan string, 20)
	old := emitEvent
	emitEvent = func(_ context.Context, name string, data ...any) {
		s := name
		for _, d := range data {
			if v, ok := d.(string); ok {
				s += "|" + v
			}
		}
		events <- s
	}
	t.Cleanup(func() { emitEvent = old })
	a := NewApp(&store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()})
	a.ctx = context.Background()
	a.sess.local = localshell.NewManagerWith([]localshell.Shell{{ID: localshell.Cmd, Name: "Eingabeaufforderung", Admin: true}}, nil,
		func(ctx context.Context, _ localshell.Shell, _, _ int, _ uintptr, onStep localshell.StepFunc) (localshell.Proc, error) {
			return start(ctx, onStep)
		})
	return a, events
}

func nextEvent(t *testing.T, events chan string, want string) {
	t.Helper()
	select {
	case e := <-events:
		if !strings.HasPrefix(e, want) {
			t.Fatalf("%q statt %q", e, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("%q kam nicht an", want)
	}
}

func TestAdminConsoleInTab(t *testing.T) {
	r, w := io.Pipe()
	f := &fakeAdmin{PipeReader: r, w: w, done: make(chan struct{})}
	a, events := adminApp(t, func(_ context.Context, onStep localshell.StepFunc) (localshell.Proc, error) {
		onStep(localshell.StepConsent, time.Second)
		return f, nil
	})
	if r := a.LocalShellOpenAdmin("s", localshell.Cmd, 80, 25); !r.OK {
		t.Fatalf("%+v", r)
	}
	nextEvent(t, events, "session:status|s|Bitte die Nachfrage von Windows")
	_, _ = w.Write([]byte("C:\\>"))
	nextEvent(t, events, "ssh:data|s|"+base64.StdEncoding.EncodeToString([]byte("C:\\>")))
	a.SSHWrite("s", "vorher")
	// Locked: nothing reaches the console and no new one opens.
	a.lock = &applock.Lock{}
	a.lock.Engage(applock.ReasonManual)
	a.SSHWrite("s", "gesperrt")
	if r := a.LocalShellOpenAdmin("t", localshell.Cmd, 80, 25); r.OK || r.Message != errLocked.Error() {
		t.Fatalf("%+v", r)
	}
	f.mu.Lock()
	got := f.input
	f.mu.Unlock()
	if got != "vorher" {
		t.Fatalf("Eingaben: %q", got)
	}
	a.sess.closeAll() // Raxoon ends
	nextEvent(t, events, "ssh:closed|s|")
	select {
	case <-f.done:
	default:
		t.Fatal("Die Konsole läuft weiter")
	}
}

func TestAdminConsoleNotOpened(t *testing.T) {
	waiting := make(chan struct{})
	for code, start := range map[string]func(context.Context, localshell.StepFunc) (localshell.Proc, error){
		"declined": func(context.Context, localshell.StepFunc) (localshell.Proc, error) {
			return nil, localshell.ErrDeclined
		},
		"error": func(context.Context, localshell.StepFunc) (localshell.Proc, error) { return nil, errors.New("kaputt") },
		sshterm.CodeCancelled: func(ctx context.Context, _ localshell.StepFunc) (localshell.Proc, error) {
			close(waiting)
			<-ctx.Done()
			return nil, ctx.Err()
		},
	} {
		a, _ := adminApp(t, start)
		if code == sshterm.CodeCancelled {
			go func() { <-waiting; a.SSHClose("s") }()
		}
		if r := a.LocalShellOpenAdmin("s", localshell.Cmd, 80, 25); r.OK || r.Code != code || r.Message == "" {
			t.Errorf("%s: %+v", code, r)
		}
		if a.sess.local.Has("s") {
			t.Errorf("%s: Tab gilt als offen", code)
		}
	}
}
