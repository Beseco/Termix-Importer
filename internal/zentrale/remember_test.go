package zentrale

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

type loginOut struct {
	Token, Account, RememberToken, RememberExpires string
	MustChangePassword                             bool
}

func (e *env) rememberLogin(account, pw string) (o loginOut) {
	e.t.Helper()
	json.Unmarshal([]byte(e.must("", "POST", "auth/password", `{"account":"`+account+`","password":"`+pw+`","computer":"PC1","remember":true}`, 200)), &o)
	return
}

func (e *env) resume(tok string, want int) (o loginOut) {
	e.t.Helper()
	json.Unmarshal([]byte(e.must("", "POST", "auth/resume", `{"token":"`+tok+`","computer":"PC1"}`, want)), &o)
	return
}

func rememberRows(t *testing.T, db *sql.DB) int { t.Helper(); return count(t, db, "remember") }

func rememberEnv(t *testing.T) (e *env, s *server, uid int) {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s = pwEnv(t, cfg)
	uid = e.id(adminToken, "users", `{"account":"Nachname"}`)
	e.must(adminToken, "PUT", "users/"+itoa(uid)+"/password", `{"password":"passwort-eins-1"}`, 204)
	eigenePasswoerter(t, s.db)
	return
}

func TestAngemeldetBleiben(t *testing.T) {
	e, s, _ := rememberEnv(t)
	if m := e.must("", "GET", "auth/methods", "", 200); !strings.Contains(m, `"rememberDays":7`) {
		t.Fatalf("Standard: %s", m)
	}
	// Ohne Häkchen gibt es kein Token.
	if b := e.must("", "POST", "auth/password", `{"account":"Nachname","password":"passwort-eins-1","computer":"PC1"}`, 200); strings.Contains(b, "remember") {
		t.Fatalf("Token ohne Häkchen: %s", b)
	}
	l := e.rememberLogin("Nachname", "passwort-eins-1")
	until, err := time.Parse(time.RFC3339, l.RememberExpires)
	if d := time.Until(until); err != nil || d < 167*time.Hour || d > 168*time.Hour {
		t.Fatalf("Höchstdauer: %v %v", d, err)
	}
	// Das gemerkte Token öffnet selbst nichts und steht nicht im Klartext in der Datenbank.
	e.must(l.RememberToken, "GET", "hosts", "", 401)
	var stored string
	s.db.QueryRow(`SELECT token||pw_key FROM remember`).Scan(&stored)
	if stored == "" || strings.Contains(stored, l.RememberToken) {
		t.Fatalf("gespeichert: %q", stored)
	}
	// Neustart der Zentrale: Sitzungen weg, das gemerkte Token holt eine neue.
	s.mu.Lock()
	s.sessions = map[string]session{}
	s.mu.Unlock()
	e.must(l.Token, "GET", "hosts", "", 401)
	r := e.resume(l.RememberToken, 200)
	if r.Account != "Nachname" || r.MustChangePassword {
		t.Fatalf("%+v", r)
	}
	e.must(r.Token, "GET", "hosts", "", 200)
	if strings.Contains(e.must(adminToken, "GET", "audit", "", 200), l.RememberToken) {
		t.Fatal("Token im Protokoll")
	}
	// Abmelden beendet auch die daraus entstandene Sitzung.
	e.must("", "POST", "auth/forget", `{"token":"`+l.RememberToken+`"}`, 204)
	e.must(r.Token, "GET", "hosts", "", 401)
	e.resume(l.RememberToken, 401)
	e.must("", "POST", "auth/forget", `{"token":"gibtsnicht"}`, 204)
	e.resume("kurz", 401)
}

func TestAngemeldetBleibenWiderruf(t *testing.T) {
	const pw = "passwort-eins-1"
	for name, revoke := range map[string]func(e *env, s *server, user string){
		"neues Passwort vom Admin": func(e *env, _ *server, u string) {
			e.must(adminToken, "PUT", u+"/password", `{"password":"passwort-zwei-2"}`, 204)
		},
		"Passwort an der API vorbei (Befehl im Container)": func(_ *env, s *server, _ string) {
			s.db.Exec(`UPDATE users SET pwhash='anders'`)
		},
		"Anmeldungen beenden": func(e *env, _ *server, u string) { e.must(adminToken, "DELETE", u+"/sessions", "", 204) },
		"Konto gelöscht":      func(e *env, _ *server, u string) { e.must(adminToken, "DELETE", u, "", 204) },
		"Konto umbenannt": func(e *env, _ *server, u string) {
			e.must(adminToken, "PUT", u, `{"account":"Neuname"}`, 200)
		},
		"abgelaufen": func(_ *env, s *server, _ string) { s.db.Exec(`UPDATE remember SET expires=1`) },
		"Vorgabe verkürzt": func(e *env, s *server, _ string) {
			s.db.Exec(`UPDATE remember SET created=created-?`, 2*24*3600)
			e.must(adminToken, "PUT", "admin/policy", `{"rememberDays":1}`, 200)
		},
		"Vorgabe verbietet": func(e *env, _ *server, _ string) {
			e.must(adminToken, "PUT", "admin/policy", `{"rememberDays":0}`, 200)
			e.must(adminToken, "PUT", "admin/policy", `{"rememberDays":7}`, 200)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, s, uid := rememberEnv(t)
			l := e.rememberLogin("Nachname", pw)
			e.resume(l.RememberToken, 200)
			revoke(e, s, "users/"+itoa(uid))
			e.resume(l.RememberToken, 401)
			if n := rememberRows(t, s.db); n != 0 {
				t.Fatalf("%d gemerkte Anmeldungen übrig", n)
			}
		})
	}
}

