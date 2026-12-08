package main

import (
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/termixmock"
)

func offlineApp(t *testing.T) (*App, *httptest.Server) {
	t.Helper()
	m := termixmock.New("tmx_test")
	m.Add(map[string]any{"name": "jump01", "ip": "10.0.0.1", "port": 22, "username": "admin",
		"folder": "Tier0", "connectionType": "ssh", "authType": "password"})
	srv := httptest.NewServer(m)
	st := &store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()}
	if err := st.SaveSettings(store.Settings{TermixURL: srv.URL, APIKey: "tmx_test", HostSource: "termix"}); err != nil {
		t.Fatal(err)
	}
	return NewApp(st), srv
}

func TestLoadHostsFallsBackToOfflineCopy(t *testing.T) {
	a, srv := offlineApp(t)
	r, err := a.LoadHosts()
	if err != nil || r.Mode != hostsource.ModeTermix || len(r.Hosts) != 1 {
		t.Fatalf("online: %+v, %v", r, err)
	}
	if _, err := a.client(); err != nil {
		t.Fatalf("online client must work: %v", err)
	}
	srv.Close() // data centre down

	r, err = a.LoadHosts()
	if err != nil || r.Mode != hostsource.ModeCache || len(r.Hosts) != 1 || r.SavedAt == "" || r.Notice == "" {
		t.Fatalf("offline: %+v, %v", r, err)
	}
	if _, err := a.client(); !errors.Is(err, errNoTermix) {
		t.Fatalf("offline: Termix calls must be refused, got %v", err)
	}
	lg := a.login(r.Hosts[0])
	if lg.User != "admin" || lg.Source != "offline" || lg.Password != "" {
		t.Fatalf("offline login must not ask Termix: %+v", lg)
	}
	if _, err := a.HostStatus(); err != nil {
		t.Fatalf("status must work offline (local check only): %v", err)
	}
}

func TestLoadHostsFromFile(t *testing.T) {
	a, srv := offlineApp(t)
	srv.Close()
	path := filepath.Join(t.TempDir(), "hosts.json")
	hostsource.WriteFile(path, hostsource.Snapshot{Hosts: offlineHosts()})
	s, _ := a.store.Settings()
	s.HostSource, s.HostFile = "file", path
	a.store.SaveSettings(s)

	r, err := a.LoadHosts()
	if err != nil || r.Mode != hostsource.ModeFile || len(r.Hosts) != 1 || r.Server != "Datei: hosts.json" {
		t.Fatalf("file mode: %+v, %v", r, err)
	}
	if _, err := a.client(); !errors.Is(err, errNoTermix) {
		t.Fatalf("file mode: Termix calls must be refused, got %v", err)
	}
}

func offlineHosts() []termix.Host {
	return []termix.Host{{ID: 1, Name: "tier0-srv", IP: "10.0.0.5", Port: 22, Username: "root", ConnectionType: "ssh"}}
}

func TestExportSnapshot(t *testing.T) {
	a, srv := offlineApp(t)
	defer srv.Close()
	r, _ := a.LoadHosts()
	all := a.exportSnapshot(nil)
	if len(all.Hosts) != 1 || all.Server != srv.URL || all.SavedAt.IsZero() || len(all.Folders) == 0 {
		t.Fatalf("export all: %+v", all)
	}
	if one := a.exportSnapshot([]int{r.Hosts[0].ID, 999}); len(one.Hosts) != 1 {
		t.Fatalf("export selection must skip unknown ids: %+v", one)
	}
}
