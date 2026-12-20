// Package termix contains the Termix host model and the REST API client.
package termix

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"termix-explorer/internal/logins"
)

// Connection types supported by Termix.
const (
	SSH    = "ssh"
	RDP    = "rdp"
	VNC    = "vnc"
	Telnet = "telnet"
)

// Host is a Termix host as shown and edited in the explorer.
// Raw keeps the complete API object so updates never drop fields this app
// does not know about (jump hosts, SOCKS settings, plugin options, …).
type Host struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	IP             string   `json:"ip"`
	Port           int      `json:"port"`
	Username       string   `json:"username"`
	Folder         string   `json:"folder"`
	Tags           []string `json:"tags"`
	ConnectionType string   `json:"connectionType"`
	AuthType       string   `json:"authType"`
	CredentialID   int      `json:"credentialId"`
	Notes          string   `json:"notes"`
	Pin            bool     `json:"pin"`

	EnableSSH    bool `json:"enableSsh"`
	EnableRDP    bool `json:"enableRdp"`
	EnableVNC    bool `json:"enableVnc"`
	EnableTelnet bool `json:"enableTelnet"`
	SSHPort      int  `json:"sshPort"`
	RDPPort      int  `json:"rdpPort"`
	VNCPort      int  `json:"vncPort"`
	TelnetPort   int  `json:"telnetPort"`

	RDPUser       string `json:"rdpUser"`
	RDPDomain     string `json:"rdpDomain"`
	RDPIgnoreCert bool   `json:"rdpIgnoreCert"`

	// Login details (Termix 2.9+): use the credential's username unless overridden,
	// and per-protocol logins for RDP/VNC/… (no secrets, only what is configured).
	OverrideCredentialUsername bool                     `json:"overrideCredentialUsername"`
	ProtocolAuth               map[string]ProtocolLogin `json:"protocolAuth"`
	StatusCheckEnabled         bool                     `json:"statusCheckEnabled"`
	JumpHostIDs                []int                    `json:"jumpHostIds"`  // Termix jump hosts, closest to this PC first
	WebEndpoints               []WebEndpoint            `json:"webEndpoints"` // only when the plugin is enabled for the host

	Raw map[string]any `json:"-"`
}

// ProtocolLogin is Termix' summary of one protocol's login.
type ProtocolLogin struct {
	AuthType     string            `json:"authType"` // direct | credential | none
	CredentialID int               `json:"credentialId"`
	Username     string            `json:"username"`
	HasPassword  bool              `json:"hasPassword"`
	Fields       map[string]string `json:"fields"`
}

// Key used by Termix' bulk import to recognise an existing host.
func (h Host) ImportKey() string {
	return fmt.Sprintf("%s:%d:%s", h.IP, h.Port, h.Username)
}

// HostFromAPI converts a raw API object. Termix returns tags as array or
// comma string and booleans as bool or 0/1, so all access is lenient.
func HostFromAPI(m map[string]any) Host {
	h := Host{
		ID:             asInt(m["id"]),
		Name:           asString(m["name"]),
		IP:             asString(m["ip"]),
		Port:           asInt(m["port"]),
		Username:       asString(m["username"]),
		Folder:         asString(m["folder"]),
		Tags:           asTags(m["tags"]),
		ConnectionType: asString(m["connectionType"]),
		AuthType:       asString(m["authType"]),
		CredentialID:   asInt(m["credentialId"]),
		Notes:          asString(m["notes"]),
		Pin:            asBool(m["pin"]),
		EnableSSH:      asBool(m["enableSsh"]),
		EnableRDP:      asBool(m["enableRdp"]),
		EnableVNC:      asBool(m["enableVnc"]),
		EnableTelnet:   asBool(m["enableTelnet"]),
		SSHPort:        asInt(m["sshPort"]),
		RDPPort:        asInt(m["rdpPort"]),
		VNCPort:        asInt(m["vncPort"]),
		TelnetPort:     asInt(m["telnetPort"]),
		RDPUser:        asString(m["rdpUser"]),
		RDPDomain:      asString(m["rdpDomain"]),
		RDPIgnoreCert:  asBool(m["rdpIgnoreCert"]),
		Raw:            m,

		OverrideCredentialUsername: asBool(m["overrideCredentialUsername"]),
		StatusCheckEnabled:         m["statusCheckEnabled"] == nil || asBool(m["statusCheckEnabled"]),
		ProtocolAuth:               map[string]ProtocolLogin{},
	}
	h.JumpHostIDs = []int{}
	if jl, ok := m["jumpHosts"].([]any); ok {
		for _, j := range jl {
			if jm, ok := j.(map[string]any); ok && asInt(jm["hostId"]) > 0 {
				h.JumpHostIDs = append(h.JumpHostIDs, asInt(jm["hostId"]))
			}
		}
	}
	h.applyRemoteDesktop(m)
	if on, eps := webEndpointsFrom(m); on {
		h.WebEndpoints = eps
	} else {
		h.WebEndpoints = []WebEndpoint{}
	}
	if pa, ok := m["protocolAuth"].(map[string]any); ok {
		for proto, v := range pa {
			if l, ok := v.(map[string]any); ok {
				h.ProtocolAuth[proto] = ProtocolLogin{
					AuthType: asString(l["authType"]), CredentialID: asInt(l["credentialId"]),
					Username: asString(l["username"]), HasPassword: asBool(l["hasPassword"]),
					Fields: map[string]string{},
				}
				if f, ok := l["fields"].(map[string]any); ok {
					for k, v := range f {
						h.ProtocolAuth[proto].Fields[k] = asString(v)
					}
				}
			}
		}
	}
	if h.ConnectionType == "" {
		h.ConnectionType = SSH
	}
	if h.Name == "" {
		h.Name = h.IP
	}
	return h
}

