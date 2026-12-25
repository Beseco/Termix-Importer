package main

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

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
	return a.profilesForUI(list), nil
}

// profilesForUI adds what is saved for each profile, never the secrets themselves.
func (a *App) profilesForUI(list []logins.Profile) []logins.Profile {
	return logins.WithKeyInfo(logins.WithSecretFlags(list, a.store.Secrets), a.store.Keys())
}

// SaveLoginProfiles replaces the list (saved passwords and keys that are no
// longer allowed are deleted).
func (a *App) SaveLoginProfiles(list []logins.Profile) ([]logins.Profile, error) {
	if a.locked() {
		return nil, errLocked
	}
	saved, err := a.store.SaveLoginProfiles(list)
	if err != nil {
		if saved != nil { // saved, but an old password or key could not be deleted
			return nil, errors.New("Die Profile sind gespeichert, aber: " + err.Error())
		}
		return nil, err
	}
	return a.profilesForUI(saved), nil
}

// SetLoginPassword saves (or with "" deletes) the password of a saved profile.
func (a *App) SetLoginPassword(name, password string) error {
	if a.locked() {
		return errLocked
	}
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

// PickLoginKeyFile asks for the file of an SSH key and returns its path ("" = cancelled).
func (a *App) PickLoginKeyFile() (string, error) {
	if a.locked() {
		return "", errLocked
	}
	dir := ""
	if home, err := os.UserHomeDir(); err == nil {
		if fi, err := os.Stat(filepath.Join(home, ".ssh")); err == nil && fi.IsDir() {
			dir = filepath.Join(home, ".ssh")
		}
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Privaten SSH-Schlüssel wählen", DefaultDirectory: dir,
		ShowHiddenFiles: true, Filters: []runtime.FileFilter{{DisplayName: "Alle Dateien (*.*)", Pattern: "*.*"}}})
}

// SetLoginKey checks an SSH key (pasted text, or else the file at path) and
// stores it for a saved profile, encrypted and on this PC only. No function
// gives the key back to the UI, it only learns type and fingerprint.
func (a *App) SetLoginKey(name, text, path, passphrase string) error {
	if a.locked() {
		return errLocked
	}
	if text == "" && path != "" {
		f, err := os.Open(path)
		if err != nil {
			return errors.New("Die Schlüsseldatei lässt sich nicht öffnen: " + err.Error())
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, logins.MaxKeySize+1))
		if err != nil {
			return errors.New("Die Schlüsseldatei lässt sich nicht lesen: " + err.Error())
		}
		text = string(b)
	}
	k, err := logins.CheckKey(text, passphrase)
	if err != nil {
		return err
	}
	return a.store.SaveLoginKey(name, k)
}

// DeleteLoginKey removes the stored SSH key of a profile.
func (a *App) DeleteLoginKey(name string) error {
	if a.locked() {
		return errLocked
	}
	return a.store.DeleteLoginKey(name)
}

// useStoredKey makes lg log in with the SSH key of profile r, if that is its
// method. A signature is worth nothing on another server, so unlike a saved
// password the key needs no confirmation per address.
func (a *App) useStoredKey(h termix.Host, r logins.Resolved, lg *termix.Login) {
	if r.Method != logins.MethodKey || h.ConnectionType != termix.SSH && h.ConnectionType != "" {
		return
	}
	lg.KeyOnly = true
	list, _ := a.store.LoginProfiles()
	p, ok := logins.Find(list, r.Profile)
	if !ok || !p.CanSaveKey() {
		return
	}
	k, _, err := a.store.Keys().Get(p.KeyID)
	if err != nil {
		log.Printf("Anmeldeprofil: gespeicherter SSH-Schlüssel nicht lesbar")
	}
	lg.Key, lg.KeyPassword = k.Key, k.Passphrase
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
	if r.Password != "" && !a.profileTrusted(h, name) {
		// Not confirmed for this address: never send the saved password unasked.
		r.Password = ""
		r.Hint = "Das gespeicherte Passwort des Profils „" + name + "“ wurde für diesen Host (" + h.IP + ") nicht freigegeben – bitte Passwort eingeben."
	}
	user := r.User
	if user == "" {
		if h.ConnectionType == termix.RDP {
			user = firstNonEmpty(h.RDPUser, h.Username)
		} else {
			user = h.Username
		}
	}
	lg := termix.Login{User: user, Domain: r.Domain, Password: r.Password, Source: "profile"}
	a.useStoredKey(h, r, &lg)
	return lg, r, true
}

// Confirmations of saved profile passwords, see logins.Trust. Refusals are only
// remembered briefly so one connect attempt does not ask several times.
var (
	trustDenyMu sync.Mutex
	trustDeny   = map[string]time.Time{}
	// askTrust asks the user; replaced in tests.
	askTrust = func(ctx context.Context, title, msg string) bool {
		res, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type: runtime.QuestionDialog, Title: title, Message: msg,
			Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No",
		})
		return err == nil && dialogYes(res)
	}
)

// dialogYes: Windows ignores the button texts of a question, always shows Yes/No
// in its own language and answers "Yes" or "No".
func dialogYes(answer string) bool { return answer == "Yes" }

