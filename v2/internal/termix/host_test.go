package termix

import (
	"encoding/json"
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
