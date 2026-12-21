package termix

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHostFromAPILenient(t *testing.T) {
	var m map[string]any
	_ = json.Unmarshal([]byte(`{"id":5,"name":"","ip":"10.0.0.1","port":"22","tags":"a, b,,c",
		"enableSsh":1,"pin":true,"credentialId":null,"folder":null}`), &m)
	h := HostFromAPI(m)
	if h.ID != 5 || h.Name != "10.0.0.1" || h.Port != 22 || len(h.Tags) != 3 || !h.EnableSSH || !h.Pin ||
		h.ConnectionType != SSH || h.Folder != "" {
		t.Fatalf("%+v", h)
	}
}

func TestImportPayloadOmitsEmpty(t *testing.T) {
	p := Host{Name: "x", IP: "1", Port: 22, Username: "root", ConnectionType: SSH}.ImportPayload()
	for _, k := range []string{"folder", "notes", "credentialId", "rdpUser"} {
		if _, ok := p[k]; ok {
			t.Fatalf("%s should be omitted", k)
		}
	}
	if p["authType"] != "none" || p["sshPort"] != 22 {
		t.Fatalf("%v", p)
	}
}

func authHost() Host {
	return HostFromAPI(map[string]any{
		"id": float64(7), "name": "srv", "ip": "10.0.0.7", "port": float64(22), "username": "root",
		"authType": "password", "password": "alt", "credentialId": float64(3),
		"tags": []any{"linux", "anmeldung:Tier 3"},
	})
}

func TestAuthModeFromTags(t *testing.T) {
	if m := authHost().AuthMode(); m != AuthProfile {
		t.Fatalf("AuthMode = %q", m)
	}
	h := authHost()
	h.Tags = []string{"linux"}
	if m := h.AuthMode(); m != AuthPassword {
		t.Fatalf("AuthMode = %q", m)
	}
}

// An empty password field leaves the stored password unchanged.
func TestHostPasswordEmptyIsUnchanged(t *testing.T) {
	p, err := authHost().UpdatePayloadWithAuth(AuthEdit{Mode: AuthPassword})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p["password"]; ok {
		t.Fatalf("leeres Feld darf kein Passwort mitschicken: %v", p["password"])
	}
	if p["authType"] != "password" || p["credentialId"] != nil {
		t.Fatalf("authType/credentialId: %v %v", p["authType"], p["credentialId"])
	}
	p, _ = authHost().UpdatePayloadWithAuth(AuthEdit{Mode: AuthPassword, Password: "neu"})
	if p["password"] != "neu" {
		t.Fatalf("neues Passwort fehlt: %v", p["password"])
	}
	p, _ = authHost().UpdatePayloadWithAuth(AuthEdit{Mode: AuthPassword, Password: "egal", ClearPassword: true})
	if v, ok := p["password"]; !ok || v != "" {
		t.Fatalf("Passwort entfernen: %v %v", v, ok)
	}
	// The profile tag goes when another mode is chosen.
	if strings.Join(p["tags"].([]string), ",") != "linux" {
		t.Fatalf("Profil-Tag blieb: %v", p["tags"])
	}
}

func TestProfileModeClearsHostSecrets(t *testing.T) {
	h := authHost()
	h.Tags = []string{"linux"}
	p, err := h.UpdatePayloadWithAuth(AuthEdit{Mode: AuthProfile, Profile: "Tier 0", Password: "darf nicht"})
	if err != nil {
		t.Fatal(err)
	}
	if p["password"] != "" || p["authType"] != "none" || p["credentialId"] != nil {
		t.Fatalf("Profil: %v %v %v", p["password"], p["authType"], p["credentialId"])
	}
	if strings.Join(p["tags"].([]string), ",") != "linux,anmeldung:Tier 0" {
		t.Fatalf("Tags: %v", p["tags"])
	}
	if _, err := h.UpdatePayloadWithAuth(AuthEdit{Mode: AuthProfile}); err == nil {
		t.Fatal("Profil ohne Namen erwartet Fehler")
	}
	// Keep: nothing about the login changes, secrets stay out.
	p, _ = authHost().UpdatePayloadWithAuth(AuthEdit{})
	if _, ok := p["password"]; ok || p["authType"] != "password" {
		t.Fatalf("Keep: %v", p)
	}
	p, _ = authHost().UpdatePayloadWithAuth(AuthEdit{Mode: AuthCredential, CredentialID: 9})
	if p["credentialId"] != 9 || p["authType"] != "credential" {
		t.Fatalf("Credential: %v", p)
	}
}

