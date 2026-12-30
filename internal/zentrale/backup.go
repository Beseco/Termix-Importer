package zentrale

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"

	"termix-explorer/internal/zentraleupdate"
)

// Sichern und Wiederherstellen der Datenbank (nur Verwalter).
//
// Die Sicherung ist eine einzelne SQLite-Datei, im laufenden Betrieb konsistent erstellt (VACUUM INTO).
// Sie enthält alles aus der Datenbank: Server, Ordner, Benutzer, Gruppen, Freigaben, Geräte (nur öffentliche
// Geräteschlüssel), Passwort-Hashes (argon2id, keine Klartextpasswörter), Team-Zugänge (verschlüsselt) und das
// Protokoll. Nicht enthalten sind der Hauptschlüssel der Team-Zugänge (RAXOON_MASTER_KEY_FILE), Dateien im
// Datenvolumen (Zertifikat server.pem, Schlüssel der Exportdatei export-key.pem) und
// die Umgebungsvariablen (Betreiber-Token, Anmeldeweg).

// schemaVersion steht als PRAGMA user_version in der Datenbank. Eine Sicherung mit höherer Version stammt von
// einer neueren Zentrale und wird nicht eingespielt. Version 0 sind Stände vor Einführung der Zahl.
// Version 2: Team-Zugänge. Version 3: Tier am Team-Zugang; ein Programm, das ihn nicht kennt, würde ihn nicht prüfen.
const schemaVersion = 3

const (
	restoreMaxBody = 1 << 30 // 1 GB; Größe der hochgeladenen Sicherungsdatei
	restoreConfirm = "WIEDERHERSTELLEN"
	backupSubdir   = "sicherungen"
)

// Tabellen, die eine Sicherung der Zentrale enthalten muss.
var requiredTables = []string{"folders", "hosts", "import_map", "users", "groups", "members", "grants", "devices", "audit"}

func (s *server) backupEnabled(w http.ResponseWriter) bool {
	if s.cfg.DataDir == "" {
		failMsg(w, 501, "Sichern und Wiederherstellen sind in dieser Zentrale nicht eingerichtet (kein Datenverzeichnis).")
		return false
	}
	return true
}

// vacuumInto schreibt eine konsistente Kopie der laufenden Datenbank in eine neue Datei.
func (s *server) vacuumInto(ctx context.Context, file string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", file)
	return err
}

// BackupTo sichert die Datenbank in eine neue Datei und prüft die Sicherung (Befehl des Starters vor einem Update).
func BackupTo(ctx context.Context, db *sql.DB, file string) error {
	if _, err := os.Lstat(file); err == nil {
		return errors.New("Die Zieldatei der Sicherung gibt es schon.")
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "VACUUM INTO ?", file)
	if err == nil {
		err = checkBackupFile(ctx, file)
	}
	if err != nil {
		os.Remove(file)
	}
	return err
}

func (s *server) backupDownload(w http.ResponseWriter, r *http.Request, p *principal) {
	if !s.backupEnabled(w) {
		return
	}
	tmp, err := os.MkdirTemp(s.cfg.DataDir, ".sicherung-")
	if err != nil {
		failMsg(w, 500, "Die Sicherung konnte nicht erstellt werden (Datenverzeichnis nicht beschreibbar).")
		return
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "sicherung.sqlite")
	if err := s.vacuumInto(r.Context(), file); err != nil {
		s.logf("Sicherung fehlgeschlagen: %v", err)
		failMsg(w, 500, "Die Sicherung konnte nicht erstellt werden.")
		return
	}
	f, err := os.Open(file)
	if err != nil {
		fail(w, 500)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		fail(w, 500)
		return
	}
	name := "raxoon-zentrale-" + time.Now().Format("2006-01-02-1504") + ".sqlite"
	rc := http.NewResponseController(w)
	rc.SetWriteDeadline(time.Now().Add(15 * time.Minute))
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.WriteHeader(200)
	if _, err := io.Copy(w, f); err != nil {
		s.logf("Sicherung wurde nicht vollständig übertragen: %v", err)
		return
	}
	s.audit(r.Context(), p.name, "sicherung", name+" ("+strconv.FormatInt(st.Size(), 10)+" Bytes)")
}

