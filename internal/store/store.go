// Package store persists settings, sync profiles, sync state and run
// history under %APPDATA%\TermixExplorer. Secrets live in the secrets store.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"termix-explorer/internal/dpapi"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/termix"
)

// Settings are the global app settings.
type Settings struct {
	TermixURL        string   `json:"termixUrl"`
	APIKey           string   `json:"apiKey,omitempty"` // kept in the secret store
	VerifySSL        bool     `json:"verifySsl"`
	SSHUser          string   `json:"sshUser"`
	RDPUser          string   `json:"rdpUser"`
	RDPDomain        string   `json:"rdpDomain"`
	CredentialName   string   `json:"credentialName"`
	ShareRoles       []string `json:"shareRoles"`
	Theme            string   `json:"theme"`            // system | light | dark
	SSHTerminal      string   `json:"sshTerminal"`      // auto | wt | powershell | cmd
	RDPFullscreen    bool     `json:"rdpFullscreen"`    // external mstsc: full screen instead of a window
	ExternalSessions bool     `json:"externalSessions"` // open SSH/RDP in external windows instead of tabs
	LocalStatusCheck bool     `json:"localStatusCheck"` // TCP check from this PC for hosts Termix does not monitor
	AppLock          bool     `json:"appLock"`          // lock at start, on Windows lock and when idle
	AutoLockMinutes  int      `json:"autoLockMinutes"`  // 0 = only at start and on Windows lock
	UpdateCheck      bool     `json:"updateCheck"`      // look for new versions at start (git.lrafs.net, GitHub)
	ImportLocal      bool     `json:"importLocal,omitempty"`
	HostSource       string   `json:"hostSource"`    // termix | central (Zentrale) | file (host file, Termix is not used) | export (signed export file, read only)
	CentralURL       string   `json:"centralUrl"`    // https address of the Zentrale (HostSource "central")
	CentralPin       string   `json:"centralPin"`    // confirmed certificate fingerprint (hex); only set by App.TrustCentral
	HostFile         string   `json:"hostFile"`      // path of the host file for HostSource "file" / the export file for "export"
	ExportKey        string   `json:"exportKey"`     // public key of the Zentrale for signed export files (HostSource "export"), no secret
	OnlyReachable    bool     `json:"onlyReachable"` // host list: check every host from this PC, hide unreachable ones
	Tier             string   `json:"tier"`          // host list: only hosts with this tier tag ("" = all)
}

// SourceConfig holds the settings of every source type; each type uses a subset.
type SourceConfig struct {
	Host         string `json:"host"`
	Port         int    `json:"port"`
	User         string `json:"user"`
	Password     string `json:"password,omitempty"` // secret
	TokenName    string `json:"tokenName"`
	TokenValue   string `json:"tokenValue,omitempty"` // secret
	VerifySSL    bool   `json:"verifySsl"`
	IncludeOff   bool   `json:"includeOff"`
	FolderFilter string `json:"folderFilter"`
	NodeFilter   string `json:"nodeFilter"`
	FilePath     string `json:"filePath"`
	Delimiter    string `json:"delimiter"`
	IncludeRDP   bool   `json:"includeRdp"`
	IncludeSSH   bool   `json:"includeSsh"`
	IncludeVNC   bool   `json:"includeVnc"`
	ResolveDNS   bool   `json:"resolveDns"`
	Subnet       string `json:"subnet"`
	ScanPorts    string `json:"scanPorts"`
	NmapPath     string `json:"nmapPath"`
}

