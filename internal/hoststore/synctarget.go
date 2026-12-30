package hoststore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/serversync"
	"termix-explorer/internal/termix"
)

// SyncTarget lets the sync engine of this PC write into the Zentrale as the signed-in user
// (the Server-Sync uses serversync.CentralTarget with the operator token instead). The
// Zentrale checks the right „Verwalten“ for every single write.
type SyncTarget struct {
	Ctx   context.Context
	Store *Central

	hosts   map[int]termix.Host // as last listed; keeps the fields the engine does not know
	folders map[string]bool
}

var _ engine.API = (*SyncTarget)(nil)

// CheckManage tells beforehand if the user may not change anything at all in the Zentrale.
func (t *SyncTarget) CheckManage() error {
	body, err := t.Store.Call(t.Ctx, "GET", "me", nil)
	if err != nil {
		return err
	}
	var me struct{ Admin bool }
	if err := json.Unmarshal(body, &me); err != nil {
		return err
	}
	if me.Admin {
		return nil
	}
	snap, err := t.Store.List(t.Ctx)
	if err != nil {
		return err
	}
	if len(snap.ManagedFolders) > 0 || slices.ContainsFunc(snap.Hosts, func(h termix.Host) bool { return snap.Access[h.ID].Manage }) {
		return nil
	}
	return errors.New("Für den Sync in die Zentrale brauchst du in mindestens einem Ordner das Recht „Verwalten“. Ein Admin der Zentrale kann es dir geben")
}

func (t *SyncTarget) list() (hostsource.Snapshot, error) {
	snap, err := t.Store.List(t.Ctx)
	if err != nil {
		return snap, err
	}
	// The status placeholder of the Server-Sync is not a server: never match, change or mark it.
	snap.Hosts = slices.DeleteFunc(snap.Hosts, serversync.IsStatusHost)
	t.hosts, t.folders = map[int]termix.Host{}, map[string]bool{}
	for _, h := range snap.Hosts {
		t.hosts[h.ID] = h
	}
	for _, f := range snap.Folders {
		t.folders[f] = true
	}
	return snap, nil
}

func (t *SyncTarget) ListHosts() ([]termix.Host, error) {
	snap, err := t.list()
	return snap.Hosts, err
}

// hostFromPayload reads a payload the engine built for Termix as a host.
func hostFromPayload(p map[string]any) (termix.Host, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return termix.Host{}, err
	}
	m := map[string]any{}
	if err := json.Unmarshal(b, &m); err != nil {
		return termix.Host{}, err
	}
	return termix.HostFromAPI(m), nil
}

// ensureFolder creates a missing folder. Parents are created where the user may do that;
// a parent the user cannot see or manage is no reason to fail.
func (t *SyncTarget) ensureFolder(path string) error {
	if t.folders == nil {
		if _, err := t.list(); err != nil {
			return err
		}
	}
	if path == "" || t.folders[path] {
		return nil
	}
	parts := strings.Split(path, " / ")
	for i := range parts {
		p := strings.Join(parts[:i+1], " / ")
		if t.folders[p] {
			continue
		}
		if err := t.Store.CreateFolder(t.Ctx, p); err == nil {
			t.folders[p] = true
		} else if p == path {
			return fmt.Errorf("Ordner „%s“ anlegen: %w", p, err)
		}
	}
	return nil
}

// BulkImport creates new hosts; existing ones (address, port, user) are skipped as in Termix.
func (t *SyncTarget) BulkImport(payloads []map[string]any, _ bool, progress func(done, total int)) (termix.ImportResult, error) {
	var res termix.ImportResult
	snap, err := t.list()
	if err != nil {
		return res, err
	}
	known := map[string]bool{}
	for _, h := range snap.Hosts {
		known[h.ImportKey()] = true
	}
	for i, p := range payloads {
		h, err := hostFromPayload(p)
		if err == nil && known[h.ImportKey()] {
			res.Skipped++
		} else {
			if err == nil {
				err = t.ensureFolder(h.Folder)
			}
			if err == nil {
				_, err = t.Store.CreateHost(t.Ctx, h, termix.AuthEdit{})
			}
			if err != nil {
				res.Failed++
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", h.Name, err))
			} else {
				res.Success++
				known[h.ImportKey()] = true
			}
		}
		if progress != nil {
			progress(i+1, len(payloads))
		}
	}
	return res, nil
}

func (t *SyncTarget) UpdateHost(id int, payload map[string]any) error {
	h, err := hostFromPayload(payload)
	if err != nil {
		return err
	}
	if t.hosts == nil {
		if _, err := t.list(); err != nil {
			return err
		}
	}
	old, ok := t.hosts[id]
	if !ok {
		return termix.ErrNotFound
	}
	if err := t.ensureFolder(h.Folder); err != nil {
		return err
	}
	// Not part of a payload built from a host of the Zentrale: keep them.
	h.ID, h.Pin, h.StatusCheckEnabled, h.JumpHostIDs = id, old.Pin, old.StatusCheckEnabled, old.JumpHostIDs
	h.VNCPort, h.TelnetPort = old.VNCPort, old.TelnetPort
	if h.ConnectionType == termix.VNC && old.ConnectionType != termix.VNC {
		h.VNCPort = h.Port
	}
	return t.Store.UpdateHost(t.Ctx, h)
}

func (t *SyncTarget) MoveHosts(ids []int, folder string) error {
	if err := t.ensureFolder(folder); err != nil {
		return err
	}
	return t.Store.MoveHosts(t.Ctx, ids, folder)
}

func (t *SyncTarget) DeleteHost(id int) error { return t.Store.DeleteHost(t.Ctx, id) }

// The Zentrale knows neither stored credentials nor roles.
func (t *SyncTarget) ListCredentials() ([]termix.Credential, error) { return nil, nil }
func (t *SyncTarget) ListRoles() ([]termix.Role, error)             { return nil, nil }
func (t *SyncTarget) ShareHostWithRole(int, int) error              { return nil }
