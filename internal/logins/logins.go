// Package logins holds the personal login profiles ("Standard", "Tier 3", …).
//
// A host only names a profile – as the Termix tag "anmeldung:<Name>", which
// Termix keeps on every save and which all colleagues see. Each Explorer then
// uses ITS OWN profile of that name: user name and domain from the local
// profile list (per Windows user), the password – only if the profile allows
// saving it – from the Windows Credential Manager. Passwords never go to Termix.
package logins

import (
	"errors"
	"strconv"
	"strings"

	"termix-explorer/internal/secrets"
)

// Methods of a profile.
const (
	MethodPassword = "password" // password, saved in Windows if allowed, else asked
	MethodAgent    = "agent"    // SSH key via the SSH agent (Windows OpenSSH or Bitwarden)
	MethodKey      = "key"      // SSH key stored in Raxoon (KeyStore), only on this PC
	MethodAsk      = "ask"      // ask for the password every time
)

// TagPrefix marks the profile choice in a host's Termix tags.
const TagPrefix = "anmeldung:"

// Profile is one personal login profile.
type Profile struct {
	Name      string `json:"name"`
	User      string `json:"user"`
	Domain    string `json:"domain"`    // RDP only (optional)
	Method    string `json:"method"`    // password | agent | key | ask
	AllowSave bool   `json:"allowSave"` // password (Windows Credential Manager) or key (KeyStore) may be saved
	HasSecret bool   `json:"hasSecret"` // filled in for the UI: a password or key is saved

	KeyID          string `json:"keyId,omitempty"`          // name of the key file, no secret; stays when the profile is renamed
	KeyType        string `json:"keyType,omitempty"`        // filled in for the UI
	KeyFingerprint string `json:"keyFingerprint,omitempty"` // filled in for the UI
}

// CanSave reports whether a password of this profile may be stored anywhere.
func (p Profile) CanSave() bool {
	return p.AllowSave && p.Method != MethodAsk && !IsKeyMethod(p.Method)
}

// CanSaveKey reports whether an SSH key of this profile may be stored.
func (p Profile) CanSaveKey() bool { return p.AllowSave && p.Method == MethodKey }

// IsKeyMethod: the profile logs in with an SSH key, no password is involved.
// Such a profile works for SSH only.
func IsKeyMethod(method string) bool { return method == MethodAgent || method == MethodKey }

// Key normalises a profile name for comparisons (case and spaces ignored).
func Key(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// SecretKey is the Credential Manager key of a profile's password.
func SecretKey(name string) string { return "login/" + Key(name) }

// HostSecretKey is the key of a password remembered for a host without profile.
func HostSecretKey(hostID int, proto string) string {
	if proto == "" {
		proto = "ssh"
	}
	return "hostlogin/" + proto + "/" + strconv.Itoa(hostID)
}

// IsTag reports whether a host tag names a login profile.
func IsTag(tag string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(tag)), TagPrefix)
}

// Tag is the host tag for a profile.
func Tag(name string) string { return TagPrefix + strings.TrimSpace(name) }

// FromTags returns the profile name a host names ("" = none; the first one wins).
func FromTags(tags []string) string {
	for _, t := range tags {
		if IsTag(t) {
			if n := strings.TrimSpace(strings.TrimSpace(t)[len(TagPrefix):]); n != "" {
				return n
			}
		}
	}
	return ""
}

// SetTag replaces every profile tag by the one for name ("" = remove); other tags keep their order.
func SetTag(tags []string, name string) []string {
	out := []string{}
	for _, t := range tags {
		if !IsTag(t) {
			out = append(out, t)
		}
	}
	if strings.TrimSpace(name) != "" {
		out = append(out, Tag(name))
	}
	return out
}

// Find looks a profile up by name.
func Find(list []Profile, name string) (Profile, bool) {
	k := Key(name)
	if k == "" {
		return Profile{}, false
	}
	for _, p := range list {
		if Key(p.Name) == k {
			return p, true
		}
	}
	return Profile{}, false
}

// Validate checks a profile list before it is saved and normalises it.
func Validate(list []Profile) ([]Profile, error) {
	seen, ids := map[string]bool{}, map[string]bool{}
	out := make([]Profile, 0, len(list))
	for _, p := range list {
		p.Name = strings.Join(strings.Fields(p.Name), " ")
		p.User = strings.TrimSpace(p.User)
		p.Domain = strings.TrimSpace(p.Domain)
		if p.Name == "" {
			return nil, errors.New("Jedes Anmeldeprofil braucht einen Namen")
		}
		if strings.ContainsAny(p.Name, ",") {
			return nil, errors.New("Der Profilname „" + p.Name + "“ darf kein Komma enthalten (Termix trennt Tags mit Kommas)")
		}
		if seen[Key(p.Name)] {
			return nil, errors.New("Das Anmeldeprofil „" + p.Name + "“ gibt es doppelt")
		}
		seen[Key(p.Name)] = true
		switch p.Method {
		case MethodPassword, MethodAgent, MethodKey, MethodAsk:
		case "":
			p.Method = MethodPassword
		default:
			return nil, errors.New("Unbekannte Anmeldeart: " + p.Method)
		}
		if p.Method != MethodPassword && p.Method != MethodKey {
			p.AllowSave = false
		}
		// Two profiles never share a key, and one without key has no ID.
		if !p.CanSaveKey() || !keyID.MatchString(p.KeyID) || ids[p.KeyID] {
			p.KeyID = ""
		}
		ids[p.KeyID] = true
		p.HasSecret, p.KeyType, p.KeyFingerprint = false, "", ""
		out = append(out, p)
	}
	return out, nil
}