func TestCreatePayloadWithAuth(t *testing.T) {
	base := Host{Name: "neu", IP: "10.0.0.20", Port: 3389, ConnectionType: RDP, EnableRDP: true, RDPPort: 3389,
		Folder: `Server\Windows`, Tags: []string{"win", "anmeldung:Alt"}}

	// Login profile: only the tag, authType none, no secret at all.
	p, err := base.CreatePayloadWithAuth(AuthEdit{Mode: AuthProfile, Profile: "Tier 1", Password: "darf-nicht-mit"})
	if err != nil {
		t.Fatal(err)
	}
	tags := p["tags"].([]string)
	if p["authType"] != "none" || strings.Join(tags, ",") != "win,anmeldung:Tier 1" || p["folder"] != `Server\Windows` {
		t.Fatalf("Profil: %v", p)
	}
	for _, k := range secretKeys {
		if _, ok := p[k]; ok {
			t.Fatalf("Profil: %s darf nicht mitgeschickt werden: %v", k, p)
		}
	}
	if _, ok := p["credentialId"]; ok {
		t.Fatalf("Profil: credentialId: %v", p)
	}

	// Password only when typed; the profile tag is removed.
	p, _ = base.CreatePayloadWithAuth(AuthEdit{Mode: AuthPassword})
	if _, ok := p["password"]; ok || p["authType"] != "password" || strings.Contains(strings.Join(p["tags"].([]string), ","), "anmeldung:") {
		t.Fatalf("Passwort leer: %v", p)
	}
	p, _ = base.CreatePayloadWithAuth(AuthEdit{Mode: AuthPassword, Password: "pw"})
	if p["rdpPassword"] != "pw" || p["password"] != nil {
		t.Fatalf("Passwort bei Remote Desktop gehört an die Anmeldung des Protokolls: %v", p)
	}
	ssh := Host{Name: "s", IP: "10.0.0.21", Port: 22, ConnectionType: SSH, EnableSSH: true}
	if p, _ = ssh.CreatePayloadWithAuth(AuthEdit{Mode: AuthPassword, Password: "pw"}); p["password"] != "pw" {
		t.Fatalf("SSH-Passwort: %v", p)
	}

	// Credential and none.
	p, _ = base.CreatePayloadWithAuth(AuthEdit{Mode: AuthCredential, CredentialID: 7})
	if p["authType"] != "credential" || p["credentialId"] != 7 {
		t.Fatalf("Credential: %v", p)
	}
	p, _ = Host{Name: "x", IP: "1.2.3.4", Port: 22}.CreatePayloadWithAuth(AuthEdit{Mode: AuthKeep})
	if p["authType"] != "none" || p["folder"] != "" || p["connectionType"] != SSH {
		t.Fatalf("Keine: %v", p)
	}
	if _, err := base.CreatePayloadWithAuth(AuthEdit{Mode: AuthProfile}); err == nil {
		t.Fatal("Profil ohne Namen muss abgelehnt werden")
	}
	if _, err := base.CreatePayloadWithAuth(AuthEdit{Mode: "key"}); err == nil {
		t.Fatal("unbekannte Anmeldeart muss abgelehnt werden")
	}
}

func TestProfileDropsProtocolPasswords(t *testing.T) {
	h := Host{ID: 5, Name: "x", IP: "10.0.0.1", Port: 22, ConnectionType: SSH,
		ProtocolAuth: map[string]ProtocolLogin{
			"rdp": {AuthType: "direct", Username: "u", HasPassword: true},
			"vnc": {AuthType: "direct", HasPassword: false},
		}, Raw: map[string]any{}}
	for _, mode := range []string{AuthProfile, AuthNone} {
		p, err := h.UpdatePayloadWithAuth(AuthEdit{Mode: mode, Profile: "Tier 3"})
		if err != nil {
			t.Fatal(err)
		}
		pa, _ := p["protocolAuth"].(map[string]any)
		if len(pa) != 1 || pa["rdp"].(map[string]any)["authType"] != "none" {
			t.Errorf("%s: protocolAuth %v", mode, p["protocolAuth"])
		}
	}
	p, _ := h.UpdatePayloadWithAuth(AuthEdit{Mode: AuthKeep})
	if _, ok := p["protocolAuth"]; ok {
		t.Error("ohne Änderung der Anmeldung darf protocolAuth nicht gesendet werden")
	}
}

// Termix 26.11+: RDP/VNC/Telnet "an", Ports and "Zertifikat ignorieren" are
// settings of the Remote Desktop plugin, not host columns.
func TestHostFromAPIReadsRemoteDesktopPlugin(t *testing.T) {
	var m map[string]any
	_ = json.Unmarshal([]byte(`{"id":3,"ip":"x","connectionType":"rdp","pluginSettings":{"remote-desktop":
		{"enableRdp":true,"enableVnc":false,"enableTelnet":true,"rdpPort":3390,"vncPort":5901,"telnetPort":2323,"rdpIgnoreCert":true}}}`), &m)
	h := HostFromAPI(m)
	if !h.EnableRDP || h.EnableVNC || !h.EnableTelnet || h.RDPPort != 3390 || h.VNCPort != 5901 || h.TelnetPort != 2323 || !h.RDPIgnoreCert {
		t.Fatalf("%+v", h)
	}
	// older Termix: top-level fields
	m = nil
	_ = json.Unmarshal([]byte(`{"id":4,"ip":"x","enableRdp":true,"rdpPort":3389}`), &m)
	if h = HostFromAPI(m); !h.EnableRDP || h.RDPPort != 3389 {
		t.Fatalf("alt: %+v", h)
	}
}

