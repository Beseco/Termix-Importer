package zentrale

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"termix-explorer/internal/termix"
	"termix-explorer/internal/termixmock"
)

// Ende-zu-Ende: Termix-Mock → Aufbereiten (ohne Geheimnisse) → Zentrale: Vorschau → Übernehmen mit
// Freigabe → zweiter Lauf legt nichts doppelt an. So ruft Raxoon die Zentrale auf.
func TestImportAusTermixMockEndeZuEnde(t *testing.T) {
	m := termixmock.New("tmx_t")
	srv := httptest.NewServer(m)
	defer srv.Close()
	m.Add(map[string]any{"name": "web", "ip": "10.0.0.1", "port": 22, "username": "root", "folder": "Server / Linux",
		"authType": "password", "password": "geheim-pw", "key": "geheim-key", "keyPassword": "geheim-kp",
		"sudoPassword": "geheim-sudo", "credentialId": 7, "tags": []string{"tier2"}})
	m.Add(map[string]any{"name": "rdp", "ip": "10.0.0.2", "port": 3389, "username": "admin", "folder": "Server / Windows",
		"connectionType": "rdp", "protocolAuth": map[string]any{"rdp": map[string]any{"authType": "direct", "username": "admin",
			"hasPassword": true, "fields": map[string]any{"password": "geheim-rdp", "domain": "FIRMA"}}}})
	m.Add(map[string]any{"name": "alt", "ip": "10.0.0.3", "port": 22, "username": "root", "folder": `Alt\Server`})
	m.Folders["Leer"] = true

	tc := termix.New(srv.URL, "Bearer tmx_t", true)
	body, err := tc.ReadForCentralImport()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "geheim") {
		t.Fatalf("Geheimnis im Text für die Zentrale: %s", body)
	}
	var sent struct {
		Hosts   []termix.Host `json:"hosts"`
		Folders []string      `json:"folders"`
	}
	if err := json.Unmarshal(body, &sent); err != nil || len(sent.Hosts) != 3 {
		t.Fatalf("%v %s", err, body)
	}
	for _, h := range sent.Hosts {
		if h.CredentialID != 0 {
			t.Fatalf("Verweis auf Termix-Zugangsdaten mitgeschickt: %+v", h)
		}
		if h.Name == "rdp" && h.ProtocolAuth["rdp"].Fields["domain"] != "FIRMA" {
			t.Fatalf("Domäne fehlt: %+v", h.ProtocolAuth)
		}
	}
	found := false
	for _, f := range sent.Folders {
		found = found || f == "Leer"
	}
	if !found {
		t.Fatalf("leerer Ordner fehlt: %v", sent.Folders)
	}

	e, s, chef, _ := importEnv(t)
	var plan ImportPlan
	json.Unmarshal([]byte(e.must(chef, "POST", "admin/import/plan", string(body), 200)), &plan)
	if plan.Count(ImportNew) != 3 || count(t, s.db, "hosts") != 0 || len(plan.OldFolders) != 1 {
		t.Fatalf("Vorschau: %+v", plan)
	}

	gid := e.id(chef, "groups", `{"name":"Linux-Team"}`)
	withGrants := func() string {
		var m map[string]json.RawMessage
		json.Unmarshal(body, &m)
		m["grants"] = json.RawMessage(`[{"folder":"Server / Linux","group_id":` + strconv.Itoa(gid) + `,"right":"manage"}]`)
		b, _ := json.Marshal(m)
		return string(b)
	}
	var out struct {
		Result ImportResult
		Plan   ImportPlan
	}
	json.Unmarshal([]byte(e.must(chef, "POST", "admin/import/apply", withGrants(), 200)), &out)
	if out.Result.Created != 3 || out.Result.GrantsCreated != 1 || count(t, s.db, "hosts") != 3 || count(t, s.db, "grants") != 1 {
		t.Fatalf("Übernahme: %+v", out.Result)
	}
	rows, _ := s.db.Query(`SELECT data FROM hosts`)
	for rows.Next() {
		var d string
		rows.Scan(&d)
		if strings.Contains(d, "geheim") {
			t.Fatalf("Geheimnis in der Datenbank: %s", d)
		}
	}
	rows.Close()

	// Zweiter Lauf: Termix frisch lesen, nichts doppelt.
	body2, _ := tc.ReadForCentralImport()
	_ = body2
	json.Unmarshal([]byte(e.must(chef, "POST", "admin/import/apply", withGrants(), 200)), &out)
	if out.Result.Created != 0 || out.Result.Known != 3 || out.Result.GrantsCreated != 0 ||
		count(t, s.db, "hosts") != 3 || count(t, s.db, "grants") != 1 {
		t.Fatalf("zweiter Lauf: %+v", out.Result)
	}
}

func TestImportAusTermixFalscherKey(t *testing.T) {
	srv := httptest.NewServer(termixmock.New("richtig"))
	defer srv.Close()
	if _, err := termix.New(srv.URL, "falsch", true).ReadForCentralImport(); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("erwartet 401, war %v", err)
	}
}