// Wer sein Passwort selbst ändert, bleibt an diesem PC angemeldet, alle anderen PCs nicht.
func TestAngemeldetBleibenEigenesPasswort(t *testing.T) {
	e, _, _ := rememberEnv(t)
	here, other := e.rememberLogin("Nachname", "passwort-eins-1"), e.rememberLogin("Nachname", "passwort-eins-1")
	e.must(here.Token, "POST", "me/password", `{"old":"passwort-eins-1","new":"passwort-zwei-2"}`, 204)
	e.resume(other.RememberToken, 401)
	e.resume(here.RememberToken, 200)
	e.must(other.Token, "GET", "hosts", "", 401)
}

func TestAngemeldetBleibenVorgabe(t *testing.T) {
	e, s, uid := rememberEnv(t)
	for _, bad := range []string{"-1", "91"} {
		e.must(adminToken, "PUT", "admin/policy", `{"rememberDays":`+bad+`}`, 400)
	}
	e.must(adminToken, "PUT", "admin/policy", `{"rememberDays":0}`, 200)
	// Ein älteres Raxoon kennt den Wert nicht und darf ihn nicht zurücksetzen.
	e.must(adminToken, "PUT", "admin/policy", `{"appLockRequired":true,"appLockMaxIdleMinutes":5}`, 200)
	if m := e.must("", "GET", "auth/methods", "", 200); !strings.Contains(m, `"rememberDays":0`) {
		t.Fatalf("verboten: %s", m)
	}
	if l := e.rememberLogin("Nachname", "passwort-eins-1"); l.RememberToken != "" || l.Token == "" {
		t.Fatalf("trotz Verbot gemerkt: %+v", l)
	}
	// Nicht beliebig viele je Benutzer; die Verwaltung bleibt Admins vorbehalten.
	e.must(adminToken, "PUT", "admin/policy", `{"rememberDays":3}`, 200)
	var l loginOut
	for i := 0; i < maxRememberPerUser+2; i++ {
		if _, _, _, err := s.newRemember(t.Context(), uid, AuthPassword, "x", "PC"+strconv.Itoa(i), 3); err != nil {
			t.Fatal(err)
		}
	}
	l = e.rememberLogin("Nachname", "passwort-eins-1")
	if n := rememberRows(t, s.db); n != maxRememberPerUser {
		t.Fatalf("%d Einträge", n)
	}
	e.must(l.Token, "DELETE", "users/"+itoa(uid)+"/sessions", "", 403)
	e.resume(l.RememberToken, 200)
}

func TestAngemeldetBleibenAD(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthLDAP
	e, s := pwEnv(t, cfg)
	ad := &fakeAD{users: map[string]string{"Nachname": "ad-passwort-1"}, groups: map[string][]string{"Nachname": {}}, pwdSet: map[string]string{"Nachname": "100"}}
	s.ldap = ad
	l := e.rememberLogin("Nachname", "ad-passwort-1")
	e.resume(l.RememberToken, 200)
	// AD nicht erreichbar: keine Sitzung, aber die Anmeldung bleibt gemerkt.
	ad.down = true
	e.resume(l.RememberToken, 503)
	ad.down = false
	e.resume(l.RememberToken, 200)
	// Neues AD-Passwort.
	ad.pwdSet["Nachname"] = "200"
	e.resume(l.RememberToken, 401)
	// Konto im AD gesperrt.
	l = e.rememberLogin("Nachname", "ad-passwort-1")
	delete(ad.groups, "Nachname")
	e.resume(l.RememberToken, 401)
	if n := rememberRows(t, s.db); n != 0 {
		t.Fatalf("%d übrig", n)
	}
	// Ohne Dienstkonto lässt sich das Konto nicht nachprüfen: nicht angeboten.
	s.ldap = newLDAPAuth(LDAPConfig{UPNDomain: "firma.test"})
	if m := e.must("", "GET", "auth/methods", "", 200); !strings.Contains(m, `"rememberDays":0`) {
		t.Fatalf("ohne Dienstkonto: %s", m)
	}
}
