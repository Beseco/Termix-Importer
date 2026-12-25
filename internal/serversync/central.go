package serversync

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/termix"
)

// CentralTarget schreibt den Sync in die Zentrale (Raxoon) statt in Termix. Es ist der Zugang des
// Betreibers (Token) über die Schnittstelle der Zentrale; die Zentrale speichert keine Passwörter,
// daher gibt es hier keine Zugangsdaten-Ablage und keine Rollen.
type CentralTarget struct {
	URL         string // https://zentrale:8443
	Token       string // Betreiber-Token
	Fingerprint string // SHA-256 des Zertifikats (hex, beliebige Schreibweise), Pflicht

	once    sync.Once
	hc      *http.Client
	pin     string
	initErr error
	folders map[string]bool
}

var _ engine.API = (*CentralTarget)(nil)

// NormalizeFingerprint nimmt "AA:BB…", "aa bb…" oder reines Hex und liefert Kleinbuchstaben ("" = ungültig).
func NormalizeFingerprint(s string) string {
	s = strings.ToLower(strings.NewReplacer(":", "", " ", "", "-", "").Replace(strings.TrimSpace(s)))
	if b, err := hex.DecodeString(s); err != nil || len(b) != sha256.Size {
		return ""
	}
	return s
}

// Validate prüft die Einstellungen, ohne das Netz zu benutzen.
func (c *CentralTarget) Validate() error { return c.init() }

func (c *CentralTarget) init() error {
	c.once.Do(func() {
		u, err := url.Parse(c.URL)
		switch {
		case err != nil || u.Host == "" || u.Scheme != "https":
			c.initErr = errors.New("ZENTRALE_URL muss eine https-Adresse sein")
			return
		case c.Token == "":
			c.initErr = errors.New("ZENTRALE_TOKEN (Betreiber-Token der Zentrale) muss gesetzt sein")
			return
		}
		if c.pin = NormalizeFingerprint(c.Fingerprint); c.pin == "" {
			c.initErr = errors.New("ZENTRALE_FINGERPRINT fehlt oder ist ungültig (SHA-256 des Zertifikats)")
			return
		}
		pin := c.pin
		c.hc = &http.Client{Timeout: 60 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true,
				VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
					if len(raw) > 0 {
						sum := sha256.Sum256(raw[0])
						if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(pin)) == 1 {
							return nil
						}
					}
					return errors.New("Zertifikat der Zentrale passt nicht zum Fingerabdruck")
				}}},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	})
	return c.initErr
}