// Profile is a saved sync source with its rules.
type Profile struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	SourceType     string            `json:"sourceType"` // vmware | proxmox | rdm | csv | netscan
	Source         SourceConfig      `json:"source"`
	FolderMapping  map[string]string `json:"folderMapping"` // source folder → Termix folder
	DefaultFolder  string            `json:"defaultFolder"` // for unmapped devices; "" keeps source folder
	CredLinux      string            `json:"credLinux"`
	CredWindows    string            `json:"credWindows"`  // legacy (v1), not applied
	CredByFolder   map[string]string `json:"credByFolder"` // Termix folder → credential name
	Tags           []string          `json:"tags"`
	ShareRoles     []string          `json:"shareRoles"`
	OrphanPolicy   string            `json:"orphanPolicy"`   // keep | mark | delete
	FolderOnCreate bool              `json:"folderOnCreate"` // set the folder only when creating a host
	LoginProfile   string            `json:"loginProfile"`   // login profile for new hosts ("" = none), as host tag
	// ProfileByFolder: target folder → login profile for new hosts there, overrides LoginProfile.
	ProfileByFolder map[string]string `json:"profileByFolder"`
	LastRun         string            `json:"lastRun"`
}

// RunRecord is one entry of the sync history.
type RunRecord struct {
	Time     string   `json:"time"`
	Profile  string   `json:"profile"`
	DryRun   bool     `json:"dryRun"`
	Trigger  string   `json:"trigger"` // ui | cli
	Created  int      `json:"created"`
	Updated  int      `json:"updated"`
	Deleted  int      `json:"deleted"`
	Marked   int      `json:"marked"` // orphans tagged instead of deleted
	Shared   int      `json:"shared"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors"`
	Duration string   `json:"duration"`
}

// Store is the file-backed persistence layer.
type Store struct {
	Dir     string
	Secrets secrets.Store
	mu      sync.Mutex
}

// DataDirName is the folder name below %APPDATA% (before the rename: TermixExplorer).
const DataDirName = "Raxoon"
const legacyDataDirName = "TermixExplorer"

// Env reads a setting from the environment: RAXOON_<name>, else (old name)
// TERMIX_EXPLORER_<name>.
func Env(name string) string {
	if v := os.Getenv("RAXOON_" + name); v != "" {
		return v
	}
	return os.Getenv("TERMIX_EXPLORER_" + name)
}

// Open uses %APPDATA%\Raxoon; on the first start it takes over the data of
// %APPDATA%\TermixExplorer (see MigrateLegacy) and migrates v1 data.
func Open() (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	s := &Store{Dir: filepath.Join(base, DataDirName), Secrets: secrets.Default}
	// RAXOON_HOME (old: TERMIX_EXPLORER_HOME): separate data directory and secret
	// namespace, e.g. for tests or a second Termix instance. No migration there.
	custom := Env("HOME")
	if custom != "" {
		if abs, err := filepath.Abs(custom); err == nil {
			custom = abs // also normalises / vs \
		}
		s.Dir = custom
		secrets.UseNamespace(strings.ToLower(custom))
	}
	_, existed := os.Stat(s.Dir)
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return nil, err
	}
	if custom == "" {
		if existed != nil {
			s.MigrateLegacy(filepath.Join(base, legacyDataDirName), filepath.Join(base, legacyDataDirName+".exe"))
		}
		if home, err := os.UserHomeDir(); err == nil {
			s.MigrateV1(home)
		}
	}
	return s, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.Dir, name) }

