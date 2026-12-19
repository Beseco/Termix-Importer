package hostsource

import (
	"errors"
	"fmt"
	"log"
	"time"

	"termix-explorer/internal/termix"
)

// Where the current host list came from.
const (
	ModeTermix = "termix" // live from the Termix server
	ModeCache  = "cache"  // offline copy of the last Termix list
	ModeFile   = "file"   // host file, Termix is not used
)

// reachTimeout keeps the fallback quick: the API client itself waits up to 120 s.
const reachTimeout = 3 * time.Second

// Remote is the part of the Termix client the host list needs.
type Remote interface {
	Reachable(time.Duration) error
	ListHosts() ([]termix.Host, error)
	ListFolders() ([]string, error)
	BaseURL() string
}

// Result is the host list with where it came from.
type Result struct {
	Snapshot
	Mode   string
	Notice string // why the offline copy is shown
}

// Config selects the source.
type Config struct {
	Source   string // termix | file (Settings.HostSource)
	File     string // Settings.HostFile
	CacheDir string // data directory for the offline copy
	Remote   Remote // nil when Termix is not configured
	Now      func() time.Time
}

var errNotConfigured = errors.New("Bitte zuerst Termix-Server und API-Key in den Einstellungen hinterlegen")

// Load returns the host list: from the host file in file mode, otherwise from
// Termix (refreshing the offline copy) or — when Termix fails — the offline copy.
func Load(c Config) (Result, error) {
	if c.Source == ModeFile {
		if c.File == "" {
			return Result{}, errors.New("Keine Hostdatei ausgewählt — bitte in den Einstellungen festlegen")
		}
		s, err := ReadFile(c.File)
		if err != nil {
			return Result{}, err
		}
		return Result{Snapshot: s, Mode: ModeFile}, nil
	}

	s, err := fromTermix(c)
	if err == nil {
		if werr := WriteCache(c.CacheDir, s); werr != nil {
			log.Printf("offline copy not written: %v", werr)
		}
		return Result{Snapshot: s, Mode: ModeTermix}, nil
	}
	cached, cerr := ReadCache(c.CacheDir)
	if cerr != nil {
		if errors.Is(err, errNotConfigured) {
			return Result{}, err
		}
		return Result{}, fmt.Errorf("%v — %v", err, cerr)
	}
	return Result{Snapshot: cached, Mode: ModeCache, Notice: err.Error()}, nil
}

func fromTermix(c Config) (Snapshot, error) {
	if c.Remote == nil {
		return Snapshot{}, errNotConfigured
	}
	if err := c.Remote.Reachable(reachTimeout); err != nil {
		return Snapshot{}, fmt.Errorf("Termix nicht erreichbar: %v", err)
	}
	hosts, err := c.Remote.ListHosts()
	if err != nil {
		return Snapshot{}, fmt.Errorf("Termix-Fehler: %v", err)
	}
	folders, _ := c.Remote.ListFolders() // optional, as before
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	s := Snapshot{Version: formatVersion, SavedAt: now(), Server: c.Remote.BaseURL(), Hosts: hosts, Folders: folders}
	extractSyncStatus(&s)
	normalize(&s)
	return s, nil
}
