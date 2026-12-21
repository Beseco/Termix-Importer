// Package serversync runs the source → Termix sync headless on a server
// (Docker container "termix-sync"): profiles come from a file exported by the
// Explorer, secrets from the environment. It never deletes hosts: hosts gone
// from the source are tagged engine.OrphanTag.
package serversync

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/sources"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// ComposeExample is the docker-compose snippet shown after an export.
//
//go:embed docker-compose.example.yml
var ComposeExample string

// Defaults are the global settings the sync needs besides the profiles.
type Defaults struct {
	SSHUser        string   `json:"sshUser"`
	RDPUser        string   `json:"rdpUser"`
	RDPDomain      string   `json:"rdpDomain"`
	CredentialName string   `json:"credentialName"`
	ShareRoles     []string `json:"shareRoles"`
}

// File is the export format (/config/profiles.json).
type File struct {
	Version  int             `json:"version"`
	Defaults Defaults        `json:"defaults"`
	Profiles []store.Profile `json:"profiles"`
}

// EnvName is the environment variable holding a profile's secret;
// kind is "PASSWORD" or "TOKEN".
func EnvName(profileName, kind string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(profileName) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return "SYNC_" + b.String() + "_" + kind
}

// secretKind says which secret a profile needs ("" = none).
func secretKind(p store.Profile) string {
	switch {
	case p.Source.TokenName != "":
		return "TOKEN"
	case (p.SourceType == "vmware" || p.SourceType == "proxmox") && p.Source.User != "":
		return "PASSWORD"
	}
	return ""
}

// Export turns profiles into the server file: no secrets, folders only set on
// creation, orphans marked. It returns the needed environment variables and
// warnings worth showing before anyone deploys the file.
func Export(ps []store.Profile, d Defaults) (data []byte, envVars, warnings []string) {
	f := File{Version: 1, Defaults: d, Profiles: make([]store.Profile, 0, len(ps))}
	envOwner := map[string]string{}
	for _, p := range ps {
		p.Source.Password, p.Source.TokenValue = "", ""
		p.FolderOnCreate, p.OrphanPolicy, p.LastRun = true, "mark", ""
		if k := secretKind(p); k != "" {
			n := EnvName(p.Name, k)
			if other, dup := envOwner[n]; dup {
				warnings = append(warnings, fmt.Sprintf("%s und %s brauchen beide %s – bitte ein Profil umbenennen", other, p.Name, n))
			} else {
				envOwner[n] = p.Name
				envVars = append(envVars, n)
			}
		}
		if len(p.ShareRoles) == 0 && len(d.ShareRoles) == 0 {
			warnings = append(warnings, fmt.Sprintf("%s: keine Freigabe an Rollen – neue Hosts gehören dem Sync-Benutzer und sind im Explorer für niemanden sichtbar", p.Name))
		}
		if noCertCheck(p) {
			warnings = append(warnings, fmt.Sprintf("%s: Zertifikatsprüfung ist abgeschaltet – Passwörter könnten im Netz abgefangen werden (im Profil „SSL prüfen“ einschalten)", p.Name))
		}
		if _, err := store.NormalizeCredFolders(p.CredByFolder); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v. Bis dahin überspringt der Server-Sync dieses Profil", p.Name, err))
		}
		if p.SourceType == "netscan" {
			warnings = append(warnings, fmt.Sprintf("%s: Netzwerk-Scans laufen im Container nicht (kein nmap) – Profil nur am PC nutzen", p.Name))
		}
		if p.SourceType == "csv" || p.SourceType == "rdm" {
			warnings = append(warnings, fmt.Sprintf("%s: liest die Datei %q – der Pfad muss im Container gültig sein", p.Name, p.Source.FilePath))
		}
		f.Profiles = append(f.Profiles, p)
	}
	data, _ = json.MarshalIndent(f, "", "  ")
	return data, envVars, warnings
}

// noCertCheck reports whether a vCenter/Proxmox profile skips certificate checks.
func noCertCheck(p store.Profile) bool {
	return (p.SourceType == "vmware" || p.SourceType == "proxmox") && !p.Source.VerifySSL
}

// Load reads the export file.
func Load(path string) (File, error) {
	var f File
	b, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, fmt.Errorf("%s: %w", path, err)
	}
	if f.Version != 1 {
		return f, fmt.Errorf("%s: unbekannte Version %d", path, f.Version)
	}
	return f, nil
}

