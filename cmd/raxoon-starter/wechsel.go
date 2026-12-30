//go:build linux

package main

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"termix-explorer/internal/zentraleupdate"
)

const backupDir = "sicherungen" // wie bei der Vorsicherung in internal/zentrale/backup.go

type starter struct {
	data, db string
	image    string // Programm im Image
	version  string // und seine Version
	store    zentraleupdate.Store
	key      ed25519.PublicKey
	out      io.Writer
	logf     func(string, ...any)

	health func(context.Context) (version string, err error)

	trialLimit  time.Duration // so lange darf die neue Fassung brauchen, bis sie gesund ist
	backupLimit time.Duration
	stopLimit   time.Duration // unter den 10 Sekunden, nach denen Docker hart beendet
	poll        time.Duration
	retry       time.Duration
}

func newStarter(data, image, version string) *starter {
	return &starter{
		data: data, db: filepath.Join(data, "raxoon.db"), image: image, version: version,
		store: zentraleupdate.NewStore(data), out: os.Stderr, logf: log.Printf, health: askHealth,
		trialLimit: 90 * time.Second, backupLimit: 10 * time.Minute, stopLimit: 8 * time.Second, poll: time.Second, retry: 30 * time.Second,
	}
}

// askHealth fragt die Zentrale im selben Container. Das Zertifikat zu prüfen brächte hier nichts.
func askHealth(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "https://127.0.0.1:8443"+zentraleupdate.HealthPath, nil)
	if err != nil {
		return "", err
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true}
	res, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var v struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&v); err != nil || res.StatusCode != 200 {
		return "", fmt.Errorf("Selbstprüfung: HTTP %d", res.StatusCode)
	}
	return v.Version, nil
}

// change steht in wechsel.json, solange ein Wechsel läuft. Liegt die Datei beim Start da, wurde er unterbrochen.
type change struct {
	From string `json:"von"`
	To   string `json:"nach"`
	// Backup ist erst gesetzt, wenn die Sicherung fertig ist; vorher hat die neue Fassung nie laufen dürfen.
	Backup string `json:"sicherung"`
}

func (s *starter) run(ctx context.Context) int {
	usable := true
	if err := os.MkdirAll(s.store.Versions(), 0700); err != nil {
		s.logf("WARNUNG: Updates sind nicht möglich, Datenverzeichnis nicht beschreibbar: %v", err)
		usable = false
	}
	if usable {
		unlock, err := s.lock()
		switch {
		case errors.Is(err, errRunning):
			s.logf("%v", err)
			return 1
		case err != nil:
			s.logf("WARNUNG: Updates sind nicht möglich: %v", err)
			usable = false
		default:
			defer unlock()
			s.cleanTemp()
		}
	}
	note, ok := s.recover(ctx)
	if !ok {
		return 0
	}
	for {
		var pr *process
		if usable && s.pending() {
			pr, note = s.change(ctx, nil)
		}
		if ctx.Err() != nil {
			if pr != nil {
				pr.stop(s.stopLimit)
			}
			return 0
		}
		if pr == nil {
			p := s.current()
			s.logf("Zentrale %s wird gestartet (%s)", p.version, origin(p))
			var extra []string
			if note != "" {
				extra = append(extra, zentraleupdate.EnvOutcome+"="+note)
			}
			var err error
			if pr, err = s.start(p, false, extra...); err != nil {
				s.logf("Die Zentrale lässt sich nicht starten: %v", err)
				return 1
			}
		}
		note = ""
		for pr != nil {
			select {
			case <-ctx.Done():
				pr.stop(s.stopLimit)
				return 0
			case <-pr.done:
				return pr.code()
			case <-time.After(s.poll):
				if !usable || !s.pending() {
					continue
				}
				if pr, note = s.change(ctx, pr); ctx.Err() != nil {
					if pr != nil {
						pr.stop(s.stopLimit)
					}
					return 0
				}
			}
		}
	}
}

func origin(p program) string {
	if p.mem != nil {
		return "aus einem Update-Paket"
	}
	return "aus dem Image"
}

func (s *starter) pending() bool {
	_, err := os.Lstat(s.store.Pending())
	return err == nil
}

var errRunning = errors.New("Auf diesem Datenvolumen läuft schon eine Zentrale")

