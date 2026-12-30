// Package hostsource decides where the host list comes from: Termix live,
// the local offline copy of the last Termix list (when Termix is down), or a
// host file (jump hosts without access to Termix). Neither the copy nor the
// file contain secrets: termix.Host has no secret fields.
package hostsource

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"termix-explorer/internal/dpapi"
	"termix-explorer/internal/termix"
)

// CacheFile is the offline copy in the data directory (DPAPI-protected).
const CacheFile = "hosts-cache.bin"

const formatVersion = 1

// ErrNoCache: there is no usable offline copy (missing, or written by
// another Windows user or PC).
var ErrNoCache = errors.New("keine Offline-Kopie vorhanden")

// Snapshot is a host list as stored in the offline copy and the host file.
type Snapshot struct {
	ManagedFolders []string  `json:"-"` // live permissions only
	Version        int       `json:"version"`
	SavedAt        time.Time `json:"savedAt"`
	// ExpiresAt: only in a signed export file – after this date the Explorer warns (but still shows the list).
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	Server    string    `json:"server"` // Termix URL it came from, "" for a hand-written file
	// Account: who was signed in at the Zentrale when the offline copy was written
	// ("" for Termix, files and older copies).
	Account string        `json:"account,omitempty"`
	Hosts   []termix.Host `json:"hosts"`
	Folders []string      `json:"folders"`
	// SyncStatus is the notes text of the Server-Sync status host (see
	// serversync.StatusTag). The host itself is removed from Hosts.
	SyncStatus string `json:"syncStatus,omitempty"`
	// Access is what the Zentrale allows per host ID (only with the Zentrale as source).
	Access map[int]HostAccess `json:"access,omitempty"`
}

// HostAccess is what the current user may do with one host of the Zentrale.
type HostAccess struct {
	Connect bool   `json:"connect"`
	Manage  bool   `json:"manage"`
	Account string `json:"account,omitempty"` // account to connect with (tier account)
	Domain  string `json:"domain,omitempty"`
	Tier    int    `json:"tier"`
	Reason  string `json:"reason,omitempty"` // why it is greyed out
	// Credential is the team login at this host (nil = none); it goes before every other login.
	Credential *HostCredential `json:"credential,omitempty"`
}

