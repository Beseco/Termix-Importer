package serversync_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"termix-explorer/internal/serversync"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/zentrale"
)

const token = "betreiber-test-token-1234"

func centralSetup(t *testing.T) (*serversync.CentralTarget, serversync.Config) {
	t.Helper()
	db, err := zentrale.Open(filepath.Join(t.TempDir(), "z.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	srv := httptest.NewTLSServer(zentrale.New(db, zentrale.Config{AdminToken: token, DefaultTier: 3}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(srv.Certificate().Raw)
	ct := &serversync.CentralTarget{URL: srv.URL, Token: token, Fingerprint: hex.EncodeToString(sum[:])}
	return ct, serversync.Config{Central: ct, DataDir: filepath.Join(t.TempDir(), "data"), Getenv: func(string) string { return "" }}
}

func csvFile(t *testing.T, dir, content string) store.Profile {
	t.Helper()
	path := filepath.Join(dir, "hosts.csv")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return store.Profile{ID: "c", Name: "Liste", SourceType: "csv", OrphanPolicy: "mark", FolderOnCreate: true,
		Source: store.SourceConfig{FilePath: path, Delimiter: ","}}
}

func TestSyncIntoCentral(t *testing.T) {
	ct, cfg := centralSetup(t)
	dir := t.TempDir()
	f := serversync.File{Version: 1, Profiles: []store.Profile{csvFile(t, dir, "name,ip,os,folder\nweb,10.0.0.1,linux,Server / Linux\ndb,10.0.0.2,linux,Server / Linux\n")}}

	var log bytes.Buffer
	res := serversync.RunOnceDetailed(context.Background(), cfg, f, &log)
	if res.Failed != 0 || res.Profiles[0].Created != 2 {
		t.Fatalf("erster Lauf: %+v\n%s", res, log.String())
	}
	hosts, err := ct.ListHosts()
	if err != nil || len(hosts) != 2 || hosts[0].Folder != "Server / Linux" {
		t.Fatalf("%v %+v", err, hosts)
	}
	// Zweiter Lauf: unverändert, nichts doppelt.
	log.Reset()
	res = serversync.RunOnceDetailed(context.Background(), cfg, f, &log)
	if res.Failed != 0 || res.Profiles[0].Created != 0 || res.Profiles[0].Unchanged != 2 {
		t.Fatalf("zweiter Lauf: %+v\n%s", res, log.String())
	}
	// Ein Gerät verschwindet: markiert, nicht gelöscht. Ein anderes ändert den Ordner.
	f.Profiles[0] = csvFile(t, dir, "name,ip,os,folder\nweb,10.0.0.1,linux,Server / Neu\n")
	res = serversync.RunOnceDetailed(context.Background(), cfg, f, &log)
	if res.Failed != 0 || res.Profiles[0].Marked != 1 {
		t.Fatalf("dritter Lauf: %+v\n%s", res, log.String())
	}
	hosts, _ = ct.ListHosts()
	if len(hosts) != 2 {
		t.Fatalf("der Sync löscht nie: %d", len(hosts))
	}
	for _, h := range hosts {
		if h.Name == "web" && h.Folder != "Server / Linux" { // Ordner wird nur beim Anlegen gesetzt (folderOnCreate)
			t.Fatalf("Ordner: %+v", h)
		}
		if h.Name == "db" && !strings.Contains(strings.Join(h.Tags, ","), "nicht-in-quelle") {
			t.Fatalf("nicht markiert: %+v", h)
		}
	}
}

func TestCentralStatus(t *testing.T) {
	ct, cfg := centralSetup(t)
	f := serversync.File{Version: 1, Profiles: []store.Profile{csvFile(t, t.TempDir(), "name,ip,os\nweb,10.0.0.1,linux\n")}}
	res := serversync.RunOnceDetailed(context.Background(), cfg, f, &bytes.Buffer{})
	for i := 0; i < 2; i++ { // zweimal: legt an, dann aktualisiert
		if err := serversync.WriteRunStatus(cfg, f, res); err != nil {
			t.Fatal(err)
		}
	}
	hosts, _ := ct.ListHosts()
	n := 0
	for _, h := range hosts {
		if serversync.IsStatusHost(h) {
			n++
			st, err := serversync.ParseStatus(h.Notes)
			if err != nil || st.Profiles != 1 || st.Failed != 0 {
				t.Fatalf("%+v %v", st, err)
			}
		}
	}
	if n != 1 || len(hosts) != 2 {
		t.Fatalf("Statuseintrag: %d von %d", n, len(hosts))
	}
}

func TestCentralWrongFingerprintAndToken(t *testing.T) {
	ct, _ := centralSetup(t)
	bad := &serversync.CentralTarget{URL: ct.URL, Token: token, Fingerprint: strings.Repeat("ab", 32)}
	if _, err := bad.ListHosts(); err == nil {
		t.Fatal("falscher Fingerabdruck muss scheitern")
	}
	wrong := &serversync.CentralTarget{URL: ct.URL, Token: "falsch", Fingerprint: ct.Fingerprint}
	if err := wrong.Test(); err == nil || !strings.Contains(err.Error(), "Token") {
		t.Fatalf("%v", err)
	}
	if err := (&serversync.CentralTarget{URL: ct.URL, Token: token}).Validate(); err == nil {
		t.Fatal("ohne Fingerabdruck darf es nicht laufen")
	}
}

// Eine Änderung durch den Sync darf die Sprunghosts eines Servers nicht löschen.
func TestCentralUpdateKeepsJumpHosts(t *testing.T) {
	ct, _ := centralSetup(t)
	mk := func(name, ip string) map[string]any {
		return termix.Host{Name: name, IP: ip, Port: 22, ConnectionType: termix.SSH, EnableSSH: true}.ImportPayload()
	}
	if r, err := ct.BulkImport([]map[string]any{mk("sprung", "10.0.0.1"), mk("ziel", "10.0.0.2")}, false, nil); err != nil || r.Success != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	find := func() (jump, target termix.Host) {
		hosts, err := ct.ListHosts()
		if err != nil || len(hosts) != 2 {
			t.Fatalf("%+v %v", hosts, err)
		}
		if hosts[0].Name == "sprung" {
			return hosts[0], hosts[1]
		}
		return hosts[1], hosts[0]
	}
	jump, target := find()
	p := target.UpdatePayload()
	p["jumpHostIds"] = []int{jump.ID}
	if err := ct.UpdateHost(target.ID, p); err != nil {
		t.Fatal(err)
	}
	_, target = find()
	target.Notes = "geändert"
	if err := ct.UpdateHost(target.ID, target.UpdatePayload()); err != nil {
		t.Fatal(err)
	}
	if err := ct.MoveHosts([]int{target.ID}, "Neu"); err != nil {
		t.Fatal(err)
	}
	if _, target = find(); len(target.JumpHostIDs) != 1 || target.JumpHostIDs[0] != jump.ID || target.Notes != "geändert" || target.Folder != "Neu" {
		t.Fatalf("%+v", target)
	}
}
