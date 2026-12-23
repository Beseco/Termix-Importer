package hoststore

import (
	"context"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
)

// readOnly is the base of the stores that only read: every write is refused.
type readOnly struct{}

func (readOnly) Caps() Caps                { return Caps{ReadOnly: true, Folders: true} }
func (readOnly) Access(termix.Host) Access { return Access{Connect: true, Reason: "nur lesen"} }
func (readOnly) CreateHost(context.Context, termix.Host, termix.AuthEdit) (termix.Host, error) {
	return termix.Host{}, ErrReadOnly
}
func (readOnly) UpdateHost(context.Context, termix.Host) error { return ErrReadOnly }
func (readOnly) UpdateHostAuth(context.Context, termix.Host, termix.AuthEdit) error {
	return ErrReadOnly
}
func (readOnly) DeleteHost(context.Context, int) error              { return ErrReadOnly }
func (readOnly) MoveHosts(context.Context, []int, string) error     { return ErrReadOnly }
func (readOnly) CreateFolder(context.Context, string) error         { return ErrReadOnly }
func (readOnly) RenameFolder(context.Context, string, string) error { return ErrReadOnly }
func (readOnly) DeleteFolder(context.Context, string) error         { return ErrReadOnly }

// File is a host file (jump hosts without access to Termix), read-only.
type File struct {
	readOnly
	Path string
}

func (f *File) Kind() string { return KindFile }
func (f *File) List(ctx context.Context) (hostsource.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return hostsource.Snapshot{}, err
	}
	return hostsource.ReadFile(f.Path)
}

// Cache is the offline copy of the last list in the data directory, read-only.
type Cache struct {
	readOnly
	Dir string
}

func (c *Cache) Kind() string { return KindCache }
func (c *Cache) List(ctx context.Context) (hostsource.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return hostsource.Snapshot{}, err
	}
	return hostsource.ReadCache(c.Dir)
}

var (
	_ Store = (*File)(nil)
	_ Store = (*Cache)(nil)
)
