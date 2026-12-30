package zentrale

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

// eigenePasswoerter tut für Tests zu anderen Themen so, als hätte jeder sein Startpasswort schon ersetzt.
func eigenePasswoerter(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`UPDATE users SET must_change=0`); err != nil {
		t.Fatal(err)
	}
}

// gesperrt prüft, dass eine Anmeldung mit Startpasswort nirgends etwas bekommt.
func gesperrt(e *env, token string) {
	e.t.Helper()
	for _, r := range [][2]string{
		{"GET", "hosts"}, {"POST", "hosts"}, {"GET", "credentials"}, {"POST", "credentials"}, {"PUT", "hosts/1/credential"}, {"POST", "hosts/1/credential/secret"}, {"GET", "hosts/1"}, {"GET", "folders"}, {"GET", "users"},
		{"PUT", "users/1/password"}, {"GET", "groups"}, {"GET", "grants"}, {"GET", "devices"}, {"GET", "audit"},
		{"GET", "export"}, {"GET", "export/key"}, {"GET", "admin/backup"}, {"POST", "admin/restore"},
		{"GET", "admin/targets"}, {"POST", "admin/import/plan"},
	} {
		body := e.must(token, r[0], r[1], "", 403)
		var out struct{ Error, Code string }
		json.Unmarshal([]byte(body), &out)
		if out.Code != "password-change-required" || out.Error == "" {
			e.t.Fatalf("%s %s: %s", r[0], r[1], body)
		}
	}
}

func TestStartPassword(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s := pwEnv(t, cfg)
	e.seed()
	a := adminToken
	// Konto 1 (Nachname) wird Verwalter, damit auch die Verwalterwege geprüft werden.
	betreiber := e.id(a, "groups", `{"name":"Betreiber","admin":true}`)
	e.must(a, "POST", "groups/"+itoa(betreiber)+"/members", `{"userId":1}`, 204)

	e.must(a, "PUT", "users/1/password", `{"password":"start-passwort-1"}`, 204)
	b, _ := json.Marshal(map[string]string{"account": "Nachname", "password": "start-passwort-1"})
	if body := e.must("", "POST", "auth/password", string(b), 200); !strings.Contains(body, `"mustChangePassword":true`) {
		t.Fatalf("Anmeldeantwort: %s", body)
	}
	_, tok := e.pwLogin("Nachname", "start-passwort-1")
	_, zweite := e.pwLogin("Nachname", "start-passwort-1")
	if me := e.must(tok, "GET", "me", "", 200); !strings.Contains(me, `"mustChangePassword":true`) {
		t.Fatalf("me: %s", me)
	}
	gesperrt(e, tok)

	// Gleiches, zu kurzes oder falsches Passwort ändert nichts.
	e.must(tok, "POST", "me/password", `{"old":"start-passwort-1","new":"start-passwort-1"}`, 400)
	e.must(tok, "POST", "me/password", `{"old":"start-passwort-1","new":"kurz"}`, 400)
	e.must(tok, "POST", "me/password", `{"old":"falsch-falsch","new":"eigenes-passwort-1"}`, 403)
	gesperrt(e, tok)

	// Nach dem Wechsel ist alles frei, die eigene Sitzung bleibt, andere enden.
	e.must(tok, "POST", "me/password", `{"old":"start-passwort-1","new":"eigenes-passwort-1"}`, 204)
	for _, p := range []string{"hosts", "folders", "users", "export/key"} {
		if code, body := e.do(tok, "GET", p, ""); code == 401 || strings.Contains(body, "password-change-required") {
			t.Fatalf("%s nach dem Wechsel: %d %s", p, code, body)
		}
	}
	e.must(tok, "GET", "hosts", "", 200)
	e.must(tok, "GET", "users", "", 200)
	e.must(zweite, "GET", "me", "", 401)
	if me := e.must(tok, "GET", "me", "", 200); !strings.Contains(me, `"mustChangePassword":false`) {
		t.Fatalf("me nach Wechsel: %s", me)
	}

	// Ein Verwalter setzt sein eigenes Passwort: kein Startpasswort.
	e.must(tok, "PUT", "users/1/password", `{"password":"selbst-gesetzt-1"}`, 204)
	_, tok = e.pwLogin("Nachname", "selbst-gesetzt-1")
	e.must(tok, "GET", "hosts", "", 200)

	// Ein Verwalter setzt ein fremdes Passwort: Startpasswort.
	e.must(tok, "PUT", "users/3/password", `{"password":"start-passwort-3"}`, 204)
	_, koll := e.pwLogin("Kollege", "start-passwort-3")
	gesperrt(e, koll)
	e.must(koll, "POST", "me/password", `{"old":"start-passwort-3","new":"eigenes-passwort-3"}`, 204)
	e.must(koll, "GET", "hosts", "", 200)

	// Erneutes Setzen sperrt wieder.
	e.must(a, "PUT", "users/3/password", `{"password":"start-passwort-4"}`, 204)
	e.must(koll, "GET", "hosts", "", 401)
	_, koll = e.pwLogin("Kollege", "start-passwort-4")
	gesperrt(e, koll)

	// Einrichtungsbefehl im Container: wirkt auch auf laufende Sitzungen.
	res, err := SetupUser(context.Background(), s.db, "Nachname", false, true)
	if err != nil {
		t.Fatal(err)
	}
	gesperrt(e, tok)
	_, tok = e.pwLogin("Nachname", res.StartPasswd)
	gesperrt(e, tok)

	// Weder Start- noch eigenes Passwort im Protokoll.
	audit := e.must(a, "GET", "audit", "", 200)
	for _, pw := range []string{"start-passwort", "eigenes-passwort", res.StartPasswd} {
		if strings.Contains(audit, pw) {
			t.Fatalf("Passwort im Protokoll: %s", pw)
		}
	}
}

