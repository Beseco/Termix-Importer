//go:build windows

package localshell

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The test program plays Raxoon and, started once more, the helper.
func TestMain(m *testing.M) {
	if windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil {
		startupFlags = 0
	}
	if len(os.Args) > 1 && os.Args[1] == AdminArg {
		os.Exit(RunAdminHelper(os.Args[2:]))
	}
	os.Exit(m.Run())
}

type launcher = func(exe string) func([]string) (helperProc, error)

// starters are the ways to start the helper here: directly if this process has
// administrator rights, and through Windows with RAXOON_TEST_RUNAS=1. Without
// those rights Windows then asks; Wine never does (tools/test-adminkonsole.sh).
func starters(t *testing.T) map[string]launcher {
	t.Helper()
	m := map[string]launcher{}
	if windows.GetCurrentProcessToken().IsElevated() {
		m["direkt"] = plain
	}
	if os.Getenv("RAXOON_TEST_RUNAS") == "1" {
		m["runas"] = func(exe string) func([]string) (helperProc, error) {
			return func(args []string) (helperProc, error) { return runas(0, exe, args) }
		}
	}
	if len(m) == 0 {
		t.Skip("nur mit Administratorrechten (sonst fragt Windows nach)")
	}
	return m
}

func each(t *testing.T, f func(*testing.T, launcher)) {
	t.Helper()
	for name, l := range starters(t) {
		t.Run(name, func(t *testing.T) { f(t, l) })
	}
}

// plain starts exe as the helper without the Windows prompt.
func plain(exe string) func([]string) (helperProc, error) {
	return func(args []string) (helperProc, error) {
		cmd := exec.Command(exe, args...)
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		go cmd.Wait() //nolint:errcheck
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(cmd.Process.Pid))
		if err != nil {
			return nil, err
		}
		return newWinHelper(h)
	}
}

func testElevator(launch func([]string) (helperProc, error)) elevator {
	return elevator{self: selfPeer, listen: listenPipe, launch: launch,
		limits: map[AdminStep]time.Duration{StepConsent: 20 * time.Second, StepStart: 10 * time.Second}}
}

