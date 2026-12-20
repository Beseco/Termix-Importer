package termix

import (
	"os"
	"strings"
	"testing"
)

// Integrationstest gegen ein ECHTES Termix (Wegwerf-Container mit eigenem
// Testbenutzer). Ohne TERMIX_TEST_URL und TERMIX_TEST_KEY wird er übersprungen.
//
//	TERMIX_TEST_URL=http://host.docker.internal:18480 TERMIX_TEST_KEY=tmx_... go test ./internal/termix -run Integration -v
//
// Der Schlüssel braucht den Umfang „full“. Es werden Hosts mit Namen „it-…“
// angelegt und am Ende wieder gelöscht.
func realClient(t *testing.T) *Client {
	t.Helper()
	u, k := os.Getenv("TERMIX_TEST_URL"), os.Getenv("TERMIX_TEST_KEY")
	if u == "" || k == "" {
		t.Skip("TERMIX_TEST_URL/TERMIX_TEST_KEY nicht gesetzt")
	}
	return New(u, k, false)
}

func findHost(t *testing.T, c *Client, id int) Host {
	t.Helper()
	hs, err := c.ListHosts()
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hs {
		if h.ID == id {
			return h
		}
	}
	t.Fatalf("Host %d nicht in der Liste", id)
	return Host{}
}

func hasSecretText(m map[string]any, secrets ...string) bool {
	for k, v := range m {
		if s, ok := v.(string); ok {
			for _, x := range secrets {
				if x != "" && strings.Contains(s, x) {
					return true
				}
			}
		}
		_ = k
	}
	return false
}

