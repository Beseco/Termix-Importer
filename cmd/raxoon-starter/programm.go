//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"termix-explorer/internal/zentraleupdate"
)

// program ist eine startbereite Fassung. Bei Paketen zeigt mem auf eine versiegelte Kopie im Arbeitsspeicher:
// Geprüft und ausgeführt werden dieselben Bytes, ein Austausch der Datei dazwischen bleibt wirkungslos.
type program struct {
	version string
	path    string
	mem     *os.File
}

func (p program) close() {
	if p.mem != nil {
		p.mem.Close()
	}
}

func openRegular(file string) (*os.File, error) {
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, zentraleupdate.ErrNotPackage
	}
	return f, nil
}

// header prüft Unterschrift und Eignung, noch nicht das Programm selbst.
func (s *starter) header(file, newerThan string) (zentraleupdate.Header, error) {
	f, err := openRegular(file)
	if err != nil {
		return zentraleupdate.Header{}, err
	}
	defer f.Close()
	h, err := zentraleupdate.ReadHeader(f, s.key)
	if err == nil {
		err = h.Suitable(newerThan, runtime.GOOS, runtime.GOARCH)
	}
	return h, err
}

// load prüft ein Paket vollständig und macht sein Programm startbereit.
func (s *starter) load(file, newerThan string) (program, error) {
	f, err := openRegular(file)
	if err != nil {
		return program{}, err
	}
	defer f.Close()
	h, err := zentraleupdate.ReadHeader(f, s.key)
	if err != nil {
		return program{}, err
	}
	if err := h.Suitable(newerThan, runtime.GOOS, runtime.GOARCH); err != nil {
		return program{}, err
	}
	const flags = unix.MFD_CLOEXEC | unix.MFD_ALLOW_SEALING
	fd, err := unix.MemfdCreate("raxoon-zentrale", flags|unix.MFD_EXEC)
	if errors.Is(err, unix.EINVAL) { // Kernel vor 6.3
		fd, err = unix.MemfdCreate("raxoon-zentrale", flags)
	}
	if err != nil {
		return program{}, fmt.Errorf("Programm nicht ladbar: %w", err)
	}
	mem := os.NewFile(uintptr(fd), "raxoon-zentrale")
	err = zentraleupdate.Extract(mem, f, h)
	if err == nil {
		_, err = unix.FcntlInt(mem.Fd(), unix.F_ADD_SEALS, unix.F_SEAL_WRITE|unix.F_SEAL_GROW|unix.F_SEAL_SHRINK|unix.F_SEAL_SEAL)
	}
	if err != nil {
		mem.Close()
		return program{}, err
	}
	return program{version: h.Version, path: fmt.Sprintf("/proc/self/fd/%d", mem.Fd()), mem: mem}, nil
}

// current ist die höchste bewährte Fassung über der des Images, sonst die des Images.
func (s *starter) current() program {
	image := program{version: s.version, path: s.image}
	files, _ := filepath.Glob(filepath.Join(s.store.Versions(), "*.rxu"))
	type candidate struct{ file, version string }
	var list []candidate
	for _, f := range files {
		h, err := s.header(f, s.version)
		if err != nil {
			s.logf("%s wird nicht benutzt: %v", filepath.Base(f), err)
			continue
		}
		list = append(list, candidate{f, h.Version})
	}
	slices.SortFunc(list, func(a, b candidate) int {
		if zentraleupdate.Newer(a.version, b.version) {
			return -1
		}
		return 1
	})
	for _, c := range list {
		p, err := s.load(c.file, s.version)
		if err == nil {
			return p
		}
		s.logf("WARNUNG: %s wird nicht benutzt: %v", filepath.Base(c.file), err)
	}
	return image
}

// env ist die Umgebung für ein Programm. Eigene Variablen des Starters kommen nie von außen durch.
func env(extra ...string) []string {
	out := slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, zentraleupdate.EnvTrial+"=") || strings.HasPrefix(e, zentraleupdate.EnvOutcome+"=")
	})
	return append(out, extra...)
}

type process struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser // nur im Probelauf
	done  chan struct{}  // geschlossen, wenn beendet
}

// start startet das Programm; p ist danach verbraucht.
func (s *starter) start(p program, trial bool, extra ...string) (*process, error) {
	defer p.close()
	cmd := exec.Command(p.path)
	cmd.Args = []string{"raxoon-zentrale"}
	cmd.Env = env(extra...)
	cmd.Stdout, cmd.Stderr = s.out, s.out
	pr := &process{cmd: cmd, done: make(chan struct{})}
	if trial {
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		pr.stdin = in
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() { cmd.Wait(); close(pr.done) }()
	return pr, nil
}

func (p *process) ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *process) code() int {
	if c := p.cmd.ProcessState.ExitCode(); c >= 0 {
		return c
	}
	return 1
}

// stop beendet das Programm geordnet, notfalls hart. Danach läuft es sicher nicht mehr.
func (p *process) stop(grace time.Duration) {
	p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(grace):
		p.cmd.Process.Kill()
		<-p.done
	}
}

// runBackup lässt die bisherige Fassung die Datenbank sichern.
func (s *starter) runBackup(ctx context.Context, p program, file string) error {
	defer p.close()
	ctx, cancel := context.WithTimeout(ctx, s.backupLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.path)
	cmd.Args = []string{"raxoon-zentrale", zentraleupdate.BackupCommand, file}
	cmd.Env = env("RAXOON_DB=" + s.db)
	cmd.Stdout, cmd.Stderr = s.out, s.out
	return cmd.Run()
}

// runAudit lässt die Fassung p eine Meldung ins Protokoll der Zentrale schreiben; p ist danach verbraucht.
// Scheitert es, etwa bei einer Fassung ohne diesen Befehl, läuft alles weiter wie bisher.
func (s *starter) runAudit(ctx context.Context, p program, detail string) {
	defer p.close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.path)
	cmd.Args = []string{"raxoon-zentrale", zentraleupdate.AuditCommand, detail}
	cmd.Env = env("RAXOON_DB=" + s.db)
	cmd.Stdout, cmd.Stderr = s.out, s.out
	if err := cmd.Run(); err != nil {
		s.logf("WARNUNG: Die Ablehnung steht nicht im Protokoll der Zentrale: %v", err)
	}
}

// command ersetzt den Starter durch die laufende Fassung mit den Argumenten; zurück kommt es nur mit einem Fehler.
func (s *starter) command(args []string) error {
	if _, err := os.Lstat(s.store.Journal()); err == nil {
		return errors.New("Die Zentrale wird gerade aktualisiert. Bitte in einer Minute erneut versuchen")
	}
	p := s.current()
	return syscall.Exec(p.path, args, env())
}
