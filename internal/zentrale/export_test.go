package zentrale

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"termix-explorer/internal/hostsource"
)

func TestExportEndpoint(t *testing.T) {
	db, err := Open(t.TempDir() + "/e.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pub, priv, _ := hostsource.GenerateKey()
	cfg := DefaultConfig()
	cfg.AdminToken, cfg.ExportKey = "betreiber-test-token-1234", priv
	api := New(db, cfg)
	do := func(method, path, body, token string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		api.ServeHTTP(w, req)
		return w
	}
	const tok = "betreiber-test-token-1234"
	must := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("%d (want %d): %s", w.Code, code, w.Body)
		}
	}
	must(do("POST", "folders", `{"path":"Firma / Server"}`, tok), 201)
	must(do("POST", "hosts", `{"name":"dc01","ip":"10.0.0.5","folder":"Firma / Server","tags":["tier0"],"notes":"Passwort: geheim"}`, tok), 201)
	must(do("POST", "hosts", `{"name":"web01","ip":"10.0.0.9","folder":"Firma / Server","tags":["tier3"]}`, tok), 201)

	must(do("GET", "export?tier=0", "", ""), 401)
	e := do("GET", "export?tier=0", "", tok)
	must(e, 200)
	snap, info, err := hostsource.OpenExport(e.Body.Bytes(), []ed25519.PublicKey{pub})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Hosts) != 1 || snap.Hosts[0].Name != "dc01" || len(snap.Folders) != 1 {
		t.Fatalf("only tier 0 expected: %+v", snap)
	}
	if strings.Contains(e.Body.String(), "geheim") || snap.Hosts[0].Notes != "" {
		t.Error("notes must not be exported")
	}
	if info.ExpiresAt.IsZero() {
		t.Error("export needs an end date")
	}
	// foreign key refuses it
	other, _, _ := hostsource.GenerateKey()
	if _, _, err := hostsource.OpenExport(e.Body.Bytes(), []ed25519.PublicKey{other}); err == nil {
		t.Error("foreign key must refuse the export")
	}
	// group export
	ng := do("POST", "groups", `{"name":"Admins"}`, tok)
	must(ng, 201)
	var group struct{ ID int }
	if err := json.Unmarshal(ng.Body.Bytes(), &group); err != nil {
		t.Fatal(err)
	}
	must(do("POST", "grants", fmt.Sprintf(`{"groupId":%d,"hostId":2,"perm":"connect"}`, group.ID), tok), 201)
	g := do("GET", "export?group=Admins", "", tok)
	must(g, 200)
	snap, _, _ = hostsource.OpenExport(g.Body.Bytes(), []ed25519.PublicKey{pub})
	if len(snap.Hosts) != 1 || snap.Hosts[0].Name != "web01" {
		t.Fatalf("group export: %+v", snap.Hosts)
	}
	must(do("GET", "export?group=Nix", "", tok), 404)
	must(do("GET", "export", "", tok), 400)
	must(do("GET", "export?tier=9", "", tok), 400)
	k := do("GET", "export/key", "", tok)
	must(k, 200)
	if !strings.Contains(k.Body.String(), hostsource.FormatPublicKey(pub)) || strings.Contains(k.Body.String(), "PRIVATE") {
		t.Errorf("key endpoint: %s", k.Body)
	}
	// without key configured
	cfg.ExportKey = nil
	api = New(db, cfg)
	must(do("GET", "export?tier=0", "", tok), 503)
}
