// Package hoststore is the layer between the Explorer and the place the hosts
// are stored (concept docs/konzepte/raxoon-3.0.md, section 1). The App only
// talks to Store. Termix is the first implementation; the offline copy and the
// host file are read-only ones. Things only Termix has (stored credentials,
// roles, web endpoints, status checks) are in TermixExtras, which the App asks
// for by type assertion.
package hoststore

import (
	"context"
	"errors"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
)

// Kinds of stores.
const (
	KindTermix = "termix"
	KindCache  = "cache"
	KindFile   = "file"
)

var (
	// ErrReadOnly: the whole store is read-only.
	ErrReadOnly = errors.New("Dieser Speicherort ist nur zum Lesen")
	// ErrUnsupported: the store cannot do this.
	ErrUnsupported = errors.New("Dieser Speicherort unterstützt das nicht")
)

// Caps says what a store can do as a whole.
type Caps struct {
	ReadOnly     bool // no create/update/delete at all
	Folders      bool // folders are stored (empty ones too)
	WebEndpoints bool // see TermixExtras
}

// Access is what the current user may do with one host.
type Access struct {
	Connect bool
	Manage  bool
	Account string // account to connect with, "" = the host's own user
	Reason  string // why something is greyed out
}

// Store is a place the hosts live in. The data model is termix.Host with tags
// and folders ("A / B").
type Store interface {
	Kind() string
	Caps() Caps
	// List returns hosts and folders as stored. Callers add Version, SavedAt
	// and the Sync status extraction (see hostsource.Load).
	List(ctx context.Context) (hostsource.Snapshot, error)
	// Access tells what the user may do with h.
	Access(h termix.Host) Access

	// CreateHost adds a host; auth is the "Anmeldung" part of the dialog.
	CreateHost(ctx context.Context, h termix.Host, auth termix.AuthEdit) (termix.Host, error)
	// UpdateHost writes the host fields only (no login change).
	UpdateHost(ctx context.Context, h termix.Host) error
	// UpdateHostAuth writes the host with a login edit.
	UpdateHostAuth(ctx context.Context, h termix.Host, auth termix.AuthEdit) error
	DeleteHost(ctx context.Context, id int) error
	// MoveHosts puts hosts into a folder ("" = none). Returns termix.ErrNotFound
	// where the server cannot do it in one call.
	MoveHosts(ctx context.Context, ids []int, folder string) error
	// CreateFolder returns termix.ErrNotFound where empty folders are not stored.
	CreateFolder(ctx context.Context, name string) error
	RenameFolder(ctx context.Context, oldName, newName string) error
	DeleteFolder(ctx context.Context, name string) error
}

// TermixExtras is what only the Termix store offers.
type TermixExtras interface {
	BaseURL() string
	HostWebURL(id int) string
	ListCredentials() ([]termix.Credential, error)
	ListRoles() ([]termix.Role, error)
	ShareHostWithRole(hostID, roleID int) error
	SetWebEndpoints(hostID int, endpoints []termix.WebEndpoint) error
	Statuses() (map[int]string, error)
	ResolveLogin(h termix.Host, protocol string) termix.Login
	RenameOldFolders(confirmed []string) ([]termix.FolderRename, error)
}
