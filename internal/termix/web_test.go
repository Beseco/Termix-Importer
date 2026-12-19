package termix

import (
	"encoding/json"
	"testing"
)

func TestWebEndpoints(t *testing.T) {
	var m map[string]any
	_ = json.Unmarshal([]byte(`{"id":1,"ip":"10.0.0.5","pluginSettings":{"web-endpoint":{"enableWebUi":true,
		"webUiConfig":{"endpoints":[
			{"id":"a","label":"iLO","scheme":"https","port":443,"path":"/","access":"direct","render":"embedded"},
			{"id":"b","label":"Admin","scheme":"http","port":8080,"path":"admin","access":"tunnel","bindHost":"0.0.0.0"}]}}}}`), &m)
	h := HostFromAPI(m)
	if len(h.WebEndpoints) != 2 || h.WebEndpoints[1].BindHost != "0.0.0.0" {
		t.Fatalf("%+v", h.WebEndpoints)
	}
	if u := h.WebEndpoints[0].URL(h.IP); u != "https://10.0.0.5/" {
		t.Fatal(u)
	}
	if u := h.WebEndpoints[1].URL(h.IP); u != "http://10.0.0.5:8080/admin" {
		t.Fatal(u)
	}
	if u := (WebEndpoint{Scheme: "https", Port: 8443}).URL("fe80::1"); u != "https://[fe80::1]:8443/" {
		t.Fatal(u)
	}
	// disabled plugin → no endpoints, and the update never echoes pluginSettings
	_ = json.Unmarshal([]byte(`{"id":2,"ip":"x","pluginSettings":{"web-endpoint":{"enableWebUi":false}}}`), &m)
	h = HostFromAPI(m)
	if len(h.WebEndpoints) != 0 {
		t.Fatal("disabled endpoints must not show")
	}
	if _, ok := h.UpdatePayload()["pluginSettings"]; ok {
		t.Fatal("pluginSettings must not be sent with a host update")
	}
}
