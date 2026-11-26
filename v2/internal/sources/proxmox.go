package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"termix-explorer/internal/store"
)

type pveClient struct {
	base string
	hdr  http.Header
	http *http.Client
}

func newPVE(ctx context.Context, cfg store.SourceConfig) (*pveClient, error) {
	if cfg.Host == "" || cfg.User == "" {
		return nil, fmt.Errorf("Proxmox-Host und Benutzer angeben")
	}
	port := cfg.Port
	if port == 0 {
		port = 8006
	}
	c := &pveClient{
		base: fmt.Sprintf("https://%s:%d/api2/json", cfg.Host, port),
		hdr:  http.Header{},
		http: directHTTP(cfg.VerifySSL, 30*time.Second),
	}
	if cfg.TokenName != "" && cfg.TokenValue != "" {
		c.hdr.Set("Authorization", fmt.Sprintf("PVEAPIToken=%s!%s=%s", cfg.User, cfg.TokenName, cfg.TokenValue))
		return c, nil
	}
	if cfg.Password == "" {
		return nil, fmt.Errorf("API-Token oder Passwort angeben")
	}
	form := url.Values{"username": {cfg.User}, "password": {cfg.Password}}
	req, _ := http.NewRequestWithContext(ctx, "POST", c.base+"/access/ticket", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Proxmox nicht erreichbar: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Proxmox-Anmeldung fehlgeschlagen (%d)", resp.StatusCode)
	}
	var r struct {
		Data struct {
			Ticket string `json:"ticket"`
			CSRF   string `json:"CSRFPreventionToken"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	c.hdr.Set("Cookie", "PVEAuthCookie="+r.Data.Ticket)
	c.hdr.Set("CSRFPreventionToken", r.Data.CSRF)
	return c, nil
}

// get returns the "data" member; errors on non-2xx.
func (c *pveClient) get(ctx context.Context, path string) (json.RawMessage, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", c.base+path, nil)
	for k, v := range c.hdr {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == 401 {
		return nil, fmt.Errorf("Proxmox: Zugriff verweigert (401) — Token/Rechte prüfen")
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Proxmox %s: HTTP %d", path, resp.StatusCode)
	}
	var r struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	return r.Data, nil
}

func discoverProxmox(ctx context.Context, cfg store.SourceConfig) ([]Device, error) {
	c, err := newPVE(ctx, cfg)
	if err != nil {
		return nil, err
	}
	raw, err := c.get(ctx, "/nodes")
	if err != nil {
		return nil, err
	}
	var nodes []struct {
		Node string `json:"node"`
	}
	_ = json.Unmarshal(raw, &nodes)

	var out []Device
	for _, n := range nodes {
		if cfg.NodeFilter != "" && !strings.EqualFold(cfg.NodeFilter, n.Node) {
			continue
		}
		for _, typ := range []string{"qemu", "lxc"} {
			raw, err := c.get(ctx, fmt.Sprintf("/nodes/%s/%s", n.Node, typ))
			if err != nil {
				continue
			}
			var guests []map[string]any
			_ = json.Unmarshal(raw, &guests)
			for _, g := range guests {
				if d, ok := c.guest(ctx, cfg, n.Node, typ, g); ok {
					out = append(out, d)
				}
			}
		}
	}
	return dedupe(out), nil
}

func (c *pveClient) guest(ctx context.Context, cfg store.SourceConfig, node, typ string, g map[string]any) (Device, bool) {
	vmid := int(num(g["vmid"]))
	name := fmt.Sprint(g["name"])
	if g["name"] == nil {
		name = fmt.Sprintf("%s-%d", typ, vmid)
	}
	status := fmt.Sprint(g["status"])
	if !cfg.IncludeOff && status != "running" {
		return Device{}, false
	}
	var ip string
	if typ == "qemu" {
		ip = c.qemuIP(ctx, node, vmid)
	} else {
		ip = c.lxcIP(ctx, node, vmid)
	}
	if ip == "" {
		return Device{}, false
	}
	conf := map[string]any{}
	if raw, err := c.get(ctx, fmt.Sprintf("/nodes/%s/%s/%d/config", node, typ, vmid)); err == nil {
		_ = json.Unmarshal(raw, &conf)
	}
	os := ""
	if typ == "lxc" {
		if t, _ := conf["ostemplate"].(string); t != "" {
			os = "LXC: " + t
		} else {
			os = "Linux (LXC Container)"
		}
	} else if t, _ := conf["ostype"].(string); t != "" {
		if strings.Contains(strings.ToLower(t), "win") {
			os = "Windows (" + t + ")"
		} else {
			os = "Linux (" + t + ")"
		}
	}
	return Device{
		Key:    fmt.Sprintf("proxmox:%s:%d", cfg.Host, vmid),
		Name:   name,
		IP:     ip,
		OSHint: os,
		Folder: node,
		Meta: map[string]string{
			"node": node, "vmid": strconv.Itoa(vmid), "type": typ, "status": status,
		},
	}, true
}

func (c *pveClient) qemuIP(ctx context.Context, node string, vmid int) string {
	raw, err := c.get(ctx, fmt.Sprintf("/nodes/%s/qemu/%d/agent/network-get-interfaces", node, vmid))
	if err != nil {
		return ""
	}
	var r struct {
		Result []struct {
			Name  string `json:"name"`
			Addrs []struct {
				IP   string `json:"ip-address"`
				Type string `json:"ip-address-type"`
			} `json:"ip-addresses"`
		} `json:"result"`
	}
	_ = json.Unmarshal(raw, &r)
	for _, iface := range r.Result {
		if iface.Name == "lo" || strings.HasPrefix(iface.Name, "Loopback") {
			continue
		}
		for _, a := range iface.Addrs {
			if a.Type == "ipv4" && a.IP != "" && !strings.HasPrefix(a.IP, "127.") && !strings.HasPrefix(a.IP, "169.254.") {
				return a.IP
			}
		}
	}
	return ""
}

func (c *pveClient) lxcIP(ctx context.Context, node string, vmid int) string {
	if raw, err := c.get(ctx, fmt.Sprintf("/nodes/%s/lxc/%d/interfaces", node, vmid)); err == nil {
		var ifs []struct {
			Name string `json:"name"`
			Inet string `json:"inet"`
		}
		_ = json.Unmarshal(raw, &ifs)
		for _, i := range ifs {
			if i.Name != "lo" && i.Inet != "" {
				return strings.Split(i.Inet, "/")[0]
			}
		}
	}
	if raw, err := c.get(ctx, fmt.Sprintf("/nodes/%s/lxc/%d/config", node, vmid)); err == nil {
		var conf map[string]any
		_ = json.Unmarshal(raw, &conf)
		for _, k := range []string{"net0", "net1"} {
			s, _ := conf[k].(string)
			for _, part := range strings.Split(s, ",") {
				if ip, ok := strings.CutPrefix(part, "ip="); ok {
					ip = strings.Split(ip, "/")[0]
					if ip != "" && ip != "dhcp" {
						return ip
					}
				}
			}
		}
	}
	return ""
}

func num(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	}
	return 0
}