// Config is what RunOnce needs from the environment.
type Config struct {
	TermixURL string
	APIKey    string
	VerifySSL bool
	// Central != nil: Ziel ist die Zentrale statt Termix (TermixURL/APIKey werden dann nicht gebraucht).
	Central *CentralTarget
	DataDir string // sync state and history
	Getenv  func(string) string
}

// target is where the sync writes to.
func (cfg Config) target() engine.API {
	if cfg.Central != nil {
		return cfg.Central
	}
	return termix.New(cfg.TermixURL, cfg.APIKey, cfg.VerifySSL)
}

func (cfg Config) targetName() string {
	if cfg.Central != nil {
		return "Zentrale"
	}
	return "Termix"
}

// discoverTimeout bounds one source query.
var discoverTimeout = 5 * time.Minute

type RunResult struct {
	Start, End time.Time
	Profiles   []ProfileResult
	Failed     int // number of failed profiles
}

type ProfileResult struct {
	Name, Source                        string
	Created, Updated, Unchanged, Marked int
	Error                               string
}

// RunOnce syncs every profile once and logs one line per profile. It returns
// the number of profiles that failed; a failing profile does not stop others.
// Cancelling ctx starts no further profile; the one running finishes.
func RunOnce(ctx context.Context, cfg Config, f File, log io.Writer) int {
	return RunOnceDetailed(ctx, cfg, f, log).Failed
}

// RunOnceDetailed also reports each attempted or skipped profile in file order.
func RunOnceDetailed(ctx context.Context, cfg Config, f File, log io.Writer) (result RunResult) {
	result.Start = time.Now()
	defer func() { result.End = time.Now() }()
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		fmt.Fprintf(log, "Datenordner %s: %v\n", cfg.DataDir, err)
		for _, p := range f.Profiles {
			result.Profiles = append(result.Profiles, ProfileResult{Name: p.Name, Source: p.SourceType, Error: fmt.Sprintf("Datenordner %s: %v", cfg.DataDir, err)})
		}
		result.Failed = len(f.Profiles)
		return result
	}
	st := &store.Store{Dir: cfg.DataDir, Secrets: secrets.NewMemory()}
	api := cfg.target()
	s := store.Settings{SSHUser: f.Defaults.SSHUser, RDPUser: f.Defaults.RDPUser, RDPDomain: f.Defaults.RDPDomain,
		CredentialName: f.Defaults.CredentialName, ShareRoles: f.Defaults.ShareRoles}
	// Profiles whose secret variable names collide would share one secret
	// (and send it to both hosts) – skip all of them.
	conflict := secretConflicts(f.Profiles)
	for _, p := range f.Profiles {
		if ctx.Err() != nil {
			break
		}
		r := ProfileResult{Name: p.Name, Source: p.SourceType}
		if msg, bad := conflict[p.ID+"\x00"+p.Name]; bad {
			r.Error = msg
		} else if err := runProfile(context.WithoutCancel(ctx), cfg, st, api, s, p, log, &r); err != nil {
			r.Error = err.Error()
		}
		if r.Error != "" {
			fmt.Fprintf(log, "%s: Fehler – %s\n", p.Name, r.Error)
			result.Failed++
		}
		result.Profiles = append(result.Profiles, r)
	}
	return result
}

// secretConflicts maps profiles (key: ID, 0-byte, name) whose secret variable
// name is shared with another profile to an error message.
func secretConflicts(ps []store.Profile) map[string]string {
	byVar := map[string][]store.Profile{}
	for _, p := range ps {
		if k := secretKind(p); k != "" {
			n := EnvName(p.Name, k)
			byVar[n] = append(byVar[n], p)
		}
	}
	out := map[string]string{}
	for n, list := range byVar {
		if len(list) < 2 {
			continue
		}
		for _, p := range list {
			other := ""
			for _, q := range list {
				if q.ID != p.ID || q.Name != p.Name {
					other = q.Name
					break
				}
			}
			out[p.ID+"\x00"+p.Name] = fmt.Sprintf("%s und %s nutzen beide %s – Profil umbenennen (übersprungen, damit kein Passwort an das falsche System geht)", p.Name, other, n)
		}
	}
	return out
}

