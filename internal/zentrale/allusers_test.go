package zentrale

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func (e *env) allUsers() (g groupOut) {
	e.t.Helper()
	var gs []groupOut
	if err := json.Unmarshal([]byte(e.must(adminToken, "GET", "groups", "", 200)), &gs); err != nil {
		e.t.Fatal(err)
	}
	found := 0
	for _, x := range gs {
		if x.Builtin {
			g, found = x, found+1
		}
	}
	if found != 1 || g.Name != AllUsersGroup || g.Admin {
		e.t.Fatalf("eingebaute Gruppe falsch: %+v", gs)
	}
	return g
}

func TestAlleKollegenEnthaeltJeden(t *testing.T) {
	e := newEnv(t, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }())
	e.seed()
	g := e.allUsers()
	e.must(adminToken, "POST", "grants", `{"groupId":`+itoa(g.ID)+`,"folder":"Firma","perm":"connect"}`, 201)
	e.id(adminToken, "users", `{"account":"Neu"}`)
	e.id(adminToken, "users", `{"account":"T0-Neu"}`)

	// Ohne weitere Gruppe: Tier 3 und 2 sichtbar, das T0-Konto sieht nur Tier 0.
	if h := e.hosts(e.as("Neu")); len(h) != 2 || !h["A"].Connect || !h["B"].Connect {
		t.Fatalf("neuer Benutzer: %+v", h)
	}
	tok := e.as("T0-Neu")
	if h := e.hosts(tok); len(h) != 1 || !h["D"].Connect {
		t.Fatalf("T0-Konto: %+v", h)
	}
	if me := e.must(tok, "GET", "me", "", 200); !strings.Contains(me, AllUsersGroup) || !strings.Contains(me, `"admin":false`) {
		t.Fatalf("me: %s", me)
	}
	if got := e.allUsers(); len(got.Members) != 5 {
		t.Fatalf("Mitglieder: %v", got.Members)
	}

	path := "groups/" + itoa(g.ID)
	for _, c := range [][3]string{
		{"DELETE", path, ""},
		{"PUT", path, `{"name":"Andere"}`},
		{"PUT", path, `{"name":"Alle Kollegen","admin":true}`},
		{"PUT", path, `{"name":"Alle Kollegen","adGroup":"CN=x,DC=firma"}`},
		{"POST", path + "/members", `{"userId":1}`},
		{"DELETE", path + "/members/1", ""},
	} {
		if out := e.must(adminToken, c[0], c[1], c[2], 409); !strings.Contains(out, "eingebaut") {
			t.Fatalf("%v: %s", c, out)
		}
	}
	e.must(adminToken, "POST", "groups", `{"name":"alle kollegen"}`, 409)
	e.allUsers()
}

// Alte Datenbanken und Sicherungen hatten eine gewöhnliche Gruppe dieses Namens.
func TestAlleKollegenUebernimmtAlteGruppe(t *testing.T) {
	for _, admin := range []int{0, 1} {
		file := filepath.Join(t.TempDir(), "alt.db")
		db, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`DELETE FROM groups`,
			`ALTER TABLE groups DROP COLUMN all_users`,
			`INSERT INTO users(id,account) VALUES (1,'Chef'), (2,'Neu')`,
			`INSERT INTO groups(id,name,ad_group) VALUES (7,'alle kollegen','CN=x,DC=firma')`,
			`INSERT INTO members(group_id,user_id) VALUES (7,1)`,
			`INSERT INTO folders(path) VALUES ('Firma')`,
			`INSERT INTO grants(group_id,folder,perm) VALUES (7,'Firma','connect')`,
		} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(q, err)
			}
		}
		db.Exec(`UPDATE groups SET admin=?`, admin)
		db.Close()
		if db, err = Open(file); err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		s := buildServer(db, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }(), nil)
		p, err := s.loadPrincipal(context.Background(), session{account: "Neu", method: AuthLDAP})
		if err != nil {
			t.Fatal(err)
		}
		if p.admin || len(p.groups) != 1 || p.groups[0] != AllUsersGroup {
			t.Fatalf("admin=%d: %+v", admin, p)
		}
		var members, grants int
		db.QueryRow(`SELECT (SELECT count(*) FROM members), (SELECT count(*) FROM grants WHERE group_id=7)`).Scan(&members, &grants)
		if admin == 0 {
			if len(p.grants) != 1 || members != 0 || grants != 1 {
				t.Fatalf("Übernahme: %+v, %d Mitglieder, %d Freigaben", p.grants, members, grants)
			}
			continue
		}
		// Frühere Admin-Gruppe: niemand gewinnt oder verliert etwas.
		chef, err := s.loadPrincipal(context.Background(), session{account: "Chef", method: AuthPassword})
		if err != nil || !chef.admin || len(chef.grants) != 1 || len(p.grants) != 0 || members != 1 {
			t.Fatalf("Admin-Fall: %v %+v / %+v", err, chef, p)
		}
	}
}

// AD-Anmeldung: Auch wer in keiner verknüpften AD-Gruppe ist, gehört zu „Alle Kollegen“.
func TestAlleKollegenImADModus(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Auth = AuthLDAP
	e, s := pwEnv(t, cfg)
	s.ldap = &fakeAD{
		users:  map[string]string{"Kollege": "ad-passwort-3"},
		groups: map[string][]string{"Kollege": {"cn=andere,dc=firma,dc=test"}},
	}
	e.id(adminToken, "folders", `{"path":"Firma"}`)
	e.id(adminToken, "hosts", `{"name":"A","ip":"192.0.2.1","folder":"Firma"}`)
	e.id(adminToken, "hosts", `{"name":"D","ip":"192.0.2.1","folder":"Firma","tags":["tier0"]}`)
	e.id(adminToken, "grants", `{"groupId":`+itoa(e.allUsers().ID)+`,"folder":"Firma","perm":"connect"}`)
	code, tok := e.pwLogin("Kollege", "ad-passwort-3") // erste Anmeldung legt das Konto an
	if code != 200 {
		t.Fatalf("AD-Anmeldung: %d", code)
	}
	if h := e.hosts(tok); len(h) != 1 || !h["A"].Connect {
		t.Fatalf("Kollege: %+v", h)
	}
}
