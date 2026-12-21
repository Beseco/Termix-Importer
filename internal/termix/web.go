package termix

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// WebEndpoint is one entry of Termix' "Web Endpoint" plugin (host setting
// pluginSettings["web-endpoint"].webUiConfig.endpoints).
type WebEndpoint struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Scheme string `json:"scheme"` // http | https
	Port   int    `json:"port"`
	Path   string `json:"path"`
	Access string `json:"access"` // direct | tunnel (tunnel runs through Termix' SSH tunnel)
	Render string `json:"render"` // embedded | …
	// BindHost is kept so editing never drops tunnel settings.
	BindHost string `json:"bindHost,omitempty"`
}

// URL is the address of the endpoint on the given host.
func (e WebEndpoint) URL(address string) string {
	scheme := strings.ToLower(e.Scheme)
	if scheme != "http" {
		scheme = "https"
	}
	host := address
	if strings.Contains(host, ":") && net.ParseIP(host) != nil {
		host = "[" + host + "]" // IPv6
	}
	if e.Port > 0 && !(scheme == "https" && e.Port == 443) && !(scheme == "http" && e.Port == 80) {
		host += ":" + strconv.Itoa(e.Port)
	}
	path := e.Path
	if path == "" || path[0] != '/' {
		path = "/" + path
	}
	return fmt.Sprintf("%s://%s%s", scheme, host, path)
}

// webEndpointsFrom reads the plugin settings of a host ("" when disabled).
func webEndpointsFrom(raw map[string]any) (bool, []WebEndpoint) {
	ps, _ := raw["pluginSettings"].(map[string]any)
	we, _ := ps["web-endpoint"].(map[string]any)
	if we == nil {
		return false, []WebEndpoint{}
	}
	enabled := asBool(we["enableWebUi"])
	cfg, _ := we["webUiConfig"].(map[string]any)
	list, _ := cfg["endpoints"].([]any)
	out := []WebEndpoint{}
	for _, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, WebEndpoint{
			ID: asString(m["id"]), Label: asString(m["label"]), Scheme: asString(m["scheme"]),
			Port: asInt(m["port"]), Path: asString(m["path"]), Access: asString(m["access"]),
			Render: asString(m["render"]), BindHost: asString(m["bindHost"]),
		})
	}
	return enabled, out
}

// SetWebEndpoints stores the web endpoints of a host through Termix' plugin
// settings API (PUT /plugins/web-endpoint/settings/host/:id), leaving all
// other host data untouched.
func (c *Client) SetWebEndpoints(hostID int, endpoints []WebEndpoint) error {
	list := make([]map[string]any, 0, len(endpoints))
	for _, e := range endpoints {
		m := map[string]any{
			"id": e.ID, "label": e.Label, "scheme": orDefault(e.Scheme, "https"), "port": e.Port,
			"path": orDefault(e.Path, "/"), "access": orDefault(e.Access, "direct"), "render": orDefault(e.Render, "embedded"),
		}
		if e.BindHost != "" {
			m["bindHost"] = e.BindHost
		}
		list = append(list, m)
	}
	body := map[string]any{"enableWebUi": len(list) > 0, "webUiConfig": map[string]any{"endpoints": list}}
	return c.do("PUT", fmt.Sprintf("/plugins/web-endpoint/settings/host/%d", hostID), body, nil)
}

// StatusPort returns the local TCP probe port and whether it belongs to a web endpoint.
func (h Host) StatusPort() (port int, web bool) {
	if (h.EnableSSH || h.EnableRDP || h.EnableVNC || h.EnableTelnet) && h.Port > 0 && h.Port <= 65535 {
		return h.Port, false
	}
	if len(h.WebEndpoints) == 0 {
		return 0, false
	}
	e := h.WebEndpoints[0]
	if e.Port < 0 || e.Port > 65535 {
		return 0, false
	}
	if e.Port > 0 {
		return e.Port, true
	}
	if strings.EqualFold(e.Scheme, "http") {
		return 80, true
	}
	return 443, true
}
