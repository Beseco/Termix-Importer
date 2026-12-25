package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"termix-explorer/internal/secrets"
)

func newStore(t *testing.T) (*Store, *secrets.Memory) {
	t.Helper()
	mem := secrets.NewMemory()
	return &Store{Dir: t.TempDir(), Secrets: mem}, mem
}

func TestSettingsKeepAPIKeyOutOfFile(t *testing.T) {
	s, mem := newStore(t)
	if err := s.SaveSettings(Settings{TermixURL: "http://t", APIKey: "tmx_secret"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(s.Dir, "settings.json"))
	if strings.Contains(string(b), "tmx_secret") {
		t.Fatal("api key written to file")
	}
	if mem.Data["api_key"] != "tmx_secret" {
		t.Fatal("api key not in secret store")
	}
	got, _ := s.Settings()
	if got.APIKey != "tmx_secret" || got.TermixURL != "http://t" {
		t.Fatalf("%+v", got)
	}
}

func TestProfilesSecretsAndUniqueNames(t *testing.T) {
	s, mem := newStore(t)
	p, err := s.SaveProfile(Profile{Name: "VC", SourceType: "vmware", Source: SourceConfig{Host: "vc", Password: "pw"}})
	if err != nil || p.ID == "" {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(s.Dir, "profiles.json"))
	if strings.Contains(string(b), `"pw"`) || mem.Data["profile/"+p.ID+"/password"] != "pw" {
		t.Fatal("password not moved to secret store")
	}
	if _, err := s.SaveProfile(Profile{Name: "vc", SourceType: "csv"}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	got, err := s.Profile("vc")
	if err != nil || got.Source.Password != "pw" || got.OrphanPolicy != "keep" {
		t.Fatalf("%+v %v", got, err)
	}
	_ = s.SaveState(p.ID, map[string]int{"k": 1})
	if err := s.DeleteProfile(p.ID); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.State(p.ID); len(st) != 0 || len(mem.Data) != 0 {
		t.Fatal("delete must clear state and secrets")
	}
}

func TestMigrateV1(t *testing.T) {
	s, mem := newStore(t)
	home := t.TempDir()
	mem.Data["vcenter_password"] = "vcpw"
	_ = os.WriteFile(filepath.Join(home, ".termix-importer.json"), []byte(`{
		"termix_url":"http://10.0.0.1:8880","api_key":"legacy","verify_ssl":false,
		"ssh_user":"admin","share_roles":["Ops"],"vcenter_host":"vc01","vcenter_user":"fb",
		"vcenter_skip_ssl":true,"rdm_file_path":"C:/x.json","rdm_include_vnc":true}`), 0o600)
	_ = os.WriteFile(filepath.Join(home, ".termix-explorer-profiles.json"), []byte(`[
		{"name":"VMWare","source_type":"vmware","folder_mapping":{"A/B":"X\\Y"},
		 "credential_rules":{"_default_linux":"L","Schulen":"S"},"tags":[],"share_roles":[]},
		{"name":"RDM","source_type":"rdm","folder_mapping":{},"credential_rules":{}}]`), 0o600)

	s.MigrateV1(home)

	st, _ := s.Settings()
	if st.TermixURL != "http://10.0.0.1:8880" || st.APIKey != "legacy" || st.SSHUser != "admin" || st.ShareRoles[0] != "Ops" {
		t.Fatalf("settings %+v", st)
	}
	vc, err := s.Profile("VMWare")
	if err != nil || vc.Source.Host != "vc01" || vc.Source.Password != "vcpw" || vc.Source.VerifySSL ||
		vc.FolderMapping["A/B"] != `X\Y` || vc.CredLinux != "L" || vc.CredByFolder["Schulen"] != "S" {
		t.Fatalf("vmware profile %+v %v", vc, err)
	}
	rdm, _ := s.Profile("RDM")
	if rdm.Source.FilePath != "C:/x.json" || !rdm.Source.IncludeVNC || !rdm.Source.IncludeRDP {
		t.Fatalf("rdm profile %+v", rdm.Source)
	}
	// Second run must not duplicate anything.
	s.MigrateV1(home)
	if ps, _ := s.Profiles(); len(ps) != 2 {
		t.Fatalf("profiles duplicated: %d", len(ps))
	}
}

func TestDefaultHostSourceIsTermix(t *testing.T) {
	s, _ := newStore(t)
	st, err := s.Settings()
	if err != nil || st.HostSource != "termix" {
		t.Fatalf("default host source: %q, %v", st.HostSource, err)
	}
	os.WriteFile(filepath.Join(s.Dir, "settings.json"), []byte(`{"hostSource":""}`), 0o600)
	if st, _ := s.Settings(); st.HostSource != "termix" {
		t.Fatalf("empty host source must read as termix: %q", st.HostSource)
	}
}

// Profiles of older versions name sub-folders "Server\Linux".
func TestCredByFolderOldNotation(t *testing.T) {
	s, _ := newStore(t)
	write := func(rules string) Profile {
		t.Helper()
		_ = os.WriteFile(filepath.Join(s.Dir, "profiles.json"), []byte(`[{"id":"a","name":"P","credByFolder":`+rules+`}]`), 0o600)
		p, err := s.Profile("a")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := write(`{"Server\\Linux":"FolderCred","Server / Linux":"FolderCred","Web":"W"}`)
	if len(p.CredByFolder) != 2 || p.CredByFolder["Server / Linux"] != "FolderCred" || p.CredByFolder["Web"] != "W" {
		t.Fatalf("%v", p.CredByFolder)
	}
	// contradicting rules: kept for the choice on the Sync page, reported by the sync
	p = write(`{"Server\\Linux":"A","Server / Linux":"B"}`)
	if len(p.CredByFolder) != 2 {
		t.Fatalf("%v", p.CredByFolder)
	}
	if _, err := NormalizeCredFolders(p.CredByFolder); err == nil || !strings.Contains(err.Error(), "Server / Linux") {
		t.Fatalf("conflict must be reported: %v", err)
	}
	if p = write(`null`); p.CredByFolder == nil {
		t.Fatal("nil map")
	}
}

func TestAskedFolders(t *testing.T) {
	s, _ := newStore(t)
	for _, f := range [][]string{{`A\B`}, {`A\B`, `C\D`}} {
		if err := s.AddAskedFolders("https://T1/", f); err != nil {
			t.Fatal(err)
		}
	}
	if a := s.AskedFolders("https://t1"); len(a) != 2 || !a[`C\D`] {
		t.Fatalf("%v", a)
	}
	if a := s.AskedFolders("https://t2"); len(a) != 0 {
		t.Fatalf("other server: %v", a)
	}
}

func TestMigrateLegacyCopiesOnceAndKeepsOld(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "TermixExplorer")
	oldWeb := filepath.Join(root, "TermixExplorer.exe")
	for f, c := range map[string]string{
		"settings.json":          `{"termixUrl":"http://t"}`,
		"logins.json":            `[{"name":"Admin"}]`,
		"asked_folders.json":     `{"a":1}`,
		"offline/hosts.json":     `[]`,
		"bin/rdphost.exe":        "x",
		"settings.json.tmp":      "halb",
		"webview/EBWebView/junk": "nicht uebernehmen",
	} {
		p := filepath.Join(oldDir, f)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		_ = os.WriteFile(p, []byte(c), 0o600)
	}
	_ = os.MkdirAll(filepath.Join(oldWeb, "EBWebView"), 0o700)
	_ = os.WriteFile(filepath.Join(oldWeb, "EBWebView", "Local Storage"), []byte("fav"), 0o600)

	s := &Store{Dir: filepath.Join(root, "Raxoon"), Secrets: secrets.NewMemory()}
	_ = os.MkdirAll(s.Dir, 0o700)
	if n := s.MigrateLegacy(oldDir, oldWeb); n != 5 {
		t.Fatalf("kopiert: %d, erwartet 5", n)
	}
	for _, f := range []string{"settings.json", "logins.json", "asked_folders.json", "offline/hosts.json", "webview/EBWebView/Local Storage", legacyMarker} {
		if _, err := os.Stat(filepath.Join(s.Dir, f)); err != nil {
			t.Errorf("fehlt: %s", f)
		}
	}
	for _, f := range []string{"bin", "settings.json.tmp", "webview/EBWebView/junk"} {
		if _, err := os.Stat(filepath.Join(s.Dir, f)); err == nil {
			t.Errorf("darf nicht übernommen werden: %s", f)
		}
	}
	if got, _ := s.Settings(); got.TermixURL != "http://t" {
		t.Errorf("Einstellungen nicht lesbar: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(oldDir, "settings.json")); err != nil {
		t.Error("alter Ordner wurde verändert")
	}
	// zweiter Start: nichts mehr; neue Änderungen bleiben
	_ = os.WriteFile(filepath.Join(s.Dir, "settings.json"), []byte(`{"termixUrl":"http://neu"}`), 0o600)
	if n := s.MigrateLegacy(oldDir, oldWeb); n != 0 {
		t.Errorf("zweiter Lauf kopiert %d", n)
	}
	if got, _ := s.Settings(); got.TermixURL != "http://neu" {
		t.Error("neue Einstellungen überschrieben")
	}
}

func TestProfileByFolderAndStatePerTarget(t *testing.T) {
	s := &Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()}
	p, err := s.SaveProfile(Profile{Name: "P", SourceType: "csv", ProfileByFolder: map[string]string{`Server\Linux`: "alt", "Server / Linux": " neu ", `A\B`: "x", "Leer": " "}})
	if err != nil {
		t.Fatal(err)
	}
	p, _ = s.Profile(p.ID)
	if len(p.ProfileByFolder) != 2 || p.ProfileByFolder["Server / Linux"] != "neu" || p.ProfileByFolder["A / B"] != "x" {
		t.Fatalf("%v", p.ProfileByFolder)
	}
	p.ProfileByFolder["Web"] = "a,b"
	if _, err := s.SaveProfile(p); err == nil || !strings.Contains(err.Error(), "Komma") {
		t.Fatalf("Komma: %v", err)
	}
	central := StateKey(p.ID, "https://Zentrale:8443/")
	if StateKey(p.ID, "") != p.ID || central != StateKey(p.ID, "https://zentrale:8443") {
		t.Fatal(central)
	}
	s.SaveState(p.ID, map[string]int{"k": 1})
	s.SaveState(central, map[string]int{"k": 2})
	if a, _ := s.State(p.ID); a["k"] != 1 {
		t.Fatal(a)
	}
	if err := s.DeleteProfile(p.ID); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{p.ID, central} {
		if m, _ := s.State(k); len(m) != 0 {
			t.Fatalf("%s nicht gelöscht: %v", k, m)
		}
	}
}
