package hoststore_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/termixmock"
)

func setup(t *testing.T) (*termixmock.Server, *hoststore.Termix) {
	t.Helper()
	m := termixmock.New("tmx_test")
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return m, hoststore.NewTermix(termix.New(srv.URL, "Bearer tmx_test", true))
}

var ctx = context.Background()

func TestTermixIsStoreWithExtras(t *testing.T) {
	_, s := setup(t)
	var st hoststore.Store = s
	if st.Kind() != hoststore.KindTermix || st.Caps().ReadOnly || !st.Caps().Folders {
		t.Fatalf("Kind/Caps: %s %+v", st.Kind(), st.Caps())
	}
	if a := st.Access(termix.Host{}); !a.Connect || !a.Manage {
		t.Fatalf("Termix erlaubt alles: %+v", a)
	}
	if _, ok := st.(hoststore.TermixExtras); !ok {
		t.Fatal("Termix muss TermixExtras anbieten")
	}
	if _, ok := hoststore.Store(&hoststore.File{}).(hoststore.TermixExtras); ok {
		t.Fatal("Hostdatei darf keine Termix-Zusätze anbieten")
	}
}

func TestTermixCreateListUpdateMoveDelete(t *testing.T) {
	m, s := setup(t)
	h := termix.Host{Name: "neu-srv", IP: "10.1.2.3", Port: 22, Username: "root", ConnectionType: termix.SSH,
		EnableSSH: true, SSHPort: 22, Folder: "Server / Linux", Tags: []string{"linux"}}
	created, err := s.CreateHost(ctx, h, termix.AuthEdit{Mode: termix.AuthProfile, Profile: "Tier 3"})
	if err != nil {
		t.Fatal(err)
	}
	if logins.FromTags(created.Tags) != "Tier 3" || m.LastCreate["authType"] != "none" || m.LastCreate["password"] != nil && m.LastCreate["password"] != "" {
		t.Fatalf("Profil-Sonderfall: %+v / %v", created, m.LastCreate)
	}

	snap, err := s.List(ctx)
	if err != nil || len(snap.Hosts) != 1 || snap.Server == "" || snap.Folders == nil {
		t.Fatalf("List: %+v %v", snap, err)
	}

	created.Notes = "geändert"
	if err := s.UpdateHost(ctx, created); err != nil {
		t.Fatal(err)
	}
	if got := m.Host(created.ID)["notes"]; got != "geändert" {
		t.Fatalf("notes: %v", got)
	}
	if err := s.UpdateHostAuth(ctx, created, termix.AuthEdit{Mode: termix.AuthPassword, Password: "geheim"}); err != nil {
		t.Fatal(err)
	}
	if m.Secrets[created.ID]["password"] != "geheim" {
		t.Fatalf("Passwort nicht übergeben: %v", m.Secrets[created.ID])
	}

	if err := s.MoveHosts(ctx, []int{created.ID}, "Anderer"); err != nil {
		t.Fatal(err)
	}
	if m.Host(created.ID)["folder"] != "Anderer" {
		t.Fatalf("folder: %v", m.Host(created.ID)["folder"])
	}
	if err := s.DeleteHost(ctx, created.ID); err != nil || m.Len() != 0 {
		t.Fatalf("delete: %v len=%d", err, m.Len())
	}
}

func TestTermixMoveOldTermixReportsNotFound(t *testing.T) {
	m, s := setup(t)
	m.NoBulkUpdate = true
	id := m.Add(map[string]any{"name": "a", "ip": "1.1.1.1", "port": 22})
	if err := s.MoveHosts(ctx, []int{id}, "X"); !errors.Is(err, termix.ErrNotFound) {
		t.Fatalf("erwartet ErrNotFound, bekam %v", err)
	}
}

