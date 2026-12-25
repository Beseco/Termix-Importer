package zentrale

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestServerVerlauf(t *testing.T) {
	e := newEnv(t, func() Config { c := DefaultConfig(); c.TrustTest = true; return c }())
	e.seed()
	type hist struct {
		Created, Changed *change
		Imported         bool
	}
	get := func(tok string, id int) (h hist) {
		t.Helper()
		out := e.must(tok, "GET", "hosts/"+itoa(id)+"/history", "", 200)
		if err := json.Unmarshal([]byte(out), &h); err != nil {
			t.Fatal(err)
		}
		return
	}
	nach, koll := e.as("Nachname"), e.as("Kollege")
	// Server 1 („A“, Tier 3) und ein Server mit Nummer 1x dürfen sich nicht vermischen.
	last := 0
	for last < 11 {
		last = e.id(adminToken, "hosts", `{"name":"1 A","ip":"192.0.2.9","folder":"Firma / Labor","tags":["tier0"]}`)
	}
	e.must(nach, "PUT", "hosts/"+itoa(last), `{"name":"1 A","ip":"192.0.2.8","folder":"Firma / Labor","tags":["tier0"]}`, 200)
	if h := get(nach, 1); h.Created == nil || h.Changed != nil || h.Imported || !strings.Contains(h.Created.At, "T") {
		t.Fatalf("%+v", h)
	}
	if h := get(nach, last); h.Changed == nil || !strings.Contains(h.Changed.By, "Nachname") {
		t.Fatalf("%+v", h)
	}

	visible := e.hosts(koll)
	if _, ok := visible["A"]; !ok {
		t.Fatalf("Kollege sieht A nicht: %v", visible)
	}
	if h := get(koll, 1); h.Created == nil {
		t.Fatal("Leserecht genügt nicht")
	}
	// Ohne Sichtrecht gibt es auch keinen Verlauf, und das Protokoll bleibt zu.
	e.id(adminToken, "users", `{"account":"Fremd"}`)
	e.must(e.as("Fremd"), "GET", "hosts/1/history", "", 404)
	e.must(koll, "GET", "audit", "", 403)
	e.must("", "GET", "hosts/1/history", "", 401)
	e.must(nach, "GET", "hosts/999/history", "", 404)
}
