package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"encoding/pem"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/termix"
)

func keyText(t *testing.T, priv any, pass string) string {
	t.Helper()
	b, err := ssh.MarshalPrivateKey(priv, "")
	if pass != "" {
		b, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(pass))
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(b))
}

func keyProfile() *logins.Profile {
	return &logins.Profile{Name: "Supertux", User: "tux", Method: logins.MethodKey, AllowSave: true}
}

// Storing, renaming, removing: the key follows its profile and never leaves the key file.
func TestLoginKeyLifecycle(t *testing.T) {
	a := profileApp(t, keyProfile(), "", 22)
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	text := keyText(t, priv, "phrase")
	secret := strings.Split(text, "\n")[3]
	path := filepath.Join(t.TempDir(), "id_test")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.SetLoginKey("Supertux", "", path, "falsch"); err == nil || !strings.Contains(err.Error(), "passt nicht") {
		t.Fatal(err)
	}
	if err := a.SetLoginKey("Gibt es nicht", text, "", "phrase"); err == nil {
		t.Fatal("Schlüssel ohne Profil gespeichert")
	}
	if err := a.SetLoginKey("supertux", "", path, "phrase"); err != nil {
		t.Fatal(err)
	}
	list, err := a.GetLoginProfiles()
	if err != nil || !list[0].HasSecret || list[0].KeyType != "Ed25519" || list[0].KeyFingerprint == "" {
		t.Fatalf("%+v %v", list, err)
	}

	// Neither the answer to the UI, nor a profile file, nor any file but the key file holds it.
	ui, _ := json.Marshal(list)
	export, err := logins.Export(list)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(a.exportSnapshot(nil))
	for name, b := range map[string][]byte{"Oberfläche": ui, "Weitergabe": export, "Hostliste": snapshot} {
		if bytes.Contains(b, []byte(secret)) || bytes.Contains(b, []byte("PRIVATE")) || bytes.Contains(b, []byte("phrase")) {
			t.Fatal("Schlüssel in: " + name)
		}
	}
	keyFiles := func() (n int) {
		t.Helper()
		_ = filepath.WalkDir(a.store.Dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if filepath.Base(filepath.Dir(p)) == "keys" {
				n++
				return nil
			}
			if b, _ := os.ReadFile(p); bytes.Contains(b, []byte("PRIVATE")) || bytes.Contains(b, []byte("phrase")) {
				t.Fatal("Schlüssel in " + p)
			}
			return nil
		})
		return n
	}
	if keyFiles() != 1 {
		t.Fatal("eine Schlüsseldatei erwartet")
	}

	list[0].Name = "Neuer Name"
	if list, err = a.SaveLoginProfiles(list); err != nil || !list[0].HasSecret || list[0].KeyType != "Ed25519" {
		t.Fatalf("Umbenennen: %+v %v", list, err)
	}
	r, _ := rsa.GenerateKey(rand.Reader, 4096)
	if err := a.SetLoginKey("Neuer Name", keyText(t, r, ""), "", ""); err != nil {
		t.Fatal(err)
	}
	if list, _ = a.GetLoginProfiles(); list[0].KeyType != "RSA 4096" || keyFiles() != 1 {
		t.Fatalf("Ersetzen: %+v", list)
	}
	if err := a.DeleteLoginKey("Neuer Name"); err != nil || keyFiles() != 0 {
		t.Fatal("Entfernen", err)
	}

	set := func() {
		t.Helper()
		list, _ := a.GetLoginProfiles()
		list[0].Method, list[0].AllowSave = logins.MethodKey, true
		if _, err := a.SaveLoginProfiles(list); err != nil {
			t.Fatal(err)
		}
		if err := a.SetLoginKey("Neuer Name", text, "", "phrase"); err != nil || keyFiles() != 1 {
			t.Fatal(err)
		}
	}
	set()
	list, _ = a.GetLoginProfiles()
	list[0].AllowSave = false
	if list, err = a.SaveLoginProfiles(list); err != nil || list[0].HasSecret || keyFiles() != 0 {
		t.Fatalf("Speichern verboten: %+v %v", list, err)
	}
	if err := a.SetLoginKey("Neuer Name", text, "", "phrase"); err == nil || keyFiles() != 0 {
		t.Fatal("trotz „Speichern verboten“ gespeichert")
	}
	set()
	if _, err := a.SaveLoginProfiles(nil); err != nil || keyFiles() != 0 {
		t.Fatal("Profil gelöscht, Schlüssel noch da", err)
	}
}