func TestIntegrationCreateAndLogins(t *testing.T) {
	c := realClient(t)
	var ids []int
	t.Cleanup(func() {
		for _, id := range ids {
			_ = c.DeleteHost(id)
		}
	})

	// 1. SSH mit Anmeldeprofil, in Ordner
	h := Host{Name: "it-ssh-profil", IP: "10.9.9.1", Port: 22, Username: "root", Folder: "IT-Ordner",
		ConnectionType: SSH, EnableSSH: true, SSHPort: 22}
	p, err := h.CreatePayloadWithAuth(AuthEdit{Mode: AuthProfile, Profile: "Tier 3"})
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, created.ID)
	got := findHost(t, c, created.ID)
	t.Logf("1: ordner=%q tags=%v authType=%q conn=%q hasPassword raw=%v", got.Folder, got.Tags, got.AuthType, got.ConnectionType, got.Raw["password"])
	if got.Folder != "IT-Ordner" || got.AuthType != "none" || got.ConnectionType != SSH {
		t.Errorf("1: %+v", got)
	}
	foundTag := false
	for _, tg := range got.Tags {
		foundTag = foundTag || tg == "anmeldung:Tier 3"
	}
	if !foundTag {
		t.Errorf("1: Tag fehlt: %v", got.Tags)
	}
	if pw, _ := got.Raw["password"].(string); pw != "" {
		t.Errorf("1: Passwort gespeichert")
	}
	if s, err := c.HostSecret(created.ID, "password", ""); err == nil && s != "" {
		t.Errorf("1: Passwort über API lesbar")
	}

	// 2. Remote Desktop ohne Anmeldung, ohne Ordner
	r := Host{Name: "it-rdp", IP: "10.9.9.2", Port: 3389, ConnectionType: RDP, EnableRDP: true, RDPPort: 3389}
	p, err = r.CreatePayloadWithAuth(AuthEdit{Mode: AuthNone})
	if err != nil {
		t.Fatal(err)
	}
	rc, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, rc.ID)
	g2 := findHost(t, c, rc.ID)
	t.Logf("2: port=%d conn=%q enableRdp(Zusatzprotokoll-Schalter)=%v folder=%q auth=%q", g2.Port, g2.ConnectionType, g2.EnableRDP, g2.Folder, g2.AuthType)
	if g2.Port != 3389 || g2.ConnectionType != RDP || g2.Folder != "" {
		t.Errorf("2: port=%d conn=%q folder=%q", g2.Port, g2.ConnectionType, g2.Folder)
	}

	// 4. Host mit SSH- und RDP-Passwort, dann Profil
	pw := Host{Name: "it-mit-passwort", IP: "10.9.9.3", Port: 22, Username: "admin", ConnectionType: SSH,
		EnableSSH: true, SSHPort: 22, EnableRDP: true, RDPPort: 3389, RDPUser: "rdpadmin"}
	p, err = pw.CreatePayloadWithAuth(AuthEdit{Mode: AuthPassword, Password: "GEHEIM-SSH-123"})
	if err != nil {
		t.Fatal(err)
	}
	p["rdpPassword"] = "GEHEIM-RDP-456" // wie ihn die Weboberfläche setzen kann
	pc, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, pc.ID)
	before := findHost(t, c, pc.ID)
	sshBefore, e1 := c.HostSecret(pc.ID, "password", "")
	rdpBefore, e2 := c.HostSecret(pc.ID, "password", "rdp")
	t.Logf("4 vorher: auth=%q ssh=%q(%v) rdp=%q(%v) protocolAuth=%v", before.AuthType, sshBefore, e1, rdpBefore, e2, before.ProtocolAuth)
	up, err := before.UpdatePayloadWithAuth(AuthEdit{Mode: AuthProfile, Profile: "Tier 3"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateHost(pc.ID, up); err != nil {
		t.Fatal(err)
	}
	after := findHost(t, c, pc.ID)
	sshAfter, e3 := c.HostSecret(pc.ID, "password", "")
	rdpAfter, e4 := c.HostSecret(pc.ID, "password", "rdp")
	t.Logf("4 nachher: auth=%q tags=%v ssh=%q(%v) rdp=%q(%v) protocolAuth=%v", after.AuthType, after.Tags, sshAfter, e3, rdpAfter, e4, after.ProtocolAuth)
	if sshAfter != "" || rdpAfter != "" {
		t.Errorf("4: Passwort noch da")
	}
	if after.AuthType != "none" {
		t.Errorf("4: authType %q", after.AuthType)
	}
	for proto, l := range after.ProtocolAuth {
		if l.HasPassword {
			t.Errorf("4: protocolAuth %s hat Passwort", proto)
		}
	}
	if hasSecretText(after.Raw, "GEHEIM-SSH-123", "GEHEIM-RDP-456") {
		t.Errorf("4: Geheimnis im Host-Objekt")
	}
}

func TestIntegrationFolders(t *testing.T) {
	c := realClient(t)
	// 3. leerer Ordner bleibt, doppelt anlegen schadet nicht
	if err := c.CreateFolder("IT-Leer"); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateFolder("IT-Leer"); err != nil {
		t.Fatalf("3: zweites Anlegen: %v", err)
	}
	fs, err := c.ListFolders()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range fs {
		if f == "IT-Leer" {
			n++
		}
	}
	t.Logf("3: Ordner=%v", fs)
	if n != 1 {
		t.Errorf("3: IT-Leer %dx in %v", n, fs)
	}
}

func TestIntegrationRenameKeepsSubfolder(t *testing.T) {
	c := realClient(t)
	h := Host{Name: "it-unterordner", IP: "10.9.9.4", Port: 22, Username: "u", Folder: "Server / Linux", ConnectionType: SSH,
		EnableSSH: true, SSHPort: 22, Notes: "Notiz bleibt", Tags: []string{"a", "b"}}
	p, err := h.CreatePayloadWithAuth(AuthEdit{Mode: AuthNone})
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteHost(created.ID) })
	orig := findHost(t, c, created.ID)
	// 5. umbenennen wie SaveHost: Dialogwerte = geladener Host, nur Name neu
	edit := orig
	edit.Name = "it-unterordner-neu"
	clean, err := CleanHostEditFrom(orig, edit)
	if err != nil {
		t.Fatal(err)
	}
	orig.Name = clean.Name
	up, err := orig.UpdatePayloadWithAuth(AuthEdit{Mode: AuthKeep})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateHost(created.ID, up); err != nil {
		t.Fatal(err)
	}
	g := findHost(t, c, created.ID)
	t.Logf("5: name=%q ordner=%q notiz=%q tags=%v", g.Name, g.Folder, g.Notes, g.Tags)
	if g.Name != "it-unterordner-neu" || g.Folder != "Server / Linux" || g.Notes != "Notiz bleibt" || len(g.Tags) != 2 {
		t.Errorf("5: %+v", g)
	}
}
