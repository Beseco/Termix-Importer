package main

import (
	"os"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/serversync"
	"termix-explorer/internal/store"
)

// ServerExport is the result of ExportServerProfiles for the dialog.
type ServerExport struct {
	Path     string   `json:"path"` // "" if cancelled
	EnvVars  []string `json:"envVars"`
	Warnings []string `json:"warnings"`
	Compose  string   `json:"compose"`
}

// ExportServerProfiles saves all sync profiles for the termix-sync container
// (without passwords/tokens) and returns what the server needs besides the file.
func (a *App) ExportServerProfiles() (ServerExport, error) {
	if a.locked() {
		return ServerExport{}, errLocked
	}
	ps, err := a.store.Profiles()
	if err != nil {
		return ServerExport{}, err
	}
	s, err := a.store.Settings()
	if err != nil {
		return ServerExport{}, err
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Profile für den Server-Sync exportieren",
		DefaultFilename: "profiles.json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return ServerExport{}, err
	}
	central := s.HostSource == hostsource.ModeCentral
	if central { // the Zentrale knows neither credentials nor roles
		for i := range ps {
			ps[i], _ = forTarget(ps[i], s, syncTarget{server: s.CentralURL})
		}
		_, s = forTarget(store.Profile{}, s, syncTarget{server: s.CentralURL})
	}
	data, env, warn := serversync.Export(ps, serversync.Defaults{SSHUser: s.SSHUser, RDPUser: s.RDPUser,
		RDPDomain: s.RDPDomain, CredentialName: s.CredentialName, ShareRoles: s.ShareRoles})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return ServerExport{}, err
	}
	compose := composeWith(env)
	if central {
		warn = slices.DeleteFunc(warn, func(w string) bool { return strings.Contains(w, "keine Freigabe an Rollen") })
		compose = envLines(env)
	}
	return ServerExport{Path: path, EnvVars: nonNilStrings(env), Warnings: nonNilStrings(warn), Compose: compose}, nil
}

// composeWith adds the profile secrets to the compose example.
func composeWith(env []string) string {
	return composeFrom(serversync.ComposeExample, env)
}

// composeFrom arbeitet auf einer beliebigen Vorlage; Windows-Zeilenenden (CRLF, z. B. durch git autocrlf)
// werden vorher zu \n vereinheitlicht, sonst findet die Ersetzung ihre Stelle nicht.
func composeFrom(c string, env []string) string {
	c = strings.ReplaceAll(c, "\r\n", "\n")
	if len(env) == 0 {
		return c
	}
	return strings.Replace(c, "      SYNC_INTERVAL: 15m\n", "      SYNC_INTERVAL: 15m\n"+envLines(env), 1)
}

// envLines are the profile secrets as entries below „environment:“.
func envLines(env []string) string {
	var b strings.Builder
	for _, e := range env {
		b.WriteString("      " + e + ": ${" + e + "}\n")
	}
	return b.String()
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
