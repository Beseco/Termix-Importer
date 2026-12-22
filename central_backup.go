package main

import (
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/hoststore"
)

var backupFilters = []runtime.FileFilter{{DisplayName: "Sicherung der Zentrale (*.sqlite)", Pattern: "*.sqlite"}}

func (a *App) CentralBackup() (bool, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Sicherung speichern",
		DefaultFilename: "raxoon-zentrale-" + time.Now().Format("2006-01-02-150405") + ".sqlite",
		Filters:         backupFilters,
	})
	if err != nil || path == "" {
		return false, err
	}
	err = a.saveBackup(path)
	return err == nil, err
}

func (a *App) saveBackup(path string) error {
	return a.saveCentralFile(path, nil)
}

func (a *App) CentralAuditExport(query string) (bool, error) {
	q, err := url.ParseQuery(query)
	if err != nil {
		return false, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "Protokoll speichern", DefaultFilename: "protokoll.csv",
		Filters: []runtime.FileFilter{{DisplayName: "Excel-Tabelle (*.csv)", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return false, err
	}
	err = a.saveCentralFile(path, q)
	return err == nil, err
}

func (a *App) saveCentralFile(path string, audit url.Values) error {
	c, err := a.centralAdminClient()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".raxoon-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if audit != nil {
		err = c.ExportAudit(a.bg(), audit.Encode(), f)
	} else {
		err = c.Backup(a.bg(), f)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (a *App) CentralRestore() (bool, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Aus Sicherung wiederherstellen",
		Filters: backupFilters,
	})
	if err != nil || path == "" {
		return false, err
	}
	c, err := a.centralAdminClient()
	if err != nil {
		return false, err
	}
	answer, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "Zentrale wiederherstellen?",
		DefaultButton: "No",
		Buttons:       []string{"Yes", "No"},
		Message:       "Alle aktuellen Daten der Zentrale werden ersetzt. Vorher wird automatisch eine Sicherung angelegt.\n\n" + c.URL + "\n" + path + "\n\nJetzt wiederherstellen?",
	})
	if err != nil || answer != "Yes" {
		return false, err
	}
	if a.locked() {
		return false, errLocked
	}
	err = a.restoreBackup(c, path)
	return err == nil, err
}

func (a *App) restoreBackup(c *hoststore.Central, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return c.Restore(a.bg(), f)
}
