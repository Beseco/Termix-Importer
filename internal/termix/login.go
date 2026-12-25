package termix

import "strings"

// Login is what a client needs to connect to a host, as configured in Termix.
type Login struct {
	User        string `json:"user"`
	Password    string `json:"-"`
	Key         string `json:"-"` // private key (PEM/OpenSSH)
	KeyPassword string `json:"-"`
	Domain      string `json:"domain"`
	KeyOnly     bool   `json:"-"`      // log in with the SSH key stored in Raxoon, never ask the agent (Key "" = none stored)
	Source      string `json:"source"` // shared | credential | host | none
}

// ResolveLogin returns the SSH login (protocol "" or "ssh") or the login of
// another protocol ("rdp", "vnc", …) the way Termix itself would connect:
//   - shared hosts: Termix' local-connection-auth (username + secrets)
//   - "credential": the credential's username unless "override" is set; an
//     unset credential is inherited from the folder or user defaults
//   - secrets via GET /host/db/host/:id/password, which resolves credentials
func (c *Client) ResolveLogin(h Host, protocol string) Login {
	if protocol == "" || protocol == SSH {
		return c.sshLogin(h)
	}
	return c.protocolLogin(h, protocol)
}

func (c *Client) sshLogin(h Host) Login {
	if la, err := c.LocalConnectionAuth(h.ID); err == nil && (la.Password != "" || la.Key != "" || la.Username != "") {
		return Login{User: or(la.Username, h.Username), Password: la.Password, Key: la.Key, KeyPassword: la.KeyPassword, Source: "shared"}
	}
	l := Login{User: h.Username, Source: "host"}
	credID := 0
	if h.AuthType == "credential" {
		credID = h.CredentialID
		if credID == 0 {
			credID, _ = c.InheritedCredential(h.ID)
		}
		l.Source = "credential"
	}
	var cred CredentialSecret
	if credID > 0 {
		cred, _ = c.CredentialSecret(credID)
		if !h.OverrideCredentialUsername && cred.Username != "" {
			l.User = cred.Username
		}
	}
	if h.AuthType == "none" {
		l.Source = "none"
		return l
	}
	l.Password, _ = c.HostSecret(h.ID, "password", "")
	l.Key, _ = c.HostSecret(h.ID, "key", "")
	if l.Key != "" {
		l.KeyPassword, _ = c.HostSecret(h.ID, "keyPassword", "")
	}
	if l.Password == "" && l.Key == "" && cred.Password != "" { // older Termix without the password endpoint
		l.Password = cred.Password
	}
	return l
}

func (c *Client) protocolLogin(h Host, protocol string) Login {
	pl, configured := h.ProtocolAuth[protocol]
	l := Login{Source: "host"}
	switch protocol {
	case RDP:
		l.User, l.Domain = h.RDPUser, h.RDPDomain
	}
	if configured {
		if pl.Username != "" {
			l.User = pl.Username
		}
		if d := pl.Fields["domain"]; d != "" {
			l.Domain = d
		}
		switch pl.AuthType {
		case "none":
			l.Source = "none"
			return l
		case "credential":
			l.Source = "credential"
			if pl.CredentialID > 0 {
				if cs, err := c.CredentialSecret(pl.CredentialID); err == nil {
					if cs.Username != "" {
						l.User = cs.Username
					}
					l.Password = cs.Password
				}
			}
		}
	}
	if l.Password == "" {
		pw, err := c.HostSecret(h.ID, "", protocol)
		if err == nil {
			l.Password = pw
		}
	}
	if l.Password == "" && l.Source == "host" && h.AuthType == "password" && protocolPasswordKey(h.ConnectionType) == protocol+"Password" {
		// hosts saved by older Explorer versions kept the password at the host itself
		l.Password, _ = c.HostSecret(h.ID, "password", "")
	}
	if l.User == "" {
		l.User = h.Username
	}
	// "DOMAIN\user" typed into the username wins over a separate domain.
	if strings.ContainsAny(l.User, `\@`) {
		l.Domain = ""
	}
	return l
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