// profileTrusted: may the saved password of profile name go to this host's
// address? Asks once per (Termix server, host, address, profile) and remembers a yes.
func (a *App) profileTrusted(h termix.Host, name string) bool {
	label := firstNonEmpty(h.Name, "Host "+strconv.Itoa(h.ID))
	weak := ""
	if h.ConnectionType == termix.VNC {
		weak = "Achtung, VNC: Das Passwort ist unterwegs nur schwach geschützt. Hier gehört ein eigenes VNC-Passwort hin, kein Kennwort eines Windows- oder Admin-Kontos.\n\n"
	}
	return a.confirmTrust(h, name, "Gespeichertes Passwort senden?",
		"Das Anmeldeprofil „"+name+"“ ist am Host „"+label+"“ (Adresse "+h.IP+") eingetragen. "+
			"Dieser Eintrag in Termix kann auch von anderen geändert worden sein.\n\n"+weak+
			"Soll dein gespeichertes Passwort dieses Profils an diese Adresse geschickt werden? "+
			"Die Frage kommt erneut, wenn sich die Adresse ändert.")
}

// typedTrusted: may the password typed for target also go to jump host j, which
// names the same profile? Same confirmation as for a saved password, because
// anyone who may edit the host in Termix can put a jump host in front of it.
func (a *App) typedTrusted(target, j termix.Host, name string) bool {
	label := firstNonEmpty(j.Name, "Host "+strconv.Itoa(j.ID))
	return a.confirmTrust(j, name, "Passwort auch an den Sprung-Host senden?",
		"Der Weg zu „"+target.Name+"“ führt über den Sprung-Host „"+label+"“ (Adresse "+j.IP+"). "+
			"Dort ist dasselbe Anmeldeprofil „"+name+"“ eingetragen. "+
			"Diese Einträge in Termix können auch von anderen geändert worden sein.\n\n"+
			"Soll das Passwort dieses Profils – auch das gerade eingetippte – an diese Adresse geschickt werden? "+
			"Die Frage kommt erneut, wenn sich die Adresse ändert.")
}

func (a *App) confirmTrust(h termix.Host, name, title, msg string) bool {
	s, _ := a.store.Settings()
	key := logins.TrustKey(serverID(s), h.ID, h.IP, name)
	if a.trust.Allowed(key) {
		return true
	}
	trustDenyMu.Lock()
	until, denied := trustDeny[key]
	trustDenyMu.Unlock()
	if denied && time.Now().Before(until) {
		return false
	}
	yes := false
	if a.ctx != nil {
		log.Printf("Anmeldeprofil: Rückfrage zu Host %d wartet auf Antwort", h.ID)
		a.status("", "Bitte die Rückfrage im eigenen Fenster beantworten …", 0)
		yes = askTrust(a.ctx, title, msg)
		log.Printf("Anmeldeprofil: Rückfrage zu Host %d beantwortet, erlaubt=%v", h.ID, yes)
		a.status("", "Verbinde …", 20*time.Second)
	}
	if !yes {
		trustDenyMu.Lock()
		trustDeny[key] = time.Now().Add(20 * time.Second)
		trustDenyMu.Unlock()
		return false
	}
	_ = a.trust.Allow(key)
	return true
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
	return !logins.IsKeyMethod(r.Method) && r.Password == ""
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
		st, _ := a.store.Settings()
		_ = a.hostVault().Remember(serverID(st), h.ID, proto, h.IP, h.Port, password)
	}
}

// hostVault: passwords remembered for hosts without profile (bound to server and address).
func (a *App) hostVault() *logins.HostVault { return a.vault }

// CountRememberedHostPasswords: how many host passwords are remembered without profile.
func (a *App) CountRememberedHostPasswords() int { return a.hostVault().Count() }

// ForgetRememberedHostPasswords removes all passwords remembered without profile.
func (a *App) ForgetRememberedHostPasswords() (int, error) {
	if a.locked() {
		return 0, errLocked
	}
	return a.hostVault().ForgetAll()
}

// rememberedHostPassword is a password remembered for a host without profile.
func (a *App) rememberedHostPassword(h termix.Host, proto string) string {
	if logins.FromTags(h.Tags) != "" {
		return ""
	}
	st, _ := a.store.Settings()
	return a.hostVault().Get(serverID(st), h.ID, proto, h.IP, h.Port)
}

// profileHint names the profile in messages for jump hosts.
func profileHint(r logins.Resolved) string {
	if !r.Found {
		return "kein Anmeldeprofil „" + r.Profile + "“ – unter Einstellungen → Anmeldeprofile anlegen"
	}
	if r.Method == logins.MethodAgent {
		return "Profil „" + r.Profile + "“: SSH-Schlüssel im SSH-Agenten prüfen"
	}
	if r.Method == logins.MethodKey {
		return "Profil „" + r.Profile + "“: gespeicherten SSH-Schlüssel und Benutzer prüfen"
	}
	return "Profil „" + r.Profile + "“: Passwort ist nicht gespeichert – SSH-Schlüssel nutzen oder dasselbe Profil am Ziel-Host wählen"
}

func sameProfile(a, b string) bool { return a != "" && logins.Key(a) == logins.Key(b) }