func TestTermixFolders(t *testing.T) {
	m, s := setup(t)
	if err := s.CreateFolder(ctx, "Leer"); err != nil || !m.Folders["Leer"] {
		t.Fatalf("CreateFolder: %v %v", err, m.Folders)
	}
	if err := s.RenameFolder(ctx, "Leer", "Leerer"); err != nil || !m.Folders["Leerer"] {
		t.Fatalf("RenameFolder: %v %v", err, m.Folders)
	}
	if err := s.DeleteFolder(ctx, "Leerer"); !errors.Is(err, hoststore.ErrUnsupported) {
		t.Fatalf("DeleteFolder: %v", err)
	}
	m.NoFolderRecords = true
	if err := s.CreateFolder(ctx, "Alt"); !errors.Is(err, termix.ErrNotFound) {
		t.Fatalf("alter Termix: %v", err)
	}
}

func TestTermixListErrors(t *testing.T) {
	m := termixmock.New("right")
	srv := httptest.NewServer(m)
	defer srv.Close()
	s := hoststore.NewTermix(termix.New(srv.URL, "wrong", true))
	if _, err := s.List(ctx); err == nil || !strings.Contains(err.Error(), "Termix") {
		t.Fatalf("falscher Key: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.List(cancelled); err == nil {
		t.Fatal("abgebrochener Kontext muss Fehler geben")
	}
}

func TestTermixExtras(t *testing.T) {
	m, s := setup(t)
	id := m.Add(map[string]any{"name": "a", "ip": "1.1.1.1", "port": 22})
	roles, err := s.ListRoles()
	if err != nil || len(roles) != 2 {
		t.Fatalf("Rollen: %v %v", roles, err)
	}
	creds, err := s.ListCredentials()
	if err != nil || len(creds) != 1 {
		t.Fatalf("Zugangsdaten: %v %v", creds, err)
	}
	if err := s.ShareHostWithRole(id, 3); err != nil || len(m.Shares) != 1 {
		t.Fatalf("Teilen: %v %v", err, m.Shares)
	}
	if !strings.HasSuffix(s.HostWebURL(id), "") || s.BaseURL() == "" {
		t.Fatal("Adressen")
	}
}

func TestReadOnlyStores(t *testing.T) {
	dir := t.TempDir()
	snap := hostsource.Snapshot{Hosts: []termix.Host{{ID: 1, Name: "jump"}}, Folders: []string{"T0"}}
	path := filepath.Join(dir, "hosts.json")
	if err := hostsource.WriteFile(path, snap); err != nil {
		t.Fatal(err)
	}
	if err := hostsource.WriteCache(dir, snap); err != nil {
		t.Skip("Offline-Kopie hier nicht schreibbar:", err)
	}
	for _, st := range []hoststore.Store{&hoststore.File{Path: path}, &hoststore.Cache{Dir: dir}} {
		if !st.Caps().ReadOnly {
			t.Fatalf("%s: muss nur lesen sein", st.Kind())
		}
		got, err := st.List(ctx)
		if err != nil || len(got.Hosts) != 1 || got.Hosts[0].Name != "jump" {
			t.Fatalf("%s List: %+v %v", st.Kind(), got, err)
		}
		if a := st.Access(got.Hosts[0]); !a.Connect || a.Manage {
			t.Fatalf("%s Access: %+v", st.Kind(), a)
		}
		errs := []error{
			st.UpdateHost(ctx, got.Hosts[0]), st.DeleteHost(ctx, 1), st.MoveHosts(ctx, []int{1}, "x"),
			st.CreateFolder(ctx, "x"), st.RenameFolder(ctx, "a", "b"), st.DeleteFolder(ctx, "a"),
			st.UpdateHostAuth(ctx, got.Hosts[0], termix.AuthEdit{}),
		}
		_, cerr := st.CreateHost(ctx, termix.Host{}, termix.AuthEdit{})
		errs = append(errs, cerr)
		for i, e := range errs {
			if !errors.Is(e, hoststore.ErrReadOnly) {
				t.Fatalf("%s: Schreibversuch %d nicht abgelehnt: %v", st.Kind(), i, e)
			}
		}
	}
}
