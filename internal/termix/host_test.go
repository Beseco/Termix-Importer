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
