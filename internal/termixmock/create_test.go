package termixmock_test

import (
	"errors"
	"strings"
	"testing"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/termix"
)

func TestCreateHostWithProfile(t *testing.T) {
	m, c := setup(t)
	h := termix.Host{Name: "neu-srv", IP: "10.1.2.3", Port: 22, Username: "root", ConnectionType: termix.SSH,
		EnableSSH: true, SSHPort: 22, Folder: `Server / Linux`, Tags: []string{"linux"}}
	p, err := h.CreatePayloadWithAuth(termix.AuthEdit{Mode: termix.AuthProfile, Profile: "Tier 3"})
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.Name != "neu-srv" || created.Folder != `Server / Linux` || logins.FromTags(created.Tags) != "Tier 3" {
		t.Fatalf("angelegt: %+v", created)
	}
	if _, ok := m.LastCreate["password"]; ok || m.LastCreate["authType"] != "none" {
		t.Fatalf("Profil darf kein Passwort an Termix schicken: %v", m.LastCreate)
	}
	if len(m.Secrets[created.ID]) != 0 {
		t.Fatalf("Geheimnisse in Termix: %v", m.Secrets[created.ID])
	}
	hosts, _ := c.ListHosts()
	if len(hosts) != 1 || hosts[0].ID != created.ID || hosts[0].AuthMode() != termix.AuthProfile {
		t.Fatalf("Liste: %+v", hosts)
	}
	folders, _ := c.ListFolders()
	if strings.Join(folders, "|") != `Server / Linux` {
		t.Fatalf("Ordner: %v", folders)
	}
}

func TestCreateHostPasswordAndErrors(t *testing.T) {
	m, c := setup(t)
	p, _ := termix.Host{Name: "rdp", IP: "10.1.2.4", Port: 3389, ConnectionType: termix.RDP, EnableRDP: true, RDPPort: 3389}.
		CreatePayloadWithAuth(termix.AuthEdit{Mode: termix.AuthPassword, Password: "geheim"})
	created, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	if m.Secrets[created.ID]["proto:rdp"] != "geheim" || created.Folder != "" || created.ConnectionType != termix.RDP {
		t.Fatalf("%+v %v", created, m.Secrets[created.ID])
	}
	if _, err := c.CreateHost(map[string]any{"name": "ohne", "ip": "", "port": 22}); err == nil {
		t.Fatal("Host ohne Adresse muss abgelehnt werden")
	}
}

func TestCreateEmptyFolder(t *testing.T) {
	m, c := setup(t)
	if err := c.CreateFolder(`Neu / Leer`); err != nil {
		t.Fatal(err)
	}
	folders, err := c.ListFolders()
	if err != nil || strings.Join(folders, "|") != `Neu / Leer` {
		t.Fatalf("leerer Ordner fehlt: %v %v", folders, err)
	}
	if err := c.RenameFolder("Neu", "Alt"); err != nil {
		t.Fatal(err)
	}
	if folders, _ = c.ListFolders(); strings.Join(folders, "|") != `Alt / Leer` {
		t.Fatalf("nach Umbenennen: %v", folders)
	}
	m.NoFolderRecords = true
	if err := c.CreateFolder("X"); !errors.Is(err, termix.ErrNotFound) {
		t.Fatalf("altes Termix: %v", err)
	}
}

// Ordner aus älteren Explorer-Versionen ("A\B") werden zu "A / B" umbenannt
// und verschachteln sich dann wie im aktuellen Termix.
func TestRenameBackslashFolderToTermixNotation(t *testing.T) {
	_, c := setup(t)
	if err := c.CreateFolder(`Alt\Leer`); err != nil {
		t.Fatal(err)
	}
	if err := c.RenameFolder(`Alt\Leer`, "Alt / Leer"); err != nil {
		t.Fatal(err)
	}
	folders, err := c.ListFolders()
	if err != nil || strings.Join(folders, "|") != `Alt / Leer` {
		t.Fatalf("%v %v", folders, err)
	}
}
