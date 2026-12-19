package main

import (
	"errors"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/termix"
)

// ── Login profiles (Einstellungen → Anmeldeprofile) ───────────────

// GetLoginProfiles lists this user's login profiles; HasSecret says whether
// a password is saved (the password itself never goes to the UI).
func (a *App) GetLoginProfiles() ([]logins.Profile, error) {
	list, err := a.store.LoginProfiles()
	if err != nil {
		return nil, err
	}
	return logins.WithSecretFlags(list, a.store.Secrets), nil
}

// SaveLoginProfiles replaces the list (saved passwords that are no longer
// allowed are deleted).
func (a *App) SaveLoginProfiles(list []logins.Profile) ([]logins.Profile, error) {
	saved, err := a.store.SaveLoginProfiles(list)
	if err != nil {
		return nil, err
	}
	return logins.WithSecretFlags(saved, a.store.Secrets), nil
}

// SetLoginPassword saves (or with "" deletes) the password of a saved profile.
func (a *App) SetLoginPassword(name, password string) error {
	list, err := a.store.LoginProfiles()
	if err != nil {
		return err
	}
	if password == "" {
		p, ok := logins.Find(list, name)
		if !ok {
			return errors.New("Anmeldeprofil „" + name + "“ ist noch nicht gespeichert")
		}
		return a.store.Secrets.Delete(logins.SecretKey(p.Name))
	}
	return logins.Remember(list, name, password, a.store.Secrets)
}

// LoginPrompt tells the password prompt of a tab what to show.
type LoginPrompt struct {
	Profile     string `json:"profile"`     // profile the host asks for ("" = none)
	Found       bool   `json:"found"`       // this user has that profile
	CanRemember bool   `json:"canRemember"` // offer "Passwort merken"
	Hint        string `json:"hint"`
}

// LoginInfo is what the prompt for host id may offer.
func (a *App) LoginInfo(id int) LoginPrompt {
	h, err := a.cached(id)
	if err != nil {
		return LoginPrompt{}
	}
	name := logins.FromTags(h.Tags)
	if name == "" {
		return LoginPrompt{CanRemember: true} // no profile: remembering is allowed
	}
	r := a.resolveProfile(name, false)
	return LoginPrompt{Profile: r.Profile, Found: r.Found, CanRemember: r.CanRemember, Hint: r.Hint}
}

// resolveProfile resolves a profile name; withSecret=false reads no password.
func (a *App) resolveProfile(name string, withSecret bool) logins.Resolved {
	list, _ := a.store.LoginProfiles()
	var sec secrets.Store
	if withSecret {
		sec = a.store.Secrets
	}
	return logins.Resolve(list, name, sec)
}

// profileLogin is the login of a host that names a profile (ok=false: none).
func (a *App) profileLogin(h termix.Host) (termix.Login, logins.Resolved, bool) {
	name := logins.FromTags(h.Tags)
	if name == "" {
		return termix.Login{}, logins.Resolved{}, false
	}
	r := a.resolveProfile(name, true)
	user := r.User
	if user == "" {
		if h.ConnectionType == termix.RDP {
			user = firstNonEmpty(h.RDPUser, h.Username)
		} else {
			user = h.Username
		}
	}
	return termix.Login{User: user, Domain: r.Domain, Password: r.Password, Source: "profile"}, r, true
}

// needsPassword: connecting with this profile needs a password that is not there.
// Without a profile of that name the prompt comes once, until something is typed.
func needsPassword(r logins.Resolved, user, password string) bool {
	if password != "" {
		return false
	}
	if !r.Found {
		return user == ""
	}
	return r.Method != logins.MethodAgent && r.Password == ""
}

// rememberer saves a typed password after a successful login – only when the
// user asked for it and the profile allows it (without profile: per host).
func (a *App) rememberer(h termix.Host, proto, password string, remember bool) func() {
	if !remember || password == "" {
		return func() {}
	}
	return func() {
		if name := logins.FromTags(h.Tags); name != "" {
			list, _ := a.store.LoginProfiles()
			_ = logins.Remember(list, name, password, a.store.Secrets) // refused when not allowed
			return
		}
		_ = a.store.Secrets.Set(logins.HostSecretKey(h.ID, proto), password)
	}
}

// rememberedHostPassword is a password remembered for a host without profile.
func (a *App) rememberedHostPassword(h termix.Host, proto string) string {
	if logins.FromTags(h.Tags) != "" {
		return ""
	}
	pw, _ := a.store.Secrets.Get(logins.HostSecretKey(h.ID, proto))
	return pw
}

// profileHint names the profile in messages for jump hosts.
func profileHint(r logins.Resolved) string {
	if !r.Found {
		return "kein Anmeldeprofil „" + r.Profile + "“ – unter Einstellungen → Anmeldeprofile anlegen"
	}
	if r.Method == logins.MethodAgent {
		return "Profil „" + r.Profile + "“: SSH-Schlüssel im SSH-Agenten prüfen"
	}
	return "Profil „" + r.Profile + "“: Passwort ist nicht gespeichert – SSH-Schlüssel nutzen oder dasselbe Profil am Ziel-Host wählen"
}

func sameProfile(a, b string) bool { return a != "" && logins.Key(a) == logins.Key(b) }
