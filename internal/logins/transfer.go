package logins

import (
	"encoding/json"
	"errors"

	"termix-explorer/internal/secrets"
)

// Keep an explicit allowlist independent of local profile fields.
type sharedProfile struct {
	Name      string `json:"name"`
	User      string `json:"user"`
	Domain    string `json:"domain"`
	Method    string `json:"method"`
	AllowSave bool   `json:"allowSave"`
}

func Export(selected []Profile) ([]byte, error) {
	list, err := Validate(selected)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("Bitte mindestens ein Profil auswählen")
	}
	var rows []sharedProfile
	for _, p := range list {
		rows = append(rows, sharedProfile{p.Name, p.User, p.Domain, p.Method, p.AllowSave})
	}
	return json.MarshalIndent(rows, "", "  ")
}

func Preview(data []byte) ([]Profile, error) {
	var rows []sharedProfile
	if json.Unmarshal(data, &rows) != nil || len(rows) == 0 {
		return nil, errors.New("Die Datei enthält keine gültige Profilliste")
	}
	var list []Profile
	for _, p := range rows {
		list = append(list, Profile{Name: p.Name, User: p.User, Domain: p.Domain, Method: p.Method, AllowSave: p.AllowSave})
	}
	return Validate(list)
}

// Import receives only selected rows, already renamed where requested.
// Validate the whole batch before clearing any name-bound credentials.
func Import(current, selected []Profile, replace []string, sec secrets.Store) ([]Profile, error) {
	incoming, err := Validate(selected)
	if err != nil {
		return nil, err
	}
	for i := range incoming {
		incoming[i].KeyID = "" // a key never comes with a file; replacing a profile drops the old key
	}
	merged := append([]Profile(nil), current...)
	allowed := map[string]bool{}
	for _, name := range replace {
		allowed[Key(name)] = true
	}
	indices := make(map[string]int, len(current))
	for i, p := range current {
		indices[Key(p.Name)] = i
	}
	for _, p := range incoming {
		key := Key(p.Name)
		if i, exists := indices[key]; exists {
			if !allowed[key] {
				return nil, errors.New("Profil bereits vorhanden: " + p.Name)
			}
			merged[i] = p
		} else {
			merged = append(merged, p)
		}
	}
	for _, p := range incoming {
		if err := sec.Delete(SecretKey(p.Name)); err != nil {
			return nil, errors.New("Altes Passwort konnte nicht entfernt werden: " + p.Name)
		}
	}
	return merged, nil
}
