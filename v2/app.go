package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/connect"
	"termix-explorer/internal/engine"
	"termix-explorer/internal/sources"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// Version of the application.
const Version = "2.2.0"

// App is bound to the frontend; every exported method is callable from JS.
type App struct {
	ctx   context.Context
	store *store.Store

	mu        sync.Mutex
	hosts     map[int]termix.Host // last loaded hosts incl. raw API objects
	plans     map[string]engine.Plan
	credUsers map[int]string // credential id → username, for connecting
	sess      *sessions
	cancel    context.CancelFunc
}

func NewApp(st *store.Store) *App {
	return &App{store: st, hosts: map[int]termix.Host{}, plans: map[string]engine.Plan{}, sess: newSessions()}
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(context.Context) { a.sess.closeAll() }

func (a *App) progress(msg string, done, total int) {
	runtime.EventsEmit(a.ctx, "progress", map[string]any{"message": msg, "done": done, "total": total})
}

func (a *App) client() (*termix.Client, error) {
	s, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	if s.TermixURL == "" || s.APIKey == "" {
		return nil, errors.New("Bitte zuerst Termix-Server und API-Key in den Einstellungen hinterlegen")
	}
	return clientFor(s), nil
}

// ── App info & settings ───────────────────────────────────────────

func (a *App) Version() string { return Version }

// StartPage lets TERMIX_EXPLORER_PAGE open a specific page (hosts, sync, history, settings).
func (a *App) StartPage() string { return os.Getenv("TERMIX_EXPLORER_PAGE") }

func (a *App) GetSettings() (store.Settings, error) { return a.store.Settings() }

func (a *App) SaveSettings(s store.Settings) error { return a.store.SaveSettings(s) }

// TestConnection checks unsaved settings and returns the number of hosts.
func (a *App) TestConnection(s store.Settings) (string, error) {
	hosts, err := clientFor(s).ListHosts()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Verbunden — %d Hosts sichtbar", len(hosts)), nil
}

func (a *App) ListCredentials() ([]termix.Credential, error) {
	c, err := a.client()
	if err != nil {
		return nil, err
	}
	return c.ListCredentials()
}

func (a *App) ListRoles() ([]termix.Role, error) {
	c, err := a.client()
	if err != nil {
		return nil, err
	}
	return c.ListRoles()
}

// ── Hosts ─────────────────────────────────────────────────────────

type HostsResult struct {
	Hosts   []termix.Host `json:"hosts"`
	Folders []string      `json:"folders"`
	Server  string        `json:"server"`
}

func (a *App) LoadHosts() (HostsResult, error) {
	c, err := a.client()
	if err != nil {
		return HostsResult{}, err
	}
	hosts, err := c.ListHosts()
	if err != nil {
		return HostsResult{}, err
	}
	folders := map[string]bool{}
	cache := make(map[int]termix.Host, len(hosts))
	for _, h := range hosts {
		cache[h.ID] = h
		if h.Folder != "" {
			folders[h.Folder] = true
		}
	}
	if fs, err := c.ListFolders(); err == nil {
		for _, f := range fs {
			folders[f] = true
		}
	}
	a.mu.Lock()
	a.hosts = cache
	a.mu.Unlock()
	sort.SliceStable(hosts, func(i, j int) bool { return strings.ToLower(hosts[i].Name) < strings.ToLower(hosts[j].Name) })
	return HostsResult{Hosts: hosts, Folders: keys(folders), Server: c.BaseURL()}, nil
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

// SaveHost writes the editable fields of a host back to Termix.
func (a *App) SaveHost(edit termix.Host) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	orig, err := a.cached(edit.ID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(edit.Name) == "" || strings.TrimSpace(edit.IP) == "" || edit.Port <= 0 {
		return errors.New("Name, Adresse und Port sind Pflichtfelder")
	}
	h := orig
	h.Name, h.IP, h.Port, h.Username = strings.TrimSpace(edit.Name), strings.TrimSpace(edit.IP), edit.Port, edit.Username
	h.Folder, h.Tags, h.Notes = engine.NormalizeFolder(edit.Folder), edit.Tags, edit.Notes
	h.ConnectionType = edit.ConnectionType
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
	return c.UpdateHost(h.ID, h.UpdatePayload())
}

// MoveHosts puts hosts into a folder ("" = no folder).
func (a *App) MoveHosts(ids []int, folder string) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	folder = engine.NormalizeFolder(folder)
	err = c.MoveHosts(ids, folder)
	if !errors.Is(err, termix.ErrNotFound) {
		return err
	}
	// Older Termix without PATCH /host/bulk-update: full update per host.
	var errs []string
	for _, id := range ids {
		h, err := a.cached(id)
		if err == nil {
			h.Folder = folder
			err = c.UpdateHost(id, h.UpdatePayload())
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
	c, err := a.client()
	if err != nil {
		return 0, err
	}
	n := 0
	var first error
	for _, id := range ids {
		if err := c.DeleteHost(id); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		n++
	}
	return n, first
}

func (a *App) RenameFolder(oldName, newName string) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	newName = engine.NormalizeFolder(newName)
	if newName == "" {
		return errors.New("Neuer Ordnername fehlt")
	}
	return c.RenameFolder(oldName, newName)
}

func (a *App) OpenInTermix(id int) error {
	c, err := a.client()
	if err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, c.HostWebURL(id))
	return nil
}

// ConnectHost opens an SSH terminal or a Remote Desktop session to the host.
// Hosts with other connection types open in the Termix web terminal.
func (a *App) ConnectHost(id int) (string, error) {
	h, err := a.cached(id)
	if err != nil {
		return "", err
	}
	s, err := a.store.Settings()
	if err != nil {
		return "", err
	}
	opt := connect.Options{Terminal: s.SSHTerminal, RDPFullscreen: s.RDPFullscreen}
	err = connect.Session(h, a.credentialUsers(h)[h.CredentialID], opt)
	if errors.Is(err, connect.ErrUnsupported) {
		return "web", a.OpenInTermix(id)
	}
	if err != nil {
		return "", err
	}
	return h.ConnectionType, nil
}

// credentialUsers maps credential ids to usernames, loaded once per session.
func (a *App) credentialUsers(h termix.Host) map[int]string {
	if h.AuthType != "credential" || h.CredentialID == 0 {
		return nil
	}
	a.mu.Lock()
	cached := a.credUsers
	a.mu.Unlock()
	if cached != nil && cached[h.CredentialID] != "" {
		return cached
	}
	c, err := a.client()
	if err != nil {
		return nil
	}
	creds, err := c.ListCredentials()
	if err != nil {
		return nil
	}
	m := make(map[int]string, len(creds))
	for _, cr := range creds {
		m[cr.ID] = cr.Username
	}
	a.mu.Lock()
	a.credUsers = m
	a.mu.Unlock()
	return m
}

func (a *App) OpenTermix() error {
	c, err := a.client()
	if err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, c.BaseURL())
	return nil
}

// ExportHosts saves the given hosts as Termix import JSON. Returns the path ("" if cancelled).
func (a *App) ExportHosts(ids []int) (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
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

func (a *App) SaveProfile(p store.Profile) (store.Profile, error) { return a.store.SaveProfile(p) }

func (a *App) DeleteProfile(id string) error {
	a.mu.Lock()
	delete(a.plans, id)
	a.mu.Unlock()
	return a.store.DeleteProfile(id)
}

func (a *App) PickFile(title, pattern string) (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: pattern, Pattern: pattern}},
	})
}

// PreviewSync discovers the source and returns the plan (nothing is changed).
func (a *App) PreviewSync(profileID string) (engine.Plan, error) {
	p, err := a.store.Profile(profileID)
	if err != nil {
		return engine.Plan{}, err
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.mu.Lock()
	a.cancel = cancel
	a.mu.Unlock()
	defer cancel()
	plan, err := previewSync(ctx, a.store, p, a.progress)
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
	return runSync(a.store, p, plan, deleteOrphans, "ui", a.progress)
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
