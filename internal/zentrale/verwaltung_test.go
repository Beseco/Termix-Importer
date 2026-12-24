package zentrale

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Erste Einrichtung per Befehl, danach Verwaltung nur mit der normalen Anmeldung eines Verwalters
// (ohne Betreiber-Token): Benutzer und Gruppe anlegen, AD-Gruppe verknüpfen, Ordner freigeben –
// der Kollege sieht den Server sofort.
func TestVerwaltungOhneToken(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	e, s := pwEnv(t, cfg)
	ctx := context.Background()

	res, err := SetupUser(ctx, s.db, "chef", true, true)
	if err != nil || !res.Created || !res.Admin || !res.GroupNew || len(res.StartPasswd) < minPasswordLen {
		t.Fatalf("Einrichtung: %+v %v", res, err)
	}
	// Zweiter Lauf: nichts doppelt, neues Startpasswort (zum Zurücksetzen).
	res2, err := SetupUser(ctx, s.db, "CHEF", true, true)
	if err != nil || res2.Created || res2.GroupNew || res2.Account != "chef" || res2.StartPasswd == res.StartPasswd {
		t.Fatalf("zweiter Lauf: %+v %v", res2, err)
	}
	if _, err := SetupUser(ctx, s.db, `FIRMA\chef`, false, false); err == nil {
		t.Fatal("Konto mit Domäne angenommen")
	}
	if code, _ := e.pwLogin("chef", res.StartPasswd); code != 401 {
		t.Fatalf("altes Startpasswort gilt noch: %d", code)
	}
	code, chef := e.pwLogin("chef", res2.StartPasswd)
	if code != 200 {
		t.Fatalf("Anmeldung Verwalter: %d", code)
	}
	e.must(chef, "GET", "admin/targets", "", 403)
	e.must(chef, "POST", "me/password", `{"old":"`+res2.StartPasswd+`","new":"chef-eigenes-passwort"}`, 204)
	if !strings.Contains(e.must(chef, "GET", "me", "", 200), `"admin":true`) {
		t.Fatal("Verwalter nicht erkannt")
	}

	// Ein Server in einem Ordner (angelegt über den Betreiberzugang wie bei der Übernahme).
	e.id(adminToken, "folders", `{"path":"Firma"}`)
	e.id(adminToken, "folders", `{"path":"Firma / Linux"}`)
	hostID := e.id(adminToken, "hosts", `{"name":"web1","ip":"10.0.0.1","folder":"Firma / Linux","tags":["tier3"]}`)

	// Der Verwalter sieht den Server selbst nicht, kann ihn aber für Freigaben auswählen.
	if strings.Contains(e.must(chef, "GET", "hosts", "", 200), "web1") {
		t.Fatal("Verwalter sieht ohne Freigabe den Server")
	}
	var targets struct {
		Folders []Folder
		Hosts   []struct {
			ID     int
			Name   string
			Folder string
			Tier   int
		}
	}
	json.Unmarshal([]byte(e.must(chef, "GET", "admin/targets", "", 200)), &targets)
	if len(targets.Folders) != 2 || len(targets.Hosts) != 1 || targets.Hosts[0].ID != hostID || targets.Hosts[0].Tier != 3 {
		t.Fatalf("Ziele: %+v", targets)
	}
	set := e.must(chef, "GET", "admin/settings", "", 200)
	if !strings.Contains(set, `"auth":"passwort"`) || !strings.Contains(set, `"pattern":"T0-{name}"`) {
		t.Fatalf("Einstellungen: %s", set)
	}

	// Benutzer und Gruppe anlegen, AD-Gruppe verknüpfen, Mitglied eintragen, Ordner freigeben.
	uid := e.id(chef, "users", `{"account":"mustermann","display":"Max Mustermann"}`)
	e.must(chef, "PUT", "users/"+itoa(uid)+"/password", `{"password":"startpasswort-1"}`, 204)
	e.must(chef, "POST", "groups", `{"name":"Alle","adGroup":"Alle"}`, 400) // nur vollständiger DN
	gid := e.id(chef, "groups", `{"name":"Alle","adGroup":"CN=Raxoon-Nutzer,OU=Gruppen,DC=firma,DC=local"}`)
	e.must(chef, "POST", "groups/"+itoa(gid)+"/members", `{"userId":0}`, 400)
	e.must(chef, "POST", "groups/"+itoa(gid)+"/members", `{"userId":`+itoa(uid)+`}`, 204)
	e.must(chef, "POST", "grants", `{"groupId":`+itoa(gid)+`,"folder":"Gibt es nicht","perm":"connect"}`, 400)
	grant := e.id(chef, "grants", `{"groupId":`+itoa(gid)+`,"folder":"Firma","perm":"connect"}`)

	eigenePasswoerter(t, s.db)
	code, mm := e.pwLogin("mustermann", "startpasswort-1")
	if code != 200 {
		t.Fatalf("Anmeldung Kollege: %d", code)
	}
	if out := e.must(mm, "GET", "hosts", "", 200); !strings.Contains(out, "web1") || !strings.Contains(out, `"connect":true`) {
		t.Fatalf("Kollege sieht den freigegebenen Server nicht: %s", out)
	}
	// Kein Verwalter: Verwaltungswege gesperrt.
	for _, p := range []string{"users", "groups", "grants", "admin/targets", "admin/settings", "audit", "export/key"} {
		e.must(mm, "GET", p, "", 403)
	}
	e.must(mm, "POST", "groups", `{"name":"Hintertür","admin":true}`, 403)

	// Freigabe entziehen wirkt sofort.
	e.must(chef, "DELETE", "grants/"+itoa(grant), "", 204)
	if strings.Contains(e.must(mm, "GET", "hosts", "", 200), "web1") {
		t.Fatal("Server nach Entzug noch sichtbar")
	}
	// Protokoll nennt den Einrichtungsbefehl und den Verwalter.
	audit := e.must(chef, "GET", "audit", "", 200)
	if !strings.Contains(audit, "Befehl im Container") || !strings.Contains(audit, `"actor":"chef"`) {
		t.Fatalf("Protokoll: %s", audit)
	}
}

// Eine vorhandene Gruppe „Zentrale-Betreiber“ ohne Verwalter-Merkmal wird gemeldet, wenn sie hochgestuft wird.
func TestEinrichtungMeldetHochstufung(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthPassword
	_, s := pwEnv(t, cfg)
	ctx := context.Background()
	if _, err := SetupUser(ctx, s.db, "alt", false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO groups(name,admin) VALUES (?,0)`, AdminGroup); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO members(group_id,user_id) SELECT g.id,u.id FROM groups g, users u WHERE g.name=? AND u.account='alt'`, AdminGroup); err != nil {
		t.Fatal(err)
	}
	res, err := SetupUser(ctx, s.db, "neu", true, false)
	if err != nil || !res.Promoted || len(res.OtherMembers) != 1 || res.OtherMembers[0] != "alt" {
		t.Fatalf("Hochstufung nicht gemeldet: %+v %v", res, err)
	}
	if res, _ = SetupUser(ctx, s.db, "neu", true, false); res.Promoted {
		t.Fatal("zweiter Lauf meldet Hochstufung erneut")
	}
}
