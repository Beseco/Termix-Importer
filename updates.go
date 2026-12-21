package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/store"
	"termix-explorer/internal/update"
)

// UpdateInfo is shown in the settings.
type UpdateInfo struct {
	Current    string          `json:"current"`
	Available  *update.Release `json:"available"`
	Installed  bool            `json:"installed"` // runs from %LOCALAPPDATA%\Programs\Raxoon
	InstallDir string          `json:"installDir"`
	Error      string          `json:"error"`
}

func exePath() string {
	exe, _ := os.Executable()
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		return p
	}
	return exe
}

// startupUpdate cleans up after an update and checks for a new version in
// the background (setting "updateCheck"); the UI gets "update:available".
func (a *App) startupUpdate() {
	update.Cleanup(exePath())
	if update.Installed(exePath()) {
		update.CleanLegacyInstall() // program files of the old name, after the move
	}
	s, err := a.store.Settings()
	if err != nil || !s.UpdateCheck || store.Env("HOME") != "" {
		return
	}
	go func() {
		time.Sleep(5 * time.Second)
		ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
		defer cancel()
		if rel, err := update.Check(ctx, Version); err == nil && rel != nil {
			runtime.EventsEmit(a.ctx, "update:available", rel)
		}
	}()
}

// CheckUpdate asks the release sources for a newer version.
func (a *App) CheckUpdate() UpdateInfo {
	info := UpdateInfo{Current: Version, Installed: update.Installed(exePath()), InstallDir: update.InstallDir()}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	rel, err := update.Check(ctx, Version)
	if err != nil {
		info.Error = err.Error()
	}
	info.Available = rel
	return info
}

// ApplyUpdate downloads the new version, replaces this EXE and restarts.
func (a *App) ApplyUpdate() error {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	defer cancel()
	rel, err := update.Check(ctx, Version)
	if err != nil {
		return err
	}
	if rel == nil {
		return errors.New("Keine neuere Version verfügbar")
	}
	exe := exePath()
	err = update.Apply(ctx, *rel, exe, func(done, total int64) {
		runtime.EventsEmit(a.ctx, "update:progress", done, total)
	})
	if err != nil {
		return err
	}
	return a.restart(exe)
}

func (a *App) restart(exe string) error {
	cmd := exec.Command(exe)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("Neustart fehlgeschlagen — bitte selbst neu starten: %w", err)
	}
	runtime.Quit(a.ctx)
	return nil
}

// Install copies the program to %LOCALAPPDATA%\Programs\Raxoon, adds
// a Start menu shortcut (no admin rights needed) and starts the installed copy.
func (a *App) Install() error {
	exe := exePath()
	if update.Installed(exe) {
		return errors.New("Bereits installiert")
	}
	dir := update.InstallDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(dir, update.AssetName)
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if err := os.WriteFile(target+".new", data, 0o755); err != nil {
		return err
	}
	_ = os.Remove(target + ".old")
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, target+".old"); err != nil {
			return errors.New("Die installierte Version läuft gerade — bitte erst beenden")
		}
	}
	if err := os.Rename(target+".new", target); err != nil {
		return err
	}
	if err := startMenuShortcut(target); err != nil {
		return fmt.Errorf("installiert, aber Startmenü-Eintrag fehlgeschlagen: %w", err)
	}
	return a.restart(target)
}

// moveFromLegacyInstall is the transition from Termix Explorer: an old version
// updated itself in place (Programs\TermixExplorer\TermixExplorer.exe) and started
// this program. It moves to Programs\Raxoon\Raxoon.exe, replaces the Start menu
// shortcut and starts the new copy. Reports true if the new copy was started
// (this process must then exit). The old program files are removed by the new copy.
func moveFromLegacyInstall() bool {
	exe := exePath()
	if !update.InLegacyInstall(exe) {
		return false
	}
	dir := update.InstallDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	target := filepath.Join(dir, update.AssetName)
	data, err := os.ReadFile(exe)
	if err != nil {
		return false
	}
	_ = os.Remove(target + ".old")
	if _, err := os.Stat(target); err == nil {
		if os.Rename(target, target+".old") != nil {
			return false
		}
	}
	if err := os.WriteFile(target, data, 0o755); err != nil {
		return false
	}
	_ = startMenuShortcut(target)
	cmd := exec.Command(target)
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	return cmd.Start() == nil
}

// startMenuShortcut creates "Raxoon.lnk" in the user's Start menu and removes the old "Termix Explorer.lnk".
func startMenuShortcut(target string) error {
	programs := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`)
	_ = os.Remove(filepath.Join(programs, "Termix Explorer.lnk"))
	lnk := filepath.Join(programs, "Raxoon.lnk")
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	script := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" + q(lnk) + ");" +
		"$s.TargetPath=" + q(target) + ";$s.WorkingDirectory=" + q(filepath.Dir(target)) + ";" +
		"$s.Description='Raxoon';$s.Save()"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
