package termix

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to the Termix REST API with an API key.
type Client struct {
	base string
	key  string
	http *http.Client
}

// ErrNotFound is returned for HTTP 404 (e.g. endpoint missing on older servers).
var ErrNotFound = errors.New("not found")

// New creates a client. Termix runs on the internal network, so the system
// proxy is bypassed deliberately.
func New(baseURL, apiKey string, verifySSL bool) *Client {
	tr := &http.Transport{
		Proxy:           nil,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: !verifySSL}, //nolint:gosec // user setting
	}
	return &Client{
		base: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		key:  strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(apiKey), "Bearer ")),
		http: &http.Client{Transport: tr, Timeout: 120 * time.Second},
	}
}

// BaseURL returns the configured server URL.
func (c *Client) BaseURL() string { return c.base }

func (c *Client) do(method, path string, body, out any) error {
	if c.base == "" || c.key == "" {
		return errors.New("Termix-Server oder API-Key nicht konfiguriert")
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return friendlyNetError(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%s %s: %w", method, path, ErrNotFound)
	}
	if resp.StatusCode >= 300 {
		return apiError(resp.StatusCode, data)
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

func apiError(status int, data []byte) error {
	var e struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &e)
	msg := e.Error
	if msg == "" {
		msg = e.Message
	}
	if msg == "" {
		msg = strings.TrimSpace(string(data))
		if len(msg) > 200 {
			msg = msg[:200]
		}
	}
	switch {
	case status == http.StatusUnauthorized:
		return fmt.Errorf("API-Key ungültig oder abgelaufen (401): %s", msg)
	case strings.Contains(strings.ToLower(msg), "locked") || strings.Contains(strings.ToLower(msg), "encryption key"):
		return fmt.Errorf("Termix-Datenspeicher ist gesperrt — bitte einmal in der Termix-Weboberfläche anmelden (%d): %s", status, msg)
	}
	return fmt.Errorf("Termix-Fehler %d: %s", status, msg)
}

func friendlyNetError(err error) error {
	s := err.Error()
	switch {
	case strings.Contains(s, "refused") || strings.Contains(s, "verweigert"):
		return fmt.Errorf("Termix-Server nicht erreichbar (Verbindung abgelehnt): %w", err)
	case strings.Contains(s, "certificate"):
		return fmt.Errorf("Zertifikat ungültig — ggf. 'SSL prüfen' in den Einstellungen deaktivieren: %w", err)
	case strings.Contains(s, "Timeout") || strings.Contains(s, "timeout"):
		return fmt.Errorf("Zeitüberschreitung beim Termix-Server: %w", err)
	}
	return err
}

// ── Hosts ─────────────────────────────────────────────────────────

func (c *Client) ListHosts() ([]Host, error) {
	var raw []map[string]any
	if err := c.do("GET", "/host/db/host", nil, &raw); err != nil {
		return nil, err
	}
	hosts := make([]Host, 0, len(raw))
	for _, m := range raw {
		hosts = append(hosts, HostFromAPI(m))
	}
	return hosts, nil
}

func (c *Client) Test() error {
	var raw []map[string]any
	return c.do("GET", "/host/db/host", nil, &raw)
}

// ImportResult is the summary returned by the bulk import endpoint.
type ImportResult struct {
	Success int      `json:"success"`
	Updated int      `json:"updated"`
	Skipped int      `json:"skipped"`
	Failed  int      `json:"failed"`
	Errors  []string `json:"errors"`
}

func (r *ImportResult) Add(o ImportResult) {
	r.Success += o.Success
	r.Updated += o.Updated
	r.Skipped += o.Skipped
	r.Failed += o.Failed
	r.Errors = append(r.Errors, o.Errors...)
}

// BulkImport posts hosts in batches of 25.
func (c *Client) BulkImport(payloads []map[string]any, overwrite bool, progress func(done, total int)) (ImportResult, error) {
	const batch = 25
	var total ImportResult
	for i := 0; i < len(payloads); i += batch {
		end := min(i+batch, len(payloads))
		var r ImportResult
		body := map[string]any{"hosts": payloads[i:end], "overwrite": overwrite}
		if err := c.do("POST", "/host/bulk-import", body, &r); err != nil {
			return total, err
		}
		total.Add(r)
		if progress != nil {
			progress(end, len(payloads))
		}
	}
	return total, nil
}

// CreateHost adds one host (POST /host/db/host) and returns it as Termix
// stored it. Use Host.CreatePayloadWithAuth.
func (c *Client) CreateHost(payload map[string]any) (Host, error) {
	var raw map[string]any
	if err := c.do("POST", "/host/db/host", payload, &raw); err != nil {
		return Host{}, err
	}
	h := HostFromAPI(raw)
	if h.ID == 0 {
		return h, errors.New("Termix hat den neuen Host ohne Nummer zurückgegeben – bitte die Liste aktualisieren")
	}
	if err := c.syncRemoteDesktop(h.ID, payload); err != nil {
		return h, fmt.Errorf("Der Host wurde angelegt, aber „Remote Desktop“ ließ sich in Termix nicht einschalten (%w) – bitte den Host bearbeiten und erneut speichern", err)
	}
	if rd, ok := remoteDesktopSettings(payload); ok { // what the list will report from now on
		h.EnableRDP, h.EnableVNC, h.EnableTelnet = asBool(rd["enableRdp"]), asBool(rd["enableVnc"]), asBool(rd["enableTelnet"])
	}
	return h, nil
}

// UpdateHost replaces a host (PUT /host/db/host/:id). Use Host.UpdatePayload.
// The Remote Desktop switches (RDP/VNC/Telnet on, ports, ignore certificate)
// are plugin settings in Termix and are written separately.
func (c *Client) UpdateHost(id int, payload map[string]any) error {
	if err := c.updateHostRaw(id, payload); err != nil {
		return err
	}
	return c.syncRemoteDesktop(id, payload)
}

func (c *Client) updateHostRaw(id int, payload map[string]any) error {
	return c.do("PUT", fmt.Sprintf("/host/db/host/%d", id), payload, nil)
}

// syncRemoteDesktop stores the Remote Desktop settings of a host payload
// (PUT /plugins/remote-desktop/settings/host/:id). Termix ignores
// "enableRdp" & co. in the host body itself, so without this a new RDP host
// stays switched off in Termix. Older Termix versions without the plugin
// (404) keep them in the host body, which has been sent already.
func (c *Client) syncRemoteDesktop(id int, payload map[string]any) error {
	body, ok := remoteDesktopSettings(payload)
	if !ok {
		return nil
	}
	err := c.do("PUT", fmt.Sprintf("/plugins/%s/settings/host/%d", remoteDesktopPlugin, id), body, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// UpdateHostWithAuth saves a host with a login edit. Where Termix would keep a
// secret the edit means to remove (see Host.clearFirstPayload), the secret is
// wiped by a first save and the final state written by the second. If the
// second one fails, it is tried once more so that a host is not left in the
// intermediate state.
func (c *Client) UpdateHostWithAuth(h Host, a AuthEdit) error {
	payload, err := h.UpdatePayloadWithAuth(a)
	if err != nil {
		return err
	}
	pre, needed := h.clearFirstPayload(a)
	if !needed {
		return c.UpdateHost(h.ID, payload)
	}
	if err := c.updateHostRaw(h.ID, pre); err != nil {
		return err
	}
	if err := c.UpdateHost(h.ID, payload); err != nil {
		if err2 := c.UpdateHost(h.ID, payload); err2 != nil {
			return err
		}
	}
	return nil
}

// MoveHosts sets the folder of several hosts without touching other fields
// (PATCH /host/bulk-update). Returns ErrNotFound on servers without it.
func (c *Client) MoveHosts(ids []int, folder string) error {
	if len(ids) == 0 {
		return nil
	}
	body := map[string]any{"hostIds": ids, "updates": map[string]any{"folder": folder}}
	return c.do("PATCH", "/host/bulk-update", body, nil)
}

func (c *Client) DeleteHost(id int) error {
	return c.do("DELETE", fmt.Sprintf("/host/db/host/%d", id), nil, nil)
}

// ── Folders ───────────────────────────────────────────────────────

func (c *Client) ListFolders() ([]string, error) {
	var raw []any
	if err := c.do("GET", "/host/folders", nil, &raw); err != nil {
		return nil, err
	}
	var out []string
	for _, f := range raw {
		switch t := f.(type) {
		case string:
			out = append(out, t)
		case map[string]any:
			if n := asString(t["name"]); n != "" {
				out = append(out, n)
			}
		}
	}
	return out, nil
}

func (c *Client) RenameFolder(oldName, newName string) error {
	return c.do("PUT", "/host/folders/rename", map[string]string{"oldName": oldName, "newName": newName}, nil)
}

// CreateFolder stores a folder in Termix even while no host is in it
// (PUT /host/folders/metadata creates the folder record when missing).
// Returns ErrNotFound on older servers without folder records.
func (c *Client) CreateFolder(name string) error {
	return c.do("PUT", "/host/folders/metadata", map[string]any{"name": name}, nil)
}

// ── Credentials & roles ───────────────────────────────────────────

type Credential struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
}

func (c *Client) ListCredentials() ([]Credential, error) {
	var raw []map[string]any
	if err := c.do("GET", "/credentials", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Credential, 0, len(raw))
	for _, m := range raw {
		out = append(out, Credential{ID: asInt(m["id"]), Name: asString(m["name"]), Username: asString(m["username"])})
	}
	return out, nil
}

// CredentialSecret is GET /credentials/:id — Termix returns the password
// to the credential's owner (private keys are never returned).
type CredentialSecret struct {
	Credential
	Password string `json:"-"`
	HasKey   bool   `json:"-"`
}

func (c *Client) CredentialSecret(id int) (CredentialSecret, error) {
	var m map[string]any
	if err := c.do("GET", fmt.Sprintf("/credentials/%d", id), nil, &m); err != nil {
		return CredentialSecret{}, err
	}
	return CredentialSecret{
		Credential: Credential{ID: asInt(m["id"]), Name: asString(m["name"]), Username: asString(m["username"])},
		Password:   asString(m["password"]),
		HasKey:     asBool(m["hasKey"]),
	}, nil
}

// HostSecret returns a resolved secret of a host (GET /host/db/host/:id/password):
// field is password | key | keyPassword, or protocol (e.g. "rdp") for that
// protocol's saved password. Credentials are resolved by Termix. "" if none.
func (c *Client) HostSecret(id int, field, protocol string) (string, error) {
	q := url.Values{}
	if protocol != "" {
		q.Set("protocol", protocol)
	} else {
		q.Set("field", field)
	}
	var r struct {
		Value string `json:"value"`
	}
	err := c.do("GET", fmt.Sprintf("/host/db/host/%d/password?%s", id, q.Encode()), nil, &r)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	return r.Value, err
}

// LocalAuth is the resolved login for a host shared with this user.
type LocalAuth struct {
	Username    string `json:"username"`
	AuthType    string `json:"authType"`
	Password    string `json:"password"`
	Key         string `json:"key"`
	KeyPassword string `json:"keyPassword"`
}

// LocalConnectionAuth works only for hosts shared with edit/manage rights;
// ErrNotFound for own hosts (and on older servers).
func (c *Client) LocalConnectionAuth(id int) (LocalAuth, error) {
	var m map[string]any
	if err := c.do("GET", fmt.Sprintf("/host/db/host/%d/local-connection-auth", id), nil, &m); err != nil {
		return LocalAuth{}, err
	}
	return LocalAuth{Username: asString(m["username"]), AuthType: asString(m["authType"]),
		Password: asString(m["password"]), Key: asString(m["key"]), KeyPassword: asString(m["keyPassword"])}, nil
}

// InheritedCredential resolves the credential a host inherits from its folder
// or the user's defaults (GET /host/defaults/resolve). 0 if none.
func (c *Client) InheritedCredential(hostID int) (int, error) {
	var r struct {
		Values map[string]struct {
			Value map[string]any `json:"value"`
		} `json:"values"`
	}
	if err := c.do("GET", fmt.Sprintf("/host/defaults/resolve?hostId=%d", hostID), nil, &r); err != nil {
		return 0, err
	}
	auth := r.Values["core.auth"].Value
	if asString(auth["authType"]) != "credential" {
		return 0, nil
	}
	return asInt(auth["credentialId"]), nil
}

// Statuses returns Termix' reachability checks: host id → online | reachable | offline.
// Hosts without status checks are missing.
func (c *Client) Statuses() (map[int]string, error) {
	var raw map[string]struct {
		Status string `json:"status"`
	}
	if err := c.do("GET", "/host/status", nil, &raw); err != nil {
		return nil, err
	}
	out := make(map[int]string, len(raw))
	for k, v := range raw {
		if id := asInt(k); id > 0 && v.Status != "" {
			out[id] = v.Status
		}
	}
	return out, nil
}

type Role struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

func (c *Client) ListRoles() ([]Role, error) {
	var raw struct {
		Roles []map[string]any `json:"roles"`
	}
	if err := c.do("GET", "/rbac/roles", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Role, 0, len(raw.Roles))
	for _, m := range raw.Roles {
		out = append(out, Role{ID: asInt(m["id"]), Name: asString(m["name"]), DisplayName: asString(m["displayName"])})
	}
	return out, nil
}

func (c *Client) ShareHostWithRole(hostID, roleID int) error {
	body := map[string]any{"targetType": "role", "targetRoleId": roleID}
	return c.do("POST", fmt.Sprintf("/rbac/host/%d/share", hostID), body, nil)
}

// HostWebURL is the link that opens a host in the Termix web UI.
func (c *Client) HostWebURL(id int) string {
	return c.base + "/#/host/" + url.PathEscape(fmt.Sprint(id))
}
