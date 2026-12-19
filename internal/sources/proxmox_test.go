package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"termix-explorer/internal/store"
)

// fakePVE serves a two-node cluster: web1 (qemu, pool Prod, tags), ct1 (lxc,
// no pool), a template and a stopped VM.
func fakePVE(t *testing.T, cluster bool) store.SourceConfig {
	t.Helper()
	routes := map[string]string{
		"/api2/json/cluster/resources": `{"data":[
			{"type":"qemu","vmid":100,"name":"web1","node":"pve1","status":"running","pool":"Prod","tags":"tier1;web"},
			{"type":"lxc","vmid":101,"name":"ct1","node":"pve2","status":"running"},
			{"type":"qemu","vmid":102,"name":"tpl","node":"pve1","status":"stopped","template":1},
			{"type":"qemu","vmid":103,"name":"off","node":"pve1","status":"stopped"}]}`,
		"/api2/json/nodes/pve1/qemu/100/agent/network-get-interfaces": `{"data":{"result":[{"name":"eth0","ip-addresses":[{"ip-address":"10.0.0.100","ip-address-type":"ipv4"}]}]}}`,
		"/api2/json/nodes/pve1/qemu/100/config":                       `{"data":{"ostype":"l26"}}`,
		"/api2/json/nodes/pve2/lxc/101/interfaces":                    `{"data":[{"name":"eth0","inet":"10.0.0.101/24"}]}`,
		"/api2/json/nodes/pve2/lxc/101/config":                        `{"data":{}}`,
	}
	if cluster {
		routes["/api2/json/cluster/status"] = `{"data":[{"type":"cluster","name":"clu"},{"type":"node","name":"pve1"}]}`
	} else {
		routes["/api2/json/cluster/status"] = `{"data":[{"type":"node","name":"pve1"}]}`
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/api2/json/cluster/resources" && r.URL.Query().Get("type") != "vm" {
			http.Error(w, "type=vm expected", 400)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return store.SourceConfig{Host: u.Hostname(), Port: port, User: "root@pam", TokenName: "t", TokenValue: "v"}
}

func TestProxmoxClusterResources(t *testing.T) {
	devs, err := discoverProxmox(context.Background(), fakePVE(t, true))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Device{}
	for _, d := range devs {
		by[d.Name] = d
	}
	if len(devs) != 3 || by["off"].Skipped != true || by["off"].Key != "proxmox:clu:103" || by["web1"].Skipped {
		t.Fatalf("want web1, ct1 and the stopped VM as skipped (no template), got %+v", devs)
	}
	w := by["web1"]
	if w.Key != "proxmox:clu:100" || w.Folder != "Prod" || w.IP != "10.0.0.100" {
		t.Fatalf("web1: %+v", w)
	}
	if len(w.Tags) != 2 || w.Tags[0] != "tier1" || w.Tags[1] != "web" {
		t.Fatalf("tags: %v", w.Tags)
	}
	if w.Meta["legacyKey"] != "proxmox:127.0.0.1:100" || w.Meta["node"] != "pve1" || w.Meta["pool"] != "Prod" {
		t.Fatalf("meta: %v", w.Meta)
	}
	if c := by["ct1"]; c.Folder != "Proxmox" || c.IP != "10.0.0.101" {
		t.Fatalf("ct1: %+v", c)
	}
}

func TestProxmoxWithoutClusterUsesNode(t *testing.T) {
	devs, err := discoverProxmox(context.Background(), fakePVE(t, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devs {
		if d.Name == "web1" && d.Key != "proxmox:pve1:100" {
			t.Fatalf("key %q", d.Key)
		}
	}
}

func TestProxmoxNodeFilter(t *testing.T) {
	cfg := fakePVE(t, true)
	cfg.NodeFilter = "pve2"
	devs, err := discoverProxmox(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 || devs[0].Name != "ct1" || devs[0].Skipped {
		t.Fatalf("got %+v", devs)
	}
}

func TestProxmoxClusterStatusErrorFails(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api2/json/cluster/resources" {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		http.Error(w, "forbidden", 403)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	_, err := discoverProxmox(context.Background(), store.SourceConfig{Host: u.Hostname(), Port: port, User: "u", TokenName: "t", TokenValue: "v"})
	if err == nil {
		t.Fatal("a failing /cluster/status must fail the discovery, not change every key")
	}
}