// Eine Datenbank ohne die Spalte öffnet; vorhandene Konten müssen nichts ändern.
func TestStartPasswordOldDatabase(t *testing.T) {
	file := t.TempDir() + "/alt.db"
	old, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(`CREATE TABLE users(id INTEGER PRIMARY KEY AUTOINCREMENT, account TEXT UNIQUE COLLATE NOCASE NOT NULL,
	 display TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT 'lokal', pwhash TEXT)`)
	if err == nil {
		_, err = old.Exec(`INSERT INTO users(account,pwhash) VALUES ('Alt', ?)`, HashPassword("altes-passwort-1"))
	}
	old.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e := &env{t, New(db, cfg)}
	code, tok := e.pwLogin("Alt", "altes-passwort-1")
	if code != 200 {
		t.Fatalf("Anmeldung: %d", code)
	}
	e.must(tok, "GET", "hosts", "", 200)
}

// Im AD-Modus gilt das Kennzeichen nicht: Das Passwort gehört dem AD.
func TestStartPasswordIgnoredWithAD(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthLDAP
	e, s := pwEnv(t, cfg)
	s.ldap = &fakeAD{users: map[string]string{"Nachname": "ad-passwort-1"}}
	if _, err := SetupUser(context.Background(), s.db, "Nachname", false, true); err != nil {
		t.Fatal(err)
	}
	b := `{"account":"Nachname","password":"ad-passwort-1"}`
	if body := e.must("", "POST", "auth/password", b, 200); !strings.Contains(body, `"mustChangePassword":false`) {
		t.Fatalf("Anmeldeantwort: %s", body)
	}
	_, tok := e.pwLogin("Nachname", "ad-passwort-1")
	e.must(tok, "GET", "hosts", "", 200)
}

// Wechselt das Passwort, während eine Anmeldung mit dem alten läuft, entsteht keine Sitzung.
func TestPasswordChangedDuringLogin(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s := pwEnv(t, cfg)
	e.seed()
	a := adminToken
	e.must(a, "PUT", "users/1/password", `{"password":"start-passwort-1"}`, 204)
	_, erste := e.pwLogin("Nachname", "start-passwort-1")

	s.afterPasswordCheck = func() {
		s.afterPasswordCheck = nil
		e.must(erste, "POST", "me/password", `{"old":"start-passwort-1","new":"eigenes-passwort-1"}`, 204)
	}
	if code, _ := e.pwLogin("Nachname", "start-passwort-1"); code != 401 {
		t.Fatalf("Anmeldung mit altem Passwort: %d", code)
	}
	s.mu.Lock()
	n := len(s.sessions)
	s.mu.Unlock()
	if n != 1 {
		t.Fatalf("Sitzungen: %d", n)
	}
	e.must(erste, "GET", "hosts", "", 200)

	// Gelöschtes Konto während der Anmeldung: ebenfalls keine Sitzung.
	s.afterPasswordCheck = func() {
		s.afterPasswordCheck = nil
		if _, err := s.db.Exec(`DELETE FROM users WHERE id=1`); err != nil {
			t.Fatal(err)
		}
	}
	if code, tok := e.pwLogin("Nachname", "eigenes-passwort-1"); code == 200 || tok != "" {
		t.Fatalf("Anmeldung eines gelöschten Kontos: %d", code)
	}
}

// Ein falsches bisheriges Passwort beim Wechsel steht im Protokoll, ohne die Passwörter.
func TestFailedPasswordChangeAudited(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, _ := pwEnv(t, cfg)
	e.seed()
	e.must(adminToken, "PUT", "users/1/password", `{"password":"start-passwort-1"}`, 204)
	_, tok := e.pwLogin("Nachname", "start-passwort-1")
	e.must(tok, "POST", "me/password", `{"old":"falsch-falsch","new":"eigenes-passwort-1"}`, 403)
	audit := e.must(adminToken, "GET", "audit", "", 200)
	if !strings.Contains(audit, "passwort-ändern-fehlgeschlagen") {
		t.Fatalf("Protokoll: %s", audit)
	}
	for _, pw := range []string{"start-passwort", "eigenes-passwort", "falsch-falsch"} {
		if strings.Contains(audit, pw) {
			t.Fatalf("Passwort im Protokoll: %s", pw)
		}
	}
}
