package main

import (
	"errors"
	"io"
	"os"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/logins"
)

var profileFilters = []runtime.FileFilter{{DisplayName: "Anmeldeprofile (*.json)", Pattern: "*.json"}}

func (a *App) ExportLoginProfiles(selected []logins.Profile) (bool, error) {
	if a.locked() {
		return false, errLocked
	}
	data, err := logins.Export(selected)
	if err != nil {
		return false, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "Profile weitergeben", DefaultFilename: "Anmeldeprofile.json", Filters: profileFilters})
	if err != nil || path == "" {
		return false, err
	}
	if a.locked() {
		return false, errLocked
	}
	err = os.WriteFile(path, data, 0600)
	return err == nil, err
}

func (a *App) PreviewLoginProfiles() ([]logins.Profile, error) {
	if a.locked() {
		return nil, errLocked
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Profile einlesen", Filters: profileFilters})
	if err != nil || path == "" {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("Die Profildatei ist größer als 4 MB")
	}
	return logins.Preview(data)
}

func (a *App) ImportLoginProfiles(selected []logins.Profile, replace []string) ([]logins.Profile, error) {
	if a.locked() {
		return nil, errLocked
	}
	current, err := a.store.LoginProfiles()
	if err != nil {
		return nil, err
	}
	merged, err := logins.Import(current, selected, replace, a.store.Secrets)
	if err != nil {
		return nil, err
	}
	return a.SaveLoginProfiles(merged)
}
