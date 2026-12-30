package main

import (
	"encoding/json"
	"log"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/store"
)

// „Angemeldet bleiben“ at the Zentrale: a token of the Zentrale (never the password) in the
// Windows Credential Manager. It is only offered and only used while the app lock is on, because
// then the unlocking protects it after a restart, and it is only read when Raxoon is unlocked.

// canRemember: the app lock is in force (own setting or prescribed by the Zentrale).
func (a *App) canRemember() bool {
	s, err := a.store.Settings()
	return err == nil && s.AppLock && !lockDisabledForTests()
}

// centralRemember keeps the remembered sign-in of one Zentrale.
type centralRemember struct {
	a      *App
	server string
}

func (r *centralRemember) key() string { return "central/session/" + r.server }

func (r *centralRemember) Load() (hoststore.Remembered, bool) {
	var m hoststore.Remembered
	if r.a.locked() {
		return m, false
	}
	v, err := r.a.store.Secrets.Get(r.key())
	if err != nil || v == "" {
		return m, false
	}
	// Lock switched off meanwhile (also by hand in the settings file), or an unreadable entry.
	if !r.a.canRemember() || json.Unmarshal([]byte(v), &m) != nil || m.Token == "" {
		r.Delete()
		return hoststore.Remembered{}, false
	}
	return m, true
}

func (r *centralRemember) Save(m hoststore.Remembered) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return r.a.store.Secrets.Set(r.key(), string(b))
}

func (r *centralRemember) Delete() (old hoststore.Remembered) {
	v, _ := r.a.store.Secrets.Get(r.key())
	if v == "" {
		return
	}
	_ = json.Unmarshal([]byte(v), &old)
	if err := r.a.store.Secrets.Delete(r.key()); err != nil {
		log.Printf("Zentrale: gemerkte Anmeldung nicht gelöscht: %v", err)
	}
	return
}

// dropRemembered gives up the remembered sign-in of the settings used so far if it may no longer
// be kept: the app lock was switched off or another Zentrale (or none) was chosen.
func (a *App) dropRemembered(old store.Settings) {
	if old.HostSource != hostsource.ModeCentral || old.CentralURL == "" {
		return
	}
	now, err := a.store.Settings()
	if err != nil || a.canRemember() && now.HostSource == old.HostSource && sameURL(now.CentralURL, old.CentralURL) {
		return
	}
	c, err := a.centralClient(old)
	if err != nil {
		return
	}
	c.Forget()
}