func self(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// The whole way with real pipe, real processes and a real console.
func TestAdminWindowsConsole(t *testing.T) {
	each(t, func(t *testing.T, launch launcher) {
		p, err := testElevator(launch(self(t))).start(context.Background(), Shell{ID: Cmd}, 100, 30, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		end := time.AfterFunc(20*time.Second, func() { p.Close() })
		defer end.Stop()
		if err := p.Resize(90, 28); err != nil {
			t.Fatal(err)
		}
		// One step after the other: what the console drew last may be lost when it ends.
		if _, err := p.Write([]byte("echo RAX%RANDOM:~0,0%OON & cd\r")); err != nil {
			t.Fatal(err)
		}
		out := ""
		buf := make([]byte, 4096)
		for s := ""; !strings.Contains(s, "raxoon") || !strings.Contains(s, "system32"); s = strings.ToLower(out) {
			n, err := p.Read(buf)
			out += string(buf[:n])
			if err != nil {
				t.Fatalf("Ausgabe %q: %v", out, err)
			}
		}
		if _, err := p.Write([]byte("exit 7\r")); err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, p)
		if code, err := p.Wait(); code != 7 || err != nil {
			t.Fatal(code, err)
		}
	})
}

// Closing the tab ends the helper, and with it the console.
func TestAdminWindowsClose(t *testing.T) {
	each(t, func(t *testing.T, launch launcher) {
		var h windows.Handle
		keep := func(args []string) (helperProc, error) {
			p, err := launch(self(t))(args)
			if err == nil {
				err = windows.DuplicateHandle(windows.CurrentProcess(), p.(*winHelper).h, windows.CurrentProcess(), &h, 0, false, windows.DUPLICATE_SAME_ACCESS)
			}
			return p, err
		}
		p, err := testElevator(keep).start(context.Background(), Shell{ID: Cmd}, 80, 25, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(h)
		go io.Copy(io.Discard, p) //nolint:errcheck
		_ = p.Close()
		if e, err := windows.WaitForSingleObject(h, 10000); err != nil || e != windows.WAIT_OBJECT_0 {
			t.Fatal("Der Helfer läuft weiter", e, err)
		}
	})
}

// Another program at either end is turned away.
func TestAdminWindowsForeign(t *testing.T) {
	each(t, func(t *testing.T, launch launcher) {
		other := filepath.Join(t.TempDir(), "anderes.exe")
		b, err := os.ReadFile(self(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(other, b, 0o755); err != nil {
			t.Fatal(err)
		}
		// The helper is another EXE: it refuses this Raxoon, and this Raxoon refuses it.
		if _, err := testElevator(launch(other)).start(context.Background(), Shell{ID: Cmd}, 80, 25, nil); err == nil {
			t.Fatal("fremdes Programm angenommen")
		}
		// Someone else is faster than the helper.
		var name string
		e := testElevator(func(args []string) (helperProc, error) {
			// Without administrator rights nobody even gets that far.
			if !windows.GetCurrentProcessToken().IsElevated() {
				return launch(other)(args)
			}
			n, _ := windows.UTF16PtrFromString(pipePrefix + name)
			h, err := windows.CreateFile(n, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
			if err != nil {
				return nil, err
			}
			t.Cleanup(func() { windows.CloseHandle(h) })
			if h, err := windows.CreateFile(n, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0); err == nil {
				windows.CloseHandle(h)
				t.Error("zweite Verbindung angenommen")
			}
			return launch(self(t))(args)
		})
		e.listen = func(n string) (adminPipe, error) { name = n; return listenPipe(n) }
		if _, err := e.start(context.Background(), Shell{ID: Cmd}, 80, 25, nil); err == nil {
			t.Fatal("fremde Verbindung angenommen")
		}
	})
}

func TestAdminWindowsUnknownConsole(t *testing.T) {
	each(t, func(t *testing.T, launch launcher) {
		_, err := testElevator(launch(self(t))).start(context.Background(), Shell{ID: `C:\Windows\System32\cmd.exe`}, 80, 25, nil)
		if err == nil || !strings.Contains(err.Error(), "nicht mit Administratorrechten") {
			t.Fatal(err)
		}
	})
}

func TestAdminWindowsPipe(t *testing.T) {
	// Closing wakes a waiting Accept.
	p, err := listenPipe("test-close")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := p.Accept(); done <- err }()
	time.Sleep(50 * time.Millisecond)
	_ = p.Close()
	select {
	case err := <-done:
		if !errors.Is(err, os.ErrClosed) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Accept hängt")
	}
	_ = p.Close()

	// The name cannot be taken over while Raxoon holds it.
	a, err := listenPipe("test-name")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if b, err := listenPipe("test-name"); err == nil {
		b.Close()
		t.Fatal("Pipe-Name doppelt vergeben")
	}
	// Only administrators and the read right for the owner.
	sd, err := windows.GetSecurityInfo(a.(*winPipe).h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	s := sd.String()
	t.Log(s)
	if strings.Count(s, "(") != 2 || !strings.Contains(s, ";;;BA)") || !strings.Contains(s, ";;;OW)") {
		t.Fatalf("Zugriffsrechte: %s", s)
	}
}

func TestAdminWindowsShells(t *testing.T) {
	for _, s := range Available() {
		t.Logf("%+v", s)
		if s.ID == Cmd && !s.Admin {
			t.Error("Eingabeaufforderung nicht als Administrator angeboten")
		}
	}
}

// The debug privilege is not left switched on for the console.
func TestAdminWindowsPrivilege(t *testing.T) {
	starters(t)
	restore, err := debugPrivilege()
	if err != nil {
		t.Fatal(err)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if p, err := pidPeer(windows.GetCurrentProcessId()); err != nil || !strings.HasPrefix(p.Path, `\Device\`) {
		t.Fatal(p, err)
	}
}
