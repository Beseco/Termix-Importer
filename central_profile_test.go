package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"termix-explorer/internal/logins"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// The login profile chosen at a server must reach the Zentrale and be used when connecting.
func TestCentralLoginProfileIsKeptAndUsed(t *testing.T) {
	a, srv := centralApp(t, "Nachname")
	a.ctx = context.Background()
	fp, err := a.CentralProbe(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.TrustCentral(srv.URL, fp); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	old := askTrust
	t.Cleanup(func() { askTrust = old })
	askTrust = func(context.Context, string, string) bool { return true }
	if _, err := a.SaveLoginProfiles([]logins.Profile{{Name: "Supertux", User: "tux", Method: logins.MethodPassword, AllowSave: true}}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Secrets.Set(logins.SecretKey("Supertux"), "geheim"); err != nil {
		t.Fatal(err)
	}
	profile := termix.AuthEdit{Mode: termix.AuthProfile, Profile: "Supertux"}
	tag := logins.Tag("Supertux")

	// second PC: fresh application, same Zentrale
	reload := func(id int) termix.Host {
		t.Helper()
		st, _ := a.store.Settings()
		other := &store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()}
		if err := other.SaveSettings(st); err != nil {
			t.Fatal(err)
		}
		b := NewApp(other)
		if _, err := b.LoadHosts(); err != nil {
			t.Fatal(err)
		}
		return mustHost(t, b, id)
	}

	created, err := a.CreateHost(termix.Host{Name: "Neu", IP: "192.0.2.9", Port: 22, Folder: "Firma",
		ConnectionType: termix.SSH, Tags: []string{"linux"}}, profile)
	if err != nil {
		t.Fatal(err)
	}
	if got := reload(created.ID).Tags; !slices.Equal(got, []string{"linux", tag}) {
		t.Fatalf("Anlegen: Tags = %v", got)
	}

	h := mustHost(t, a, created.ID)
	h.Tags = []string{"linux"}
	if err := a.SaveHost(h, termix.AuthEdit{Mode: termix.AuthNone}); err != nil {
		t.Fatal(err)
	}
	if got := reload(h.ID).Tags; !slices.Equal(got, []string{"linux"}) {
		t.Fatalf("Keine: Tags = %v", got)
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}

	// Without a profile the prompt suggests the user of the host, not the own account.
	h = mustHost(t, a, h.ID)
	h.Username = "Supertux"
	if err := a.SaveHost(h, termix.AuthEdit{}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	h = mustHost(t, a, h.ID)
	if tgt, res, ok := a.sshTarget(attempt{}, h, "", "", ""); !ok || tgt.User != "Supertux" {
		t.Fatalf("SSH-Benutzer: %+v %+v", tgt, res)
	}

	// Choosing the profile on an existing server: connect with it, no prompt.
	if err := a.SaveHost(h, profile); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	h = mustHost(t, a, h.ID)
	if !slices.Contains(reload(h.ID).Tags, tag) {
		t.Fatal("Ändern: Profil fehlt nach dem Neuladen")
	}
	if tgt, res, ok := a.sshTarget(attempt{}, h, "", "", ""); !ok || tgt.User != "tux" || tgt.Password != "geheim" {
		t.Fatalf("Profil beim Verbinden: %q %+v", tgt.User, res)
	}
	if err := a.SaveHost(h, termix.AuthEdit{Mode: termix.AuthProfile}); err == nil || !strings.Contains(err.Error(), "Anmeldeprofil") {
		t.Fatalf("leeres Profil: %v", err)
	}

	// RDP: the RDP user of the host, the account of the Zentrale only as fallback.
	win, err := a.CreateHost(termix.Host{Name: "Win", IP: "192.0.2.10", Port: 3389, Folder: "Firma",
		ConnectionType: termix.RDP, RDPUser: "verwalter"}, termix.AuthEdit{Mode: termix.AuthNone})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	w := mustHost(t, a, win.ID)
	if _, _, err := a.rdpOptions(attempt{}, w, "", ""); err == nil || err.Error() != "auth-required:verwalter" {
		t.Fatalf("RDP-Benutzer: %v", err)
	}
	w.RDPUser = ""
	if _, _, err := a.rdpOptions(attempt{}, w, "", ""); err == nil || err.Error() != "auth-required:Nachname" {
		t.Fatalf("RDP-Rückfall: %v", err)
	}
}
