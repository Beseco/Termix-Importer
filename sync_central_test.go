package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

func connectCentral(t *testing.T, a *App, url string) {
	t.Helper()
	fp, err := a.CentralProbe(url)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.TrustCentral(url, fp); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
}

func csvProfile(t *testing.T, a *App, folder string) (store.Profile, func(string)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hosts.csv")
	write := func(rows string) {
		if err := os.WriteFile(path, []byte("name,ip,os,folder\n"+rows), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := a.SaveProfile(store.Profile{Name: "Liste", SourceType: "csv", Source: store.SourceConfig{FilePath: path, Delimiter: ","},
		FolderMapping: map[string]string{"Q": folder}, DefaultFolder: "Firma", OrphanPolicy: "delete",
		CredLinux: "Alt", CredByFolder: map[string]string{folder: "Termix-Zugang"}, ShareRoles: []string{"Team"},
		LoginProfile: "Allgemein", ProfileByFolder: map[string]string{folder: "Supertux"}})
	if err != nil {
		t.Fatal(err)
	}
	return p, write
}

// With the Zentrale the sync on this PC reads and writes there, never in Termix.
func TestSyncWritesIntoCentral(t *testing.T) {
	a, srv := centralApp(t, "Nachname")
	termixCalls := 0
	tmx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { termixCalls++; w.WriteHeader(500) }))
	defer tmx.Close()
	s, _ := a.store.Settings()
	s.TermixURL, s.APIKey, s.CredentialName = tmx.URL, "tmx_test", "Standard"
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	p, write := csvProfile(t, a, "Firma / Linux")
	write("web,10.0.0.1,linux,Q\ndb,10.0.0.2,linux,\nfremd,10.0.0.3,linux,\n")
	// Host ids remembered from Termix mean other servers in the Zentrale.
	if err := a.store.SaveState(p.ID, map[string]int{"csv:web": 1, "web": 1, "10.0.0.1": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PreviewSync(p.ID); err == nil {
		t.Fatal("ohne verbundene Zentrale darf es keine Vorschau geben")
	}
	connectCentral(t, a, srv.URL)

	plan, err := a.PreviewSync(p.ID)
	if err != nil || plan.Counts["create"] != 3 || plan.Counts["update"]+plan.Counts["orphan"] != 0 {
		t.Fatalf("Vorschau: %+v %v", plan.Counts, err)
	}
	for _, it := range plan.Items {
		if it.Credential != "" {
			t.Fatalf("Termix-Zugangsdaten in der Vorschau: %q", it.Credential)
		}
	}
	rec, err := a.RunSync(p.ID, false, nil)
	if err != nil || rec.Created != 3 || rec.Failed != 0 {
		t.Fatalf("%+v %v", rec, err)
	}
	load := func() map[string]termix.Host {
		r, err := a.LoadHosts()
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]termix.Host{}
		for _, h := range r.Hosts {
			m[h.Name] = h
		}
		return m
	}
	hosts := load()
	if h := hosts["web"]; h.Folder != "Firma / Linux" || logins.FromTags(h.Tags) != "Supertux" {
		t.Fatalf("web: %+v", h)
	}
	if h := hosts["db"]; h.Folder != "Firma" || logins.FromTags(h.Tags) != "Allgemein" {
		t.Fatalf("db: %+v", h)
	}
	if len(hosts) != 7 {
		t.Fatalf("vorhandene Server fehlen: %d", len(hosts))
	}

	// The Termix rules stay in the profile, the state of Termix stays as it was.
	if q, _ := a.store.Profile(p.ID); q.CredLinux != "Alt" || q.CredByFolder["Firma / Linux"] != "Termix-Zugang" || q.LastRun == "" {
		t.Fatalf("Profil: %+v", q)
	}
	if st, _ := a.store.State(p.ID); len(st) != 3 || st["web"] != 1 {
		t.Fatalf("Termix-Stand verändert: %v", st)
	}

	// Rename, chosen login profile and jump host stay; vanished server only with confirmation.
	web := hosts["web"]
	web.JumpHostIDs, web.Tags = []int{hosts["A"].ID}, logins.SetTag(web.Tags, "Eigenes")
	c, err := a.backend()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateHost(a.bg(), web); err != nil {
		t.Fatal(err)
	}
	write("web-neu,10.0.0.1,linux,Q\ndb,10.0.0.2,linux,Q\n")
	if plan, err = a.PreviewSync(p.ID); err != nil || plan.Counts["orphan"] != 1 {
		t.Fatalf("%+v %v", plan.Counts, err)
	}
	if rec, err = a.RunSync(p.ID, true, nil); err != nil || rec.Failed != 0 || rec.Deleted != 1 {
		t.Fatalf("%+v %v", rec, err)
	}
	hosts = load()
	if h := hosts["web-neu"]; len(h.JumpHostIDs) != 1 || logins.FromTags(h.Tags) != "Eigenes" || h.ID != web.ID {
		t.Fatalf("web-neu: %+v", h)
	}
	if _, ok := hosts["fremd"]; ok || hosts["db"].Folder != "Firma / Linux" {
		t.Fatalf("%+v", hosts)
	}
	if termixCalls != 0 {
		t.Fatalf("Termix wurde %d-mal angesprochen", termixCalls)
	}

	// A preview is only valid for the place it was made for.
	if _, err := a.PreviewSync(p.ID); err != nil {
		t.Fatal(err)
	}
	s, _ = a.store.Settings()
	s.HostSource = hostsource.ModeTermix
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RunSync(p.ID, true, nil); err == nil || !strings.Contains(err.Error(), "Vorschau neu laden") {
		t.Fatalf("Ziel gewechselt: %v", err)
	}
	if termixCalls != 0 {
		t.Fatal("Plan der Zentrale in Termix ausgeführt")
	}
}

func TestSyncIntoCentralNeedsManage(t *testing.T) {
	a, srv := centralApp(t, "Nachname")
	connectCentral(t, a, srv.URL)
	// A folder outside „Firma“ must be refused by the Zentrale with a clear reason.
	p, write := csvProfile(t, a, "Fremd")
	write("web,10.0.0.1,linux,Q\n")
	if _, err := a.PreviewSync(p.ID); err != nil {
		t.Fatal(err)
	}
	rec, err := a.RunSync(p.ID, false, nil)
	if err != nil || rec.Created != 0 || rec.Failed != 1 || !strings.Contains(strings.Join(rec.Errors, " "), "Verwalten") {
		t.Fatalf("%+v %v", rec, err)
	}

	b, srv2 := centralApp(t, "Unbekannt")
	connectCentral(t, b, srv2.URL)
	p, write = csvProfile(t, b, "Firma")
	write("web,10.0.0.1,linux,Q\n")
	if _, err := b.PreviewSync(p.ID); err == nil {
		t.Fatal("ohne Rechte keine Vorschau")
	} else {
		t.Log(err)
	}
}

// The command line works with device sign-in; with passwords it says what to do instead.
func TestCLITargetCentral(t *testing.T) {
	a, srv := centralApp(t, "Nachname")
	connectCentral(t, a, srv.URL)
	p, write := csvProfile(t, a, "Firma")
	write("web,10.0.0.1,linux,Q\n")
	if code := cliSync(a.store, []string{p.Name}); code != 0 {
		t.Fatalf("Exit-Code %d", code)
	}
	if r, err := a.LoadHosts(); err != nil || len(r.Hosts) != 5 {
		t.Fatalf("%d %v", len(r.Hosts), err)
	}

	b, srv2 := centralAppMode(t, "Nachname", false, true)
	fp, err := b.CentralProbe(srv2.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.TrustCentral(srv2.URL, fp); err != nil {
		t.Fatal(err)
	}
	if _, err := cliTarget(b.store); err == nil || !strings.Contains(err.Error(), "Server-Sync") {
		t.Fatalf("Passwort-Anmeldung: %v", err)
	}
}
