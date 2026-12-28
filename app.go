package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/connect"
	"termix-explorer/internal/engine"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/reach"
	"termix-explorer/internal/sources"
	"termix-explorer/internal/sshterm"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// Version of the application.
const Version = "3.1.1"

// App is bound to the frontend; every exported method is callable from JS.
type App struct {
	ctx   context.Context
	store *store.Store

	mu      sync.Mutex
	hosts   map[int]termix.Host // last loaded hosts incl. raw API objects
	mode    string              // where they came from: hostsource.ModeTermix | ModeCache | ModeFile
	syncSt  string              // notes of the Server-Sync status host from the last load
	savedAt time.Time           // when the offline copy was written (zero when live)
	plans   map[string]engine.Plan
	sess    *sessions
	prober  *reach.Prober
	access  map[int]hostsource.HostAccess // what the Zentrale allows per host (nil without Zentrale)
	central *centralHandle

	centralUpd centralUpdate

	// One instance each: their mutex guards the files behind them.
	vault *logins.HostVault
	trust *logins.Trust

	lock     *applock.Lock
	lockStop chan struct{}
	cancel   context.CancelFunc
}

func NewApp(st *store.Store) *App {
	return &App{store: st, hosts: map[int]termix.Host{}, mode: hostsource.ModeTermix, plans: map[string]engine.Plan{}, sess: newSessions(), prober: reach.New(),
		vault: &logins.HostVault{Path: filepath.Join(st.Dir, "host_passwords.json"), Sec: st.Secrets},
		trust: logins.NewTrust(filepath.Join(st.Dir, "profile_trust.json"))}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.initLock()
	a.startupUpdate()
}

func (a *App) shutdown(context.Context) {
	log.Print("Raxoon wird normal beendet")
	a.mu.Lock()
	if a.lockStop != nil {
		close(a.lockStop)
	}
	a.mu.Unlock()
	a.sess.closeAll()
}

func (a *App) progress(msg string, done, total int) {
	if a.ctx == nil { // before startup (tests)
		return
	}
	runtime.EventsEmit(a.ctx, "progress", map[string]any{"message": msg, "done": done, "total": total})
}

// errNoTermix: the host list is the offline copy or a host file, so Termix is not used.
var errNoTermix = errors.New("Im Offline- bzw. Dateimodus nicht verfügbar — Termix wird nicht verwendet")

