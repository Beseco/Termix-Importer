package hostsource

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/termix"
)

type fakeRemote struct {
	reachErr, listErr error
	hosts             []termix.Host
	calls             int
}

func (f *fakeRemote) List(context.Context) (Snapshot, error) {
	f.calls++
	if f.reachErr != nil {
		return Snapshot{}, fmt.Errorf("Termix nicht erreichbar: %v", f.reachErr)
	}
	if f.listErr != nil {
		return Snapshot{}, fmt.Errorf("Termix-Fehler: %v", f.listErr)
	}
	return Snapshot{Server: "http://termix.lan", Hosts: f.hosts, Folders: []string{"Tier0"}}, nil
}

var now = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func cfg(dir string, r Online) Config {
	return Config{Source: "termix", CacheDir: dir, Remote: r, Now: func() time.Time { return now }}
}

func online() *fakeRemote {
	return &fakeRemote{hosts: []termix.Host{{ID: 1, Name: "jump01", IP: "10.0.0.1", Port: 22}}}
}

func TestOnlineWritesCache(t *testing.T) {
	dir := t.TempDir()
	res, err := Load(cfg(dir, online()))
	if err != nil || res.Mode != ModeTermix || len(res.Hosts) != 1 || res.Server != "http://termix.lan" {
		t.Fatalf("online load: %+v, %v", res, err)
	}
	c, err := ReadCache(dir)
	if err != nil || len(c.Hosts) != 1 || !c.SavedAt.Equal(now) {
		t.Fatalf("cache not written: %+v, %v", c, err)
	}
}

func TestUnreachableUsesCache(t *testing.T) {
	dir := t.TempDir()
	Load(cfg(dir, online()))
	down := &fakeRemote{reachErr: errors.New("dial tcp: timeout")}
	res, err := Load(cfg(dir, down))
	if err != nil || res.Mode != ModeCache || len(res.Hosts) != 1 {
		t.Fatalf("want cache mode: %+v, %v", res, err)
	}
	if !strings.HasPrefix(res.Notice, "Termix nicht erreichbar") {
		t.Fatalf("notice: %q", res.Notice)
	}
	if down.calls != 1 {
		t.Fatalf("must not call the API after the reachability check failed (%d calls)", down.calls)
	}
}

func TestAPIErrorUsesCacheWithReason(t *testing.T) {
	dir := t.TempDir()
	Load(cfg(dir, online()))
	res, err := Load(cfg(dir, &fakeRemote{listErr: errors.New("401 Unauthorized")}))
	if err != nil || res.Mode != ModeCache || !strings.Contains(res.Notice, "401") {
		t.Fatalf("want cache mode with reason: %+v, %v", res, err)
	}
}

func TestUnreachableNoCache(t *testing.T) {
	_, err := Load(cfg(t.TempDir(), &fakeRemote{reachErr: errors.New("dial tcp: timeout")}))
	if err == nil || !strings.Contains(err.Error(), "keine Offline-Kopie") || !strings.Contains(err.Error(), "dial tcp") {
		t.Fatalf("want error naming both causes: %v", err)
	}
}

func TestNotConfiguredUsesCache(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(cfg(dir, nil)); err == nil || !strings.Contains(err.Error(), "Bitte zuerst Termix-Server und API-Key in den Einstellungen hinterlegen") {
		t.Fatalf("not configured, no cache: %v", err)
	}
	Load(cfg(dir, online()))
	res, err := Load(cfg(dir, nil))
	if err != nil || res.Mode != ModeCache {
		t.Fatalf("not configured with cache: %+v, %v", res, err)
	}
}

func TestFileMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hosts.json")
	WriteFile(path, sample())
	never := &fakeRemote{reachErr: errors.New("must not be called")}
	c := cfg(dir, never)
	c.Source, c.File = "file", path
	res, err := Load(c)
	if err != nil || res.Mode != ModeFile || len(res.Hosts) != 2 {
		t.Fatalf("file mode: %+v, %v", res, err)
	}
	if never.calls != 0 {
		t.Fatal("file mode must never contact Termix")
	}
	if _, err := os.Stat(filepath.Join(dir, CacheFile)); err == nil {
		t.Fatal("file mode must not write the offline copy")
	}
	c.File = ""
	if _, err := Load(c); err == nil || !strings.Contains(err.Error(), "Keine Hostdatei ausgewählt") {
		t.Fatalf("empty path: %v", err)
	}
	broken := filepath.Join(dir, "kaputt.json")
	os.WriteFile(broken, []byte("{"), 0o600)
	c.File = broken
	if _, err := Load(c); err == nil || !strings.Contains(err.Error(), broken) {
		t.Fatalf("broken file must name the path: %v", err)
	}
}

func TestBackOnline(t *testing.T) {
	dir := t.TempDir()
	Load(cfg(dir, online()))
	if res, _ := Load(cfg(dir, &fakeRemote{reachErr: errors.New("down")})); res.Mode != ModeCache {
		t.Fatalf("want cache first, got %q", res.Mode)
	}
	back := online()
	back.hosts = append(back.hosts, termix.Host{ID: 2, Name: "neu", IP: "10.0.0.9", Port: 22})
	res, err := Load(cfg(dir, back))
	if err != nil || res.Mode != ModeTermix || len(res.Hosts) != 2 {
		t.Fatalf("back online: %+v, %v", res, err)
	}
	if c, _ := ReadCache(dir); len(c.Hosts) != 2 {
		t.Fatalf("cache must be rewritten when back online: %d hosts", len(c.Hosts))
	}
}

type accessRemote struct{ fakeRemote }

func (f *accessRemote) List(ctx context.Context) (Snapshot, error) {
	s, err := f.fakeRemote.List(ctx)
	s.Access = map[int]HostAccess{1: {Connect: false, Manage: true, Reason: "Tier 0"}}
	return s, err
}

// Zentrale: live mode is "central"; the offline copy keeps the access info, but only for the same server.
func TestLoadCentralKeepsAccessInOfflineCopy(t *testing.T) {
	dir := t.TempDir()
	r := &accessRemote{fakeRemote{hosts: online().hosts}}
	c := Config{Source: ModeCentral, CacheDir: dir, Remote: r, CacheServer: "http://termix.lan", Now: func() time.Time { return now }}
	res, err := Load(c)
	if err != nil || res.Mode != ModeCentral || res.Access[1].Reason != "Tier 0" {
		t.Fatalf("live: %+v %v", res, err)
	}
	r.reachErr = errors.New("aus")
	res, err = Load(c)
	if err != nil || res.Mode != ModeCache || res.Access[1].Connect || !res.Access[1].Manage {
		t.Fatalf("offline: %+v %v", res, err)
	}
	c.CacheServer = "https://andere-zentrale"
	if _, err = Load(c); err == nil {
		t.Fatal("Kopie einer anderen Zentrale darf nicht angezeigt werden")
	}
	c.Remote = nil
	if _, err = Load(c); !errors.Is(err, ErrCentralNotConfigured) {
		t.Fatalf("ohne Adresse: %v", err)
	}
}