func (s *Store) readJSON(name string, v any) error {
	b, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (s *Store) writeJSON(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path(name + ".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(name))
}

// ── Settings ──────────────────────────────────────────────────────

func defaultSettings() Settings {
	return Settings{VerifySSL: false, SSHUser: "root", RDPUser: "Administrator", Theme: "system", SSHTerminal: "auto", LocalStatusCheck: true, AppLock: true, AutoLockMinutes: 15, UpdateCheck: true, HostSource: "termix", ShareRoles: []string{}}
}

func (s *Store) Settings() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := defaultSettings()
	if err := s.readJSON("settings.json", &st); err != nil {
		return st, err
	}
	key, err := s.Secrets.Get("api_key")
	if err != nil {
		return st, err
	}
	st.APIKey = key
	// Die Richtlinie der Zentrale gilt bei jedem Lesen – eine geänderte settings.json hebelt sie nicht aus.
	st = ApplyPolicy(st, s.policyLocked())
	if st.ShareRoles == nil {
		st.ShareRoles = []string{}
	}
	if st.HostSource == "" {
		st.HostSource = "termix"
	}
	return st, nil
}

func (s *Store) SaveSettings(st Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := secrets.Put(s.Secrets, "api_key", strings.TrimSpace(st.APIKey)); err != nil {
		return err
	}
	st.APIKey = ""
	st = ApplyPolicy(st, s.policyLocked())
	return s.writeJSON("settings.json", st)
}

// ── Profiles ──────────────────────────────────────────────────────

func secretKey(profileID, field string) string { return "profile/" + profileID + "/" + field }

// NormalizeCredFolders converts the folder names of credential rules to today's
// notation (older versions stored "Server\Linux" for "Server / Linux"). Two
// rules for the same folder with different credentials are an error: guessing
// could send the wrong password to a host.
func NormalizeCredFolders(rules map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(rules))
	names := make([]string, 0, len(rules))
	for f := range rules {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, f := range names {
		cred := rules[f]
		if cred == "" {
			continue
		}
		n := termix.JoinFolder(f)
		if old, ok := out[n]; ok && old != cred {
			return nil, fmt.Errorf("Für den Ordner „%s“ sind zwei verschiedene Zugangsdaten hinterlegt („%s“ und „%s“) – bitte im Sync-Profil unter „Ordner-Zuordnung“ eine auswählen und speichern", n, old, cred)
		}
		out[n] = cred
	}
	return out, nil
}

// normalizeProfileFolders writes the folders of login profile rules in today's notation and
// drops empty rules. The exact notation wins over an old spelling of the same folder.
func normalizeProfileFolders(rules map[string]string) map[string]string {
	out := make(map[string]string, len(rules))
	for f, name := range rules {
		name, n := strings.TrimSpace(name), termix.JoinFolder(f)
		if _, exact := rules[n]; name == "" || n == "" || exact && n != f {
			continue
		}
		out[n] = name
	}
	return out
}

func normalizeProfile(p *Profile) {
	// Contradicting rules stay as they are: the Sync page offers the choice and
	// the sync refuses to run until it is made.
	if c, err := NormalizeCredFolders(p.CredByFolder); err == nil {
		p.CredByFolder = c
	}
	p.ProfileByFolder = normalizeProfileFolders(p.ProfileByFolder)
	if p.FolderMapping == nil {
		p.FolderMapping = map[string]string{}
	}
	if p.Tags == nil {
		p.Tags = []string{}
	}
	if p.ShareRoles == nil {
		p.ShareRoles = []string{}
	}
	if p.OrphanPolicy == "" {
		p.OrphanPolicy = "keep"
	}
}

func (s *Store) Profiles() ([]Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ps []Profile
	if err := s.readJSON("profiles.json", &ps); err != nil {
		return nil, err
	}
	for i := range ps {
		normalizeProfile(&ps[i])
		ps[i].Source.Password, _ = s.Secrets.Get(secretKey(ps[i].ID, "password"))
		ps[i].Source.TokenValue, _ = s.Secrets.Get(secretKey(ps[i].ID, "token"))
	}
	sort.SliceStable(ps, func(i, j int) bool { return strings.ToLower(ps[i].Name) < strings.ToLower(ps[j].Name) })
	if ps == nil {
		ps = []Profile{}
	}
	return ps, nil
}

func (s *Store) Profile(id string) (Profile, error) {
	ps, err := s.Profiles()
	if err != nil {
		return Profile{}, err
	}
	for _, p := range ps {
		if p.ID == id || strings.EqualFold(p.Name, id) {
			return p, nil
		}
	}
	return Profile{}, errors.New("Profil nicht gefunden: " + id)
}

// SaveProfile inserts or replaces a profile and returns it (with ID).
func (s *Store) SaveProfile(p Profile) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(p.Name) == "" {
		return p, errors.New("Profilname fehlt")
	}
	if p.ID == "" {
		p.ID = newID()
	}
	normalizeProfile(&p)
	// The name becomes a host tag, and tags are separated by commas.
	for _, n := range append(slices.Collect(maps.Values(p.ProfileByFolder)), p.LoginProfile) {
		if strings.Contains(n, ",") {
			return p, fmt.Errorf("Der Name des Anmeldeprofils darf kein Komma enthalten: „%s“", n)
		}
	}
	var ps []Profile
	if err := s.readJSON("profiles.json", &ps); err != nil {
		return p, err
	}
	for _, o := range ps {
		if o.ID != p.ID && strings.EqualFold(o.Name, p.Name) {
			return p, errors.New("Ein Profil mit diesem Namen existiert bereits")
		}
	}
	if err := secrets.Put(s.Secrets, secretKey(p.ID, "password"), p.Source.Password); err != nil {
		return p, err
	}
	if err := secrets.Put(s.Secrets, secretKey(p.ID, "token"), p.Source.TokenValue); err != nil {
		return p, err
	}
	stored := p
	stored.Source.Password, stored.Source.TokenValue = "", ""
	replaced := false
	for i := range ps {
		if ps[i].ID == p.ID {
			ps[i] = stored
			replaced = true
		}
	}
	if !replaced {
		ps = append(ps, stored)
	}
	return p, s.writeJSON("profiles.json", ps)
}

