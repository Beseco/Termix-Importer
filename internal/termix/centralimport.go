package termix

import (
	"encoding/json"
	"strings"
)

// Aufbereiten der Termix-Daten für die Übernahme in die Zentrale (Raxoon → admin/import/…).
// Geheimnisse verlassen den PC nie: Host hat keine Felder für Passwörter oder Schlüssel (Raw wird nicht
// serialisiert), und hier werden zusätzlich Termix-Verweise auf Zugangsdaten (Nummern) und alle
// Anmeldefelder der Protokolle entfernt, die nicht eindeutig harmlos sind.

// harmlessLoginFields sind die einzigen Protokoll-Anmeldefelder, die mitgeschickt werden.
var harmlessLoginFields = map[string]bool{"domain": true, "security": true, "port": true}

// CentralImportBody macht aus Hosts und Ordnern den JSON-Text für die Zentrale.
func CentralImportBody(hosts []Host, folders []string) ([]byte, error) {
	out := make([]Host, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, h.withoutSecrets())
	}
	if folders == nil {
		folders = []string{}
	}
	return json.Marshal(map[string]any{"hosts": out, "folders": folders})
}

func (h Host) withoutSecrets() Host {
	h.CredentialID = 0
	h.Raw = nil
	pa := map[string]ProtocolLogin{}
	for proto, l := range h.ProtocolAuth {
		f := map[string]string{}
		for k, v := range l.Fields {
			if harmlessLoginFields[strings.ToLower(k)] {
				f[k] = v
			}
		}
		pa[proto] = ProtocolLogin{AuthType: l.AuthType, Username: l.Username, Fields: f}
	}
	h.ProtocolAuth = pa
	return h
}

// ReadForCentralImport liest alle Server und Ordner aus Termix und liefert den Text für die Zentrale.
func (c *Client) ReadForCentralImport() ([]byte, error) {
	hosts, err := c.ListHosts()
	if err != nil {
		return nil, err
	}
	folders, err := c.ListFolders()
	if err != nil {
		folders = nil // ältere Termix-Versionen: Ordner ergeben sich aus den Servern
	}
	return CentralImportBody(hosts, folders)
}