func TestLoginKeyConnect(t *testing.T) {
	a := profileApp(t, keyProfile(), "", 22)
	// No key yet: said at once, without asking the server.
	r := a.SSHOpen("s", 76, "", "", "", 80, 24, false)
	if r.OK || r.Code != "key-missing" || !strings.Contains(r.Message, "Anmeldeprofile") {
		t.Fatalf("%+v", r)
	}
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	if err := a.SetLoginKey("Supertux", keyText(t, priv, ""), "", ""); err != nil {
		t.Fatal(err)
	}
	h := a.hosts[76]
	tgt, _, ok := a.sshTarget(attempt{}, h, "", "", "")
	if !ok || !tgt.KeyOnly || tgt.Key == "" || tgt.NeedAgent {
		t.Fatal("gespeicherter Schlüssel nicht benutzt")
	}
	// A typed password is used instead of the key.
	if tgt, _, ok = a.sshTarget(attempt{}, h, "", "geheim", ""); !ok || tgt.Key != "" || tgt.Password != "geheim" || !tgt.KeyOnly {
		t.Fatal("eingetipptes Passwort")
	}
	if _, err := a.ConnectHost(76); err == nil || !strings.Contains(err.Error(), "als Tab öffnen") {
		t.Fatal(err)
	}
	// Remote Desktop and VNC cannot use it: they never see it and ask for the password.
	h.ConnectionType = termix.RDP
	if lg := a.login(h); lg.Key != "" || lg.KeyOnly {
		t.Fatal("Schlüssel an RDP")
	}
	if _, _, err := a.rdpOptions(attempt{}, h, "", ""); err == nil || !strings.HasPrefix(err.Error(), "auth-required:tux") {
		t.Fatal(err)
	}
	h.ConnectionType = termix.VNC
	if _, hint := a.vncPassword(h, "", false); !strings.Contains(hint, "nicht für VNC") {
		t.Fatal(hint)
	}
	// Zentrale: a profile named like the tier account brings its key along.
	h.ConnectionType, h.Tags = termix.SSH, nil
	a.access = map[int]hostsource.HostAccess{76: {Connect: true, Account: "Supertux"}}
	if lg := a.withTierAccount(h, termix.Login{}); !lg.KeyOnly || lg.Key == "" || lg.User != "Supertux" {
		t.Fatal("Schlüssel des Tier-Kontos nicht benutzt")
	}
}

// Against real OpenSSH servers, see tools/test-schluessel.sh.
func TestLoginKeyReal(t *testing.T) {
	server := os.Getenv("RAXOON_KEY_TEST")
	if server == "" {
		t.Skip("nur mit tools/test-schluessel.sh")
	}
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	old := askTrust
	defer func() { askTrust = old }()
	askTrust = func(context.Context, string, string) bool { t.Error("Rückfrage trotz Schlüssel"); return false }

	open := func(f func(a *App, trust string) SSHResult, file, pass string, jump bool) SSHResult {
		t.Helper()
		a := profileApp(t, keyProfile(), "", 22)
		if err := a.SetLoginKey("Supertux", "", filepath.Join(os.Getenv("RAXOON_KEYS"), file), pass); err != nil {
			t.Fatal(err)
		}
		h := a.hosts[76]
		h.IP = server
		if jump {
			h.JumpHostIDs = []int{77}
			a.hosts[77] = termix.Host{ID: 77, Name: "sprung", IP: os.Getenv("RAXOON_KEY_JUMP"), Port: 22, ConnectionType: termix.SSH, Tags: h.Tags}
		}
		a.hosts[76] = h
		var r SSHResult
		trust := ""
		for range 3 { // one question per new server
			if r = f(a, trust); r.Code != "hostkey-unknown" {
				break
			}
			trust = r.Fingerprint
		}
		return r
	}
	terminal := func(a *App, trust string) SSHResult { return a.SSHOpen("s", 76, "", "", trust, 80, 24, false) }
	files := func(a *App, trust string) SSHResult {
		defer a.FilesClose("f")
		return a.FilesOpen("f", 76, "", "", trust, false)
	}
	live := func(a *App, trust string) SSHResult { return a.LiveOpen("l", 76, "", "", trust, false).Login }
	for _, k := range []struct{ file, pass string }{{"ed25519", ""}, {"ed25519-pass", "phrase"}, {"rsa", ""}, {"rsa-pass", "phrase"}, {"rsa-pem", ""}} {
		for _, jump := range []bool{false, true} {
			for name, f := range map[string]func(*App, string) SSHResult{"Terminal": terminal, "Dateien": files, "Live-Zustand": live} {
				if r := open(f, k.file, k.pass, jump); !r.OK {
					t.Errorf("%s, %s, Sprung-Host=%v: %+v", name, k.file, jump, r)
				}
			}
		}
	}
	if r := open(terminal, "fremd", "", false); r.Code != "key-rejected" || strings.Contains(r.Message, "Sprunghost") {
		t.Errorf("abgelehnter Schlüssel: %+v", r)
	}
	if r := open(terminal, "fremd", "", true); r.Code != "key-rejected" || !strings.HasPrefix(r.Message, "Sprunghost sprung: ") {
		t.Errorf("abgelehnter Schlüssel am Sprung-Host: %+v", r)
	}
	a := profileApp(t, keyProfile(), "", 22)
	if err := a.SetLoginKey("Supertux", "", filepath.Join(os.Getenv("RAXOON_KEYS"), "rsa-pass"), "falsch"); err == nil || !strings.Contains(err.Error(), "passt nicht") {
		t.Errorf("falsche Passphrase: %v", err)
	}
	if s := logged.String(); strings.Contains(s, "PRIVATE") || strings.Contains(s, "phrase") {
		t.Error("Schlüssel oder Passphrase im Protokoll")
	}
}
