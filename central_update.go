package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"termix-explorer/internal/hoststore"
)

// „Zentrale verwalten → Aktualisieren“: hand a signed update package to the Zentrale, which checks
// it, backs up its data and switches by itself (cmd/raxoon-starter). Raxoon waits for the outcome.

const (
	centralUpdateWait = 6 * time.Minute // a switch usually takes under a minute; a large database longer
	centralUpdateSend = 15 * time.Minute
)

// CentralUpdateState is the state shown before a package is chosen.
type CentralUpdateState struct {
	Supported bool   `json:"supported"` // false: Zentrale older than 3.3
	Version   string `json:"version"`
	Ready     bool   `json:"ready"`
	Busy      bool   `json:"busy"`
	// The last switch ("" = none yet).
	LastTime    string `json:"lastTime"`
	LastFrom    string `json:"lastFrom"`
	LastTo      string `json:"lastTo"`
	LastOK      bool   `json:"lastOk"`
	LastMessage string `json:"lastMessage"`
}

// CentralUpdateOffer is a package the Zentrale would accept (Version "" = dialog cancelled).
type CentralUpdateOffer struct {
	File    string `json:"file"`
	Version string `json:"version"`
	Current string `json:"current"`
}

// CentralUpdateResult is how the switch ended.
type CentralUpdateResult hoststore.UpdateResult

// centralUpdate remembers the chosen file, so the page never names a path, and allows one update at a time.
type centralUpdate struct {
	mu      sync.Mutex
	path    string
	version string
	running bool
}

var errUpdateRunning = errors.New("Es läuft bereits ein Update der Zentrale")

func (a *App) CentralUpdateStatus() (CentralUpdateState, error) {
	c, err := a.centralAdminClient()
	if err != nil {
		return CentralUpdateState{}, err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 20*time.Second)
	defer cancel()
	st, err := c.UpdateStatus(ctx)
	if errors.Is(err, hoststore.ErrNoUpdates) {
		return CentralUpdateState{}, nil
	}
	if err != nil {
		return CentralUpdateState{}, err
	}
	out := CentralUpdateState{Supported: true, Version: st.Version, Ready: st.Ready, Busy: st.Busy}
	if l := st.Last; l != nil {
		out.LastTime, out.LastFrom, out.LastTo, out.LastOK, out.LastMessage = l.Time, l.From, l.To, l.OK, l.Message
	}
	return out, nil
}

// CentralUpdateChoose lets the user pick a package and has the Zentrale check it. Nothing is changed yet.
func (a *App) CentralUpdateChoose() (CentralUpdateOffer, error) {
	if _, err := a.centralAdminClient(); err != nil {
		return CentralUpdateOffer{}, err
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Update-Paket der Zentrale wählen",
		Filters: []runtime.FileFilter{{DisplayName: "Update-Paket der Zentrale (*.rxu)", Pattern: "*.rxu"}},
	})
	if err != nil || path == "" {
		return CentralUpdateOffer{}, err
	}
	return a.checkCentralUpdate(path)
}

func (a *App) checkCentralUpdate(path string) (CentralUpdateOffer, error) {
	c, err := a.centralAdminClient() // Raxoon may have been locked while the dialog was open
	if err != nil {
		return CentralUpdateOffer{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return CentralUpdateOffer{}, errors.New("Die Datei lässt sich nicht öffnen")
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(a.bg(), 30*time.Second)
	defer cancel()
	o, err := c.CheckUpdate(ctx, f)
	if err != nil {
		return CentralUpdateOffer{}, err
	}
	a.centralUpd.mu.Lock()
	a.centralUpd.path, a.centralUpd.version = path, o.Version
	a.centralUpd.mu.Unlock()
	return CentralUpdateOffer{File: filepath.Base(path), Version: o.Version, Current: o.Current}, nil
}

// CentralUpdateStart uploads the chosen package after the user confirmed version, and waits for the
// outcome. Progress goes to the page as event "central:update" (percent; 100 = the Zentrale is switching).
func (a *App) CentralUpdateStart(version string) (CentralUpdateResult, error) {
	return a.runCentralUpdate(version, centralUpdateWait, time.Second)
}

func (a *App) runCentralUpdate(version string, wait, poll time.Duration) (CentralUpdateResult, error) {
	var none CentralUpdateResult
	c, err := a.centralAdminClient()
	if err != nil {
		return none, err
	}
	u := &a.centralUpd
	u.mu.Lock()
	path := u.path
	switch {
	case u.running:
		err = errUpdateRunning
	case path == "" || version != u.version:
		err = errors.New("Bitte zuerst ein Update-Paket wählen")
	default:
		u.running = true
	}
	u.mu.Unlock()
	if err != nil {
		return none, err
	}
	defer func() {
		u.mu.Lock()
		u.running, u.path, u.version = false, "", ""
		u.mu.Unlock()
	}()

	f, err := os.Open(path)
	if err != nil {
		return none, errors.New("Die Datei lässt sich nicht mehr öffnen")
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(a.bg(), centralUpdateSend)
	defer cancel()
	// The file may have been replaced since the question; only the confirmed version is sent.
	if o, err := c.CheckUpdate(ctx, f); err != nil {
		return none, err
	} else if o.Version != version {
		return none, errors.New("Die Datei wurde inzwischen geändert. Bitte das Update-Paket noch einmal wählen")
	}
	emit := func(percent int) {
		if a.ctx != nil {
			emitEvent(a.ctx, "central:update", percent)
		}
	}
	o, err := c.SendUpdate(ctx, f, func(p int) { emit(min(p, 99)) })
	if err != nil {
		return none, err
	}
	emit(100)
	waitCtx, stop := context.WithTimeout(a.bg(), wait)
	defer stop()
	res, err := c.WaitUpdate(waitCtx, o, poll)
	return CentralUpdateResult(res), err
}
