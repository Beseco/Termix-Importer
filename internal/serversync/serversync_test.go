package serversync

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termixmock"
)

func TestEnvName(t *testing.T) {
	if n := EnvName("Proxmox Cluster", "TOKEN"); n != "SYNC_PROXMOX_CLUSTER_TOKEN" {
		t.Fatal(n)
	}
	if n := EnvName("Proxmox Süd", "TOKEN"); n != "SYNC_PROXMOX_S_D_TOKEN" {
		t.Fatal(n)
	}
}

func TestExportStripsSecrets(t *testing.T) {
	p := store.Profile{ID: "a", Name: "P1", SourceType: "proxmox", OrphanPolicy: "delete",
		Source: store.SourceConfig{VerifySSL: true, Host: "pve", User: "root@pam", Password: "geheim1", TokenName: "sync", TokenValue: "geheim2"}}
	data, env, warn := Export([]store.Profile{p}, Defaults{})
	s := string(data)
	if strings.Contains(s, "geheim1") || strings.Contains(s, "geheim2") {
		t.Fatalf("secrets in export: %s", s)
	}
	if !strings.Contains(s, `"folderOnCreate": true`) || !strings.Contains(s, `"orphanPolicy": "mark"`) {
		t.Fatalf("server defaults missing: %s", s)
	}
	if len(env) != 1 || env[0] != "SYNC_P1_TOKEN" {
		t.Fatalf("env %v", env)
	}
	if len(warn) != 1 || !strings.Contains(warn[0], "Freigabe") {
		t.Fatalf("warnings %v", warn)
	}
	if _, _, warn := Export([]store.Profile{p}, Defaults{ShareRoles: []string{"Ops"}}); len(warn) != 0 {
		t.Fatalf("roles from defaults must count: %v", warn)
	}
}

func csvProfile(t *testing.T, dir, content string) store.Profile {
	t.Helper()
	path := filepath.Join(dir, "hosts.csv")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return store.Profile{ID: "c", Name: "Liste", SourceType: "csv", OrphanPolicy: "delete",
		Source: store.SourceConfig{FilePath: path, Delimiter: ","}}
}

func mockConfig(t *testing.T) (*termixmock.Server, Config) {
	t.Helper()
	m := termixmock.New("tmx_test")
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return m, Config{TermixURL: srv.URL, APIKey: "Bearer tmx_test", VerifySSL: true,
		DataDir: filepath.Join(t.TempDir(), "data"), Getenv: func(string) string { return "" }}
}

func TestRunOnceCreatesAndMarks(t *testing.T) {
	m, cfg := mockConfig(t)
	dir := t.TempDir()
	f := File{Version: 1, Profiles: []store.Profile{csvProfile(t, dir, "name,ip,os\nweb,10.0.0.1,linux\ndb,10.0.0.2,linux\n")}}

	var log bytes.Buffer
	first := RunOnceDetailed(context.Background(), cfg, f, &log)
	if first.Start.IsZero() || first.End.Before(first.Start) || len(first.Profiles) != 1 || first.Profiles[0] != (ProfileResult{Name: f.Profiles[0].Name, Source: "csv", Created: 2}) {
		t.Fatalf("first: %+v", first)
	}
	if failed := first.Failed; failed != 0 || m.Len() != 2 {
		t.Fatalf("first run: failed=%d hosts=%d\n%s", failed, m.Len(), log.String())
	}
	f.Profiles[0] = csvProfile(t, dir, "name,ip,os\nweb,10.0.0.1,linux\n")
	log.Reset()
	second := RunOnceDetailed(context.Background(), cfg, f, &log)
	if second.Failed != 0 || len(second.Profiles) != 1 || second.Profiles[0].Unchanged != 1 || second.Profiles[0].Marked != 1 {
		t.Fatalf("second run failed:\n%s", log.String())
	}
	if m.Len() != 2 {
		t.Fatalf("server sync must never delete, hosts=%d", m.Len())
	}
	if !strings.Contains(log.String(), "1 markiert") {
		t.Fatalf("log: %s", log.String())
	}
	marked := 0
	for id := 1; id <= 2; id++ {
		if h := m.Host(id); h != nil && strings.Contains(strings.ToLower(str(h["tags"])), engine.OrphanTag) {
			marked++
		}
	}
	if marked != 1 {
		t.Fatalf("one host must carry %q", engine.OrphanTag)
	}
}