func runProfile(ctx context.Context, cfg Config, st *store.Store, api engine.API, s store.Settings, p store.Profile, log io.Writer, result *ProfileResult) error {
	start := time.Now()
	if p.SourceType == "netscan" {
		return fmt.Errorf("Netzwerk-Scans laufen im Container nicht (kein nmap)")
	}
	// Files exported by older versions name sub-folders with a backslash.
	creds, err := store.NormalizeCredFolders(p.CredByFolder)
	if err != nil {
		return err
	}
	p.CredByFolder = creds
	switch k := secretKind(p); k {
	case "TOKEN", "PASSWORD":
		name := EnvName(p.Name, k)
		v := cfg.Getenv(name)
		if v == "" {
			return fmt.Errorf("Umgebungsvariable %s fehlt – Profil übersprungen", name)
		}
		if k == "TOKEN" {
			p.Source.TokenValue = v
		} else {
			p.Source.Password = v
		}
	}
	p.OrphanPolicy = "mark"                 // the server never deletes
	p.Source.Host = safeHost(p.Source.Host) // no "user:pass@" in the URL, so errors and logs stay clean
	if noCertCheck(p) {
		fmt.Fprintf(log, "%s: WARNUNG – Zertifikat von %s wird nicht geprüft\n", p.Name, safeHost(p.Source.Host))
	}
	// Show where the credentials go, so a tampered profile file is noticed.
	switch p.SourceType {
	case "vmware", "proxmox":
		fmt.Fprintf(log, "%s: verbinde mit %s (Quelle %s)\n", p.Name, safeHost(p.Source.Host), p.SourceType)
	case "csv", "rdm":
		fmt.Fprintf(log, "%s: lese Datei %s (Quelle %s)\n", p.Name, p.Source.FilePath, p.SourceType)
	}

	dctx, cancel := context.WithTimeout(ctx, discoverTimeout)
	devs, err := sources.Discover(dctx, p.SourceType, p.Source)
	cancel()
	if err != nil {
		return err
	}
	hosts, err := api.ListHosts()
	if err != nil {
		return fmt.Errorf("%s: %w", cfg.targetName(), err)
	}
	// The status placeholder is not a synced host: never match, change or mark it.
	hosts = slices.DeleteFunc(hosts, IsStatusHost)
	state, err := st.State(p.ID)
	if err != nil {
		return err
	}
	plan := engine.BuildPlan(devs, hosts, state, p, s)
	rec, newState := engine.Execute(api, plan, p, s, engine.Options{Trigger: "server"})
	result.Created, result.Updated, result.Marked = rec.Created, rec.Updated, rec.Marked
	for _, item := range plan.Items {
		if item.Action == engine.Unchanged {
			result.Unchanged++
		}
	}
	if err := st.SaveState(p.ID, newState); err != nil {
		rec.Errors = append(rec.Errors, "Sync-Zustand speichern: "+err.Error())
		rec.Failed++
	}
	rec.Time = time.Now().Format(time.RFC3339)
	if rec.Created+rec.Updated+rec.Marked+rec.Failed > 0 {
		_ = st.AddHistory(rec)
	}
	fmt.Fprintf(log, "%s: %d Geräte, %d neu, %d geändert, %d markiert, %d Fehler (%s)\n", p.Name, sources.Importable(devs),
		rec.Created, rec.Updated, rec.Marked, rec.Failed, time.Since(start).Round(100*time.Millisecond))
	for _, e := range rec.Errors {
		fmt.Fprintf(log, "    %s\n", e)
	}
	if rec.Failed > 0 {
		return fmt.Errorf("%d Fehler beim Abgleich", rec.Failed)
	}
	return nil
}

// safeHost returns the host as written in the profile, without any
// "user:pass@" part, so the log never carries credentials.
func safeHost(h string) string {
	h = strings.TrimSpace(h)
	prefix := ""
	if m := schemeRe.FindString(h); m != "" {
		prefix, h = m, h[len(m):]
	}
	// A real host never contains "@", but a password may contain "/", "?", "#"
	// or even "://". So everything up to the last "@" counts as credentials.
	// (Rare side effect: an "@" inside a URL path is cut off too.)
	if i := strings.LastIndex(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	return prefix + h
}

var schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
