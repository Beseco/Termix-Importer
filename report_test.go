package main

import (
	"archive/zip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
)

func readReport(t *testing.T, a *App) map[string]string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Bericht.zip")
	ok, err := a.saveReport(func() (string, error) { return path, nil })
	if !ok || err != nil {
		t.Fatalf("Speichern: %v", err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 3 {
		t.Fatal("unerwartete Dateien")
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "GEHEIM") {
			t.Fatalf("Geheimnis in %s", f.Name)
		}
		files[f.Name] = string(data)
	}
	return files
}

func TestReportPrivacy(t *testing.T) {
	a := NewApp(&store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()})
	s := store.Settings{HostSource: "local", APIKey: "GEHEIM-api", HostFile: "GEHEIM-pfad", ExportKey: "GEHEIM-key", SSHUser: "GEHEIM-nutzer", Theme: "GEHEIM-theme"}
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Raxoon")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := "Raxoon 1.0 gestartet\n" + strings.Repeat("x", reportLimit) + "\n2026/12/25 12:00:00 SSH Host 8: nicht verbunden (auth): Passwort=GEHEIM-pw\nAuthorization: Bearer GEHEIM-token\n-----BEGIN OPENSSH PRIVATE KEY-----\nGEHEIM-ssh\n-----END OPENSSH PRIVATE KEY-----\n"
	if err := os.WriteFile(filepath.Join(a.store.Dir, logName), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rdphost.log"), []byte("2026-12-25T10:00:00 Hello: 0x80000001 https://user:GEHEIM@host/?api_key=GEHEIM\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	files := readReport(t, a)
	if strings.Contains(files[logName], "gestartet") || !strings.Contains(files[logName], "SSH Host 8: nicht verbunden") || !strings.Contains(files["rdphost.log"], "Hello: 0x80000001") {
		t.Fatal("Protokollauszug fehlt oder zu lang")
	}
	for _, want := range []string{Version, "Windows", "WebView2", "Speicherort: local", "App-Sperre", "Updatesuche"} {
		if !strings.Contains(files["Bericht.txt"], want) {
			t.Error(want)
		}
	}
}

func TestReportOffline(t *testing.T) {
	a, _, fail := liveCentral(t)
	t.Setenv("LOCALAPPDATA", t.TempDir())
	fail.Store(-1)
	start := time.Now()
	files := readReport(t, a)
	if time.Since(start) > 4*time.Second || !strings.Contains(files["Bericht.txt"], "nicht erreichbar") || !strings.Contains(files["rdphost.log"], "nicht verfügbar") {
		t.Fatal(files["Bericht.txt"])
	}
}

func TestReportLocked(t *testing.T) {
	a := &App{lock: &applock.Lock{Verifier: &fakeVerifier{}}}
	path := filepath.Join(t.TempDir(), "Bericht.zip")
	ok, err := a.saveReport(func() (string, error) { a.lock.Engage(applock.ReasonStart); return path, nil })
	if ok || err != errLocked {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("Datei trotz Sperre")
	}
	if ok, err = a.SaveErrorReport(); ok || err != errLocked {
		t.Fatal(err)
	}
}

func TestReportOnline(t *testing.T) {
	a := NewApp(&store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/info" || r.Header.Get("Authorization") != "" || r.ContentLength != 0 {
			t.Error("unerwartete Anfrage")
		}
		io.WriteString(w, `{"version":"3.3.2","name":"GEHEIM"}`)
	}))
	defer srv.Close()
	fp, err := a.CentralProbe(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.store.SaveSettings(store.Settings{HostSource: "central", CentralURL: srv.URL, CentralPin: hoststore.NormalizeFingerprint(fp)}); err != nil {
		t.Fatal(err)
	}
	if got := readReport(t, a)["Bericht.txt"]; !strings.Contains(got, "erreichbar, Version 3.3.2") {
		t.Fatal(got)
	}
}
