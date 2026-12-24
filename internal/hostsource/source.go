package hostsource

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"log"
	"time"
)

var ErrPasswordChange = errors.New("Bitte zuerst ein eigenes Passwort festlegen")

// Where the current host list came from.
const (
	ModePassword = "central-password"
	ModeLocal    = "local"
	ModeTermix   = "termix" // live from the Termix server
	ModeCache    = "cache"  // offline copy of the last Termix list
	ModeFile     = "file"   // host file, Termix is not used
	// ModeCentral: live from the Zentrale (Raxoon). Its offline copy is ModeCache again.
	ModeCentral = "central"
)

// Online is the live store the list comes from (a hoststore.Store, e.g.
// Termix). It returns hosts and folders; Load adds version, date and the
// Server-Sync status.
type Online interface {
	List(ctx context.Context) (Snapshot, error)
}

// Result is the host list with where it came from.
type Result struct {
	Snapshot
	Mode   string
	Notice string      // why the offline copy is shown
	Export *ExportInfo // signed export file: what was checked
}

// Config selects the source.
type Config struct {
	Source   string // termix | central | file (Settings.HostSource)
	File     string // Settings.HostFile
	CacheDir string // data directory for the offline copy
	Remote   Online // nil when the server is not configured
	// CacheServer: only an offline copy that came from this server is used ("" = any).
	CacheServer string
	Now         func() time.Time
	// Signed export file (Source == ModeExport): accepted public keys and where they came from.
	ExportKeys      []ed25519.PublicKey
	ExportKeySource string
}

var errNotConfigured = errors.New("Bitte zuerst Termix-Server und API-Key in den Einstellungen hinterlegen")

// ErrCentralNotConfigured: Settings has no address for the Zentrale.
var ErrCentralNotConfigured = errors.New("Bitte zuerst die Adresse der Zentrale in den Einstellungen eintragen")

// Load returns the host list: from the host file in file mode, otherwise from
// Termix (refreshing the offline copy) or — when Termix fails — the offline copy.
func Load(c Config) (Result, error) {
	if c.Source == ModeLocal {
		s, e := ReadLocal(c.CacheDir)
		return Result{Snapshot: s, Mode: ModeLocal}, e
	}
	if c.Source == ModeExport {
		return loadExport(c)
	}
	if c.Source == ModeFile {
		if c.File == "" {
			return Result{}, errors.New("Keine Hostdatei ausgewählt — bitte in den Einstellungen festlegen")
		}
		if keys, _, _ := ExportKeys(""); len(keys) > 0 {
			return Result{}, errors.New("Auf diesem PC sind nur unterschriebene Exportdateien erlaubt — bitte als Hostquelle „Exportdatei“ wählen")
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
		mode := ModeTermix
		if c.Source == ModeCentral {
			mode = ModeCentral
		}
		return Result{Snapshot: s, Mode: mode}, nil
	}
	if errors.Is(err, ErrPasswordChange) {
		// Eine gesperrte Sitzung darf auch keine Offline-Kopie anzeigen.
		return Result{Mode: ModePassword, Snapshot: Snapshot{Server: c.CacheServer, Access: map[int]HostAccess{}}}, nil
	}
	cached, cerr := ReadCache(c.CacheDir)
	if cerr == nil && c.CacheServer != "" && cached.Server != c.CacheServer {
		cerr = ErrNoCache // the copy belongs to another server
	}
	if cerr != nil {
		if errors.Is(err, errNotConfigured) || errors.Is(err, ErrCentralNotConfigured) {
			return Result{}, err
		}
		return Result{}, fmt.Errorf("%v — %v", err, cerr)
	}
	return Result{Snapshot: cached, Mode: ModeCache, Notice: err.Error()}, nil
}

func fromTermix(c Config) (Snapshot, error) {
	if c.Remote == nil {
		if c.Source == ModeCentral {
			return Snapshot{}, ErrCentralNotConfigured
		}
		return Snapshot{}, errNotConfigured
	}
	s, err := c.Remote.List(context.Background())
	if err != nil {
		return Snapshot{}, err
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	s.Version = formatVersion
	s.SavedAt = now()
	extractSyncStatus(&s)
	normalize(&s)
	return s, nil
}
