package serversync

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"termix-explorer/internal/termix"
)

// StatusTag marks the placeholder host in Termix that carries the sync status.
// The host is found by this tag, never by its name.
const StatusTag = "termix-sync:status"

const (
	statusName     = "Termix-Sync Status"
	statusIP       = "127.0.0.1"
	statusPort     = 1
	statusUser     = "termix-sync-status"
	maxErrorLength = 300
	maxStatusLine  = 64 * 1024 // bytes of the JSON status line
	maxResults     = 100
)

// Status is the machine-readable status line (first line of the host's notes).
type Status struct {
	Kind       string          `json:"kind"` // always "termix-sync-status"
	Version    int             `json:"version"`
	Time       string          `json:"time"` // end of the run, RFC 3339
	DurationMs int64           `json:"durationMs"`
	Profiles   int             `json:"profiles"`
	Failed     int             `json:"failed"`
	Results    []StatusProfile `json:"results"`
}

// StatusProfile is one profile's outcome; Error is sanitized.
type StatusProfile struct {
	Name      string `json:"name"`
	Source    string `json:"source"`
	Created   int    `json:"created"`
	Updated   int    `json:"updated"`
	Unchanged int    `json:"unchanged"`
	Marked    int    `json:"marked"`
	Error     string `json:"error,omitempty"`
}

// IsStatusHost reports whether h is the status placeholder: the tag alone is
// not enough, the marks written by WriteStatus must match too. So nobody can
// hide or overwrite a real host by tagging it.
func IsStatusHost(h termix.Host) bool {
	if h.IP != statusIP || h.Port != statusPort || h.Username != statusUser {
		return false
	}
	for _, t := range h.Tags {
		if strings.EqualFold(t, StatusTag) {
			return true
		}
	}
	return false
}

// ParseStatus reads the status from a status host's notes (first line).
func ParseStatus(notes string) (Status, error) {
	var s Status
	line, _, _ := strings.Cut(notes, "\n")
	if len(line) > maxStatusLine {
		return s, fmt.Errorf("Statuszeile zu groß")
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &s); err != nil {
		return s, fmt.Errorf("Statuszeile unlesbar: %w", err)
	}
	if s.Kind != "termix-sync-status" {
		return s, fmt.Errorf("keine Statuszeile des Sync")
	}
	if len(s.Results) > maxResults {
		return s, fmt.Errorf("Statuszeile enthält zu viele Ergebnisse")
	}
	for i := range s.Results {
		s.Results[i].Name = clip(s.Results[i].Name)
		s.Results[i].Source = clip(s.Results[i].Source)
		s.Results[i].Error = clip(s.Results[i].Error)
	}
	return s, nil
}

func clip(v string) string {
	if r := []rune(v); len(r) > maxErrorLength {
		return string(r[:maxErrorLength]) + "…"
	}
	return v
}

var credsInURL = regexp.MustCompile(`://[^/\s@]*@`)

// sanitize removes secrets from an error text: the profiles' secret values,
// "user:pass@" parts of URLs; long texts are cut.
func sanitize(msg string, secrets []string) string {
	for _, s := range secrets {
		if len(s) >= 3 {
			msg = strings.ReplaceAll(msg, s, "***")
		}
	}
	msg = credsInURL.ReplaceAllString(msg, "://")
	msg = strings.Join(strings.Fields(msg), " ")
	if r := []rune(msg); len(r) > maxErrorLength {
		msg = string(r[:maxErrorLength]) + "…"
	}
	return msg
}

// BuildStatus turns a run result into the status; secret values of the
// profiles (from the environment) are removed from error texts.
func BuildStatus(cfg Config, f File, r RunResult) Status {
	var secrets []string
	for _, p := range f.Profiles {
		if k := secretKind(p); k != "" && cfg.Getenv != nil {
			if v := cfg.Getenv(EnvName(p.Name, k)); v != "" {
				secrets = append(secrets, v)
			}
		}
	}
	st := Status{Kind: "termix-sync-status", Version: 1, Time: r.End.Format(time.RFC3339),
		DurationMs: r.End.Sub(r.Start).Milliseconds(), Profiles: len(r.Profiles), Failed: r.Failed,
		Results: make([]StatusProfile, 0, len(r.Profiles))}
	for _, p := range r.Profiles {
		st.Results = append(st.Results, StatusProfile{Name: p.Name, Source: p.Source, Created: p.Created,
			Updated: p.Updated, Unchanged: p.Unchanged, Marked: p.Marked, Error: sanitize(p.Error, secrets)})
	}
	return st
}

// notes renders the JSON line plus a human-readable text.
func (s Status) notes() string {
	j, _ := json.Marshal(s)
	var b strings.Builder
	b.Write(j)
	b.WriteString("\n\nTechnischer Statuseintrag des Termix-Sync (wird nach jedem Lauf überschrieben, bitte nicht löschen oder ändern).\n")
	fmt.Fprintf(&b, "Letzter Lauf: %s – %d Profile, %d mit Fehler\n", s.Time, s.Profiles, s.Failed)
	for _, p := range s.Results {
		if p.Error != "" {
			fmt.Fprintf(&b, "- %s: Fehler – %s\n", p.Name, p.Error)
		} else {
			fmt.Fprintf(&b, "- %s: %d neu, %d geändert, %d unverändert, %d markiert\n", p.Name, p.Created, p.Updated, p.Unchanged, p.Marked)
		}
	}
	return b.String()
}

// statusAPI is what the status needs of the target (Termix client or Zentrale).
type statusAPI interface {
	ListHosts() ([]termix.Host, error)
	UpdateHost(id int, payload map[string]any) error
	BulkImport(payloads []map[string]any, overwrite bool, progress func(done, total int)) (termix.ImportResult, error)
}

// WriteStatus stores the status in the placeholder host: created on the first
// run, updated afterwards (found by tag). The caller treats an error as a
// warning only.
func WriteStatus(api statusAPI, s Status) error {
	hosts, err := api.ListHosts()
	if err != nil {
		name := "Termix"
		if _, ok := api.(*CentralTarget); ok {
			name = "Zentrale"
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	for _, h := range hosts {
		if IsStatusHost(h) {
			h.Notes = s.notes()
			if err := api.UpdateHost(h.ID, h.UpdatePayload()); err != nil {
				return fmt.Errorf("Statuseintrag aktualisieren: %w", err)
			}
			return nil
		}
	}
	h := termix.Host{Name: statusName, IP: statusIP, Port: statusPort, Username: statusUser,
		ConnectionType: termix.SSH, AuthType: "none", Tags: []string{StatusTag}, Notes: s.notes()}
	res, err := api.BulkImport([]map[string]any{h.ImportPayload()}, false, nil)
	if err != nil {
		return fmt.Errorf("Statuseintrag anlegen: %w", err)
	}
	if res.Failed > 0 || res.Success == 0 {
		return fmt.Errorf("Statuseintrag anlegen: %v", res.Errors)
	}
	return nil
}

// WriteRunStatus builds and writes the status for a finished run.
func WriteRunStatus(cfg Config, f File, r RunResult) error {
	var api statusAPI = termix.New(cfg.TermixURL, cfg.APIKey, cfg.VerifySSL)
	if cfg.Central != nil {
		api = cfg.Central
	}
	return WriteStatus(api, BuildStatus(cfg, f, r))
}