// checkBackupFile prüft eine hochgeladene Datei, ohne die laufende Datenbank anzufassen. Die Meldung ist für Verwalter lesbar.
func checkBackupFile(ctx context.Context, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return errors.New("Die Datei konnte nicht gelesen werden.")
	}
	head := make([]byte, 16)
	_, err = io.ReadFull(f, head)
	f.Close()
	if err != nil || !bytes.Equal(head, []byte("SQLite format 3\x00")) {
		return errors.New("Das ist keine Sicherung der Zentrale (keine SQLite-Datei).")
	}
	db, err := sql.Open("sqlite", "file:"+file+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return errors.New("Die Datei lässt sich nicht öffnen.")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	bad := errors.New("Die Sicherungsdatei ist beschädigt (Integritätsprüfung fehlgeschlagen).")
	rows, err := db.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return bad
	}
	ok := false
	for rows.Next() {
		var line string
		rows.Scan(&line)
		ok = line == "ok"
		if !ok {
			break
		}
	}
	rows.Close()
	if !ok {
		return bad
	}
	have := map[string]bool{}
	trows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		return bad
	}
	for trows.Next() {
		var n string
		trows.Scan(&n)
		have[n] = true
	}
	trows.Close()
	for _, t := range requiredTables {
		if !have[t] {
			return errors.New("Das ist keine Sicherung der Zentrale (Tabelle „" + t + "“ fehlt).")
		}
	}
	var extra int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type IN ('trigger','view')`).Scan(&extra); err != nil {
		return bad
	}
	if extra > 0 {
		return errors.New("Die Sicherung enthält Bestandteile, die eine Zentrale nie anlegt.")
	}
	var ver int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&ver); err != nil {
		return bad
	}
	if ver > schemaVersion {
		return fmt.Errorf("Die Sicherung stammt von einer neueren Zentrale (Version %d, diese kennt bis %d). Bitte zuerst die Zentrale aktualisieren.", ver, schemaVersion)
	}
	fk, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return bad
	}
	defer fk.Close()
	if fk.Next() {
		return errors.New("Die Sicherungsdatei ist in sich widersprüchlich (Verweise ohne Ziel).")
	}
	return nil
}

// receiveUpload liest das Formular (erst Feld „bestaetigung“, dann Datei „datei“) in eine Temp-Datei.
func (s *server) receiveUpload(w http.ResponseWriter, r *http.Request, dir string) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, restoreMaxBody)
	mr, err := r.MultipartReader()
	if err != nil {
		failMsg(w, 400, "Erwartet wird ein Formular mit „bestaetigung“ und „datei“.")
		return "", false
	}
	confirmed := false
	for {
		part, err := mr.NextPart()
		if err != nil {
			break
		}
		switch part.FormName() {
		case "bestaetigung":
			b, _ := io.ReadAll(io.LimitReader(part, 64))
			confirmed = strings.TrimSpace(string(b)) == restoreConfirm
		case "datei":
			if !confirmed {
				failMsg(w, 400, "Bestätigung fehlt: Feld „bestaetigung“ muss „"+restoreConfirm+"“ enthalten und vor der Datei stehen. Es wurde nichts verändert.")
				return "", false
			}
			dst := filepath.Join(dir, "hochgeladen.sqlite")
			out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
			if err != nil {
				fail(w, 500)
				return "", false
			}
			_, err = io.Copy(out, part)
			out.Close()
			if err != nil {
				var big *http.MaxBytesError
				if errors.As(err, &big) {
					failMsg(w, 413, "Die Sicherungsdatei ist zu groß (mehr als 1 GB). Es wurde nichts verändert.")
				} else {
					failMsg(w, 400, "Die Datei wurde nicht vollständig übertragen. Es wurde nichts verändert.")
				}
				return "", false
			}
			return dst, true
		}
	}
	if !confirmed {
		failMsg(w, 400, "Bestätigung fehlt: Feld „bestaetigung“ muss „"+restoreConfirm+"“ enthalten. Es wurde nichts verändert.")
	} else {
		failMsg(w, 400, "Es wurde keine Datei „datei“ mitgeschickt. Es wurde nichts verändert.")
	}
	return "", false
}

func (s *server) restoreUpload(w http.ResponseWriter, r *http.Request, p *principal) {
	if !s.backupEnabled(w) {
		return
	}
	if !s.restoreMu.TryLock() {
		failMsg(w, 423, msgOccupied)
		return
	}
	defer s.restoreMu.Unlock()
	if zentraleupdate.NewStore(s.cfg.DataDir).Busy() {
		failMsg(w, 423, zentraleupdate.ErrBusy.Error()+".")
		return
	}
	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Now().Add(30 * time.Minute))
	rc.SetWriteDeadline(time.Now().Add(30 * time.Minute))

	tmp, err := os.MkdirTemp(s.cfg.DataDir, ".wiederherstellung-")
	if err != nil {
		failMsg(w, 500, "Datenverzeichnis nicht beschreibbar. Es wurde nichts verändert.")
		return
	}
	defer os.RemoveAll(tmp)
	file, ok := s.receiveUpload(w, r, tmp)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := checkBackupFile(ctx, file); err != nil {
		failMsg(w, 422, err.Error()+" Es wurde nichts verändert.")
		return
	}

	// Vorsicherung des aktuellen Stands.
	dir := filepath.Join(s.cfg.DataDir, backupSubdir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		failMsg(w, 500, "Die Vorsicherung konnte nicht angelegt werden. Es wurde nichts verändert.")
		return
	}
	pre := filepath.Join(dir, "vor-wiederherstellung-"+time.Now().Format("2006-01-02-150405.000")+".sqlite")
	if err := s.vacuumInto(ctx, pre); err != nil {
		s.logf("Vorsicherung fehlgeschlagen: %v", err)
		os.Remove(pre)
		failMsg(w, 500, "Die Vorsicherung des aktuellen Stands ist fehlgeschlagen. Es wurde nichts verändert.")
		return
	}
	if err := s.replaceDB(ctx, file); err != nil {
		s.logf("Wiederherstellung fehlgeschlagen: %v", err)
		if rerr := s.replaceDB(ctx, pre); rerr != nil {
			s.logf("Rückkehr zum alten Stand fehlgeschlagen: %v (Vorsicherung: %s)", rerr, pre)
			failMsg(w, 500, "Die Wiederherstellung ist fehlgeschlagen und der alte Stand konnte nicht sicher zurückgeholt werden. Die Vorsicherung liegt in „"+backupSubdir+"/"+filepath.Base(pre)+"“. Bitte die Zentrale neu starten und das Protokoll prüfen.")
			return
		}
		failMsg(w, 500, "Die Wiederherstellung ist fehlgeschlagen. Der alte Stand wurde beibehalten.")
		return
	}
	s.audit(ctx, p.name, "wiederherstellung", "aus hochgeladener Sicherung; Vorsicherung: "+backupSubdir+"/"+filepath.Base(pre))
	hint := ""
	if st, err := LoadCredentialStatus(ctx, s.db, s.cfg); err == nil && st.stored > 0 && !st.on() {
		s.logf("WARNUNG: Team-Zugänge nach der Wiederherstellung nicht nutzbar: %s", st.Message)
		hint = " Achtung: " + st.Message
	}
	writeJSON(w, 200, map[string]any{"ok": true, "vorsicherung": backupSubdir + "/" + filepath.Base(pre),
		"hinweis": "Die Sicherung ist eingespielt. Ein Neustart der Zentrale ist nicht nötig. Anmeldungen bleiben nur bestehen, wenn es das Konto in der Sicherung gibt; „Angemeldet bleiben“ gilt erst nach der nächsten Anmeldung wieder." + hint})
}

// replaceDB überschreibt die laufende Datenbank atomar mit dem Inhalt der Datei (SQLite-Backup-Schnittstelle auf
// der einzigen Verbindung; andere Anfragen warten so lange). Schlägt etwas fehl, bleibt der alte Inhalt.
func (s *server) replaceDB(ctx context.Context, file string) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	err = conn.Raw(func(dc any) error {
		rs, ok := dc.(interface {
			NewRestore(string) (*sqlite.Backup, error)
		})
		if !ok {
			return errors.New("Treiber unterstützt kein Wiederherstellen")
		}
		b, err := rs.NewRestore(file)
		if err != nil {
			return err
		}
		if _, err := b.Step(-1); err != nil {
			b.Finish()
			return err
		}
		return b.Finish()
	})
	conn.Close()
	if err != nil {
		return err
	}
	var res string
	if err := s.db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&res); err != nil || res != "ok" {
		return errors.New("Integritätsprüfung nach dem Einspielen fehlgeschlagen")
	}
	if err := initSchema(s.db); err != nil {
		return err
	}
	if err := fillCredentialTiers(ctx, s.db, s.cfg); err != nil {
		return err
	}
	// Eine alte Sicherung darf widerrufene Anmeldungen nicht zurückbringen.
	_, err = s.db.ExecContext(ctx, `DELETE FROM remember`)
	return err
}
