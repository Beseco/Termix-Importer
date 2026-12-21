package termixmock_test

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/sources"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/termixmock"
)

func setup(t *testing.T) (*termixmock.Server, *termix.Client) {
	t.Helper()
	m := termixmock.New("tmx_test")
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return m, termix.New(srv.URL, "Bearer tmx_test", true)
}

func TestClientAuthError(t *testing.T) {
	m := termixmock.New("right")
	srv := httptest.NewServer(m)
	defer srv.Close()
	_, err := termix.New(srv.URL, "wrong", true).ListHosts()
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("want 401 error, got %v", err)
	}
}

func TestEditKeepsUnknownFieldsAndSecrets(t *testing.T) {
	m, c := setup(t)
	id := m.Add(map[string]any{"name": "web", "ip": "10.0.0.1", "port": 22, "username": "root",
		"authType": "password", "jumpHosts": []any{map[string]any{"hostId": 9}}, "tags": "a,b"})
	hosts, err := c.ListHosts()
	if err != nil || len(hosts) != 1 || len(hosts[0].Tags) != 2 {
		t.Fatalf("%v %+v", err, hosts)
	}
	h := hosts[0]
	h.Name, h.Folder = "web-neu", `Server / Linux`
	if err := c.UpdateHost(h.ID, h.UpdatePayload()); err != nil {
		t.Fatal(err)
	}
	got := m.Host(id)
	if got["name"] != "web-neu" || got["folder"] != `Server / Linux` || got["authType"] != "password" || got["jumpHosts"] == nil {
		t.Fatalf("update lost data: %v", got)
	}
}

func TestCredentialSecret(t *testing.T) {
	_, c := setup(t)
	cs, err := c.CredentialSecret(7)
	if err != nil || cs.Username != "admin" || cs.Password != "geheim" {
		t.Fatalf("%+v %v", cs, err)
	}
	list, _ := c.ListCredentials()
	if len(list) != 1 || list[0].Name != "Mein_Admin" {
		t.Fatalf("%+v", list)
	}
	if _, err := c.CredentialSecret(99); !errors.Is(err, termix.ErrNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestMoveAndFallback(t *testing.T) {
	m, c := setup(t)
	a := m.Add(map[string]any{"name": "a", "ip": "1", "port": 22, "username": "root"})
	if err := c.MoveHosts([]int{a}, "Neu"); err != nil || m.Host(a)["folder"] != "Neu" {
		t.Fatalf("%v %v", err, m.Host(a))
	}
	m.NoBulkUpdate = true
	if err := c.MoveHosts([]int{a}, "X"); !errors.Is(err, termix.ErrNotFound) {
		t.Fatalf("want ErrNotFound for old servers, got %v", err)
	}
	if err := c.RenameFolder("Neu", "Umbenannt"); err != nil {
		t.Fatal(err)
	}
}

// Full sync round trip against the mock: create, then a second run that
// detects a rename + IP change via the remembered id, a move and an orphan.
func TestSyncRoundTrip(t *testing.T) {
	m, c := setup(t)
	p := store.Profile{ID: "p", Name: "CSV", SourceType: "csv", FolderMapping: map[string]string{"Linux": `Server / Linux`},
		CredLinux: "Mein_Admin", ShareRoles: []string{"Betrieb"}, OrphanPolicy: "delete"}
	s := store.Settings{SSHUser: "root", RDPUser: "Administrator"}
	devs := []sources.Device{
		{Key: "csv:web", Name: "web", IP: "10.0.0.1", OSHint: "Ubuntu", Folder: "Linux"},
		{Key: "csv:dc", Name: "dc", IP: "10.0.0.2", OSHint: "Windows Server", Folder: "Windows"},
		{Key: "csv:old", Name: "old", IP: "10.0.0.3", OSHint: "Debian", Folder: "Linux"},
	}

	hosts, _ := c.ListHosts()
	plan := engine.BuildPlan(devs, hosts, map[string]int{}, p, s)
	rec, state := engine.Execute(c, plan, p, s, engine.Options{})
	if rec.Created != 3 || rec.Failed != 0 || len(state) != 3 || m.Len() != 3 {
		t.Fatalf("first run %+v state %v", rec, state)
	}
	if len(m.Shares) != 3 {
		t.Fatalf("shares %v", m.Shares)
	}
	web := m.Host(state["csv:web"])
	if web["authType"] != "credential" || web["folder"] != `Server / Linux` {
		t.Fatalf("web host %v", web)
	}

	// Second run: web renamed + new IP, dc moved, old vanished.
	devs = []sources.Device{
		{Key: "csv:web", Name: "web01", IP: "10.0.0.11", OSHint: "Ubuntu", Folder: "Linux"},
		{Key: "csv:dc", Name: "dc", IP: "10.0.0.2", OSHint: "Windows Server", Folder: "AD"},
	}
	hosts, _ = c.ListHosts()
	plan = engine.BuildPlan(devs, hosts, state, p, s)
	if plan.Counts[engine.Update] != 2 || plan.Counts[engine.Orphan] != 1 || plan.Counts[engine.Create] != 0 {
		t.Fatalf("second plan %v", plan.Counts)
	}
	rec, state2 := engine.Execute(c, plan, p, s, engine.Options{DeleteOrphans: true})
	if rec.Updated != 2 || rec.Deleted != 1 || rec.Failed != 0 {
		t.Fatalf("second run %+v", rec)
	}
	if m.Len() != 2 || state2["csv:web"] != state["csv:web"] {
		t.Fatalf("hosts %d state %v", m.Len(), state2)
	}
	if h := m.Host(state["csv:web"]); h["name"] != "web01" || h["ip"] != "10.0.0.11" || h["authType"] != "credential" {
		t.Fatalf("renamed host %v", h)
	}
	if h := m.Host(state["csv:dc"]); h["folder"] != "AD" {
		t.Fatalf("moved host %v", h)
	}
}

func TestWebEndpointsRoundTrip(t *testing.T) {
	m, c := setup(t)
	id := m.Add(map[string]any{"name": "sw01", "ip": "10.0.0.2", "port": 22, "username": "admin",
		"jumpHosts": []any{}, "pluginSettings": map[string]any{"ssh-terminal": map[string]any{"fontSize": 14.0}}})
	eps := []termix.WebEndpoint{{ID: "x", Label: "Web-GUI", Scheme: "https", Port: 443, Path: "/"}}
	if err := c.SetWebEndpoints(id, eps); err != nil {
		t.Fatal(err)
	}
	hosts, _ := c.ListHosts()
	h := hosts[0]
	if len(h.WebEndpoints) != 1 || h.WebEndpoints[0].URL(h.IP) != "https://10.0.0.2/" {
		t.Fatalf("%+v", h.WebEndpoints)
	}
	if ps := m.Host(id)["pluginSettings"].(map[string]any); ps["ssh-terminal"] == nil {
		t.Fatal("other plugin settings must survive")
	}
	if err := c.SetWebEndpoints(id, nil); err != nil {
		t.Fatal(err)
	}
	hosts, _ = c.ListHosts()
	if len(hosts[0].WebEndpoints) != 0 {
		t.Fatal("removing all endpoints disables the web UI")
	}
}
