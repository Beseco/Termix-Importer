package main

import (
	"strings"

	"termix-explorer/internal/hostsource"
)

// ExportKeyStatus is what the settings page shows about the public key for signed export files.
type ExportKeyStatus struct {
	Fingerprint string `json:"fingerprint"` // of the key entered ("" if empty or invalid)
	Error       string `json:"error"`       // why the entered key is invalid
	// Admin: the key file only an administrator can write holds a key; it replaces the entered one.
	Admin            bool   `json:"admin"`
	AdminFile        string `json:"adminFile"`
	AdminFingerprint string `json:"adminFingerprint"`
}

// ExportKeyInfo checks a public key text and shows its fingerprint, so it can be compared with the
// one the Zentrale shows. Nothing is saved.
func (a *App) ExportKeyInfo(text string) (ExportKeyStatus, error) {
	if a.locked() {
		return ExportKeyStatus{}, errLocked
	}
	st := ExportKeyStatus{AdminFile: hostsource.AdminKeyFile}
	if keys, src, err := hostsource.ExportKeys(""); err == nil && src == "admin" && len(keys) > 0 {
		st.Admin = true
		fps := make([]string, len(keys))
		for i, k := range keys {
			fps[i] = hostsource.Fingerprint(k)
		}
		st.AdminFingerprint = strings.Join(fps, "\n")
	}
	if strings.TrimSpace(text) != "" {
		if k, err := hostsource.ParsePublicKey(text); err != nil {
			st.Error = err.Error()
		} else {
			st.Fingerprint = hostsource.Fingerprint(k)
		}
	}
	return st, nil
}