// ImportPayload is the object sent to POST /host/bulk-import for a new host.
func (h Host) ImportPayload() map[string]any {
	p := map[string]any{
		"name":           h.Name,
		"ip":             h.IP,
		"port":           h.Port,
		"username":       h.Username,
		"authType":       orDefault(h.AuthType, "none"),
		"connectionType": orDefault(h.ConnectionType, SSH),
		"tags":           nonNil(h.Tags),
		"enableSsh":      h.EnableSSH,
		"enableRdp":      h.EnableRDP,
		"enableVnc":      h.EnableVNC,
		"enableTelnet":   h.EnableTelnet,
		"sshPort":        orInt(h.SSHPort, 22),
		"rdpPort":        orInt(h.RDPPort, 3389),
		"vncPort":        orInt(h.VNCPort, 5900),
		"telnetPort":     orInt(h.TelnetPort, 23),
		"rdpIgnoreCert":  h.RDPIgnoreCert,
	}
	setIf(p, "folder", h.Folder)
	setIf(p, "notes", h.Notes)
	setIf(p, "rdpUser", h.RDPUser)
	setIf(p, "rdpDomain", h.RDPDomain)
	if h.CredentialID > 0 {
		p["credentialId"] = h.CredentialID
	}
	return p
}

// secretKeys are never echoed back on update: Termix keeps stored secrets
// when they are absent, but would overwrite them with whatever we send.
var secretKeys = []string{
	"password", "key", "keyPassword", "sudoPassword", "socks5Password",
	"rdpPassword", "vncPassword", "telnetPassword", "autostartPassword",
}

// profileClearKeys are emptied when a login profile is chosen. Termix 26.12
// treats an empty "sudoPassword" as "remove" (checked against a real Termix).
// "autostartPassword" is a retired column there, the field no longer exists.
// "socks5Password" stays on purpose: it belongs to the proxy, not to the login
// at the host.
var profileClearKeys = []string{"password", "key", "keyPassword", "sudoPassword", "rdpPassword", "vncPassword", "telnetPassword"}

// UpdatePayload is the full object for PUT /host/db/host/:id — the original
// API object with this host's editable fields applied on top.
func (h Host) UpdatePayload() map[string]any {
	p := make(map[string]any, len(h.Raw)+16)
	for k, v := range h.Raw {
		p[k] = v
	}
	for _, k := range secretKeys {
		delete(p, k)
	}
	// Read-only summaries the list adds; absent means "keep" on update.
	for _, k := range []string{"protocolAuth", "authOverrides", "isShared", "permissionLevel", "pluginSettings"} {
		delete(p, k)
	}
	p["name"] = h.Name
	p["ip"] = h.IP
	p["port"] = h.Port
	p["username"] = h.Username
	p["folder"] = h.Folder
	p["tags"] = nonNil(h.Tags)
	p["connectionType"] = orDefault(h.ConnectionType, SSH)
	p["notes"] = h.Notes
	p["enableSsh"] = h.EnableSSH
	p["enableRdp"] = h.EnableRDP
	p["enableVnc"] = h.EnableVNC
	p["enableTelnet"] = h.EnableTelnet
	p["rdpUser"] = h.RDPUser
	p["rdpDomain"] = h.RDPDomain
	p["rdpIgnoreCert"] = h.RDPIgnoreCert
	if h.AuthType != "" {
		p["authType"] = h.AuthType
	}
	if h.CredentialID > 0 {
		p["credentialId"] = h.CredentialID
	}
	if h.SSHPort > 0 {
		p["sshPort"] = h.SSHPort
	}
	if h.RDPPort > 0 {
		p["rdpPort"] = h.RDPPort
	}
	return p
}