// lock verhindert, dass ein zweiter Starter auf demselben Datenvolumen einen laufenden Wechsel für unterbrochen hält.
func (s *starter) lock() (func(), error) {
	f, err := os.OpenFile(filepath.Join(s.store.Dir, ".sperre"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); errors.Is(err, unix.EWOULDBLOCK) {
		f.Close()
		return nil, errRunning
	}
	return func() { f.Close() }, nil
}

func (s *starter) cleanTemp() {
	files, _ := filepath.Glob(filepath.Join(s.store.Dir, zentraleupdate.TempPattern))
	for _, f := range files {
		os.Remove(f)
	}
}

// recover macht einen unterbrochenen Wechsel rückgängig. Er wird nicht wiederholt, sonst könnte eine Fassung,
// die den Rechner mitreißt, eine Endlosschleife auslösen. ok ist false, wenn dabei das Ende angefordert wurde.
func (s *starter) recover(ctx context.Context) (note string, ok bool) {
	b, err := os.ReadFile(s.store.Journal())
	if err != nil {
		return "", true
	}
	var c change
	if err := json.Unmarshal(b, &c); err != nil {
		s.logf("WARNUNG: Aufzeichnung des unterbrochenen Updates ist nicht lesbar: %v", err)
	}
	s.logf("Ein Update auf %s wurde unterbrochen. Die bisherige Fassung wird wiederhergestellt.", c.To)
	return s.rollback(ctx, c, "Das Update wurde unterbrochen (Neustart oder Stromausfall)")
}

// change wechselt auf das wartende Paket. running ist die laufende Fassung (nil beim Start des Containers).
// Zurück kommt das nun laufende Programm. Ist es nil, muss der Aufrufer die bisherige Fassung starten; note ist
// dann die Meldung für ihr Protokoll.
func (s *starter) change(ctx context.Context, running *process) (*process, string) {
	cur := s.current()
	defer cur.close()
	next, err := s.load(s.store.Pending(), cur.version)
	if err == nil {
		err = s.space()
	}
	if err != nil {
		next.close()
		// Abgelehnt, bevor etwas angehalten wurde: Eine laufende Zentrale läuft einfach weiter.
		s.logf("Update abgelehnt: %v", err)
		s.outcome(change{From: cur.version, To: next.version}, false, "Update abgelehnt: "+err.Error())
		if err := os.Remove(s.store.Pending()); err != nil {
			s.logf("WARNUNG: %v", err)
		}
		detail := "Update abgelehnt: " + err.Error()
		if running == nil { // die gleich startende Zentrale schreibt es selbst
			return nil, detail
		}
		s.runAudit(ctx, cur, detail)
		return running, ""
	}
	defer next.close()

	c := change{From: cur.version, To: next.version}
	s.logf("Update von %s auf %s beginnt", c.From, c.To)
	err = zentraleupdate.WriteJSON(s.store.Journal(), c)
	if running != nil {
		if err == nil && running.ended() {
			err = errors.New("die Zentrale ist währenddessen ausgefallen")
		}
		running.stop(s.stopLimit)
	}
	if err == nil {
		c.Backup = filepath.Join(backupDir, "vor-update-"+c.To+"-"+time.Now().Format("2006-01-02-150405.000")+".sqlite")
		err = s.backup(ctx, cur, c)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ""
		}
		c.Backup = "" // Die Datenbank ist unberührt.
		note, _ := s.rollback(ctx, c, "Vorbereitung fehlgeschlagen: "+err.Error())
		return nil, note
	}
	pr, err := s.start(next, true, zentraleupdate.EnvTrial+"="+c.From)
	if err == nil {
		if err = s.watch(ctx, pr, c.To); err == nil {
			err = s.commit(c)
		}
		if err == nil {
			if _, err = io.WriteString(pr.stdin, zentraleupdate.TrialPassed+"\n"); err != nil {
				s.logf("WARNUNG: Freigabe der neuen Fassung fehlgeschlagen: %v", err) // sie beendet sich, Docker startet neu
			}
			pr.stdin.Close()
			s.logf("Update auf %s erfolgreich. Sicherung von vorher: %s", c.To, c.Backup)
			s.outcome(c, true, "Die Zentrale läuft jetzt mit Version "+c.To+".")
			return pr, ""
		}
		pr.stop(s.stopLimit)
	}
	if ctx.Err() != nil {
		return nil, "" // wechsel.json bleibt liegen; der nächste Start stellt den alten Stand her
	}
	note, _ := s.rollback(ctx, c, "Version "+c.To+" ist nicht richtig gestartet: "+err.Error())
	return nil, note
}

// space: Sicherung und Rückweg brauchen je eine Kopie der Datenbank.
func (s *starter) space() error {
	st, err := os.Stat(s.db)
	if err != nil {
		return err
	}
	var fs unix.Statfs_t
	if err := unix.Statfs(s.data, &fs); err != nil {
		return err
	}
	if need := 2*st.Size() + 64<<20; int64(fs.Bavail)*fs.Bsize < need {
		return fmt.Errorf("Auf dem Server sind mindestens %d MB freier Speicherplatz nötig", need>>20)
	}
	return nil
}

func (s *starter) backup(ctx context.Context, cur program, c change) error {
	file := filepath.Join(s.data, c.Backup)
	s.logf("Datenbank wird gesichert")
	if err := s.runBackup(ctx, cur, file); err != nil {
		return fmt.Errorf("Sicherung der Datenbank: %w", err)
	}
	if err := errors.Join(syncFile(file), zentraleupdate.SyncDir(filepath.Dir(file)), zentraleupdate.SyncDir(s.data)); err != nil {
		return err
	}
	// Ab hier darf die neue Fassung an die Datenbank.
	return zentraleupdate.WriteJSON(s.store.Journal(), c)
}