func (c *CentralTarget) do(method, path string, in, out any) error {
	if err := c.init(); err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, strings.TrimRight(c.URL, "/")+"/api/v1/"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("Zentrale nicht erreichbar: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode >= 300 {
		var e struct{ Error string }
		_ = json.Unmarshal(data, &e)
		if e.Error == "" {
			e.Error = fmt.Sprintf("Fehler %d", resp.StatusCode)
		}
		if resp.StatusCode == 401 {
			e.Error = "Betreiber-Token abgelehnt"
		}
		return errors.New("Zentrale: " + e.Error)
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// Test prüft Erreichbarkeit, Fingerabdruck und Token.
func (c *CentralTarget) Test() error { return c.do("GET", "hosts", nil, &[]map[string]any{}) }

func (c *CentralTarget) ListHosts() ([]termix.Host, error) {
	var raw []map[string]any
	if err := c.do("GET", "hosts", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]termix.Host, 0, len(raw))
	for _, m := range raw {
		out = append(out, fromCentral(m))
	}
	return out, nil
}

// fromPayload reads a payload the engine built for Termix (typed values such as []string) as a host.
func fromPayload(p map[string]any) termix.Host {
	b, _ := json.Marshal(p)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return fromCentral(m)
}

// fromCentral liest einen Server der Zentrale. Sprunghosts heißen dort „jumpHostIds“ (nicht wie in
// Termix „jumpHosts“); ohne sie gingen sie bei jeder Änderung durch den Sync verloren.
func fromCentral(m map[string]any) termix.Host {
	delete(m, "access")
	h := termix.HostFromAPI(m)
	if ids, ok := m["jumpHostIds"].([]any); ok {
		for _, v := range ids {
			if id, ok := v.(float64); ok && id > 0 {
				h.JumpHostIDs = append(h.JumpHostIDs, int(id))
			}
		}
	}
	return h
}

// wire is what the Zentrale accepts for a host (no secrets, authType always "none").
func wire(h termix.Host) map[string]any {
	tags := h.Tags
	if tags == nil {
		tags = []string{}
	}
	jumps := h.JumpHostIDs
	if jumps == nil {
		jumps = []int{}
	}
	return map[string]any{"name": h.Name, "ip": h.IP, "port": h.Port, "username": h.Username, "folder": h.Folder,
		"tags": tags, "connectionType": h.ConnectionType, "authType": "none", "notes": h.Notes, "pin": h.Pin,
		"enableSsh": h.EnableSSH, "enableRdp": h.EnableRDP, "enableVnc": h.EnableVNC, "enableTelnet": h.EnableTelnet,
		"sshPort": h.SSHPort, "rdpPort": h.RDPPort, "vncPort": h.VNCPort, "telnetPort": h.TelnetPort,
		"rdpUser": h.RDPUser, "rdpDomain": h.RDPDomain, "rdpIgnoreCert": h.RDPIgnoreCert,
		"statusCheckEnabled": h.StatusCheckEnabled, "jumpHostIds": jumps}
}

// ensureFolder legt den Ordner samt Oberordnern an, falls es ihn noch nicht gibt.
func (c *CentralTarget) ensureFolder(path string) error {
	if path == "" {
		return nil
	}
	if c.folders == nil {
		var fs []struct{ Path string }
		if err := c.do("GET", "folders", nil, &fs); err != nil {
			return err
		}
		c.folders = map[string]bool{}
		for _, f := range fs {
			c.folders[f.Path] = true
		}
	}
	parts := strings.Split(path, " / ")
	for i := range parts {
		p := strings.Join(parts[:i+1], " / ")
		if c.folders[p] {
			continue
		}
		if err := c.do("POST", "folders", map[string]string{"path": p}, nil); err != nil {
			return fmt.Errorf("Ordner %q anlegen: %w", p, err)
		}
		c.folders[p] = true
	}
	return nil
}

// BulkImport legt neue Server an; was es schon gibt (Adresse, Port, Benutzer), wird übersprungen wie in Termix.
func (c *CentralTarget) BulkImport(payloads []map[string]any, overwrite bool, progress func(done, total int)) (termix.ImportResult, error) {
	var res termix.ImportResult
	have, err := c.ListHosts()
	if err != nil {
		return res, err
	}
	known := map[string]bool{}
	for _, h := range have {
		known[h.ImportKey()] = true
	}
	for i, p := range payloads {
		h := fromPayload(p)
		h.ID = 0
		switch {
		case known[h.ImportKey()]:
			res.Skipped++
		default:
			if err := c.ensureFolder(h.Folder); err != nil {
				res.Failed++
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", h.Name, err))
			} else if err := c.do("POST", "hosts", wire(h), nil); err != nil {
				res.Failed++
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", h.Name, err))
			} else {
				res.Success++
				known[h.ImportKey()] = true
			}
		}
		if progress != nil {
			progress(i+1, len(payloads))
		}
	}
	return res, nil
}

func (c *CentralTarget) UpdateHost(id int, payload map[string]any) error {
	h := fromPayload(payload)
	h.ID = id
	if err := c.ensureFolder(h.Folder); err != nil {
		return err
	}
	return c.do("PUT", fmt.Sprintf("hosts/%d", id), wire(h), nil)
}

func (c *CentralTarget) MoveHosts(ids []int, folder string) error {
	if err := c.ensureFolder(folder); err != nil {
		return err
	}
	for _, id := range ids {
		var m map[string]any
		if err := c.do("GET", fmt.Sprintf("hosts/%d", id), nil, &m); err != nil {
			return err
		}
		h := fromCentral(m)
		h.Folder = folder
		if err := c.do("PUT", fmt.Sprintf("hosts/%d", id), wire(h), nil); err != nil {
			return err
		}
	}
	return nil
}

func (c *CentralTarget) DeleteHost(id int) error {
	return c.do("DELETE", fmt.Sprintf("hosts/%d", id), nil, nil)
}

// Die Zentrale kennt weder gespeicherte Zugangsdaten noch Rollen: Sync-Hosts bleiben ohne Anmeldung,
// die Sichtbarkeit steuern die Gruppen der Zentrale.
func (c *CentralTarget) ListCredentials() ([]termix.Credential, error) { return nil, nil }
func (c *CentralTarget) ListRoles() ([]termix.Role, error)             { return nil, nil }
func (c *CentralTarget) ShareHostWithRole(hostID, roleID int) error    { return nil }
