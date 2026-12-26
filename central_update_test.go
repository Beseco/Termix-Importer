package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
)

func TestCentralUpdateNurBestaetigteVersion(t *testing.T) {
	a := NewApp(&store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()})
	if err := a.store.SaveSettings(store.Settings{HostSource: "central", CentralURL: "https://127.0.0.1:1"}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "3.4.0"} {
		if _, err := a.runCentralUpdate(v, time.Second, time.Millisecond); err == nil || !strings.Contains(err.Error(), "zuerst ein Update-Paket") {
			t.Errorf("ohne gewähltes Paket (%q): %v", v, err)
		}
	}
	a.centralUpd.path, a.centralUpd.version = "x.rxu", "3.4.0"
	if _, err := a.runCentralUpdate("3.5.0", time.Second, time.Millisecond); err == nil || !strings.Contains(err.Error(), "zuerst ein Update-Paket") {
		t.Errorf("andere Version als bestätigt: %v", err)
	}
	a.centralUpd.running = true
	if _, err := a.runCentralUpdate("3.4.0", time.Second, time.Millisecond); !errors.Is(err, errUpdateRunning) {
		t.Errorf("zweites Update: %v", err)
	}
}

// Gegen eine echte Zentrale samt Starter im Container; nur aus tools/test-update-zentrale.sh.
func TestCentralUpdateReal(t *testing.T) {
	url := os.Getenv("RAXOON_UPDATE_ZENTRALE")
	if url == "" {
		t.Skip("nur mit tools/test-update-zentrale.sh")
	}
	dir := os.Getenv("RAXOON_UPDATE_PAKETE")
	user := func(account, password string) *App {
		a := NewApp(&store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()})
		if err := a.store.SaveSettings(store.Settings{HostSource: "central", CentralURL: url}); err != nil {
			t.Fatal(err)
		}
		fp, err := a.CentralProbe(url)
		if err == nil {
			err = a.TrustCentral(url, fp)
		}
		if err == nil {
			err = a.CentralLogin(account, "Startpasswort-1", false)
		}
		if err == nil {
			err = a.CentralChangePassword("Startpasswort-1", password)
		}
		if err != nil {
			t.Fatalf("%s: %v", account, err)
		}
		return a
	}
	const pw = "Eigenes-Passwort-1"
	chef, kollege := user("chef", pw), user("kollege", pw)

	st, err := chef.CentralUpdateStatus()
	if err != nil || !st.Supported || !st.Ready || st.Busy || st.Version != "3.3.0" || st.LastTo != "" {
		t.Fatalf("Stand vorher: %+v %v", st, err)
	}
	// Ohne Adminrecht: weder prüfen noch hochladen, auch nicht an der Prüfung vorbei.
	good := filepath.Join(dir, "gut.rxu")
	if _, err := kollege.checkCentralUpdate(good); err == nil || !strings.Contains(err.Error(), "Berechtigung") {
		t.Errorf("Kollege prüft: %v", err)
	}
	send := func(a *App, file string) error {
		c, err := a.centralAdminClient()
		if err != nil {
			return err
		}
		f, err := os.Open(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		_, err = c.SendUpdate(context.Background(), f, nil)
		return err
	}
	if err := send(kollege, "gut.rxu"); err == nil {
		t.Error("Kollege durfte hochladen")
	}
	if _, err := kollege.CentralUpdateStatus(); err == nil {
		t.Error("Kollege sieht den Stand")
	}
	for file, want := range map[string]string{"fremd.rxu": "stammt nicht von uns", "alt.rxu": "nimmt nur neuere an"} {
		if _, err := chef.checkCentralUpdate(filepath.Join(dir, file)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", file, err)
		}
	}
	// Ein verändertes Programm fällt erst beim ganzen Hochladen auf.
	if err := send(chef, "veraendert.rxu"); err == nil || !strings.Contains(err.Error(), "beschädigt oder wurde verändert") {
		t.Errorf("verändert: %v", err)
	}

	update := func(a *App, file string) CentralUpdateResult {
		o, err := a.checkCentralUpdate(filepath.Join(dir, file))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		r, err := a.runCentralUpdate(o.Version, 90*time.Second, 500*time.Millisecond)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		return r
	}
	if r := update(chef, "gut.rxu"); !r.OK || r.Version != "3.4.0" || !r.LoginNeeded {
		t.Fatalf("Update: %+v", r)
	}
	if err := chef.CentralLogin("chef", pw, false); err != nil {
		t.Fatalf("Anmeldung nach dem Update: %v", err)
	}
	if r, err := chef.LoadHosts(); err != nil || len(r.Hosts) != 1 || r.Hosts[0].Name != "bestand-server" {
		t.Errorf("Daten nach dem Update: %+v %v", r, err)
	}
	if st, err := chef.CentralUpdateStatus(); err != nil || !st.LastOK || st.LastTo != "3.4.0" || st.Version != "3.4.0" {
		t.Errorf("Stand danach: %+v %v", st, err)
	}
	// Defekte, aber echte Fassung: zurück auf die bisherige; den Grund gibt es nach der Anmeldung.
	if r := update(chef, "defekt.rxu"); r.OK || r.Version != "3.4.0" {
		t.Errorf("defekte Fassung: %+v", r)
	}
	if err := chef.CentralLogin("chef", pw, false); err != nil {
		t.Fatal(err)
	}
	if st, err := chef.CentralUpdateStatus(); err != nil || st.LastOK || !strings.Contains(st.LastMessage, "3.6.0 ist nicht richtig gestartet") {
		t.Errorf("Grund: %+v %v", st, err)
	}
	log, err := chef.CentralAdmin("GET", "audit", "")
	for _, want := range []string{"kein Admin der Zentrale", "stammt nicht von uns", "nimmt nur neuere an", "beschädigt oder wurde verändert", "3.3.0 → 3.4.0", "3.4.0 → 3.6.0"} {
		if err != nil || !strings.Contains(log, want) {
			t.Errorf("Protokoll ohne %q (%v)", want, err)
		}
	}
}
