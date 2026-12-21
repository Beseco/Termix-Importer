package zentrale

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"

	"termix-explorer/internal/termix"
	"termix-explorer/internal/termixmock"
)

func importSetup(t *testing.T) (*termixmock.Server, *termix.Client, *sql.DB) {
	t.Helper()
	m := termixmock.New("tmx_test")
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	db, err := Open(t.TempDir() + "/z.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return m, termix.New(srv.URL, "Bearer tmx_test", true), db
}

func runImport(t *testing.T, c *termix.Client, db *sql.DB, write bool) (ImportPlan, ImportResult) {
	t.Helper()
	hosts, err := c.ListHosts()
	if err != nil {
		t.Fatal(err)
	}
	folders, err := c.ListFolders()
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanTermixImport(context.Background(), db, hosts, folders)
	if err != nil {
		t.Fatal(err)
	}
	var res ImportResult
	if write {
		if res, err = plan.Apply(context.Background(), db, "test"); err != nil {
			t.Fatal(err)
		}
	}
	return plan, res
}

func count(t *testing.T, db *sql.DB, table string) (n int) {
	t.Helper()
	if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTermixImport(t *testing.T) {
	m, c, db := importSetup(t)
	jump := m.Add(map[string]any{"name": "sprung", "ip": "10.0.0.250", "port": 22, "username": "root", "folder": "Netz / Tier0", "tags": []string{"tier0"}})
	m.Add(map[string]any{"name": "web", "ip": "10.0.0.1", "port": 22, "username": "root", "folder": "Server / Linux",
		"tags": []string{"tier2", "anmeldung:Admin"}, "authType": "password", "password": "geheim-pw", "key": "geheim-key", "keyPassword": "geheim-kp",
		"notes": "Webserver", "jumpHosts": []any{map[string]any{"hostId": jump}}})
	m.Add(map[string]any{"name": "rdp", "ip": "10.0.0.2", "port": 3389, "username": "adm", "connectionType": "rdp", "rdpPassword": "geheim-rdp"})
	m.Add(map[string]any{"name": "alt", "ip": "10.0.0.3", "port": 22, "username": "root", "folder": `Alt\Server`})
	m.Add(map[string]any{"name": "Termix-Sync Status", "ip": "127.0.0.1", "port": 1, "username": "termix-sync-status", "tags": []string{"termix-sync:status"}})
	if _, err := c.ListFolders(); err != nil {
		t.Fatal(err)
	}

	// Vorschau schreibt nichts.
	plan, _ := runImport(t, c, db, false)
	if plan.Count(ImportNew) != 4 || plan.Count(ImportSkipped) != 1 || count(t, db, "hosts") != 0 || count(t, db, "folders") != 0 {
		t.Fatalf("vorschau: %+v", plan)
	}
	if len(plan.OldFolders) != 1 || !strings.Contains(strings.Join(plan.Warnings, "|"), `\`) {
		t.Fatalf("alter Ordner muss gemeldet werden: %+v", plan)
	}

	// Schreiben: 4 Server, Ordner samt Oberordnern, Tags bleiben, alter Ordner unverändert.
	_, res := runImport(t, c, db, true)
	if res.Created != 4 || res.Skipped != 1 || count(t, db, "hosts") != 4 {
		t.Fatalf("%+v", res)
	}
	var folders []string
	rows, _ := db.Query("SELECT path FROM folders ORDER BY path")
	for rows.Next() {
		var f string
		rows.Scan(&f)
		folders = append(folders, f)
	}
	rows.Close()
	if got := strings.Join(folders, "|"); got != `Alt\Server|Netz|Netz / Tier0|Server|Server / Linux` {
		t.Fatalf("Ordner: %s", got)
	}
	// Keine Geheimnisse in der Datenbank.
	var all string
	rows, _ = db.Query("SELECT data FROM hosts")
	for rows.Next() {
		var d string
		rows.Scan(&d)
		all += d
	}
	rows.Close()
	for _, s := range []string{"geheim", "password", "keyPassword"} {
		if strings.Contains(strings.ToLower(all), strings.ToLower(s)) {
			t.Fatalf("%q in der Zentrale gefunden: %s", s, all)
		}
	}
	for _, want := range []string{`"anmeldung:Admin"`, `"tier2"`, `"authType":"none"`, `"notes":"Webserver"`} {
		if !strings.Contains(all, want) {
			t.Fatalf("%s fehlt: %s", want, all)
		}
	}
	// Sprung-Host wurde auf die neue Nummer umgerechnet.
	var jumpID, webData = 0, ""
	db.QueryRow(`SELECT id FROM hosts WHERE data LIKE '%"name":"sprung"%'`).Scan(&jumpID)
	db.QueryRow(`SELECT data FROM hosts WHERE data LIKE '%"name":"web"%'`).Scan(&webData)
	if !strings.Contains(webData, `"jumpHostIds":[`+itoa(jumpID)+`]`) {
		t.Fatalf("Sprung-Host: %s (sprung=%d)", webData, jumpID)
	}

	// Zweiter Lauf: nichts Neues, nichts doppelt.
	plan, res = runImport(t, c, db, true)
	if plan.Count(ImportNew) != 0 || plan.Count(ImportKnown) != 4 || res.Created != 0 || count(t, db, "hosts") != 4 || count(t, db, "folders") != 5 || len(plan.NewFolders) != 0 {
		t.Fatalf("zweiter Lauf: %+v %+v", plan, res)
	}
	// Neuer Termix-Eintrag kommt beim dritten Lauf dazu, der Rest bleibt.
	m.Add(map[string]any{"name": "neu", "ip": "10.0.0.9", "port": 22, "username": "root"})
	_, res = runImport(t, c, db, true)
	if res.Created != 1 || res.Known != 4 || count(t, db, "hosts") != 5 {
		t.Fatalf("dritter Lauf: %+v", res)
	}
}

// Ein Server, der schon in der Zentrale liegt (z. B. vom Sync angelegt), wird verknüpft, nicht verdoppelt.
func TestTermixImportLinksExisting(t *testing.T) {
	m, c, db := importSetup(t)
	m.Add(map[string]any{"name": "web", "ip": "10.0.0.1", "port": 22, "username": "root"})
	if _, err := db.Exec(`INSERT INTO hosts(data) VALUES ('{"name":"web","ip":"10.0.0.1","port":22,"username":"root"}')`); err != nil {
		t.Fatal(err)
	}
	_, res := runImport(t, c, db, true)
	if res.Linked != 1 || res.Created != 0 || count(t, db, "hosts") != 1 {
		t.Fatalf("%+v", res)
	}
	_, res = runImport(t, c, db, true)
	if res.Known != 1 || count(t, db, "hosts") != 1 {
		t.Fatalf("%+v", res)
	}
}

// Der Statuseintrag des Server-Sync ist für alle Angemeldeten lesbar, andere Server nicht, und er steht in keinem Export.
func TestSyncStatusVisibleToEveryone(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TrustTest = true
	_, cfg.ExportKey, _ = ed25519.GenerateKey(rand.Reader)
	e := newEnv(t, cfg)
	e.seed()
	e.id(adminToken, "hosts", `{"name":"Termix-Sync Status","ip":"127.0.0.1","port":1,"username":"termix-sync-status","tags":["termix-sync:status"],"notes":"{}"}`)
	e.id(adminToken, "hosts", `{"name":"Geheim","ip":"192.0.2.9","tags":["tier3"]}`)
	h := e.hosts(e.as("Kollege"))
	if _, ok := h["Termix-Sync Status"]; !ok || h["Termix-Sync Status"].Connect || h["Termix-Sync Status"].Manage {
		t.Fatalf("Status muss sichtbar, aber nicht verbindbar sein: %+v", h)
	}
	if _, ok := h["Geheim"]; ok {
		t.Fatalf("Server ohne Freigabe dürfen nicht sichtbar werden: %+v", h)
	}
	if out := e.must(adminToken, "GET", "export?tier=3", "", 200); strings.Contains(out, "Sync Status") {
		t.Fatalf("Export enthält Statuseintrag")
	}
}
