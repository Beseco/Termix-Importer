package hostsource

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/termix"
)

func sample() Snapshot {
	return Snapshot{
		Version: 1,
		SavedAt: time.Date(2026, 12, 8, 9, 30, 0, 0, time.UTC),
		Server:  "http://termix.lan:8080",
		Hosts: []termix.Host{
			{ID: 1, Name: "jump01", IP: "10.0.0.1", Port: 22, ConnectionType: "ssh", Username: "admin", Folder: "Tier0",
				Tags: []string{"jump"}, JumpHostIDs: []int{}, WebEndpoints: []termix.WebEndpoint{}},
			{ID: 2, Name: "srv-geheim", IP: "10.0.0.2", Port: 22, ConnectionType: "ssh", Username: "root", Folder: "Tier0",
				Tags: []string{}, JumpHostIDs: []int{1},
				WebEndpoints: []termix.WebEndpoint{{ID: "w1", Label: "Admin", Scheme: "https", Port: 443, Access: "direct"}}},
		},
		Folders: []string{"Tier0"},
	}
}

func TestFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts.json")
	if err := WriteFile(path, sample()); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || len(got.Hosts) != 2 || got.Hosts[1].JumpHostIDs[0] != 1 {
		t.Fatalf("round trip lost data: %+v", got)
	}
	if len(got.Hosts[1].WebEndpoints) != 1 || got.Hosts[1].WebEndpoints[0].Label != "Admin" {
		t.Fatalf("web endpoints lost: %+v", got.Hosts[1].WebEndpoints)
	}
	if len(got.Folders) != 1 || got.Folders[0] != "Tier0" || !got.SavedAt.Equal(sample().SavedAt) {
		t.Fatalf("folders/savedAt lost: %+v", got)
	}
}

func TestReadFileErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "fehlt.json")
	if _, err := ReadFile(missing); err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("missing file must name the path: %v", err)
	}
	broken := filepath.Join(dir, "kaputt.json")
	os.WriteFile(broken, []byte(`{"hosts": [`), 0o600)
	if _, err := ReadFile(broken); err == nil || !strings.Contains(err.Error(), "Hostdatei") || !strings.Contains(err.Error(), broken) {
		t.Fatalf("broken file must say Hostdatei and the path: %v", err)
	}
	future := filepath.Join(dir, "v2.json")
	os.WriteFile(future, []byte(`{"version": 2, "hosts": []}`), 0o600)
	if _, err := ReadFile(future); err == nil || !strings.Contains(err.Error(), "nicht unterstützte Version") {
		t.Fatalf("unknown version must be refused: %v", err)
	}
}

func TestReadFileWithoutIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hand.json")
	os.WriteFile(path, []byte(`{"version":1,"hosts":[
		{"name":"a","ip":"10.0.0.1","port":22},
		{"id":7,"name":"b","ip":"10.0.0.2","port":22},
		{"name":"c","ip":"10.0.0.3","port":3389,"connectionType":"rdp"}]}`), 0o600)
	got, err := ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[int]bool{}
	for _, h := range got.Hosts {
		if h.ID <= 0 || ids[h.ID] {
			t.Fatalf("ids must be unique and positive: %+v", got.Hosts)
		}
		ids[h.ID] = true
	}
	if got.Hosts[1].ID != 7 {
		t.Fatalf("existing id must stay: %d", got.Hosts[1].ID)
	}
	if got.Hosts[0].Tags == nil || got.Hosts[0].JumpHostIDs == nil || got.Hosts[0].WebEndpoints == nil || got.Folders == nil {
		t.Fatal("slices must never be nil (frontend expects arrays)")
	}
}

func TestCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := WriteCache(dir, sample()); err != nil {
		t.Fatal(err)
	}
	got, err := ReadCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Hosts) != 2 || got.Hosts[1].Name != "srv-geheim" || got.Server != sample().Server {
		t.Fatalf("cache round trip lost data: %+v", got)
	}
	if runtime.GOOS == "windows" {
		raw, _ := os.ReadFile(filepath.Join(dir, CacheFile))
		if bytes.Contains(raw, []byte("srv-geheim")) {
			t.Fatal("cache must not contain host names in clear text")
		}
	}
}

func TestCacheMissingOrForeign(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadCache(dir); !errors.Is(err, ErrNoCache) {
		t.Fatalf("empty dir: want ErrNoCache, got %v", err)
	}
	os.WriteFile(filepath.Join(dir, CacheFile), []byte{0x01, 0x02, 0xfe, 0x99, 0x10}, 0o600)
	if _, err := ReadCache(dir); !errors.Is(err, ErrNoCache) {
		t.Fatalf("foreign/garbage cache: want ErrNoCache, got %v", err)
	}
}

func TestFileHasNoFreeTextSecrets(t *testing.T) {
	s := sample()
	s.Hosts[0].Notes = "root pw: Geheim123"
	s.Hosts[0].ProtocolAuth = map[string]termix.ProtocolLogin{"rdp": {Username: "adm", Fields: map[string]string{"domain": "KREIS", "token": "s3cr3t"}}}
	path := filepath.Join(t.TempDir(), "hosts.json")
	if err := WriteFile(path, s); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte("Geheim123")) || bytes.Contains(raw, []byte("s3cr3t")) {
		t.Fatalf("host file must not carry notes or unknown login fields:\n%s", raw)
	}
	got, _ := ReadFile(path)
	if got.Hosts[0].ProtocolAuth["rdp"].Fields["domain"] != "KREIS" || got.Hosts[0].ProtocolAuth["rdp"].Username != "adm" {
		t.Fatalf("domain and user must stay: %+v", got.Hosts[0].ProtocolAuth)
	}
	if s.Hosts[0].Notes == "" {
		t.Fatal("WriteFile must not modify the caller's hosts")
	}
}
