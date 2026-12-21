package hoststore

import (
	"context"
	"fmt"
	"time"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
)

// reachTimeout keeps the offline fallback quick: the API client itself waits up to 120 s.
const reachTimeout = 3 * time.Second

// Termix is the store behind the Termix server. Special cases (status host,
// tags, UpdatePayloadWithAuth) stay in the termix package it calls.
type Termix struct{ c *termix.Client }

// NewTermix wraps a Termix client.
func NewTermix(c *termix.Client) *Termix { return &Termix{c: c} }

var (
	_ Store        = (*Termix)(nil)
	_ TermixExtras = (*Termix)(nil)
)

func (t *Termix) Kind() string { return KindTermix }
func (t *Termix) Caps() Caps   { return Caps{Folders: true, WebEndpoints: true} }

// Access: Termix decides on its own, so everything is allowed here.
func (t *Termix) Access(termix.Host) Access { return Access{Connect: true, Manage: true} }

func (t *Termix) List(ctx context.Context) (hostsource.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return hostsource.Snapshot{}, err
	}
	if err := t.c.Reachable(reachTimeout); err != nil {
		return hostsource.Snapshot{}, fmt.Errorf("Termix nicht erreichbar: %v", err)
	}
	hosts, err := t.c.ListHosts()
	if err != nil {
		return hostsource.Snapshot{}, fmt.Errorf("Termix-Fehler: %v", err)
	}
	folders, _ := t.c.ListFolders() // optional, as before
	return hostsource.Snapshot{Server: t.c.BaseURL(), Hosts: hosts, Folders: folders}, nil
}

// Hosts lists the hosts without the reachability pre-check (connection test).
func (t *Termix) Hosts() ([]termix.Host, error) { return t.c.ListHosts() }

func (t *Termix) CreateHost(ctx context.Context, h termix.Host, auth termix.AuthEdit) (termix.Host, error) {
	if err := ctx.Err(); err != nil {
		return termix.Host{}, err
	}
	payload, err := h.CreatePayloadWithAuth(auth)
	if err != nil {
		return termix.Host{}, err
	}
	return t.c.CreateHost(payload)
}

func (t *Termix) UpdateHost(ctx context.Context, h termix.Host) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.c.UpdateHost(h.ID, h.UpdatePayload())
}

func (t *Termix) UpdateHostAuth(ctx context.Context, h termix.Host, auth termix.AuthEdit) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.c.UpdateHostWithAuth(h, auth)
}

func (t *Termix) DeleteHost(ctx context.Context, id int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.c.DeleteHost(id)
}

func (t *Termix) MoveHosts(ctx context.Context, ids []int, folder string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.c.MoveHosts(ids, folder)
}

func (t *Termix) CreateFolder(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.c.CreateFolder(name)
}

func (t *Termix) RenameFolder(ctx context.Context, oldName, newName string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.c.RenameFolder(oldName, newName)
}

// DeleteFolder: Termix DELETE /folders/:name/hosts also deletes hosts, even ones added after a check.
func (t *Termix) DeleteFolder(context.Context, string) error { return ErrUnsupported }

// ── TermixExtras ──

func (t *Termix) BaseURL() string                               { return t.c.BaseURL() }
func (t *Termix) HostWebURL(id int) string                      { return t.c.HostWebURL(id) }
func (t *Termix) ListCredentials() ([]termix.Credential, error) { return t.c.ListCredentials() }
func (t *Termix) ListRoles() ([]termix.Role, error)             { return t.c.ListRoles() }
func (t *Termix) ShareHostWithRole(hostID, roleID int) error {
	return t.c.ShareHostWithRole(hostID, roleID)
}
func (t *Termix) SetWebEndpoints(id int, eps []termix.WebEndpoint) error {
	return t.c.SetWebEndpoints(id, eps)
}
func (t *Termix) Statuses() (map[int]string, error) { return t.c.Statuses() }
func (t *Termix) ResolveLogin(h termix.Host, protocol string) termix.Login {
	return t.c.ResolveLogin(h, protocol)
}
func (t *Termix) RenameOldFolders(confirmed []string) ([]termix.FolderRename, error) {
	return termix.RenameOldFolders(t.c, confirmed)
}
