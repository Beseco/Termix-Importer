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
// angelegt und am Ende wieder gelöscht. Ausnahme: der leere Ordner „IT-Leer“
// (TestIntegrationFolders) bleibt stehen, weil es keine Ordner-Löschfunktion gibt.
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
	p["sudoPassword"] = "GEHEIM-SUDO-789"
	pc, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	ids = append(ids, pc.ID)
	before := findHost(t, c, pc.ID)
	sudoBefore, _ := c.HostSecret(pc.ID, "sudoPassword", "")
	if sudoBefore != "GEHEIM-SUDO-789" {
		t.Fatalf("4: Sudo-Passwort wurde gar nicht gespeichert: %q", sudoBefore)
	}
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
	sudoAfter, _ := c.HostSecret(pc.ID, "sudoPassword", "")
	t.Logf("4 Sudo: vorher %q, hasSudoPassword nachher=%v", sudoBefore, after.Raw["hasSudoPassword"])
	if sudoAfter != "" || after.Raw["hasSudoPassword"] == true {
		t.Errorf("4: Sudo-Passwort noch da")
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

func secrets(t *testing.T, c *Client, id int) (ssh, key, rdp, vnc, telnet string, h Host) {
	t.Helper()
	h = findHost(t, c, id)
	ssh, _ = c.HostSecret(id, "password", "")
	key, _ = c.HostSecret(id, "key", "")
	rdp, _ = c.HostSecret(id, "", "rdp")
	vnc, _ = c.HostSecret(id, "", "vnc")
	telnet, _ = c.HostSecret(id, "", "telnet")
	return
}

func newIntegrationHost(t *testing.T, c *Client, h Host, a AuthEdit, extra map[string]any) int {
	t.Helper()
	p, err := h.CreatePayloadWithAuth(a)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range extra {
		p[k] = v
	}
	created, err := c.CreateHost(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.DeleteHost(created.ID) })
	return created.ID
}

// Neue Hosts für Remote Desktop müssen in Termix eingeschaltet sein (Plugin-
// Einstellung), und ihr Passwort muss auffindbar sein.
func TestIntegrationRemoteDesktopHosts(t *testing.T) {
	c := realClient(t)
	for _, tc := range []struct {
		ct   string
		port int
	}{{RDP, 3389}, {VNC, 5900}, {Telnet, 23}} {
		h := Host{Name: "it-rd-" + tc.ct, IP: "10.7.0.1", Port: tc.port, Username: "u", ConnectionType: tc.ct, RDPIgnoreCert: tc.ct == RDP}
		switch tc.ct {
		case RDP:
			h.EnableRDP, h.RDPPort = true, tc.port
		case VNC:
			h.EnableVNC, h.VNCPort = true, tc.port
		case Telnet:
			h.EnableTelnet, h.TelnetPort = true, tc.port
		}
		id := newIntegrationHost(t, c, h, AuthEdit{Mode: AuthPassword, Password: "PW-" + tc.ct}, nil)
		_, _, rdp, vnc, tel, got := secrets(t, c, id)
		t.Logf("%s: enable rdp/vnc/telnet=%v/%v/%v ignoreCert=%v pw rdp/vnc/telnet=%q/%q/%q", tc.ct, got.EnableRDP, got.EnableVNC, got.EnableTelnet, got.RDPIgnoreCert, rdp, vnc, tel)
		on := map[string]bool{RDP: got.EnableRDP, VNC: got.EnableVNC, Telnet: got.EnableTelnet}
		if !on[tc.ct] || (tc.ct == RDP && !got.RDPIgnoreCert) {
			t.Errorf("%s: Remote Desktop in Termix nicht eingeschaltet: %+v", tc.ct, got)
		}
		pw := map[string]string{RDP: rdp, VNC: vnc, Telnet: tel}[tc.ct]
		if pw != "PW-"+tc.ct {
			t.Errorf("%s: Passwort nicht auffindbar: %q", tc.ct, pw)
		}
		if tc.ct == RDP {
			if l := c.ResolveLogin(got, RDP); l.Password != "PW-rdp" {
				t.Errorf("rdp: ResolveLogin findet das Passwort nicht: %+v", l)
			}
			// Speichern ohne Änderung darf den Schalter nicht verlieren
			up, _ := got.UpdatePayloadWithAuth(AuthEdit{Mode: AuthKeep})
			if err := c.UpdateHost(id, up); err != nil {
				t.Fatal(err)
			}
			if g := findHost(t, c, id); !g.EnableRDP || !g.RDPIgnoreCert {
				t.Errorf("rdp: Schalter nach Speichern weg: %+v", g)
			}
		}
	}
}

