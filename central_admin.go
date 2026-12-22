package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/hostsource"
)

// Administration of the Zentrale (users, groups, AD links, grants, devices) from the Raxoon UI.
// It runs with the normal sign-in of the user; the Zentrale checks on every call that the user
// is a Verwalter (group with the "admin" mark). The UI only hides what is not allowed.

// adminPath: only the administration part of the API, no hosts or sign-in.
var adminPath = regexp.MustCompile(`^(me|users|groups|grants|devices|audit|admin/targets|admin/settings|export/key)(/[0-9]+(/(password|members|approve)(/[0-9]+)?)?)?$`)

func checkAdminCall(method, path string) error {
	switch method {
	case "GET", "POST", "PUT", "DELETE":
	default:
		return errors.New("Ungültige Anfrage")
	}
	if !adminPath.MatchString(path) {
		return errors.New("Ungültige Anfrage")
	}
	return nil
}

// centralAdminClient is the client of the live Zentrale (not the offline copy).
func (a *App) centralAdminClient() (interface {
	Call(ctx context.Context, method, path string, body []byte) ([]byte, error)
}, error) {
	if a.locked() {
		return nil, errLocked
	}
	s, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	if s.HostSource != hostsource.ModeCentral || s.CentralURL == "" {
		return nil, hostsource.ErrCentralNotConfigured
	}
	return a.centralClient(s)
}

// CentralAdmin calls the Zentrale's administration API and returns the JSON answer ("" if none).
func (a *App) CentralAdmin(method, path, body string) (string, error) {
	if err := checkAdminCall(method, path); err != nil {
		return "", err
	}
	c, err := a.centralAdminClient()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 30*time.Second)
	defer cancel()
	out, err := c.Call(ctx, method, path, []byte(body))
	return string(out), err
}

// CentralExport fetches a signed export file for tier (0–3, or -1) or a group and saves it
// where the user chooses. Returns the path ("" if cancelled).
func (a *App) CentralExport(tier int, group string, days int) (string, error) {
	q := url.Values{}
	name := "raxoon-export"
	switch {
	case group != "" && tier < 0:
		q.Set("group", group)
		name += "-" + strings.Map(func(r rune) rune {
			if strings.ContainsRune(`\/:*?"<>| `, r) {
				return '_'
			}
			return r
		}, group)
	case group == "" && tier >= 0 && tier <= 3:
		q.Set("tier", fmt.Sprint(tier))
		name += fmt.Sprintf("-tier%d", tier)
	default:
		return "", errors.New("Bitte entweder einen Tier oder eine Gruppe wählen")
	}
	if days > 0 {
		q.Set("days", fmt.Sprint(days))
	}
	c, err := a.centralAdminClient()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 60*time.Second)
	defer cancel()
	data, err := c.Call(ctx, "GET", "export?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Exportdatei speichern",
		DefaultFilename: name + ".json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o644)
}

// CentralChangePassword changes the own password at the Zentrale (only with the own-password
// sign-in; AD passwords are changed in Windows). The session stays valid. Same minimum length
// as in the Zentrale; the Zentrale checks the old password and counts wrong attempts.
func (a *App) CentralChangePassword(oldPassword, newPassword string) error {
	if oldPassword == "" {
		return errors.New("Bitte das bisherige Passwort eingeben")
	}
	if n := len([]rune(newPassword)); n < MinCentralPasswordLen {
		return fmt.Errorf("Das neue Passwort muss mindestens %d Zeichen lang sein", MinCentralPasswordLen)
	}
	if newPassword == oldPassword {
		return errors.New("Das neue Passwort muss sich vom bisherigen unterscheiden")
	}
	c, err := a.centralAdminClient()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]string{"old": oldPassword, "new": newPassword})
	ctx, cancel := context.WithTimeout(a.bg(), 30*time.Second)
	defer cancel()
	_, err = c.Call(ctx, "POST", "me/password", body)
	return err
}

// MinCentralPasswordLen is the Zentrale's minimum password length (internal/zentrale minPasswordLen).
const MinCentralPasswordLen = 10
