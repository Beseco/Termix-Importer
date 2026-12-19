package termixmock_test

import (
	"testing"

	"termix-explorer/internal/termix"
)

func TestResolveLogin(t *testing.T) {
	m, c := setup(t)
	m.Creds = append(m.Creds, map[string]any{"id": 8, "name": "Schul_Admin", "username": "schuladm", "password": "s3cret"})
	m.FolderCredential["Schulen"] = 8
	ids := map[string]int{
		// credential: its username wins over the host field
		"cred": m.Add(map[string]any{"name": "a", "ip": "10.0.0.1", "port": 22, "username": "egal", "authType": "credential", "credentialId": 7}),
		// credential, but "override username" is set
		"override": m.Add(map[string]any{"name": "b", "ip": "10.0.0.2", "port": 22, "username": "root", "authType": "credential", "credentialId": 7, "overrideCredentialUsername": true}),
		// credential inherited from the folder
		"inherit": m.Add(map[string]any{"name": "c", "ip": "10.0.0.3", "port": 22, "username": "x", "authType": "credential", "folder": "Schulen"}),
		// password stored on the host
		"direct": m.Add(map[string]any{"name": "d", "ip": "10.0.0.4", "port": 22, "username": "pi", "authType": "password", "password": "raspberry"}),
		// key stored on the host
		"key": m.Add(map[string]any{"name": "e", "ip": "10.0.0.5", "port": 22, "username": "deploy", "authType": "key", "key": "-----KEY-----", "keyPassword": "kp"}),
		// shared host with edit rights
		"shared": m.Add(map[string]any{"name": "f", "ip": "10.0.0.6", "port": 22, "username": "u", "authType": "credential", "credentialId": 7, "isShared": true}),
		// RDP with its own protocol login
		"rdp": m.Add(map[string]any{"name": "g", "ip": "10.0.0.7", "port": 3389, "username": "x", "connectionType": "rdp",
			"rdpPassword": "rdp-pw", "protocolAuth": map[string]any{"rdp": map[string]any{"authType": "direct", "username": "Administrator", "hasPassword": true, "fields": map[string]any{"domain": "LRA"}}}}),
		// RDP through a credential
		"rdpcred": m.Add(map[string]any{"name": "h", "ip": "10.0.0.8", "port": 3389, "connectionType": "rdp",
			"protocolAuth": map[string]any{"rdp": map[string]any{"authType": "credential", "credentialId": 8}}}),
	}
	hosts, err := c.ListHosts()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]termix.Host{}
	for _, h := range hosts {
		byID[h.ID] = h
	}
	check := func(name, proto, user, pw, key, domain string) {
		t.Helper()
		l := c.ResolveLogin(byID[ids[name]], proto)
		if l.User != user || l.Password != pw || l.Key != key || l.Domain != domain {
			t.Errorf("%s: got user=%q pw=%q key=%q domain=%q (source %s)", name, l.User, l.Password, l.Key, l.Domain, l.Source)
		}
	}
	check("cred", "", "admin", "geheim", "", "")
	check("override", "", "root", "geheim", "", "")
	check("inherit", "", "schuladm", "s3cret", "", "")
	check("direct", "", "pi", "raspberry", "", "")
	check("key", "", "deploy", "", "-----KEY-----", "")
	check("shared", "ssh", "admin", "geheim", "", "")
	check("rdp", "rdp", "Administrator", "rdp-pw", "", "LRA")
	check("rdpcred", "rdp", "schuladm", "s3cret", "", "")
	if l := c.ResolveLogin(byID[ids["key"]], ""); l.KeyPassword != "kp" {
		t.Errorf("key passphrase: %q", l.KeyPassword)
	}
}

func TestStatuses(t *testing.T) {
	m, c := setup(t)
	a := m.Add(map[string]any{"name": "a", "ip": "1", "port": 22, "username": "r"})
	b := m.Add(map[string]any{"name": "b", "ip": "2", "port": 22, "username": "r"})
	m.Status[a], m.Status[b] = "online", "offline"
	st, err := c.Statuses()
	if err != nil || st[a] != "online" || st[b] != "offline" || len(st) != 2 {
		t.Fatalf("%v %v", st, err)
	}
}

// Choosing a login profile  must leave no password at the host,
// for SSH as well as RDP/VNC/Telnet.
func TestProfileRemovesAllHostSecrets(t *testing.T) {
	for _, mode := range []string{termix.AuthProfile} {
		m, c := setup(t)
		id := m.Add(map[string]any{"name": "x", "ip": "10.0.0.9", "port": 22, "connectionType": "rdp", "authType": "password",
			"password": "ssh-pw", "key": "KEY", "keyPassword": "kp", "rdpPassword": "rdp-pw", "vncPassword": "vnc-pw", "telnetPassword": "tel-pw"})
		hosts, err := c.ListHosts()
		if err != nil {
			t.Fatal(err)
		}
		var h termix.Host
		for _, x := range hosts {
			if x.ID == id {
				h = x
			}
		}
		if len(m.Secrets[id]) != 6 {
			t.Fatalf("Ausgangslage: %v", m.Secrets[id])
		}
		p, err := h.UpdatePayloadWithAuth(termix.AuthEdit{Mode: mode, Profile: "Tier 0"})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.UpdateHost(id, p); err != nil {
			t.Fatal(err)
		}
		if len(m.Secrets[id]) != 0 {
			t.Errorf("Modus %s: Geheimnisse blieben: %v", mode, m.Secrets[id])
		}
	}
}