// Login modes of the host dialog ("Anmeldung").
const (
	AuthKeep       = ""           // leave the login as it is
	AuthNone       = "none"       // no login stored
	AuthPassword   = "password"   // password stored at the host in Termix
	AuthCredential = "credential" // a Termix credential
	AuthProfile    = "profile"    // a personal login profile (host tag, no secret in Termix)
)

// AuthEdit is the login part of a host edit. Secrets are write-only: an empty
// Password leaves the stored one unchanged; only ClearPassword removes it.
type AuthEdit struct {
	Mode          string `json:"mode"`
	Password      string `json:"password"`
	ClearPassword bool   `json:"clearPassword"`
	CredentialID  int    `json:"credentialId"`
	Profile       string `json:"profile"`
}

// AuthMode tells the dialog which login mode a host uses.
func (h Host) AuthMode() string {
	if logins.FromTags(h.Tags) != "" {
		return AuthProfile
	}
	switch h.AuthType {
	case "password", "credential":
		return h.AuthType
	}
	return AuthNone
}

// UpdatePayloadWithAuth is UpdatePayload with the login edit applied. The
// profile choice is the tag "anmeldung:<Name>" (Termix keeps tags on every
// save). Choosing a profile removes a password stored at the host, so a
// profile that forbids saved passwords never leaves one in Termix.
func (h Host) UpdatePayloadWithAuth(a AuthEdit) (map[string]any, error) {
	if a.Mode != AuthKeep {
		profile := ""
		if a.Mode == AuthProfile {
			profile = strings.TrimSpace(a.Profile)
			if profile == "" {
				return nil, errors.New("Bitte ein Anmeldeprofil auswählen")
			}
			if strings.Contains(profile, ",") {
				return nil, errors.New("Der Profilname darf kein Komma enthalten")
			}
		}
		h.Tags = logins.SetTag(h.Tags, profile)
	}
	p := h.UpdatePayload()
	switch a.Mode {
	case AuthKeep:
		return p, nil
	case AuthNone:
		p["authType"] = "none"
		p["credentialId"] = nil
		p["password"] = ""
		h.dropProtocolPasswords(p)
	case AuthProfile:
		p["authType"] = "none"
		p["credentialId"] = nil
		h.dropProtocolPasswords(p)
		h.dropProtocolCredentials(p)
		// Nothing secret may stay at the host: empty values overwrite, because
		// Termix keeps everything that is absent from the payload.
		for _, k := range profileClearKeys {
			p[k] = ""
		}
	case AuthPassword:
		p["authType"] = "password"
		p["credentialId"] = nil
		pk := protocolPasswordKey(h.ConnectionType)
		switch {
		case a.ClearPassword:
			p["password"] = ""
			// The stored passwords go in a first step (UpdateHostWithAuth),
			// which also drops the saved user names: put them back.
			if keep := h.keepProtocolLogins(); keep != nil {
				p["protocolAuth"] = keep
			}
		case a.Password != "" && pk != "":
			p[pk] = a.Password // Termix keeps a "password" of an RDP/VNC/Telnet host for good
		case a.Password != "":
			p["password"] = a.Password
		}
	case AuthCredential:
		p["authType"] = "credential"
		if a.CredentialID > 0 {
			p["credentialId"] = a.CredentialID
		} else {
			p["credentialId"] = nil // inherited from the folder / user defaults
		}
	default:
		return nil, errors.New("Unbekannte Anmeldeart: " + a.Mode)
	}
	return p, nil
}

