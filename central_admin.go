package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// Administration of the Zentrale (users, groups, AD links, grants, devices) from the Raxoon UI.
// It runs with the normal sign-in of the user; the Zentrale checks on every call that the user
// is a Verwalter (group with the "admin" mark). The UI only hides what is not allowed.

// adminPath: only the administration part of the API, no hosts or sign-in.
var adminPath = regexp.MustCompile(`^(me|credentials|admin/policy|users|groups|grants|devices|audit|admin/targets|admin/settings|export/key|admin/import/(plan|apply))(/[0-9]+(/(password|members|approve|sessions)(/[0-9]+)?)?)?$`)

func checkAdminCall(method, path string) error {
	switch method {
	case "GET", "POST", "PUT", "DELETE":
	default:
		return errors.New("Ungültige Anfrage")
	}
	if method == "GET" && strings.HasPrefix(path, "audit?") {
		u, err := url.ParseRequestURI("/" + path)
		if err == nil && u.Path == "/audit" {
			return nil
		}
	}
	if !adminPath.MatchString(path) {
		return errors.New("Ungültige Anfrage")
	}
	return nil
}

// centralAdminClient is the client of the live Zentrale (not the offline copy).
func (a *App) centralAdminClient() (*hoststore.Central, error) {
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

// CentralVersionInfo is what the pages show about the version of the Zentrale.
type CentralVersionInfo struct {
	Version  string `json:"version"`  // "" = the Zentrale does not tell it (older than the info page)
	Outdated bool   `json:"outdated"` // older than this Raxoon
}

// CentralVersion asks the configured Zentrale for its version; no sign-in needed.
func (a *App) CentralVersion() (CentralVersionInfo, error) {
	c, err := a.centralAdminClient()
	if err != nil {
		return CentralVersionInfo{}, err
	}
	v, err := c.Version(a.bg())
	if err != nil {
		return CentralVersionInfo{}, err
	}
	return CentralVersionInfo{Version: v, Outdated: v == "" || olderVersion(v, Version)}, nil
}

// olderVersion compares the numbers of two versions ("3.2.0-beta.1" counts as 3.2.0).
// Something that is not a version is never called older.
func olderVersion(v, than string) bool {
	parse := func(s string) (n [3]int, ok bool) {
		s, _, _ = strings.Cut(s, "-")
		s, _, _ = strings.Cut(s, "+")
		parts := strings.Split(s, ".")
		if len(parts) > 3 {
			return n, false
		}
		for i, p := range parts {
			x, err := strconv.Atoi(p)
			if err != nil {
				return n, false
			}
			n[i] = x
		}
		return n, true
	}
	a, okA := parse(v)
	b, okB := parse(than)
	return okA && okB && slices.Compare(a[:], b[:]) < 0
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

// ── Übernahme aus Termix ──────────────────────────────────────────

// TermixImportSource tells the UI whether a Termix connection is already set up in the settings.
type TermixImportSource struct {
	Configured bool   `json:"configured"`
	URL        string `json:"url"`
}

// CentralImportSource: is there a saved Termix connection to offer?
func (a *App) CentralImportSource() (TermixImportSource, error) {
	s, err := a.store.Settings()
	if err != nil {
		return TermixImportSource{}, err
	}
	return TermixImportSource{Configured: s.TermixURL != "" && s.APIKey != "", URL: s.TermixURL}, nil
}

// importClient: the saved Termix connection (url and apiKey empty) or the one typed in once
// (not stored anywhere).
func (a *App) importClient(url, apiKey string) (*termix.Client, error) {
	s, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	url, apiKey = strings.TrimSpace(url), strings.TrimSpace(apiKey)
	if url == "" && apiKey == "" {
		if s.TermixURL == "" || s.APIKey == "" {
			return nil, errors.New("Es ist noch keine Termix-Verbindung eingerichtet. Bitte Adresse und API-Key eingeben.")
		}
		return clientFor(s), nil
	}
	if url == "" || apiKey == "" {
		return nil, errors.New("Bitte Adresse und API-Key von Termix eingeben.")
	}
	return clientFor(store.Settings{TermixURL: url, APIKey: apiKey, VerifySSL: s.VerifySSL}), nil
}

// CentralImportPlan reads Termix (without secrets) and asks the Zentrale what an import would do.
// Nothing is written. Returns the Zentrale's plan as JSON.
func (a *App) CentralImportPlan(url, apiKey string) (string, error) {
	return a.centralImport("admin/import/plan", url, apiKey, nil)
}

// CentralImportApply reads Termix again and applies the import with the chosen grants
// (JSON list of {folder, group_id, right}). Returns {result, plan} as JSON.
func (a *App) CentralImportApply(url, apiKey, grantsJSON string) (string, error) {
	var grants json.RawMessage
	if strings.TrimSpace(grantsJSON) != "" {
		if !json.Valid([]byte(grantsJSON)) {
			return "", errors.New("Ungültige Freigaben")
		}
		grants = json.RawMessage(grantsJSON)
	}
	return a.centralImport("admin/import/apply", url, apiKey, grants)
}

func (a *App) centralImport(path, url, apiKey string, grants json.RawMessage) (string, error) {
	c, err := a.centralAdminClient()
	if err != nil {
		return "", err
	}
	tc, err := a.importClient(url, apiKey)
	if err != nil {
		return "", err
	}
	data, err := tc.ReadForCentralImport()
	if err != nil {
		return "", fmt.Errorf("Termix konnte nicht gelesen werden: %w", err)
	}
	if grants != nil {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(data, &m); err != nil {
			return "", err
		}
		m["grants"] = grants
		if data, err = json.Marshal(m); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(a.bg(), 120*time.Second)
	defer cancel()
	out, err := c.Call(ctx, "POST", path, data)
	return string(out), err
}