func TestRunOnceSkipsProfileWithoutSecret(t *testing.T) {
	m, cfg := mockConfig(t)
	pve := store.Profile{ID: "p", Name: "PVE", SourceType: "proxmox",
		Source: store.SourceConfig{Host: "127.0.0.1", Port: 1, User: "root@pam", TokenName: "sync"}}
	f := File{Version: 1, Profiles: []store.Profile{pve, csvProfile(t, t.TempDir(), "name,ip\nweb,10.0.0.1\n")}}
	var log bytes.Buffer
	result := RunOnceDetailed(context.Background(), cfg, f, &log)
	if len(result.Profiles) != len(f.Profiles) {
		t.Fatal(result)
	}
	for i, r := range result.Profiles {
		if r.Name != f.Profiles[i].Name || (r.Error == "") != (i == len(f.Profiles)-1) || !strings.Contains(log.String(), r.Error) {
			t.Fatalf("profile %d: %+v", i, r)
		}
	}
	failed := result.Failed
	if failed != 1 || m.Len() != 1 {
		t.Fatalf("failed=%d hosts=%d\n%s", failed, m.Len(), log.String())
	}
	if !strings.Contains(log.String(), "SYNC_PVE_TOKEN") {
		t.Fatalf("log must name the variable: %s", log.String())
	}
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []string:
		return strings.Join(t, ",")
	case []any:
		var parts []string
		for _, x := range t {
			parts = append(parts, str(x))
		}
		return strings.Join(parts, ",")
	}
	return ""
}

func TestExportWarnsNameCollisionAndNetscan(t *testing.T) {
	a := store.Profile{ID: "a", Name: "PVE-A", SourceType: "proxmox", ShareRoles: []string{"Ops"}, Source: store.SourceConfig{VerifySSL: true, User: "u", TokenName: "t"}}
	b := store.Profile{ID: "b", Name: "PVE A", SourceType: "proxmox", ShareRoles: []string{"Ops"}, Source: store.SourceConfig{VerifySSL: true, User: "u", TokenName: "t"}}
	n := store.Profile{ID: "n", Name: "Scan", SourceType: "netscan", ShareRoles: []string{"Ops"}}
	_, _, warn := Export([]store.Profile{a, b, n}, Defaults{})
	all := strings.Join(warn, "\n")
	if !strings.Contains(all, "SYNC_PVE_A_TOKEN") || !strings.Contains(all, "Scan") || len(warn) != 2 {
		t.Fatalf("warnings: %v", warn)
	}
}

func TestExportWarnsWithoutCertCheck(t *testing.T) {
	p := store.Profile{ID: "a", Name: "VC", SourceType: "vmware", ShareRoles: []string{"Ops"}, Source: store.SourceConfig{Host: "vc"}}
	_, _, warn := Export([]store.Profile{p}, Defaults{})
	if len(warn) != 1 || !strings.Contains(warn[0], "Zertifikat") {
		t.Fatalf("warnings: %v", warn)
	}
	p.Source.VerifySSL = true
	if _, _, warn := Export([]store.Profile{p}, Defaults{}); len(warn) != 0 {
		t.Fatalf("unexpected: %v", warn)
	}
	p.Source.VerifySSL = false
	p.SourceType = "csv"
	if _, _, warn := Export([]store.Profile{p}, Defaults{}); strings.Contains(strings.Join(warn, ""), "Zertifikat") {
		t.Fatalf("csv must not warn: %v", warn)
	}
}

func TestRunOnceSkipsProfilesSharingSecretName(t *testing.T) {
	m, cfg := mockConfig(t)
	secretEnv := cfg.Getenv
	cfg.Getenv = func(k string) string {
		if k == "SYNC_PVE_S_D_TOKEN" {
			return "geheim"
		}
		return secretEnv(k)
	}
	mk := func(id, name string) store.Profile {
		return store.Profile{ID: id, Name: name, SourceType: "proxmox",
			Source: store.SourceConfig{Host: "127.0.0.1", Port: 1, User: "root@pam", TokenName: "t"}}
	}
	f := File{Version: 1, Profiles: []store.Profile{mk("a", "PVE Süd"), mk("b", "PVE-S-d"),
		csvProfile(t, t.TempDir(), "name,ip\nweb,10.0.0.1\n")}}
	var log bytes.Buffer
	result := RunOnceDetailed(context.Background(), cfg, f, &log)
	if len(result.Profiles) != len(f.Profiles) {
		t.Fatal(result)
	}
	for i, r := range result.Profiles {
		if r.Name != f.Profiles[i].Name || (r.Error == "") != (i == len(f.Profiles)-1) || !strings.Contains(log.String(), r.Error) {
			t.Fatalf("profile %d: %+v", i, r)
		}
	}
	failed := result.Failed
	if failed != 2 || m.Len() != 1 {
		t.Fatalf("failed=%d hosts=%d\n%s", failed, m.Len(), log.String())
	}
	out := log.String()
	if !strings.Contains(out, "PVE Süd und PVE-S-d nutzen beide SYNC_PVE_S_D_TOKEN") || !strings.Contains(out, "PVE-S-d und PVE Süd nutzen beide") {
		t.Fatalf("log: %s", out)
	}
	if strings.Contains(out, "Geräte,") && strings.Count(out, "Geräte,") != 1 {
		t.Fatalf("conflicting profile must not run: %s", out)
	}
}