// dropProtocolPasswords removes the saved logins of RDP/VNC/Telnet that hold a
// password. Termix (26.12) ignores an empty "rdpPassword" ("empty keeps the
// saved one"), so the only way to remove it is to set that protocol's login to
// authType "none" via protocolAuth, which also drops its saved user name. The
// login profile supplies the user at connect time.
func (h Host) dropProtocolPasswords(p map[string]any) {
	var drop map[string]any
	for proto, l := range h.ProtocolAuth {
		if l.HasPassword {
			if drop == nil {
				drop = map[string]any{}
			}
			drop[proto] = map[string]any{"authType": "none"}
		}
	}
	if drop != nil {
		p["protocolAuth"] = drop
	}
}

// dropProtocolCredentials unlinks RDP/VNC/Telnet logins that use a Termix
// credential, so a chosen login profile decides for every protocol (SSH
// already loses its credentialId). Protocols that are not mentioned stay as
// they are; a protocol already set to "none" by dropProtocolPasswords is kept.
func (h Host) dropProtocolCredentials(p map[string]any) {
	drop, _ := p["protocolAuth"].(map[string]any)
	for proto, l := range h.ProtocolAuth {
		if l.AuthType != "credential" {
			continue
		}
		if drop == nil {
			drop = map[string]any{}
		}
		drop[proto] = map[string]any{"authType": "none"}
	}
	if drop != nil {
		p["protocolAuth"] = drop
	}
}

// protocolPasswordKey is the host field that carries the password of a host
// whose main protocol is not SSH. Termix never lets the plain "password" of
// such a host be removed again (an empty value is ignored for good), and
// connects with the protocol's own login, so the secret belongs there.
func protocolPasswordKey(connectionType string) string {
	switch connectionType {
	case RDP:
		return "rdpPassword"
	case VNC:
		return "vncPassword"
	case Telnet:
		return "telnetPassword"
	}
	return ""
}

// keepProtocolLogins re-creates the logins of RDP/VNC/Telnet that had a saved
// password — without the password, but with user name and fields.
func (h Host) keepProtocolLogins() map[string]any {
	var keep map[string]any
	for proto, l := range h.ProtocolAuth {
		if !l.HasPassword || (l.AuthType != "direct" && l.AuthType != "") {
			continue
		}
		if keep == nil {
			keep = map[string]any{}
		}
		fields := map[string]any{}
		for k, v := range l.Fields {
			fields[k] = v
		}
		keep[proto] = map[string]any{"authType": "direct", "username": l.Username, "fields": fields}
	}
	return keep
}

// hasStoredSecret reports whether Termix holds a password or key at the host
// itself (unknown, e.g. on an older Termix, counts as yes).
func (h Host) hasStoredSecret() bool {
	known := false
	for _, k := range []string{"hasPassword", "hasKey", "hasKeyPassword"} {
		if v, ok := h.Raw[k]; ok {
			known = true
			if asBool(v) {
				return true
			}
		}
	}
	return !known
}

// clearFirstPayload is the update that has to come BEFORE the login edit when
// Termix would otherwise keep a secret that the edit means to remove:
//   - SSH host, "Passwort entfernen": with authType "password" an empty
//     password means "keep", so the host goes to authType "none" first.
//   - RDP/VNC/Telnet host, "Keine"/profile/"Passwort entfernen": Termix ignores
//     an empty password there. Only an SSH-type save wipes it, so the host
//     briefly becomes an SSH host; the second step sets everything right.
func (h Host) clearFirstPayload(a AuthEdit) (map[string]any, bool) {
	nonSSH := protocolPasswordKey(h.ConnectionType) != ""
	switch {
	case a.Mode == AuthPassword && a.ClearPassword:
	case nonSSH && (a.Mode == AuthNone || a.Mode == AuthProfile || a.Mode == AuthCredential):
	default:
		return nil, false
	}
	if !h.hasStoredSecret() && len(h.keepProtocolLogins()) == 0 {
		return nil, false
	}
	p, err := h.UpdatePayloadWithAuth(AuthEdit{Mode: AuthNone})
	if err != nil {
		return nil, false
	}
	if nonSSH {
		p["connectionType"] = SSH
	}
	return p, true
}