// Resolved is the login a profile yields for one connection.
type Resolved struct {
	Profile     string // the name the host asks for
	Found       bool   // this user has a profile of that name
	User        string
	Domain      string
	Password    string // saved password ("" = none or not allowed)
	Method      string
	CanRemember bool   // the prompt may offer "Passwort merken"
	NeedsPrompt bool   // a password must be asked before connecting
	Hint        string // shown in the prompt
}

// Resolve finds the login for a host that names profile name. Saved passwords
// are read only when the profile allows them; otherwise nothing is read.
func Resolve(list []Profile, name string, sec secrets.Store) Resolved {
	r := Resolved{Profile: strings.TrimSpace(name)}
	p, ok := Find(list, name)
	if !ok {
		r.NeedsPrompt = true
		r.Hint = "Sie haben kein Anmeldeprofil „" + r.Profile + "“. Benutzer und Passwort bitte hier eingeben – " +
			"dauerhaft geht es mit einem gleichnamigen Profil unter Einstellungen → Anmeldeprofile."
		return r
	}
	r.Found, r.User, r.Domain, r.Method = true, p.User, p.Domain, p.Method
	r.CanRemember = p.CanSave()
	switch p.Method {
	case MethodAgent:
		r.Hint = "Anmeldung mit SSH-Schlüssel über den SSH-Agenten (Profil „" + p.Name + "“)."
	case MethodKey:
		r.Hint = "Anmeldung mit dem in Raxoon gespeicherten SSH-Schlüssel (Profil „" + p.Name + "“)."
	case MethodAsk:
		r.NeedsPrompt = true
		r.Hint = "Profil „" + p.Name + "“: Das Passwort wird bei jeder Verbindung abgefragt und nicht gespeichert."
	default:
		if p.CanSave() && sec != nil {
			r.Password, _ = sec.Get(SecretKey(p.Name))
		}
		if r.Password == "" {
			r.NeedsPrompt = true
			if p.CanSave() {
				r.Hint = "Profil „" + p.Name + "“: Noch kein Passwort gespeichert."
			} else {
				r.Hint = "Profil „" + p.Name + "“: Das Passwort darf nicht gespeichert werden und wird bei jeder Verbindung abgefragt."
			}
		}
	}
	if r.User == "" {
		r.NeedsPrompt = true
	}
	return r
}

// ErrNotAllowed: the profile forbids saving its password.
var ErrNotAllowed = errors.New("Für dieses Anmeldeprofil dürfen keine Passwörter gespeichert werden")

// Remember saves a typed password for the profile – only if it is allowed.
func Remember(list []Profile, name, password string, sec secrets.Store) error {
	p, ok := Find(list, name)
	if !ok {
		return errors.New("Anmeldeprofil „" + name + "“ nicht gefunden")
	}
	if !p.CanSave() {
		return ErrNotAllowed
	}
	return secrets.Put(sec, SecretKey(p.Name), password)
}

// Cleanup deletes saved passwords that are no longer allowed: of profiles
// that forbid saving and of profiles removed from the list (old names).
// A failed delete is reported (the first error), the rest is still tried.
func Cleanup(old, now []Profile, sec secrets.Store) error {
	var first error
	del := func(name string) {
		if err := sec.Delete(SecretKey(name)); err != nil && first == nil {
			first = errors.New("Gespeichertes Passwort von „" + name + "“ ließ sich nicht aus dem Windows-Speicher löschen: " + err.Error())
		}
	}
	for _, p := range now {
		if !p.CanSave() {
			del(p.Name)
		}
	}
	for _, p := range old {
		if _, ok := Find(now, p.Name); !ok {
			del(p.Name)
		}
	}
	return first
}

// WithSecretFlags fills HasSecret for the UI (the passwords themselves stay out).
func WithSecretFlags(list []Profile, sec secrets.Store) []Profile {
	out := make([]Profile, len(list))
	for i, p := range list {
		if p.CanSave() && sec != nil {
			v, _ := sec.Get(SecretKey(p.Name))
			p.HasSecret = v != ""
		}
		out[i] = p
	}
	return out
}
