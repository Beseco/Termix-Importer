package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/applock"
	"termix-explorer/internal/logins"
	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
)

// Greift die Sperre, während ein Fenster von Windows offen ist, wird trotz Bestätigung nichts geschrieben,
// gelesen oder übertragen.
func TestSperreWaehrendFenster(t *testing.T) {
	a := NewApp(&store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()})
	a.lock = &applock.Lock{Verifier: &fakeVerifier{}}
	target := filepath.Join(t.TempDir(), "ausgabe.json")
	shown := 0
	pick := func() { shown++; a.lock.Engage(applock.ReasonManual) }
	oldSave, oldOpen, oldFiles, oldFolder := saveDialog, openDialog, openFilesDialog, folderDialog
	t.Cleanup(func() { saveDialog, openDialog, openFilesDialog, folderDialog = oldSave, oldOpen, oldFiles, oldFolder })
	saveDialog = func(context.Context, runtime.SaveDialogOptions) (string, error) { pick(); return target, nil }
	openDialog = func(context.Context, runtime.OpenDialogOptions) (string, error) { pick(); return target, nil }
	openFilesDialog = func(context.Context, runtime.OpenDialogOptions) ([]string, error) {
		pick()
		return []string{target}, nil
	}
	folderDialog = func(context.Context, runtime.OpenDialogOptions) (string, error) { pick(); return t.TempDir(), nil }

	filesMu.Lock()
	files["sperre"] = &fileSession{} // ohne Verbindung: eine Übertragung trotz Sperre bräche den Test ab
	filesMu.Unlock()
	t.Cleanup(func() { filesMu.Lock(); delete(files, "sperre"); filesMu.Unlock() })

	calls := map[string]func() error{
		"ExportHosts":             func() error { _, err := a.ExportHosts(nil); return err },
		"ExportOffline":           func() error { _, err := a.ExportOffline(nil); return err },
		"ExportServerProfiles":    func() error { _, err := a.ExportServerProfiles(); return err },
		"ExportLoginProfiles":     func() error { _, err := a.ExportLoginProfiles([]logins.Profile{{Name: "x"}}); return err },
		"PreviewLoginProfiles":    func() error { _, err := a.PreviewLoginProfiles(); return err },
		"PickLoginKeyFile":        func() error { _, err := a.PickLoginKeyFile(); return err },
		"PickFile":                func() error { _, err := a.PickFile("x", "*"); return err },
		"CentralBackup":           func() error { _, err := a.CentralBackup(); return err },
		"CentralAuditExport":      func() error { _, err := a.CentralAuditExport(""); return err },
		"CentralRestore":          func() error { _, err := a.CentralRestore(); return err },
		"FilesDownload (eine)":    func() error { _, err := a.FilesDownload("sperre", []string{"/a"}); return err },
		"FilesDownload (mehrere)": func() error { _, err := a.FilesDownload("sperre", []string{"/a", "/b"}); return err },
		"FilesUpload":             func() error { _, err := a.FilesUpload("sperre", "/", false); return err },
		"FilesUpload (Ordner)":    func() error { _, err := a.FilesUpload("sperre", "/", true); return err },
	}
	for name, call := range calls {
		a.lock = &applock.Lock{Verifier: &fakeVerifier{}}
		before := shown
		if err := call(); err != errLocked {
			t.Errorf("%s: %v", name, err)
		}
		if shown != before+1 {
			t.Errorf("%s: Fenster %d-mal geöffnet", name, shown-before)
		}
		// Schon gesperrt: gar kein Fenster.
		before = shown
		if err := call(); err != errLocked || shown != before {
			t.Errorf("%s gesperrt: %v, Fenster %d-mal", name, err, shown-before)
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("%s hat trotz Sperre geschrieben", name)
		}
	}
	for name, call := range map[string]func() error{
		"ListCredentials":  func() error { _, err := a.ListCredentials(); return err },
		"ListRoles":        func() error { _, err := a.ListRoles(); return err },
		"FilesUploadPaths": func() error { _, err := a.FilesUploadPaths("sperre", "/", []string{target}); return err },
		"upload":           func() error { _, err := a.upload("sperre", &fileSession{}, "/", []string{target}); return err },
	} {
		if err := call(); err != errLocked {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Neue Speichern- und Auswahlfenster müssen über dialogs.go gehen, sonst fehlt ihnen die Prüfung der Sperre.
func TestFensterNurUeberDialogs(t *testing.T) {
	list, _ := filepath.Glob("*.go")
	for _, f := range list {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range []string{"runtime.SaveFileDialog(", "runtime.OpenFileDialog(", "runtime.OpenMultipleFilesDialog(", "runtime.OpenDirectoryDialog("} {
			if f != "dialogs_test.go" && strings.Contains(string(b), call) {
				t.Errorf("%s ruft %s direkt auf", f, call)
			}
		}
	}
}