// CreatePayloadWithAuth is the object for POST /host/db/host (a new host),
// with the same login rules as UpdatePayloadWithAuth: a login profile is only
// the tag "anmeldung:<Name>" with authType "none", so no secret reaches
// Termix; a host password is sent only when one was typed.
func (h Host) CreatePayloadWithAuth(a AuthEdit) (map[string]any, error) {
	profile := ""
	if a.Mode == AuthProfile {
		profile = strings.TrimSpace(a.Profile)
		if profile == "" {
			return nil, errors.New("Bitte ein Anmeldeprofil auswählen")
		}
		if strings.Contains(profile, ",") {
			return nil, errors.New("Der Profilname darf kein Komma enthalten")
		}
	}
	h.Tags = logins.SetTag(h.Tags, profile)
	h.AuthType, h.CredentialID = "none", 0
	p := h.ImportPayload()
	p["folder"] = h.Folder // "" = no folder; Termix stores null
	switch a.Mode {
	case AuthKeep, AuthNone, AuthProfile:
		p["authType"] = "none"
	case AuthPassword:
		p["authType"] = "password"
		if a.Password != "" {
			if pk := protocolPasswordKey(h.ConnectionType); pk != "" {
				p[pk] = a.Password
			} else {
				p["password"] = a.Password
			}
		}
	case AuthCredential:
		p["authType"] = "credential"
		if a.CredentialID > 0 {
			p["credentialId"] = a.CredentialID
		}
	default:
		return nil, errors.New("Unbekannte Anmeldeart: " + a.Mode)
	}
	return p, nil
}

// remoteDesktopPlugin is the id of Termix' Remote Desktop plugin. Since the
// plugin split (26.11) the switches "RDP/VNC/Telnet enabled", their ports and
// "ignore certificate" are no longer host columns: the list reports them under
// pluginSettings["remote-desktop"], and a host is only openable by RDP when
// enableRdp is set there (connectionType alone is not enough).
const remoteDesktopPlugin = "remote-desktop"

// applyRemoteDesktop reads the Remote Desktop plugin's settings of a host from
// the API object (older Termix versions have them at the top level).
func (h *Host) applyRemoteDesktop(m map[string]any) {
	ps, _ := m["pluginSettings"].(map[string]any)
	rd, _ := ps[remoteDesktopPlugin].(map[string]any)
	if rd == nil {
		return
	}
	h.EnableRDP, h.EnableVNC, h.EnableTelnet = asBool(rd["enableRdp"]), asBool(rd["enableVnc"]), asBool(rd["enableTelnet"])
	h.RDPPort, h.VNCPort, h.TelnetPort = asInt(rd["rdpPort"]), asInt(rd["vncPort"]), asInt(rd["telnetPort"])
	h.RDPIgnoreCert = asBool(rd["rdpIgnoreCert"])
}

// remoteDesktopSettings is the body for PUT /plugins/remote-desktop/settings/host/:id
// taken from a host payload; ok is false when the host has nothing to do with
// remote desktop (an SSH host without these switches).
func remoteDesktopSettings(payload map[string]any) (map[string]any, bool) {
	on := asBool(payload["enableRdp"]) || asBool(payload["enableVnc"]) || asBool(payload["enableTelnet"])
	if ct := asString(payload["connectionType"]); ct == RDP || ct == VNC || ct == Telnet {
		on = true
	}
	if !on {
		return nil, false
	}
	body := map[string]any{
		"enableRdp":    asBool(payload["enableRdp"]),
		"enableVnc":    asBool(payload["enableVnc"]),
		"enableTelnet": asBool(payload["enableTelnet"]),
	}
	switch asString(payload["connectionType"]) {
	case RDP:
		body["enableRdp"] = true
	case VNC:
		body["enableVnc"] = true
	case Telnet:
		body["enableTelnet"] = true
	}
	for _, k := range []string{"rdpPort", "vncPort", "telnetPort"} {
		if n := asInt(payload[k]); n > 0 {
			body[k] = n
		}
	}
	if _, ok := payload["rdpIgnoreCert"]; ok {
		body["rdpIgnoreCert"] = asBool(payload["rdpIgnoreCert"])
	}
	return body, true
}

// ── lenient conversions ───────────────────────────────────────────

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func asInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	}
	return 0
}

func asBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t == "true" || t == "1"
	}
	return false
}

func asTags(v any) []string {
	var out []string
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if s := strings.TrimSpace(asString(x)); s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, s := range strings.Split(t, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return nonNil(out)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func orInt(n, d int) int {
	if n == 0 {
		return d
	}
	return n
}

func setIf(m map[string]any, k, v string) {
	if v != "" {
		m[k] = v
	}
}
