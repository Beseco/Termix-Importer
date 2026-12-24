package zentrale

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Richtlinie: nur Verwalter setzen, alle angemeldeten Benutzer bekommen sie mit /me, Protokolleintrag.
func TestRichtlinieSpeichernUndAusliefern(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s := pwEnv(t, cfg)
	res, err := SetupUser(context.Background(), s.db, "chef", true, true)
	if err != nil {
		t.Fatal(err)
	}
	eigenePasswoerter(t, s.db)
	_, chef := e.pwLogin("chef", res.StartPasswd)
	uid := e.id(chef, "users", `{"account":"mustermann"}`)
	e.must(chef, "PUT", "users/"+itoa(uid)+"/password", `{"password":"startpasswort-1"}`, 204)
	eigenePasswoerter(t, s.db)
	_, mm := e.pwLogin("mustermann", "startpasswort-1")

	type me struct {
		Policy Policy `json:"policy"`
	}
	get := func(tok string) Policy {
		var m me
		if err := json.Unmarshal([]byte(e.must(tok, "GET", "me", "", 200)), &m); err != nil {
			t.Fatal(err)
		}
		return m.Policy
	}
	if p := get(mm); p.AppLockRequired || p.AppLockMaxIdleMinutes != 0 {
		t.Fatalf("Standard: %+v", p)
	}
	// Nicht-Verwalter darf nichts setzen.
	e.must(mm, "PUT", "admin/policy", `{"appLockRequired":false}`, 403)
	e.must(mm, "PUT", "admin/policy", `{"appLockRequired":true,"appLockMaxIdleMinutes":5}`, 403)
	if p := get(mm); p.AppLockRequired {
		t.Fatal("Nicht-Verwalter hat die Richtlinie gesetzt")
	}
	// Ungültige Werte.
	e.must(chef, "PUT", "admin/policy", `{"appLockRequired":true,"appLockMaxIdleMinutes":-1}`, 400)
	e.must(chef, "PUT", "admin/policy", `{"appLockRequired":true,"appLockMaxIdleMinutes":99999}`, 400)
	// Verwalter setzt: gilt sofort für alle.
	e.must(chef, "PUT", "admin/policy", `{"appLockRequired":true,"appLockMaxIdleMinutes":10}`, 200)
	for _, tok := range []string{chef, mm} {
		if p := get(tok); !p.AppLockRequired || p.AppLockMaxIdleMinutes != 10 {
			t.Fatalf("Richtlinie: %+v", p)
		}
	}
	if !strings.Contains(e.must(chef, "GET", "audit", "", 200), "richtlinie-speichern") {
		t.Fatal("kein Protokolleintrag")
	}
	// Abschalten wirkt ebenfalls.
	e.must(chef, "PUT", "admin/policy", `{"appLockRequired":false,"appLockMaxIdleMinutes":0}`, 200)
	if p := get(mm); p.AppLockRequired {
		t.Fatalf("nach Abschalten: %+v", p)
	}
}