// HostCredential names a team login of the Zentrale (shared password or SSH key), never its secret.
type HostCredential struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`               // password | key
	Usable   bool   `json:"usable"`             // this user may connect with it
	Reason   string `json:"reason,omitempty"`   // why not
	Username string `json:"username,omitempty"` // "" = the user of the host
}

// ReadFile reads a host file (plain JSON).
func ReadFile(path string) (Snapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, fmt.Errorf("Hostdatei %s nicht lesbar: %w", path, err)
	}
	s, err := decode(b)
	if err != nil {
		return Snapshot{}, fmt.Errorf("Hostdatei %s: %w", path, err)
	}
	return s, nil
}

// WriteFile writes a host file (indented JSON, plain text). Free-text fields
// that may hold secrets are left out: notes and login fields other than the
// domain.
func WriteFile(path string, s Snapshot) error {
	b, err := json.MarshalIndent(StripSecrets(s), "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, b, 0o644)
}

// StripSecrets returns s without free-text fields that may hold secrets (notes,
// login fields other than the domain) and sets the format version.
func StripSecrets(s Snapshot) Snapshot {
	s.Version = formatVersion
	hosts := make([]termix.Host, len(s.Hosts))
	for i, h := range s.Hosts {
		h.Notes = ""
		pa := make(map[string]termix.ProtocolLogin, len(h.ProtocolAuth))
		for proto, l := range h.ProtocolAuth {
			if d, ok := l.Fields["domain"]; ok {
				l.Fields = map[string]string{"domain": d}
			} else {
				l.Fields = map[string]string{}
			}
			pa[proto] = l
		}
		h.ProtocolAuth = pa
		hosts[i] = h
	}
	s.Hosts = hosts
	s.Access = nil
	s.Account = ""
	return s
}

// ReadCache reads the offline copy from dir.
func ReadCache(dir string) (Snapshot, error) {
	b, err := os.ReadFile(filepath.Join(dir, CacheFile))
	if err != nil {
		return Snapshot{}, ErrNoCache
	}
	plain, err := dpapi.Unprotect(b)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w (nicht entschlüsselbar: %v)", ErrNoCache, err)
	}
	s, err := decode(plain)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w (%v)", ErrNoCache, err)
	}
	return s, nil
}

// RemoveCache deletes the offline copy if it came from server ("" = any).
func RemoveCache(dir, server string) {
	if s, err := ReadCache(dir); err == nil && (server == "" || s.Server == server) {
		if err := os.Remove(filepath.Join(dir, CacheFile)); err != nil {
			log.Printf("offline copy not removed: %v", err)
		}
	}
}

// RemoveCacheOfOthers deletes the offline copy of server unless it was written for
// account: after another user signed in, an outage must not show the predecessor's list.
// Copies without account (older versions) are removed too — the next list rewrites them.
func RemoveCacheOfOthers(dir, server, account string) {
	if s, err := ReadCache(dir); err == nil && !strings.EqualFold(s.Account, account) {
		RemoveCache(dir, server)
	}
}

// WriteCache stores the offline copy in dir, readable only by this Windows user.
func WriteCache(dir string, s Snapshot) error {
	return writeProtected(dir, CacheFile, s)
}
func WriteLocal(dir string, s Snapshot) error { return writeProtected(dir, "einzelplatz.bin", s) }
func writeProtected(dir, name string, s Snapshot) error {
	s.Version = formatVersion
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	enc, err := dpapi.Protect(b)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, name), enc, 0o600)
}

func decode(b []byte) (Snapshot, error) {
	var probe struct {
		Format string `json:"format"`
	}
	if json.Unmarshal(b, &probe) == nil && probe.Format != "" {
		return Snapshot{}, errors.New("Das ist eine unterschriebene Exportdatei — bitte als Hostquelle „Exportdatei“ wählen")
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return Snapshot{}, fmt.Errorf("kein gültiges JSON: %v", err)
	}
	if s.Version == 0 {
		s.Version = formatVersion // hand-written files may omit it
	}
	if s.Version != formatVersion {
		return Snapshot{}, fmt.Errorf("nicht unterstützte Version %d", s.Version)
	}
	normalize(&s)
	return s, nil
}

// normalize gives hosts without id unique ids and replaces nil slices.
func normalize(s *Snapshot) {
	next := 1
	for _, h := range s.Hosts {
		if h.ID >= next {
			next = h.ID + 1
		}
	}
	for i := range s.Hosts {
		h := &s.Hosts[i]
		if h.ID <= 0 {
			h.ID = next
			next++
		}
		if h.Tags == nil {
			h.Tags = []string{}
		}
		if h.JumpHostIDs == nil {
			h.JumpHostIDs = []int{}
		}
		if h.WebEndpoints == nil {
			h.WebEndpoints = []termix.WebEndpoint{}
		}
		if h.ProtocolAuth == nil {
			h.ProtocolAuth = map[string]termix.ProtocolLogin{}
		}
	}
	if s.Hosts == nil {
		s.Hosts = []termix.Host{}
	}
	if s.Folders == nil {
		s.Folders = []string{}
	}
}

func writeAtomic(path string, b []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ReadLocal never falls back to another source on a damaged list.
func ReadLocal(dir string) (Snapshot, error) {
	b, e := os.ReadFile(filepath.Join(dir, "einzelplatz.bin"))
	if errors.Is(e, os.ErrNotExist) {
		s := Snapshot{}
		normalize(&s)
		return s, nil
	}
	if e != nil {
		return Snapshot{}, e
	}
	plain, e := dpapi.Unprotect(b)
	if e != nil {
		return Snapshot{}, e
	}
	return decode(plain)
}