// watch wartet, bis die neue Fassung mehrmals hintereinander gesund antwortet.
func (s *starter) watch(ctx context.Context, pr *process, version string) error {
	ctx, cancel := context.WithTimeout(ctx, s.trialLimit)
	defer cancel()
	var last error
	for good := 0; good < 3; {
		select {
		case <-pr.done:
			return errors.New("das Programm hat sich beendet")
		case <-ctx.Done():
			if last == nil {
				last = errors.New("keine Antwort")
			}
			return fmt.Errorf("nach %v noch nicht betriebsbereit (%w)", s.trialLimit, last)
		case <-time.After(s.poll):
		}
		v, err := s.health(ctx)
		switch {
		case err != nil:
			good, last = 0, err
		case v != version:
			return fmt.Errorf("es meldet sich Version %q", v)
		default:
			good++
		}
	}
	return nil
}

// commit macht die neue Fassung dauerhaft gültig. Der entscheidende Schritt ist das Löschen von wechsel.json;
// erst wenn es festgeschrieben ist, bekommt die neue Fassung Anfragen von außen.
func (s *starter) commit(c change) error {
	keep := s.store.Version(c.To)
	if err := os.Rename(s.store.Pending(), keep); err != nil {
		return err
	}
	if err := errors.Join(zentraleupdate.SyncDir(s.store.Versions()), zentraleupdate.SyncDir(s.store.Dir)); err != nil {
		return err
	}
	if err := os.Remove(s.store.Journal()); err != nil {
		return err
	}
	if err := zentraleupdate.SyncDir(s.store.Dir); err != nil {
		return err
	}
	files, _ := filepath.Glob(filepath.Join(s.store.Versions(), "*.rxu"))
	for _, f := range files {
		if f != keep {
			os.Remove(f)
		}
	}
	return nil
}

// rollback stellt die Datenbank von vor dem Wechsel her und verwirft die neue Fassung. Jeder Schritt darf nach einer
// Unterbrechung wiederholt werden; wechsel.json verschwindet zuletzt. Klappt es nicht (z. B. Platte voll), startet
// keine Fassung auf halbem Stand, sondern es wird weiter versucht.
func (s *starter) rollback(ctx context.Context, c change, reason string) (note string, ok bool) {
	for {
		err := s.undo(c)
		if err == nil {
			break
		}
		s.logf("FEHLER: Der Stand vor dem Update lässt sich nicht herstellen: %v. Neuer Versuch in %v.", err, s.retry)
		select {
		case <-ctx.Done():
			return "", false
		case <-time.After(s.retry):
		}
	}
	msg := reason + ". Die bisherige Version " + c.From + " läuft mit den Daten von vor dem Update weiter."
	s.logf("%s", msg)
	s.outcome(c, false, msg)
	return c.From + " → " + c.To + " gescheitert: " + msg, true
}

func (s *starter) undo(c change) error {
	if c.Backup != "" {
		if filepath.Dir(c.Backup) != backupDir {
			return errors.New("ungültiger Pfad der Sicherung")
		}
		err := s.restore(filepath.Join(s.data, c.Backup))
		if errors.Is(err, os.ErrNotExist) {
			s.logf("WARNUNG: Die Sicherung %s fehlt. Die Datenbank bleibt, wie sie ist.", c.Backup)
		} else if err != nil {
			return err
		}
	}
	drop := []string{s.store.Pending()}
	if zentraleupdate.ValidVersion(c.To) {
		drop = append(drop, s.store.Version(c.To))
	}
	for _, f := range drop {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := errors.Join(zentraleupdate.SyncDir(s.store.Versions()), zentraleupdate.SyncDir(s.store.Dir)); err != nil {
		return err
	}
	if err := os.Remove(s.store.Journal()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return zentraleupdate.SyncDir(s.store.Dir)
}

func (s *starter) restore(backup string) error {
	in, err := openRegular(backup)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := s.db + ".rueckweg"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("Datenbank nicht wiederherstellbar: %v", err)
	}
	defer os.Remove(tmp)
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	// Reste der neuen Fassung würde SQLite sonst in die alte Datenbank einspielen.
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if err := os.Remove(s.db + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Rename(tmp, s.db); err != nil {
		return fmt.Errorf("Datenbank nicht wiederherstellbar: %v", err)
	}
	return zentraleupdate.SyncDir(s.data)
}

func (s *starter) outcome(c change, ok bool, msg string) {
	if err := s.store.WriteOutcome(zentraleupdate.Outcome{From: c.From, To: c.To, OK: ok, Message: msg, Backup: c.Backup}); err != nil {
		s.logf("WARNUNG: Ergebnis des Updates nicht gespeichert: %v", err)
	}
}

func syncFile(file string) error {
	f, err := os.OpenFile(file, os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}
