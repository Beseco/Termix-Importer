package zentrale

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func backupEnv(t *testing.T) (*env, *server, string, string, string) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	cfg.DataDir = t.TempDir()
	e, s := pwEnv(t, cfg)
	chef, err := SetupUser(t.Context(), s.db, "chef", true, true)
	if err != nil {
		t.Fatal(err)
	}
	kol, err := SetupUser(t.Context(), s.db, "kollege", false, true)
	if err != nil {
		t.Fatal(err)
	}
	eigenePasswoerter(t, s.db)
	_, ct := e.pwLogin("chef", chef.StartPasswd)
	_, kt := e.pwLogin("kollege", kol.StartPasswd)
	return e, s, ct, kt, cfg.DataDir
}

func (e *env) download(token string) (int, []byte, http.Header) {
	req := httptest.NewRequest("GET", "/api/v1/admin/backup", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.api.ServeHTTP(w, req)
	return w.Code, w.Body.Bytes(), w.Header()
}

func (e *env) upload(token, confirm string, file []byte) (int, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if confirm != "" {
		mw.WriteField("bestaetigung", confirm)
	}
	if file != nil {
		fw, _ := mw.CreateFormFile("datei", "x.sqlite")
		fw.Write(file)
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/admin/restore", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.api.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func auditHas(t *testing.T, db *sql.DB, action string) bool {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM audit WHERE action=?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestBackupRestore(t *testing.T) {
	e, s, chef, kollege, data := backupEnv(t)

	// Nicht-Verwalter und ohne Anmeldung.
	if code, _, _ := e.download(kollege); code != 403 {
		t.Fatalf("Sicherung als Kollege: %d", code)
	}
	if code, _, _ := e.download(""); code != 401 {
		t.Fatalf("Sicherung ohne Anmeldung: %d", code)
	}
	if code, _ := e.upload(kollege, restoreConfirm, []byte("x")); code != 403 {
		t.Fatalf("Wiederherstellen als Kollege: %d", code)
	}

	// Alter Stand + Sicherung.
	e.must(adminToken, "POST", "folders", `{"path":"Alt"}`, 201)
	e.must(adminToken, "POST", "hosts", `{"name":"alt-server","ip":"10.0.0.1","folder":"Alt"}`, 201)
	code, backup, hdr := e.download(chef)
	if code != 200 || !strings.HasPrefix(string(backup), "SQLite format 3\x00") {
		t.Fatalf("Sicherung: %d", code)
	}
	if cd := hdr.Get("Content-Disposition"); !strings.Contains(cd, "raxoon-zentrale-") || !strings.HasSuffix(cd, `.sqlite"`) {
		t.Fatalf("Dateiname: %s", cd)
	}
	if !auditHas(t, s.db, "sicherung") {
		t.Fatal("Protokolleintrag zur Sicherung fehlt")
	}
	// Sicherung ist eine gültige DB mit allen Daten (auch Passwort-Hashes und Benutzer).
	f := filepath.Join(t.TempDir(), "b.sqlite")
	os.WriteFile(f, backup, 0600)
	if err := checkBackupFile(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	cp, _ := Open(f)
	for table, want := range map[string]int{"hosts": 1, "folders": 1, "users": 2} {
		if got := count(t, cp, table); got != want {
			t.Fatalf("Sicherung %s: %d statt %d", table, got, want)
		}
	}
	var hash string
	cp.QueryRow(`SELECT pwhash FROM users WHERE account='chef'`).Scan(&hash)
	cp.Close()
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("Passwort-Hash fehlt in der Sicherung: %q", hash)
	}
	if ents, _ := os.ReadDir(data); len(ents) != 0 {
		t.Fatalf("Temp-Reste im Datenverzeichnis: %v", ents)
	}

	// Danach Änderungen, dann zurück zum alten Stand.
	e.must(adminToken, "POST", "hosts", `{"name":"neu-server","ip":"10.0.0.2","folder":"Alt"}`, 201)
	e.must(adminToken, "POST", "folders", `{"path":"Neu"}`, 201)
	if count(t, s.db, "hosts") != 2 {
		t.Fatal("Vorbedingung")
	}
	if code, out := e.upload(chef, "", backup); code != 400 || !strings.Contains(out, "Bestätigung") {
		t.Fatalf("ohne Bestätigung: %d %s", code, out)
	}
	if code, _ := e.upload(chef, "ja", backup); code != 400 {
		t.Fatalf("falsche Bestätigung: %d", code)
	}
	if count(t, s.db, "hosts") != 2 {
		t.Fatal("ohne Bestätigung verändert")
	}
	if code, out := e.upload(chef, restoreConfirm, backup); code != 200 {
		t.Fatalf("Wiederherstellen: %d %s", code, out)
	}
	if count(t, s.db, "hosts") != 1 || count(t, s.db, "folders") != 1 {
		t.Fatal("alter Stand nicht zurück")
	}
	if !strings.Contains(e.must(adminToken, "GET", "hosts", "", 200), "alt-server") {
		t.Fatal("Server fehlt nach Wiederherstellung")
	}
	if !auditHas(t, s.db, "wiederherstellung") {
		t.Fatal("Protokolleintrag zur Wiederherstellung fehlt (nach dem Austausch)")
	}
	// Vorsicherung enthält den Stand vor dem Einspielen (2 Server).
	pre, _ := filepath.Glob(filepath.Join(data, backupSubdir, "vor-wiederherstellung-*.sqlite"))
	if len(pre) != 1 {
		t.Fatalf("Vorsicherung: %v", pre)
	}
	pdb, _ := Open(pre[0])
	if count(t, pdb, "hosts") != 2 {
		t.Fatal("Vorsicherung enthält nicht den Stand vor dem Einspielen")
	}
	pdb.Close()
	// Die Zentrale arbeitet danach normal weiter.
	e.must(adminToken, "POST", "hosts", `{"name":"danach","ip":"10.0.0.3","folder":"Alt"}`, 201)
}

func TestRestoreRejects(t *testing.T) {
	e, s, chef, _, data := backupEnv(t)
	e.must(adminToken, "POST", "folders", `{"path":"Bleibt"}`, 201)

	other := func(sql string, ver int) []byte {
		f := filepath.Join(t.TempDir(), "x.sqlite")
		db, err := Open(f)
		if err != nil {
			t.Fatal(err)
		}
		if sql != "" {
			if _, err := db.Exec(sql); err != nil {
				t.Fatal(err)
			}
		}
		if ver >= 0 {
			db.Exec("PRAGMA user_version = " + strconv.Itoa(ver))
		}
		db.Close()
		b, _ := os.ReadFile(f)
		return b
	}
	foreign := filepath.Join(t.TempDir(), "fremd.sqlite")
	fdb, _ := sql.Open("sqlite", foreign)
	fdb.Exec(`CREATE TABLE etwas(a); INSERT INTO etwas VALUES (1)`)
	fdb.Close()
	foreignBytes, _ := os.ReadFile(foreign)

	_, good, _ := e.download(chef)
	broken := append([]byte{}, good...)
	for i := 4096; i < len(broken) && i < 4096*3; i++ {
		broken[i] ^= 0xFF
	}
	truncated := good[:len(good)/2]
	newer := other("", schemaVersion+1)
	missing := other(`DROP TABLE grants`, -1)
	withTrigger := other(`CREATE TRIGGER heimlich AFTER INSERT ON audit BEGIN DELETE FROM audit; END`, -1)
	withView := other(`CREATE VIEW heimlich AS SELECT 1`, -1)

	cases := map[string][]byte{
		"Textdatei":            []byte("das ist keine Datenbank"),
		"leer":                 {},
		"fremde SQLite":        foreignBytes,
		"beschädigt":           broken,
		"abgeschnitten":        truncated,
		"zu neue Version":      newer,
		"Tabelle fehlt":        missing,
		"versteckter Trigger":  withTrigger,
		"versteckte Ansicht":   withView,
		"nur SQLite-Kopfzeile": append([]byte("SQLite format 3\x00"), make([]byte, 100)...),
	}
	for name, data := range cases {
		code, out := e.upload(chef, restoreConfirm, data)
		if code != 422 {
			t.Errorf("%s: %d statt 422 (%s)", name, code, out)
		}
		if !strings.Contains(out, "nichts verändert") {
			t.Errorf("%s: Meldung %q", name, out)
		}
		if count(t, s.db, "folders") != 1 {
			t.Fatalf("%s: Datenbank verändert", name)
		}
	}
	if code, _ := e.upload(chef, restoreConfirm, nil); code != 400 {
		t.Errorf("ohne Datei: %d", code)
	}
	// Keine Vorsicherung und keine Reste, wenn abgelehnt.
	if pre, _ := filepath.Glob(filepath.Join(data, backupSubdir, "*")); len(pre) != 0 {
		t.Errorf("Vorsicherung trotz Ablehnung: %v", pre)
	}
	if ents, _ := os.ReadDir(data); len(ents) != 0 {
		t.Errorf("Reste im Datenverzeichnis: %v", ents)
	}
	if auditHas(t, s.db, "wiederherstellung") {
		t.Error("Protokolleintrag trotz Ablehnung")
	}
	if code, _ := e.do(chef, "GET", "hosts", ""); code != 200 {
		t.Fatal("Zentrale nach Ablehnung nicht mehr nutzbar")
	}
}

func TestRestoreOldSchema(t *testing.T) {
	// Sicherung ohne Schemaversion und ohne später ergänzte Spalten wird akzeptiert und ergänzt.
	e, s, chef, _, _ := backupEnv(t)
	f := filepath.Join(t.TempDir(), "alt.sqlite")
	db, _ := Open(f)
	db.Exec(`PRAGMA user_version = 0`)
	db.Exec(`ALTER TABLE users DROP COLUMN pwhash`)
	db.Close()
	b, _ := os.ReadFile(f)
	if code, out := e.upload(chef, restoreConfirm, b); code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM pragma_table_info('users') WHERE name='pwhash'`).Scan(&n)
	if n != 1 {
		t.Fatal("Spalte nicht ergänzt")
	}
}

func TestBackupDisabledWithoutDataDir(t *testing.T) {
	cfg := DefaultConfig()
	e, _ := pwEnv(t, cfg)
	if code, _ := e.do(adminToken, "GET", "admin/backup", ""); code != 501 {
		t.Fatalf("%d", code)
	}
}