// „Passwort entfernen“, „Keine“ und Profilwechsel müssen alle Geheimnisse wirklich löschen.
func TestIntegrationSecretsRemoved(t *testing.T) {
	c := realClient(t)
	key := "-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n"
	update := func(id int, a AuthEdit) Host {
		h := findHost(t, c, id)
		if err := c.UpdateHostWithAuth(h, a); err != nil {
			t.Fatal(err)
		}
		return findHost(t, c, id)
	}
	ssh := func(name string) Host {
		return Host{Name: name, IP: "10.7.1.1", Port: 22, Username: "u", ConnectionType: SSH, EnableSSH: true, SSHPort: 22}
	}

	// 3a. SSH: Passwort entfernen
	id := newIntegrationHost(t, c, ssh("it-clear-ssh"), AuthEdit{Mode: AuthPassword, Password: "PW-SSH"}, nil)
	g := update(id, AuthEdit{Mode: AuthPassword, ClearPassword: true})
	if s, _, _, _, _, _ := secrets(t, c, id); s != "" || g.AuthType != "password" {
		t.Errorf("3a: SSH-Passwort noch da (%q) oder Art %q", s, g.AuthType)
	}
	// 3b. RDP: Passwort entfernen, Benutzer bleibt
	rdp := Host{Name: "it-clear-rdp", IP: "10.7.1.2", Port: 3389, Username: "u", ConnectionType: RDP, EnableRDP: true, RDPPort: 3389, RDPUser: "ru"}
	id = newIntegrationHost(t, c, rdp, AuthEdit{Mode: AuthPassword, Password: "PW-RDP"}, nil)
	if _, _, r, _, _, _ := secrets(t, c, id); r != "PW-RDP" {
		t.Fatalf("3b: Ausgang: %q", r)
	}
	g = update(id, AuthEdit{Mode: AuthPassword, ClearPassword: true})
	s, _, r, _, _, g := secrets(t, c, id)
	if s != "" || r != "" || g.ProtocolAuth["rdp"].HasPassword || g.ProtocolAuth["rdp"].Username != "ru" || g.ConnectionType != RDP || !g.EnableRDP {
		t.Errorf("3b: ssh=%q rdp=%q pa=%+v conn=%s enable=%v", s, r, g.ProtocolAuth, g.ConnectionType, g.EnableRDP)
	}
	// 3c. RDP-Host eines älteren Explorers: Passwort steckt im Hostpasswort
	id = newIntegrationHost(t, c, Host{Name: "it-alt-rdp", IP: "10.7.1.3", Port: 3389, ConnectionType: RDP, EnableRDP: true, RDPPort: 3389}, AuthEdit{Mode: AuthNone}, map[string]any{"authType": "password", "password": "PW-ALT"})
	update(id, AuthEdit{Mode: AuthProfile, Profile: "P"})
	if s, _, _, _, _, g := secrets(t, c, id); s != "" || g.ConnectionType != RDP || !g.EnableRDP {
		t.Errorf("3c: Altes Hostpasswort bleibt: %q conn=%s", s, g.ConnectionType)
	}

	// 4. „Keine“ bei SSH-Passwort und SSH-Schlüssel
	id = newIntegrationHost(t, c, ssh("it-none-pw"), AuthEdit{Mode: AuthPassword, Password: "PW-N"}, nil)
	update(id, AuthEdit{Mode: AuthNone})
	if s, _, _, _, _, g := secrets(t, c, id); s != "" || g.AuthType != "none" {
		t.Errorf("4: Passwort bleibt: %q", s)
	}
	id = newIntegrationHost(t, c, ssh("it-none-key"), AuthEdit{Mode: AuthNone}, map[string]any{"authType": "key", "key": key, "keyPassword": "KP"})
	if _, k, _, _, _, _ := secrets(t, c, id); k == "" {
		t.Fatal("4: Schlüssel nicht gespeichert")
	}
	update(id, AuthEdit{Mode: AuthNone})
	if _, k, _, _, _, g := secrets(t, c, id); k != "" || g.AuthType != "none" {
		t.Errorf("4: Schlüssel bleibt: %q", k)
	}

	// 5. Profilwechsel bei VNC, Telnet, SSH-Schlüssel
	id = newIntegrationHost(t, c, Host{Name: "it-p-vnc", IP: "10.7.1.4", Port: 5900, ConnectionType: VNC, EnableVNC: true, VNCPort: 5900}, AuthEdit{Mode: AuthNone}, map[string]any{"vncPassword": "PW-V"})
	update(id, AuthEdit{Mode: AuthProfile, Profile: "P"})
	if s, _, _, v, _, g := secrets(t, c, id); s != "" || v != "" || g.ConnectionType != VNC || !g.EnableVNC {
		t.Errorf("5 vnc: %q %q %s", s, v, g.ConnectionType)
	}
	id = newIntegrationHost(t, c, Host{Name: "it-p-tel", IP: "10.7.1.5", Port: 23, ConnectionType: Telnet, EnableTelnet: true, TelnetPort: 23}, AuthEdit{Mode: AuthNone}, map[string]any{"telnetPassword": "PW-T"})
	update(id, AuthEdit{Mode: AuthProfile, Profile: "P"})
	if s, _, _, _, tl, g := secrets(t, c, id); s != "" || tl != "" || g.ConnectionType != Telnet || !g.EnableTelnet {
		t.Errorf("5 telnet: %q %q %s", s, tl, g.ConnectionType)
	}
	id = newIntegrationHost(t, c, ssh("it-p-key"), AuthEdit{Mode: AuthNone}, map[string]any{"authType": "key", "key": key, "keyPassword": "KP"})
	update(id, AuthEdit{Mode: AuthProfile, Profile: "P"})
	if _, k, _, _, _, g := secrets(t, c, id); k != "" || g.AuthType != "none" || g.Raw["hasKeyPassword"] == true {
		t.Errorf("5 key: %q %v", k, g.Raw["hasKeyPassword"])
	}
}