func TestRemoteDesktopSettings(t *testing.T) {
	ssh := Host{Name: "s", IP: "1", Port: 22, ConnectionType: SSH, EnableSSH: true}.ImportPayload()
	if _, ok := remoteDesktopSettings(ssh); ok {
		t.Fatal("reiner SSH-Host braucht keine Plugin-Einstellung")
	}
	rdp := Host{Name: "r", IP: "1", Port: 3390, ConnectionType: RDP, RDPPort: 3390, RDPIgnoreCert: true}.ImportPayload()
	b, ok := remoteDesktopSettings(rdp)
	if !ok || b["enableRdp"] != true || b["rdpPort"] != 3390 || b["rdpIgnoreCert"] != true {
		t.Fatalf("%v", b)
	}
}

func TestClearFirstPayload(t *testing.T) {
	ssh := Host{ID: 1, Name: "s", IP: "1", Port: 22, ConnectionType: SSH, AuthType: "password",
		Raw: map[string]any{"hasPassword": true}}
	pre, ok := ssh.clearFirstPayload(AuthEdit{Mode: AuthPassword, ClearPassword: true})
	if !ok || pre["authType"] != "none" || pre["connectionType"] != "ssh" {
		t.Fatalf("SSH: %v", pre)
	}
	if _, ok := ssh.clearFirstPayload(AuthEdit{Mode: AuthPassword, Password: "neu"}); ok {
		t.Fatal("neues Passwort braucht keinen Vorschritt")
	}
	if _, ok := ssh.clearFirstPayload(AuthEdit{Mode: AuthNone}); ok {
		t.Fatal("SSH + Keine braucht keinen Vorschritt")
	}
	empty := ssh
	empty.Raw = map[string]any{"hasPassword": false, "hasKey": false}
	if _, ok := empty.clearFirstPayload(AuthEdit{Mode: AuthPassword, ClearPassword: true}); ok {
		t.Fatal("nichts gespeichert")
	}
	rdp := Host{ID: 2, Name: "r", IP: "1", Port: 3389, ConnectionType: RDP, AuthType: "password",
		Raw:          map[string]any{"hasPassword": true},
		ProtocolAuth: map[string]ProtocolLogin{"rdp": {AuthType: "direct", Username: "ru", HasPassword: true, Fields: map[string]string{"domain": "D"}}}}
	pre, ok = rdp.clearFirstPayload(AuthEdit{Mode: AuthProfile, Profile: "P"})
	if !ok || pre["connectionType"] != "ssh" || pre["authType"] != "none" {
		t.Fatalf("RDP: %v", pre)
	}
	fin, _ := rdp.UpdatePayloadWithAuth(AuthEdit{Mode: AuthPassword, ClearPassword: true})
	keep, _ := fin["protocolAuth"].(map[string]any)["rdp"].(map[string]any)
	if fin["authType"] != "password" || fin["connectionType"] != RDP || keep["username"] != "ru" || keep["authType"] != "direct" {
		t.Fatalf("RDP-Endzustand: %v", fin)
	}
}

func TestProfileModeClearsSudoAndUnlinksCredentials(t *testing.T) {
	h := Host{ID: 5, Name: "m", IP: "1", Port: 22, ConnectionType: SSH, AuthType: "password",
		ProtocolAuth: map[string]ProtocolLogin{
			"rdp":    {AuthType: "credential", CredentialID: 4},
			"vnc":    {AuthType: "direct", HasPassword: true},
			"telnet": {AuthType: "direct"},
		}}
	p, err := h.UpdatePayloadWithAuth(AuthEdit{Mode: AuthProfile, Profile: "P"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := p["sudoPassword"]; !ok || v != "" {
		t.Fatalf("Sudo-Passwort wird nicht geleert: %v %v", v, ok)
	}
	if _, ok := p["socks5Password"]; ok {
		t.Fatal("socks5Password gehört zum Proxy und bleibt unangetastet")
	}
	pa, _ := p["protocolAuth"].(map[string]any)
	for _, proto := range []string{"rdp", "vnc"} {
		m, _ := pa[proto].(map[string]any)
		if m["authType"] != "none" {
			t.Errorf("%s nicht auf none: %v", proto, pa[proto])
		}
	}
	if _, ok := pa["telnet"]; ok {
		t.Error("Telnet ohne Passwort/Zugangsdaten bleibt unverändert")
	}
}
