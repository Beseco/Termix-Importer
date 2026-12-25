package main

import (
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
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
	if _, err := a.backend(); err != nil {
		t.Fatalf("online client must work: %v", err)
	}
	srv.Close() // data centre down

	r, err = a.LoadHosts()
	if err != nil || r.Mode != hostsource.ModeCache || len(r.Hosts) != 1 || r.SavedAt == "" || r.Notice == "" {
		t.Fatalf("offline: %+v, %v", r, err)
	}
	if _, err := a.backend(); !errors.Is(err, errNoTermix) {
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
	if _, err := a.backend(); !errors.Is(err, errNoTermix) {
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

func TestOfflineSSHTarget(t *testing.T) {
	a, srv := offlineApp(t)
	r, _ := a.LoadHosts()
	srv.Close()
	a.LoadHosts() // offline copy
	jump := r.Hosts[0]
	target := termix.Host{ID: 50, Name: "tier0-srv", IP: "10.0.0.5", Port: 22, Username: "root", ConnectionType: "ssh", JumpHostIDs: []int{jump.ID}}
	tgt, _, ok := a.sshTarget(attempt{}, target, "", "", "")
	if !ok || tgt.User != "root" || tgt.Password != "" || len(tgt.Jumps) != 1 {
		t.Fatalf("offline target: %+v", tgt)
	}
	if !strings.Contains(tgt.Jumps[0].AuthHint, "nur mit SSH-Schlüssel") {
		t.Fatalf("offline hop must carry the offline hint: %+v", tgt.Jumps[0])
	}
}

func TestOfflineRDPAsksForPassword(t *testing.T) {
	a, srv := offlineApp(t)
	a.LoadHosts() // online: writes the offline copy
	srv.Close()
	if r, err := a.LoadHosts(); err != nil || r.Mode != hostsource.ModeCache {
		t.Fatalf("precondition offline: %+v %v", r, err)
	}
	h := termix.Host{ID: 60, Name: "dc01", IP: "10.0.2.10", Port: 3389, ConnectionType: "rdp", RDPUser: "Administrator", RDPDomain: "KREIS"}
	if _, _, err := a.rdpOptions(attempt{}, h, "", ""); err == nil || !strings.HasPrefix(err.Error(), "auth-required:Administrator") {
		t.Fatalf("offline without password must ask: %v", err)
	}
	o, pw, err := a.rdpOptions(attempt{}, h, "adm-flo", "geheim")
	if err != nil || pw != "geheim" || o.User != "adm-flo" || o.Domain != "KREIS" {
		t.Fatalf("typed login must be used: %+v %q %v", o, pw, err)
	}
}

func TestFileModeWithBrokenFileNeverUsesTermix(t *testing.T) {
	a, srv := offlineApp(t)
	defer srv.Close()
	if r, err := a.LoadHosts(); err != nil || r.Mode != hostsource.ModeTermix {
		t.Fatalf("precondition online: %+v %v", r, err)
	}
	s, _ := a.store.Settings()
	s.HostSource, s.HostFile = "file", filepath.Join(t.TempDir(), "fehlt.json")
	a.store.SaveSettings(s)
	if _, err := a.LoadHosts(); err == nil {
		t.Fatal("missing host file must be an error")
	}
	if _, err := a.backend(); !errors.Is(err, errNoTermix) {
		t.Fatalf("file mode must never use Termix, even after a failed load: %v", err)
	}
}

func TestLocalSwitch(t *testing.T) {
	a, srv := offlineApp(t)
	defer srv.Close()
	s, err := a.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.HostSource, s.ImportLocal = hostsource.ModeLocal, true
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	a = NewApp(a.store)
	r, err := a.LoadHosts()
	if err != nil || r.Mode != hostsource.ModeLocal || len(r.Hosts) != 1 || r.Hosts[0].Name != "jump01" {
		t.Fatal(r, err)
	}
	if _, err := a.DeleteHosts([]int{r.Hosts[0].ID}); err != nil {
		t.Fatal(err)
	}
	r, err = NewApp(a.store).LoadHosts()
	if err != nil || len(r.Hosts) != 0 {
		t.Fatal(r, err)
	}
}

func TestDeleteFolderBySource(t *testing.T) {
	a, srv := offlineApp(t)
	defer srv.Close()
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	if stored, err := a.CreateFolder("Leer"); err != nil || !stored {
		t.Fatal(stored, err)
	}
	if a.DeleteFolder("Leer") == nil {
		t.Fatal("Termix darf keine Hosts mitlöschen")
	}
	srv.Close()
	if r, err := a.LoadHosts(); err != nil || r.Mode != hostsource.ModeCache || a.DeleteFolder("Leer") == nil {
		t.Fatal(r, err)
	}
	if err := a.store.SaveSettings(store.Settings{HostSource: hostsource.ModeLocal}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateFolder("Leer"); err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteFolder("Leer"); err != nil {
		t.Fatal(err)
	}
	if r, err := a.LoadHosts(); err != nil || len(r.Folders) != 0 {
		t.Fatal(r, err)
	}
}