func (s *Store) DeleteProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ps []Profile
	if err := s.readJSON("profiles.json", &ps); err != nil {
		return err
	}
	out := ps[:0]
	for _, p := range ps {
		if p.ID != id {
			out = append(out, p)
		}
	}
	_ = s.Secrets.Delete(secretKey(id, "password"))
	_ = s.Secrets.Delete(secretKey(id, "token"))
	if err := s.writeJSON("profiles.json", out); err != nil {
		return err
	}
	var st map[string]map[string]int
	if err := s.readJSON("state.json", &st); err == nil && st != nil {
		for k := range st {
			if k == id || strings.HasPrefix(k, id+"@") {
				delete(st, k)
			}
		}
		_ = s.writeJSON("state.json", st)
	}
	return nil
}

// ── Sync state: source key → Termix host id, per profile ───────────

// StateKey is the name of a profile's sync state for one target. Host ids are only valid in the
// place they come from, so every Zentrale has its own state (server "" = Termix).
func StateKey(profileID, server string) string {
	if server == "" {
		return profileID
	}
	return profileID + "@" + strings.ToLower(strings.TrimRight(strings.TrimSpace(server), "/"))
}

func (s *Store) State(profileID string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var st map[string]map[string]int
	if err := s.readJSON("state.json", &st); err != nil {
		return nil, err
	}
	if m := st[profileID]; m != nil {
		return m, nil
	}
	return map[string]int{}, nil
}

func (s *Store) SaveState(profileID string, m map[string]int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var st map[string]map[string]int
	if err := s.readJSON("state.json", &st); err != nil {
		return err
	}
	if st == nil {
		st = map[string]map[string]int{}
	}
	st[profileID] = m
	return s.writeJSON("state.json", st)
}

// ── History ───────────────────────────────────────────────────────

const historyLimit = 500

func (s *Store) History() ([]RunRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var h []RunRecord
	if err := s.readJSON("history.json", &h); err != nil {
		return nil, err
	}
	if h == nil {
		h = []RunRecord{}
	}
	return h, nil
}

func (s *Store) AddHistory(r RunRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var h []RunRecord
	if err := s.readJSON("history.json", &h); err != nil {
		return err
	}
	if r.Time == "" {
		r.Time = time.Now().Format(time.RFC3339)
	}
	h = append([]RunRecord{r}, h...)
	if len(h) > historyLimit {
		h = h[:historyLimit]
	}
	return s.writeJSON("history.json", h)
}

// ── Old folder names (asked once) ─────────────────────────────────

func serverKey(termixURL string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(termixURL), "/"))
}