// Alte Ordnernamen ("A\B"): Termix prüft beim Umbenennen nicht, ob es den
// Zielordner schon gibt, und führt beide zusammen (zwei gleichnamige Ordner-
// Einträge mit eigenen Zugangsdaten). RenameOldFolders muss ihn überspringen.
func TestIntegrationRenameOldFolders(t *testing.T) {
	c := realClient(t)
	mk := func(name, ip, folder string) int {
		return newIntegrationHost(t, c, Host{Name: name, IP: ip, Port: 22, Username: "u", Folder: folder,
			ConnectionType: SSH, EnableSSH: true, SSHPort: 22}, AuthEdit{Mode: AuthNone}, nil)
	}
	free, dup := mk("it-alt-1", "10.9.8.1", `IT-Alt\Frei`), mk("it-alt-2", "10.9.8.2", `IT-Alt\Doppelt`)
	mk("it-alt-3", "10.9.8.3", "IT-Alt / Doppelt")
	res, err := RenameOldFolders(c, []string{`IT-Alt\Frei`, `IT-Alt\Doppelt`})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", res)
	if f := findHost(t, c, free).Folder; f != "IT-Alt / Frei" {
		t.Errorf("nicht umbenannt: %q", f)
	}
	if f := findHost(t, c, dup).Folder; f != `IT-Alt\Doppelt` {
		t.Errorf("zusammengelegt: %q", f)
	}
}
