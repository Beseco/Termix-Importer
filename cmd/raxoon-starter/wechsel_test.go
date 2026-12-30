//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"termix-explorer/internal/zentraleupdate"
)

// Als Programme der Zentrale dient das Testprogramm selbst: Angehängte Bytes sagen ihm Version und Verhalten.
const mark = "\nNACHBAU:"

func TestMain(m *testing.M) {
	b, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		panic(err)
	}
	tail := string(b[max(0, len(b)-64):])
	if i := strings.LastIndex(tail, mark); i >= 0 {
		version, mode, _ := strings.Cut(tail[i+len(mark):], ":")
		fake(version, mode)
		return
	}
	os.Exit(m.Run())
}

func fake(version, mode string) {
	dir := os.Getenv("NACHBAU_ORDNER")
	db := filepath.Join(dir, "raxoon.db")
	line := func(s string) {
		f, _ := os.OpenFile(filepath.Join(dir, "verlauf"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		fmt.Fprintln(f, s)
		f.Close()
	}
	if len(os.Args) == 3 && os.Args[1] == zentraleupdate.BackupCommand {
		if mode == "ohne-sicherung" {
			os.Exit(1)
		}
		b, _ := os.ReadFile(os.Getenv("RAXOON_DB"))
		os.MkdirAll(filepath.Dir(os.Args[2]), 0700)
		os.WriteFile(os.Args[2], b, 0600)
		return
	}
	if len(os.Args) == 3 && os.Args[1] == zentraleupdate.AuditCommand {
		line("protokoll " + os.Args[2])
		return
	}
	line("start " + version + " " + os.Getenv(zentraleupdate.EnvOutcome))
	if os.Getenv(zentraleupdate.EnvTrial) != "" {
		os.WriteFile(db, []byte("umgebaut von "+version), 0600)
		os.WriteFile(db+"-journal", []byte("rest"), 0600)
		if mode == "absturz" {
			os.Exit(3)
		}
		go func() {
			if s, _ := bufio.NewReader(os.Stdin).ReadString('\n'); s != zentraleupdate.TrialPassed+"\n" {
				os.Exit(4)
			}
			line("frei " + version)
		}()
	}
	if mode != "haengt" {
		os.WriteFile(filepath.Join(dir, "gesund"), []byte(version), 0600)
	}
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM)
	<-c
	os.Remove(filepath.Join(dir, "gesund"))
}

type bench struct {
	t    *testing.T
	s    *starter
	priv ed25519.PrivateKey
	self []byte
	stop func() int
}

func newBench(t *testing.T, version, mode string) *bench {
	dir := t.TempDir()
	t.Setenv("NACHBAU_ORDNER", dir)
	self, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	b := &bench{t: t, priv: priv, self: self}
	image := filepath.Join(t.TempDir(), "zentrale")
	os.WriteFile(image, b.program(version, mode), 0700)
	s := newStarter(dir, image, version)
	s.key, s.poll, s.trialLimit, s.retry = pub, 20*time.Millisecond, 3*time.Second, 50*time.Millisecond
	s.logf = func(f string, a ...any) { t.Logf(f, a...) }
	s.health = func(context.Context) (string, error) {
		v, err := os.ReadFile(filepath.Join(dir, "gesund"))
		if len(v) == 0 {
			err = errors.New("noch nicht")
		}
		return string(v), err
	}
	b.s = s
	os.WriteFile(s.db, []byte("alte Daten"), 0600)
	os.MkdirAll(s.store.Versions(), 0700)
	return b
}

func (b *bench) program(version, mode string) []byte {
	return append(bytes.Clone(b.self), mark+version+":"+mode...)
}

func (b *bench) pack(version, mode string) []byte {
	var out bytes.Buffer
	if err := zentraleupdate.Pack(&out, b.priv, version, runtime.GOOS, runtime.GOARCH, b.program(version, mode)); err != nil {
		b.t.Fatal(err)
	}
	return out.Bytes()
}

func (b *bench) write(file string, data []byte) {
	if err := os.WriteFile(file, data, 0600); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) run() {
	ctx, cancel := context.WithCancel(context.Background())
	res := make(chan int, 1)
	go func() { res <- b.s.run(ctx) }()
	b.stop = func() int { cancel(); return <-res }
	b.t.Cleanup(cancel)
}

func (b *bench) log() string {
	v, _ := os.ReadFile(filepath.Join(b.s.data, "verlauf"))
	return string(v)
}

func (b *bench) wait(what string, ok func() bool) {
	b.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	b.t.Fatalf("%s blieb aus. Verlauf:\n%s", what, b.log())
}

func (b *bench) waitLog(s string) {
	b.t.Helper()
	b.wait(s, func() bool { return strings.Contains(b.log(), s) })
}

// clean: Nach dem Wechsel ist nichts Halbes übrig.
func (b *bench) clean(db string) {
	b.t.Helper()
	if got, _ := os.ReadFile(b.s.db); string(got) != db {
		b.t.Errorf("Datenbank: %q, erwartet %q", got, db)
	}
	for _, f := range []string{b.s.store.Pending(), b.s.store.Journal()} {
		if _, err := os.Lstat(f); err == nil {
			b.t.Errorf("%s blieb liegen", filepath.Base(f))
		}
	}
}

func TestWechselGelingtUndBleibt(t *testing.T) {
	b := newBench(t, "3.3.0", "ok")
	b.run()
	b.waitLog("start 3.3.0")
	b.write(b.s.store.Version("3.3.5"), b.pack("3.3.5", "ok")) // überholter Rest
	b.write(b.s.store.Pending(), b.pack("3.4.0", "ok"))
	b.waitLog("frei 3.4.0")
	b.clean("umgebaut von 3.4.0")
	b.wait("Ergebnis", func() bool { o, ok := b.s.store.LastOutcome(); return ok && o.OK && o.To == "3.4.0" && o.Backup != "" })
	o, _ := b.s.store.LastOutcome()
	if v, _ := os.ReadFile(filepath.Join(b.s.data, o.Backup)); string(v) != "alte Daten" {
		t.Errorf("Sicherung: %q", v)
	}
	if files, _ := os.ReadDir(b.s.store.Versions()); len(files) != 1 {
		t.Errorf("Ablage: %v", files)
	}
	if code := b.stop(); code != 0 {
		t.Errorf("Ende mit %d", code)
	}

	// Neustart: Die Fassung aus dem Paket läuft weiter, auch für Befehle.
	b.run()
	b.wait("zweiter Start", func() bool { return strings.Count(b.log(), "start 3.4.0") == 2 })
	b.stop()

	// Ein neueres Image gewinnt, ein gleich altes auch.
	for _, v := range []string{"3.4.0", "3.5.0"} {
		b.s.version = v
		if p := b.s.current(); p.mem != nil || p.version != v {
			t.Errorf("Image %s gewinnt nicht: %+v", v, p)
		}
	}
	// Verändertes oder fremdes Paket in der Ablage: Das Image läuft.
	b.s.version = "3.3.0"
	file := b.s.store.Version("3.4.0")
	good, _ := os.ReadFile(file)
	bad := bytes.Clone(good)
	bad[len(bad)-1] ^= 1
	b.write(file, bad)
	if p := b.s.current(); p.mem != nil {
		t.Error("verändertes Paket wird gestartet")
	}
	b.write(file, good)
	b.s.key, _, _ = ed25519.GenerateKey(rand.Reader)
	if p := b.s.current(); p.mem != nil {
		t.Error("fremdes Paket wird gestartet")
	}
}

func TestDefekteFassungKehrtZurueck(t *testing.T) {
	for _, mode := range []string{"absturz", "haengt"} {
		t.Run(mode, func(t *testing.T) {
			b := newBench(t, "3.3.0", "ok")
			b.run()
			b.waitLog("start 3.3.0")
			b.write(b.s.store.Pending(), b.pack("3.4.0", mode))
			b.waitLog("start 3.3.0 3.3.0 → 3.4.0 gescheitert")
			b.clean("alte Daten")
			if _, err := os.Lstat(b.s.db + "-journal"); err == nil {
				t.Error("Rest der neuen Fassung liegt neben der alten Datenbank")
			}
			if files, _ := os.ReadDir(b.s.store.Versions()); len(files) != 0 {
				t.Errorf("Ablage: %v", files)
			}
			time.Sleep(200 * time.Millisecond)
			if n := strings.Count(b.log(), "start 3.4.0"); n != 1 {
				t.Errorf("defekte Fassung %d-mal gestartet", n)
			}
			b.stop()
		})
	}
}

func TestAblehnungOhneAusfall(t *testing.T) {
	b := newBench(t, "3.4.0", "ok")
	b.run()
	b.waitLog("start 3.4.0")
	good := b.pack("3.5.0", "ok")
	good[len(good)-1] ^= 1
	for _, p := range [][]byte{good, b.pack("3.3.0", "ok"), b.pack("3.4.0", "ok"), []byte("unsinn")} {
		n := strings.Count(b.log(), "protokoll ")
		b.write(b.s.store.Pending(), p)
		b.wait("Ablehnung im Protokoll", func() bool { return !b.s.pending() && strings.Count(b.log(), "protokoll ") == n+1 })
	}
	time.Sleep(100 * time.Millisecond)
	if !strings.Contains(b.log(), "protokoll Update abgelehnt: Das Update-Paket enthält Version 3.3.0.") {
		t.Errorf("Grund fehlt:\n%s", b.log())
	}
	if strings.Count(b.log(), "start") != 1 {
		t.Errorf("Zentrale wurde neu gestartet:\n%s", b.log())
	}
	b.stop()
}

func TestAblehnungBeimStart(t *testing.T) {
	b := newBench(t, "3.4.0", "ok")
	b.write(b.s.store.Pending(), []byte("unsinn"))
	b.run()
	b.waitLog("start 3.4.0 Update abgelehnt: ") // die Zentrale schreibt die Meldung beim Start selbst ins Protokoll
	b.stop()
}

func TestSicherungScheitert(t *testing.T) {
	b := newBench(t, "3.3.0", "ohne-sicherung")
	b.write(b.s.store.Pending(), b.pack("3.4.0", "ok"))
	b.run()
	b.waitLog("Vorbereitung fehlgeschlagen")
	b.clean("alte Daten")
	if strings.Contains(b.log(), "start 3.4.0") {
		t.Error("ohne Sicherung gewechselt")
	}
	b.stop()
}

// Der Strom fällt an jeder Stelle des Wechsels aus, an der sich der Stand auf der Platte unterscheidet.
func TestStromausfall(t *testing.T) {
	const backup = backupDir + "/vor-update-3.4.0.sqlite"
	for name, prepare := range map[string]func(b *bench){
		"vor der Sicherung": func(b *bench) {
			zentraleupdate.WriteJSON(b.s.store.Journal(), change{From: "3.3.0", To: "3.4.0"})
			b.write(b.s.store.Pending(), b.pack("3.4.0", "ok"))
		},
		"im Probelauf": func(b *bench) {
			zentraleupdate.WriteJSON(b.s.store.Journal(), change{"3.3.0", "3.4.0", backup})
			b.write(b.s.store.Pending(), b.pack("3.4.0", "ok"))
			b.write(b.s.db, []byte("halb umgebaut"))
			b.write(b.s.db+"-journal", []byte("rest"))
		},
		"beim Festschreiben": func(b *bench) {
			zentraleupdate.WriteJSON(b.s.store.Journal(), change{"3.3.0", "3.4.0", backup})
			b.write(b.s.store.Version("3.4.0"), b.pack("3.4.0", "ok"))
			b.write(b.s.db, []byte("umgebaut"))
		},
		"im Rückweg": func(b *bench) {
			zentraleupdate.WriteJSON(b.s.store.Journal(), change{"3.3.0", "3.4.0", backup})
			b.write(b.s.db+".rueckweg", []byte("halbe Kopie"))
			b.write(b.s.db, []byte("umgebaut"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, "3.3.0", "ok")
			os.MkdirAll(filepath.Join(b.s.data, backupDir), 0700)
			b.write(filepath.Join(b.s.data, backup), []byte("alte Daten"))
			prepare(b)
			b.run()
			b.waitLog("unterbrochen")
			b.clean("alte Daten")
			if strings.Contains(b.log(), "start 3.4.0") {
				t.Error("unterbrochenes Update wird wiederholt")
			}
			b.stop()
		})
	}
}

// Lässt sich der alte Stand nicht herstellen, startet nichts auf halbem Stand; sobald es geht, geht es weiter.
func TestRueckwegWartetAufPlatz(t *testing.T) {
	b := newBench(t, "3.3.0", "ok")
	backup := filepath.Join(b.s.data, backupDir, "x.sqlite")
	os.MkdirAll(filepath.Dir(backup), 0700)
	b.write(backup, []byte("alte Daten"))
	b.write(b.s.db, []byte("umgebaut"))
	os.MkdirAll(filepath.Join(b.s.db+".rueckweg", "hindernis"), 0700)
	zentraleupdate.WriteJSON(b.s.store.Journal(), change{"3.3.0", "3.4.0", backupDir + "/x.sqlite"})
	b.run()
	time.Sleep(200 * time.Millisecond)
	if b.log() != "" {
		t.Fatalf("Start auf halbem Stand: %s", b.log())
	}
	os.RemoveAll(b.s.db + ".rueckweg")
	b.waitLog("start 3.3.0")
	b.clean("alte Daten")
	b.stop()
}

func TestNurEinStarterJeDatenvolumen(t *testing.T) {
	b := newBench(t, "3.3.0", "ok")
	b.run()
	b.waitLog("start 3.3.0")
	if code := b.s.run(context.Background()); code != 1 {
		t.Errorf("zweiter Starter lief: %d", code)
	}
	b.stop()
}