// AskedFolders are the folders in the old "\" notation of a Termix server the
// user has already decided about.
func (s *Store) AskedFolders(termixURL string) map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all map[string][]string
	_ = s.readJSON("asked_folders.json", &all) // unreadable: ask again
	out := map[string]bool{}
	for _, f := range all[serverKey(termixURL)] {
		out[f] = true
	}
	return out
}

func (s *Store) AddAskedFolders(termixURL string, folders []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all map[string][]string
	_ = s.readJSON("asked_folders.json", &all)
	if all == nil {
		all = map[string][]string{}
	}
	k := serverKey(termixURL)
	have := map[string]bool{}
	for _, f := range all[k] {
		have[f] = true
	}
	for _, f := range folders {
		if !have[f] {
			have[f] = true
			all[k] = append(all[k], f)
		}
	}
	return s.writeJSON("asked_folders.json", all)
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ── Login profiles ────────────────────────────────────────────────

// LoginProfiles are the personal login profiles of this Windows user
// (logins.json: names, users, domains, rules – passwords only in the secret store).
func (s *Store) LoginProfiles() ([]logins.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loginProfiles()
}

func (s *Store) loginProfiles() ([]logins.Profile, error) {
	list := []logins.Profile{}
	if err := s.readJSON("logins.json", &list); err != nil {
		return []logins.Profile{}, err
	}
	if list == nil {
		list = []logins.Profile{}
	}
	return list, nil
}

// SaveLoginProfiles replaces the list. Saved passwords of profiles that no
// longer allow saving, or that were removed, are deleted at once.
func (s *Store) SaveLoginProfiles(list []logins.Profile) ([]logins.Profile, error) {
	list, err := logins.Validate(list)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, _ := s.loginProfiles()
	if err := s.writeJSON("logins.json", list); err != nil {
		return nil, err
	}
	// Both are always tried, whatever goes wrong with the other.
	err = logins.Cleanup(old, list, s.Secrets)
	if kerr := s.Keys().Sweep(list); err == nil {
		err = kerr
	}
	return list, err
}

// Keys holds the SSH keys of the login profiles (folder "keys", encrypted with DPAPI).
func (s *Store) Keys() *logins.KeyStore {
	return &logins.KeyStore{Dir: s.path("keys"), Seal: dpapi.Protect, Unseal: dpapi.Unprotect}
}

// SaveLoginKey stores the SSH key of a saved profile, or replaces it.
func (s *Store) SaveLoginKey(name string, k logins.StoredKey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, i, err := s.keyProfile(name)
	if err != nil {
		return err
	}
	if !list[i].CanSaveKey() {
		return errors.New("Für dieses Anmeldeprofil darf kein SSH-Schlüssel gespeichert werden")
	}
	if list[i].KeyID != "" {
		return s.Keys().Put(list[i].KeyID, k)
	}
	// First the key, then the list: a key without profile is swept, never used.
	list[i].KeyID = logins.NewKeyID()
	if err := s.Keys().Put(list[i].KeyID, k); err != nil {
		return err
	}
	if err := s.writeJSON("logins.json", list); err != nil {
		list[i].KeyID = ""
		_ = s.Keys().Sweep(list)
		return err
	}
	return nil
}

// DeleteLoginKey removes the SSH key of a profile.
func (s *Store) DeleteLoginKey(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, i, err := s.keyProfile(name)
	if err != nil {
		return err
	}
	list[i].KeyID = ""
	if err := s.writeJSON("logins.json", list); err != nil {
		return err
	}
	return s.Keys().Sweep(list)
}

func (s *Store) keyProfile(name string) ([]logins.Profile, int, error) {
	list, err := s.loginProfiles()
	if err != nil {
		return nil, 0, err
	}
	for i, p := range list {
		if logins.Key(p.Name) == logins.Key(name) {
			return list, i, nil
		}
	}
	return nil, 0, errors.New("Anmeldeprofil „" + name + "“ ist noch nicht gespeichert")
}
