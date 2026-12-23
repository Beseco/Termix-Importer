package main

import (
	"os"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/serversync"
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
	data, env, warn := serversync.Export(ps, serversync.Defaults{SSHUser: s.SSHUser, RDPUser: s.RDPUser,
		RDPDomain: s.RDPDomain, CredentialName: s.CredentialName, ShareRoles: s.ShareRoles})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return ServerExport{}, err
	}
	return ServerExport{Path: path, EnvVars: nonNilStrings(env), Warnings: nonNilStrings(warn), Compose: composeWith(env)}, nil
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
	var b strings.Builder
	for _, e := range env {
		b.WriteString("      " + e + ": ${" + e + "}\n")
	}
	return strings.Replace(c, "      SYNC_INTERVAL: 15m\n", "      SYNC_INTERVAL: 15m\n"+b.String(), 1)
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