// offline reports whether Termix must not be used: the hosts come from the
// offline copy or a host file, or file mode is set (even if loading failed).
func (a *App) offline() bool {
	if s, err := a.store.Settings(); err == nil && (s.HostSource == hostsource.ModeLocal || s.HostSource == hostsource.ModeFile || s.HostSource == hostsource.ModeExport || s.HostSource == hostsource.ModeCentral) {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mode != hostsource.ModeTermix
}

// backend is the writable place the hosts live in (hoststore.Store). In
// offline copy and host file mode there is none.
func (a *App) backend() (hoststore.Store, error) {
	s, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	if s.HostSource == hostsource.ModeLocal {
		return hoststore.Local{Dir: a.store.Dir}, nil
	}
	if s.HostSource == hostsource.ModeCentral {
		return a.centralBackend(s)
	}
	if a.offline() {
		return nil, errNoTermix
	}
	if s.TermixURL == "" || s.APIKey == "" {
		return nil, errors.New("Bitte zuerst Termix-Server und API-Key in den Einstellungen hinterlegen")
	}
	return hoststore.NewTermix(clientFor(s)), nil
}

// extras gives the functions only Termix has (credentials, roles, web
// endpoints, status, login lookup); other stores do not offer them.
func (a *App) extras() (hoststore.TermixExtras, error) {
	b, err := a.backend()
	if err != nil {
		return nil, err
	}
	x, ok := b.(hoststore.TermixExtras)
	if !ok {
		return nil, errNoTermix
	}
	return x, nil
}

// bg is the context for store calls: the app's, or a plain one before startup (tests).
func (a *App) bg() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// ── App info & settings ───────────────────────────────────────────

func (a *App) Version() string { return Version }

// StartPage lets TERMIX_EXPLORER_PAGE open a specific page (hosts, sync, history, settings).
func (a *App) StartPage() string { return store.Env("PAGE") }

// GetSettings returns the settings with the Zentrale's policy already applied.
func (a *App) GetSettings() (store.Settings, error) { return a.store.Settings() }

// GetPolicy returns the last known policy of the Zentrale (kept locally, valid offline too).
// The settings page greys out what it prescribes.
func (a *App) GetPolicy() store.Policy { return a.store.Policy() }

func (a *App) SaveSettings(s store.Settings) error {
	if a.locked() {
		return errLocked
	}
	// The confirmed fingerprint is only set by TrustCentral, never by the page.
	old, oldErr := a.store.Settings()
	if oldErr == nil {
		if s.ImportLocal && s.HostSource == hostsource.ModeLocal && old.HostSource == hostsource.ModeTermix {
			src, e := hostsource.Load(hostsource.Config{Remote: hoststore.NewTermix(clientFor(old)), CacheDir: a.store.Dir, CacheServer: strings.TrimRight(old.TermixURL, "/")})
			if e != nil {
				return e
			}
			if e = (hoststore.Local{Dir: a.store.Dir}).Import(src.Snapshot); e != nil {
				return e
			}
		}
		s.CentralURL = strings.TrimSpace(s.CentralURL)
		s.CentralPin = old.CentralPin
		if sameURL(old.CentralURL, s.CentralURL) == false {
			s.CentralPin = ""
		}
	}
	s.ImportLocal = false
	if err := a.store.SaveSettings(s); err != nil {
		return err
	}
	if oldErr == nil {
		a.dropRemembered(old)
	}
	return nil
}

// TestConnection checks unsaved settings and returns the number of hosts.
func (a *App) TestConnection(s store.Settings) (string, error) {
	hosts, err := hoststore.NewTermix(clientFor(s)).Hosts()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Verbunden — %d Hosts sichtbar", len(hosts)), nil
}

func (a *App) ListCredentials() ([]termix.Credential, error) {
	if a.locked() {
		return nil, errLocked
	}
	c, err := a.extras()
	if err != nil {
		return nil, err
	}
	return c.ListCredentials()
}

func (a *App) ListRoles() ([]termix.Role, error) {
	if a.locked() {
		return nil, errLocked
	}
	c, err := a.extras()
	if err != nil {
		return nil, err
	}
	return c.ListRoles()
}

// ── Hosts ─────────────────────────────────────────────────────────

type HostsResult struct {
	ManagedFolders []string      `json:"managedFolders"`
	Hosts          []termix.Host `json:"hosts"`
	Folders        []string      `json:"folders"`
	Server         string        `json:"server"`
	Mode           string        `json:"mode"` // termix | central | central-trust | central-login | central-password | central-denied | cache | file
	// Mode central-login: how to sign in (passwort | ldap) and the suggested account.
	LoginMethod string `json:"loginMethod"`
	Account     string `json:"account"`
	// RememberDays: how long „Angemeldet bleiben“ would last; 0 = do not offer it.
	RememberDays int `json:"rememberDays"`
	// Access is what the Zentrale allows per host ID (only with the Zentrale; offline copy too).
	Access map[int]hostsource.HostAccess `json:"access"`
	// Fingerprint of the Zentrale's certificate, to be confirmed (Mode central-trust).
	Fingerprint string `json:"fingerprint"`
	// Export: what was checked on a signed export file (Mode export).
	Export  *hostsource.ExportInfo `json:"export"`
	SavedAt string                 `json:"savedAt"` // RFC3339: when the offline copy / file was written
	Notice  string                 `json:"notice"`  // why the offline copy is shown / access was refused
	// Cause of the offline copy of the Zentrale: unreachable | server | certificate | error.
	Cause string `json:"cause"`
	// Folders in the old "\" notation the user was not asked about yet.
	OldFolders []termix.FolderRename `json:"oldFolders"`
}

func (a *App) LoadHosts() (HostsResult, error) {
	if a.locked() {
		return HostsResult{}, errLocked
	}
	s, err := a.store.Settings()
	if err != nil {
		return HostsResult{}, err
	}
	cfg := hostsource.Config{Source: s.HostSource, File: s.HostFile, CacheDir: a.store.Dir}
	if s.HostSource == hostsource.ModeExport {
		keys, src, err := hostsource.ExportKeys(s.ExportKey)
		if err != nil {
			return HostsResult{}, err
		}
		cfg.ExportKeys, cfg.ExportKeySource = keys, src
	}
	if s.HostSource == hostsource.ModeCentral {
		pending, ok, down := a.centralPending(s)
		if ok {
			return pending, nil
		}
		cfg.CacheServer = strings.TrimRight(s.CentralURL, "/")
		if s.CentralURL != "" {
			c, err := a.centralClient(s)
			if err != nil {
				return HostsResult{}, err
			}
			// If the first request already shows that the Zentrale is not there, do not try again.
			if down == nil {
				var login HostsResult
				login, ok, down = a.centralLogin(s, c)
				if ok {
					return login, nil
				}
			}
			cfg.Remote = c
			if down != nil {
				cfg.Remote = failedRemote{down}
			}
		}
	} else if s.HostSource != hostsource.ModeLocal && s.TermixURL != "" && s.APIKey != "" {
		cfg.Remote = hoststore.NewTermix(clientFor(s))
	}
	r, err := hostsource.Load(cfg)
	if err != nil {
		if s.HostSource == hostsource.ModeCentral {
			if res, ok := a.centralRefused(s, err); ok {
				return res, nil
			}
		}
		return HostsResult{}, err
	}
	if r.Mode == hostsource.ModeCentral {
		a.refreshPolicy(s)
	}
	hosts := r.Hosts
	folders := map[string]bool{}
	cache := make(map[int]termix.Host, len(hosts))
	for _, h := range hosts {
		cache[h.ID] = h
		if h.Folder != "" {
			folders[h.Folder] = true
		}
	}
	for _, f := range r.Folders {
		folders[f] = true
	}
	a.mu.Lock()
	a.hosts = cache
	a.mode = r.Mode
	a.syncSt = r.SyncStatus
	a.access = r.Access
	a.savedAt = time.Time{}
	if r.Mode != hostsource.ModeTermix && r.Mode != hostsource.ModeCentral && r.Mode != hostsource.ModePassword {
		a.savedAt = r.SavedAt
	}
	a.mu.Unlock()
	sort.SliceStable(hosts, func(i, j int) bool { return strings.ToLower(hosts[i].Name) < strings.ToLower(hosts[j].Name) })
	res := HostsResult{ManagedFolders: r.ManagedFolders, Hosts: hosts, Folders: keys(folders), Server: r.Server, Mode: r.Mode, Notice: r.Notice, Cause: r.Cause, Access: r.Access}
	if r.Mode != hostsource.ModeTermix && r.Mode != hostsource.ModeCentral && !r.SavedAt.IsZero() {
		res.SavedAt = r.SavedAt.Format(time.RFC3339)
	}
	res.OldFolders = []termix.FolderRename{}
	if r.Mode == hostsource.ModeTermix {
		asked := a.store.AskedFolders(s.TermixURL)
		for _, f := range termix.PlanOldFolders(termix.FolderNames(hosts, r.Folders)) {
			if !asked[f.Old] {
				res.OldFolders = append(res.OldFolders, f)
			}
		}
	}
	if r.Mode == hostsource.ModeFile {
		res.Server = "Datei: " + filepath.Base(s.HostFile)
	}
	if r.Mode == hostsource.ModeExport {
		res.Server = "Exportdatei: " + filepath.Base(s.HostFile)
		res.Export = r.Export
	}
	return res, nil
}

// RenameOldFolders renames the folders the user confirmed ("Server\Linux" →
// "Server / Linux") and reports every one of them. Folders that were skipped
// are not offered again; after a Termix error the question comes back.
func (a *App) RenameOldFolders(folders []string) ([]termix.FolderRename, error) {
	if a.locked() {
		return nil, errLocked
	}
	c, err := a.extras()
	if err != nil {
		return nil, err
	}
	s, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	res, err := c.RenameOldFolders(folders)
	if err != nil {
		return nil, err
	}
	var done []string
	for _, r := range res {
		if !r.Failed {
			done = append(done, r.Old)
		}
	}
	return res, a.store.AddAskedFolders(s.TermixURL, done)
}

// KeepOldFolders: the user does not want these folders renamed, do not ask again.
func (a *App) KeepOldFolders(folders []string) error {
	if a.locked() {
		return errLocked
	}
	s, err := a.store.Settings()
	if err != nil {
		return err
	}
	return a.store.AddAskedFolders(s.TermixURL, folders)
}

// ServerSyncStatus tells when the Server-Sync (Docker container) last ran,
// from the status host of the last loaded host list. The host list is not
// reloaded here; the Sync page loads it first.
func (a *App) ServerSyncStatus() (hostsource.SyncStatusInfo, error) {
	if a.locked() {
		return hostsource.SyncStatusInfo{}, errLocked
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return hostsource.BuildSyncStatus(a.syncSt, a.savedAt, time.Now()), nil
}

func (a *App) cached(id int) (termix.Host, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	h, ok := a.hosts[id]
	if !ok {
		return h, fmt.Errorf("Host %d nicht geladen — bitte aktualisieren", id)
	}
	return h, nil
}

// SaveHost writes the editable fields of a host back to Termix. auth is the
// "Anmeldung" section: a new host password only when typed (write-only), the
// profile choice as host tag; see termix.Host.UpdatePayloadWithAuth.
func (a *App) SaveHost(edit termix.Host, auth termix.AuthEdit) error {
	if a.locked() {
		return errLocked
	}
	c, err := a.backend()
	if err != nil {
		return err
	}
	orig, err := a.cached(edit.ID)
	if err != nil {
		return err
	}
	h, err := applyHostEdit(orig, edit)
	if err != nil {
		return err
	}
	if auth.Mode == termix.AuthPassword {
		if name := logins.FromTags(orig.Tags); name != "" {
			list, _ := a.store.LoginProfiles()
			if p, ok := logins.Find(list, name); ok && !p.CanSave() {
				return errors.New("Das Anmeldeprofil „" + p.Name + "“ erlaubt keine gespeicherten Passwörter – zuerst „Keine“ wählen und speichern")
			}
		}
	}
	if err := c.UpdateHostAuth(a.bg(), h, auth); err != nil {
		return err
	}
	if auth.Mode == termix.AuthProfile || logins.FromTags(h.Tags) != "" { // a profile now decides: drop passwords remembered per host
		_ = a.hostVault().ForgetHost(h.ID)
	}
	return nil
}

// applyHostEdit puts the fields of the host dialog onto h (the stored host,
// or an empty one for a new host). Name, address and port are required.
func applyHostEdit(h termix.Host, edit termix.Host) (termix.Host, error) {
	edit, err := termix.CleanHostEditFrom(h, edit)
	if err != nil {
		return h, err
	}
	h.Name, h.IP, h.Port, h.Username = edit.Name, edit.IP, edit.Port, edit.Username
	h.Folder, h.Tags, h.Notes = edit.Folder, edit.Tags, edit.Notes
	h.ConnectionType = edit.ConnectionType
	if h.ConnectionType == "" {
		h.ConnectionType = termix.SSH
	}
	h.EnableSSH, h.EnableRDP, h.EnableVNC, h.EnableTelnet = edit.EnableSSH, edit.EnableRDP, edit.EnableVNC, edit.EnableTelnet
	h.RDPUser, h.RDPDomain, h.RDPIgnoreCert = edit.RDPUser, edit.RDPDomain, edit.RDPIgnoreCert
	switch h.ConnectionType {
	case termix.SSH:
		h.EnableSSH, h.SSHPort = true, h.Port
	case termix.RDP:
		h.EnableRDP, h.RDPPort = true, h.Port
	case termix.VNC:
		h.EnableVNC, h.VNCPort = true, h.Port
	case termix.Telnet:
		h.EnableTelnet, h.TelnetPort = true, h.Port
	}
	return h, nil
}

// CreateHost adds a new host to Termix from the host dialog. The login
// follows the same rules as SaveHost: a login profile is only the host tag
// (no password in Termix), a host password only when typed.
func (a *App) CreateHost(edit termix.Host, auth termix.AuthEdit) (termix.Host, error) {
	if a.locked() {
		return termix.Host{}, errLocked
	}
	c, err := a.backend()
	if err != nil {
		return termix.Host{}, err
	}
	h, err := applyHostEdit(termix.Host{}, edit)
	if err != nil {
		return termix.Host{}, err
	}
	created, err := c.CreateHost(a.bg(), h, auth)
	if err != nil {
		return termix.Host{}, err
	}
	_ = a.hostVault().ForgetHost(created.ID) // a reused ID must not inherit an old remembered password
	a.mu.Lock()
	if a.hosts != nil {
		a.hosts[created.ID] = created
	}
	a.mu.Unlock()
	return created, nil
}

// CreateFolder adds a folder to the host list. Termix keeps empty folders
// as folder records; stored is false on an older Termix without them — the
// explorer then shows the folder only until the next reload, unless a host
// is put into it first.
func (a *App) CreateFolder(name string) (stored bool, err error) {
	if a.locked() {
		return false, errLocked
	}
	c, err := a.backend()
	if err != nil {
		return false, err
	}
	name, err = termix.CleanFolder(name)
	if err != nil {
		return false, err
	}
	if name == "" {
		return false, errors.New("Ordnername fehlt")
	}
	if err := c.CreateFolder(a.bg(), name); err != nil {
		if errors.Is(err, termix.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (a *App) DeleteFolder(name string) error {
	if a.locked() {
		return errLocked
	}
	if clean, err := termix.CleanFolder(name); err != nil || clean == "" || clean != name {
		return errors.New("Ungültiger Ordnername")
	}
	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()
	if mode != hostsource.ModeLocal && mode != hostsource.ModeCentral {
		return hoststore.ErrUnsupported
	}
	c, err := a.backend()
	if err != nil {
		return err
	}
	return c.DeleteFolder(a.bg(), name)
}

// MoveHosts puts hosts into a folder ("" = no folder).
func (a *App) MoveHosts(ids []int, folder string) error {
	if a.locked() {
		return errLocked
	}
	c, err := a.backend()
	if err != nil {
		return err
	}
	folder = engine.NormalizeFolder(folder)
	err = c.MoveHosts(a.bg(), ids, folder)
	if !errors.Is(err, termix.ErrNotFound) {
		return err
	}
	// Older Termix without PATCH /host/bulk-update: full update per host.
	var errs []string
	for _, id := range ids {
		h, err := a.cached(id)
		if err == nil {
			h.Folder = folder
			err = c.UpdateHost(a.bg(), h)
		}
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d Fehler: %s", len(errs), errs[0])
	}
	return nil
}

func (a *App) DeleteHosts(ids []int) (int, error) {
	if a.locked() {
		return 0, errLocked
	}
	c, err := a.backend()
	if err != nil {
		return 0, err
	}
	n := 0
	var first error
	for _, id := range ids {
		if err := c.DeleteHost(a.bg(), id); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		n++
		if err := a.hostVault().ForgetHost(id); err != nil && first == nil {
			first = errors.New("Host gelöscht, aber ein gemerktes Passwort blieb im Windows-Speicher: " + err.Error())
		}
	}
	return n, first
}

func (a *App) RenameFolder(oldName, newName string) error {
	if a.locked() {
		return errLocked
	}
	c, err := a.backend()
	if err != nil {
		return err
	}
	newName = engine.NormalizeFolder(newName)
	if newName == "" {
		return errors.New("Neuer Ordnername fehlt")
	}
	return c.RenameFolder(a.bg(), oldName, newName)
}

func (a *App) OpenInTermix(id int) error {
	c, err := a.extras()
	if err != nil {
		return err
	}
	a.openWindow(c.HostWebURL(id))
	return nil
}

// ConnectHost opens an SSH terminal or a Remote Desktop session to the host.
// Hosts with other connection types open in the Termix web terminal.
func (a *App) ConnectHost(id int) (string, error) {
	if a.locked() {
		return "", errLocked
	}
	h, err := a.cached(id)
	if err != nil {
		return "", err
	}
	if why := a.connectBlocked(id); why != "" {
		return "", errors.New(why)
	}
	s, err := a.store.Settings()
	if err != nil {
		return "", err
	}
	opt := connect.Options{Terminal: s.SSHTerminal, RDPFullscreen: s.RDPFullscreen}
	if h.ConnectionType == termix.RDP {
		// Own window via the RDP helper: it can take the password from Termix.
		err := a.openRDPWindow(h)
		if err == nil {
			return termix.RDP, nil
		}
		var te *teamError
		if errors.As(err, &te) { // never silently another login
			return "", te
		}
	}
	if c := a.teamLoginAt(id); c != nil && h.ConnectionType != termix.RDP {
		return "", errors.New("Für diesen Server gilt der Team-Zugang „" + c.Name + "“. Er bleibt in Raxoon und kann nicht an ein eigenes Terminal-Fenster übergeben werden. Bitte die Sitzung als Tab öffnen (Einstellungen: „Sitzungen in eigenen Fenstern öffnen“ ausschalten).")
	}
	if h.ConnectionType == termix.SSH || h.ConnectionType == "" {
		// External ssh.exe says nothing when the agent is missing: check first.
		if _, r, ok := a.profileLogin(h); ok && r.Found && r.Method == logins.MethodAgent {
			if e := sshterm.CheckAgent(sshterm.DefaultConfig(a.store.Dir)); e != nil {
				return "", errors.New(e.Message)
			}
		}
	}
	lg := a.login(h)
	if lg.KeyOnly {
		// ssh.exe reads a key only from a plain file or the agent: neither is wanted.
		return "", errors.New("Diese Anmeldung nutzt den in Raxoon gespeicherten SSH-Schlüssel. Er bleibt verschlüsselt und kann nicht an ein eigenes Terminal-Fenster übergeben werden. Bitte die Sitzung als Tab öffnen (Einstellungen: „Sitzungen in eigenen Fenstern öffnen“ ausschalten) oder im Anmeldeprofil den SSH-Agenten wählen.")
	}
	err = connect.Session(h, lg, opt)
	if errors.Is(err, connect.ErrUnsupported) {
		return "web", a.OpenInTermix(id)
	}
	if err != nil {
		return "", err
	}
	return h.ConnectionType, nil
}

func (a *App) OpenTermix() error {
	c, err := a.extras()
	if err != nil {
		return err
	}
	// Termix forbids being embedded (X-Frame-Options: DENY) — app window instead.
	a.openWindow(c.BaseURL())
	return nil
}

// ExportHosts saves the given hosts as Termix import JSON. Returns the path ("" if cancelled).
func (a *App) ExportHosts(ids []int) (string, error) {
	path, err := a.askSave(runtime.SaveDialogOptions{
		Title:           "Hosts exportieren",
		DefaultFilename: "termix-hosts.json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		if h, err := a.cached(id); err == nil {
			out = append(out, h.ImportPayload())
		}
	}
	b, _ := json.MarshalIndent(map[string]any{"hosts": out}, "", "  ")
	return path, os.WriteFile(path, b, 0o644)
}

// ExportOffline saves the given hosts (none = all loaded) as a host file for
// the offline/file mode, e.g. for jump hosts. Returns the path ("" if cancelled).
func (a *App) ExportOffline(ids []int) (string, error) {
	path, err := a.askSave(runtime.SaveDialogOptions{
		Title:           "Als Offline-Hostliste exportieren",
		DefaultFilename: "termix-hostliste.json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	return path, hostsource.WriteFile(path, a.exportSnapshot(ids))
}

// exportSnapshot collects the loaded hosts (no secrets: termix.Host has none).
func (a *App) exportSnapshot(ids []int) hostsource.Snapshot {
	a.mu.Lock()
	var hosts []termix.Host
	if len(ids) == 0 {
		for _, h := range a.hosts {
			hosts = append(hosts, h)
		}
	} else {
		for _, id := range ids {
			if h, ok := a.hosts[id]; ok {
				hosts = append(hosts, h)
			}
		}
	}
	mode := a.mode
	a.mu.Unlock()
	sort.SliceStable(hosts, func(i, j int) bool { return strings.ToLower(hosts[i].Name) < strings.ToLower(hosts[j].Name) })
	folders := map[string]bool{}
	for _, h := range hosts {
		if h.Folder != "" {
			folders[h.Folder] = true
		}
	}
	snap := hostsource.Snapshot{SavedAt: time.Now(), Hosts: hosts, Folders: keys(folders)}
	if s, err := a.store.Settings(); err == nil && mode != hostsource.ModeFile && mode != hostsource.ModeExport {
		snap.Server = serverID(s)
	}
	return snap
}

// ── Sources & profiles ────────────────────────────────────────────

type SourceType struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (a *App) SourceTypes() []SourceType {
	out := make([]SourceType, len(sources.Types))
	for i, t := range sources.Types {
		out[i] = SourceType{t.ID, t.Label}
	}
	return out
}

func (a *App) ListProfiles() ([]store.Profile, error) { return a.store.Profiles() }

func (a *App) SaveProfile(p store.Profile) (store.Profile, error) {
	if a.locked() {
		return store.Profile{}, errLocked
	}
	return a.store.SaveProfile(p)
}

func (a *App) DeleteProfile(id string) error {
	if a.locked() {
		return errLocked
	}
	a.mu.Lock()
	delete(a.plans, id)
	a.mu.Unlock()
	return a.store.DeleteProfile(id)
}

func (a *App) PickFile(title, pattern string) (string, error) {
	return a.askOpen(runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: pattern, Pattern: pattern}},
	})
}

// PreviewSync discovers the source and returns the plan (nothing is changed).
func (a *App) PreviewSync(profileID string) (engine.Plan, error) {
	if a.locked() {
		return engine.Plan{}, errLocked
	}
	p, err := a.store.Profile(profileID)
	if err != nil {
		return engine.Plan{}, err
	}
	ctx, cancel := context.WithCancel(a.bg())
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	defer cancel()
	target, err := a.syncTarget(ctx)
	if err != nil {
		return engine.Plan{}, err
	}
	plan, err := previewSync(ctx, a.store, p, target, a.progress)
	if err != nil {
		if ctx.Err() != nil {
			return plan, errors.New("Abgebrochen")
		}
		return plan, err
	}
	a.mu.Lock()
	a.plans[p.ID] = plan
	a.mu.Unlock()
	return plan, nil
}

func (a *App) CancelPreview() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}

// RunSync executes the last previewed plan. skipKeys excludes plan items
// the user unticked in the preview.
func (a *App) RunSync(profileID string, deleteOrphans bool, skipKeys []string) (store.RunRecord, error) {
	if a.locked() {
		return store.RunRecord{}, errLocked
	}
	p, err := a.store.Profile(profileID)
	if err != nil {
		return store.RunRecord{}, err
	}
	a.mu.Lock()
	plan, ok := a.plans[p.ID]
	delete(a.plans, p.ID)
	a.mu.Unlock()
	if !ok {
		return store.RunRecord{}, errors.New("Bitte zuerst die Vorschau laden")
	}
	if len(skipKeys) > 0 {
		skip := map[string]bool{}
		for _, k := range skipKeys {
			skip[k] = true
		}
		kept := plan.Items[:0]
		for _, it := range plan.Items {
			if skip[it.Key] && it.Action != engine.Unchanged {
				continue
			}
			kept = append(kept, it)
		}
		plan.Items = kept
	}
	target, err := a.syncTarget(a.bg())
	if err != nil {
		return store.RunRecord{}, err
	}
	return runSync(a.store, p, plan, target, deleteOrphans, "ui", a.progress)
}

func (a *App) GetHistory() ([]store.RunRecord, error) { return a.store.History() }

// CLICommand returns the command line for a scheduled sync of a profile.
func (a *App) CLICommand(profileName string) string {
	exe, _ := os.Executable()
	return fmt.Sprintf(`"%s" sync "%s"`, exe, profileName)
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}