func TestLogShowsTargetHostButNoSecret(t *testing.T) {
	_, cfg := mockConfig(t)
	const secret = "geheim-Token-123"
	cfg.Getenv = func(string) string { return secret }
	pve := store.Profile{ID: "p", Name: "PVE", SourceType: "proxmox",
		Source: store.SourceConfig{Host: "admin:hunter2@127.0.0.1", Port: 1, User: "root@pam", TokenName: "sync"}}
	var log bytes.Buffer
	result := RunOnceDetailed(context.Background(), cfg, File{Version: 1, Profiles: []store.Profile{pve}}, &log)
	if len(result.Profiles) != 1 || result.Profiles[0].Error == "" {
		t.Fatal(result)
	}
	out := log.String() + result.Profiles[0].Error
	if !strings.Contains(out, "PVE: verbinde mit 127.0.0.1 (Quelle proxmox)") {
		t.Fatalf("host line missing: %s", out)
	}
	for _, bad := range []string{secret, "hunter2", "admin:"} {
		if strings.Contains(out, bad) {
			t.Fatalf("log leaks %q: %s", bad, out)
		}
	}
}

func TestSafeHost(t *testing.T) {
	for in, want := range map[string]string{
		"vc.local": "vc.local", "u:p@vc.local": "vc.local",
		"https://u:p@vc.local:443/sdk": "https://vc.local:443/sdk", "https://vc.local/a@b": "https://b",
		"u:pa/ss@vc.local": "vc.local", "u:p@ss/word@vc.local": "vc.local", "u:pa://ss@vc.local": "vc.local",
		"u:p@[::1]:8006": "[::1]:8006", "u:p@ss@vc.local": "vc.local", "https://u:p/x@vc.local/sdk": "https://vc.local/sdk",
	} {
		if got := safeHost(in); got != want {
			t.Errorf("safeHost(%q)=%q want %q", in, got, want)
		}
	}
}

// profiles.json exported by 2.12 names sub-folders "Server\Linux".
func TestRunOnceOldFolderRules(t *testing.T) {
	m, cfg := mockConfig(t)
	m.Creds = append(m.Creds,
		map[string]any{"id": 71, "name": "FolderCred", "username": "u"}, map[string]any{"id": 72, "name": "Standard", "username": "root"})
	p := csvProfile(t, t.TempDir(), "name,ip,os,folder\nweb,10.0.0.1,linux,Server/Linux\n")
	p.CredLinux = "Standard"
	p.CredByFolder = map[string]string{`Server\Linux`: "FolderCred"}
	var log bytes.Buffer
	if n := RunOnce(context.Background(), cfg, File{Version: 1, Profiles: []store.Profile{p}}, &log); n != 0 {
		t.Fatalf("%d failed: %s", n, log.String())
	}
	if h := m.Host(1); m.Len() != 1 || fmt.Sprint(h["credentialId"]) != "71" || h["folder"] != "Server / Linux" {
		t.Fatalf("wrong credential: %v", h)
	}
	p.CredByFolder["Server / Linux"] = "Standard"
	log.Reset()
	if n := RunOnce(context.Background(), cfg, File{Version: 1, Profiles: []store.Profile{p}}, &log); n != 1 || !strings.Contains(log.String(), "zwei verschiedene Zugangsdaten") {
		t.Fatalf("conflict must stop the profile: %d %s", n, log.String())
	}
	if _, _, warn := Export([]store.Profile{p}, Defaults{ShareRoles: []string{"Ops"}}); !strings.Contains(strings.Join(warn, "|"), "zwei verschiedene") {
		t.Fatalf("export must warn: %v", warn)
	}
}
