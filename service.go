package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/sources"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// Progress reports long-running work to the UI or console.
type Progress func(msg string, done, total int)

func clientFor(s store.Settings) *termix.Client {
	return termix.New(s.TermixURL, s.APIKey, s.VerifySSL)
}

// syncTarget is the place a sync compares with and writes to.
type syncTarget struct {
	api    engine.API
	name   string // „Termix“ or „die Zentrale“, for messages
	server string // address of the Zentrale, "" = Termix; part of the sync state's name
}

func (t syncTarget) central() bool { return t.server != "" }

// id tells targets apart, so a plan is never carried out somewhere else.
func (t syncTarget) id(s store.Settings) string {
	if t.central() {
		return "central|" + strings.ToLower(t.server)
	}
	return "termix|" + strings.ToLower(strings.TrimRight(s.TermixURL, "/"))
}

func centralTarget(ctx context.Context, s store.Settings, c *hoststore.Central) syncTarget {
	return syncTarget{api: &hoststore.SyncTarget{Ctx: ctx, Store: c}, name: "die Zentrale", server: strings.TrimRight(strings.TrimSpace(s.CentralURL), "/")}
}

// syncTarget: with the Zentrale the sync writes there, as the signed-in user; else into Termix.
func (a *App) syncTarget(ctx context.Context) (syncTarget, error) {
	s, err := a.store.Settings()
	if err != nil {
		return syncTarget{}, err
	}
	if s.HostSource != hostsource.ModeCentral {
		return syncTarget{api: clientFor(s), name: "Termix"}, nil
	}
	if _, err := a.centralBackend(s); err != nil { // only while the list is live
		return syncTarget{}, err
	}
	c, err := a.centralClient(s)
	if err != nil {
		return syncTarget{}, err
	}
	return centralTarget(ctx, s, c), nil
}

// cliTarget is syncTarget for the command line. Nobody can sign in there, and a remembered
// sign-in is only to be used after unlocking Raxoon: it is not touched.
func cliTarget(st *store.Store) (syncTarget, error) {
	s, err := st.Settings()
	if err != nil {
		return syncTarget{}, err
	}
	if s.HostSource != hostsource.ModeCentral {
		return syncTarget{api: clientFor(s), name: "Termix"}, nil
	}
	if s.CentralURL == "" {
		return syncTarget{}, hostsource.ErrCentralNotConfigured
	}
	c, err := NewApp(st).centralClient(s)
	if err != nil {
		return syncTarget{}, err
	}
	c.Remember = nil
	m, err := c.NeedsLogin(context.Background())
	if err != nil {
		return syncTarget{}, err
	}
	if m != "" {
		return syncTarget{}, errors.New("Die Zentrale verlangt eine Anmeldung mit Passwort, das geht beim automatischen Sync am PC nicht. Bitte den Server-Sync der Zentrale verwenden oder in Raxoon auf der Sync-Seite abgleichen")
	}
	return centralTarget(context.Background(), s, c), nil
}

// forTarget drops what only Termix knows: credentials and roles.
func forTarget(p store.Profile, s store.Settings, t syncTarget) (store.Profile, store.Settings) {
	if t.central() {
		p.CredByFolder, p.CredLinux, p.ShareRoles = nil, "", nil
		s.CredentialName, s.ShareRoles = "", nil
	}
	return p, s
}

// previewSync discovers the profile's source and compares it with the target.
func previewSync(ctx context.Context, st *store.Store, p store.Profile, t syncTarget, progress Progress) (engine.Plan, error) {
	s, err := st.Settings()
	if err != nil {
		return engine.Plan{}, err
	}
	p, s = forTarget(p, s, t)
	if p.CredByFolder, err = store.NormalizeCredFolders(p.CredByFolder); err != nil {
		return engine.Plan{}, err
	}
	if c, ok := t.api.(*hoststore.SyncTarget); ok {
		if err := c.CheckManage(); err != nil {
			return engine.Plan{}, err
		}
	}
	progress(fmt.Sprintf("Frage %s ab…", p.Name), 0, 0)
	devs, err := sources.Discover(ctx, p.SourceType, p.Source)
	if err != nil {
		return engine.Plan{}, err
	}
	progress(fmt.Sprintf("%d Geräte gefunden — gleiche mit %s ab…", sources.Importable(devs), dative(t.name)), 0, 0)
	hosts, err := t.api.ListHosts()
	if err != nil {
		return engine.Plan{}, err
	}
	state, err := st.State(store.StateKey(p.ID, t.server))
	if err != nil {
		return engine.Plan{}, err
	}
	plan := engine.BuildPlan(devs, hosts, state, p, s)
	plan.Target = t.id(s)
	return plan, nil
}

func dative(name string) string { return strings.Replace(name, "die ", "der ", 1) }

// runSync executes a plan and records state, history and the profile's last run.
func runSync(st *store.Store, p store.Profile, plan engine.Plan, t syncTarget, deleteOrphans bool, trigger string, progress Progress) (store.RunRecord, error) {
	s, err := st.Settings()
	if err != nil {
		return store.RunRecord{}, err
	}
	if plan.Target != t.id(s) {
		return store.RunRecord{}, errors.New("Der Speicherort der Server wurde seit der Vorschau gewechselt – bitte die Vorschau neu laden")
	}
	ep, es := forTarget(p, s, t) // p itself is saved below and keeps its Termix rules
	rec, state := engine.Execute(t.api, plan, ep, es, engine.Options{
		DeleteOrphans: deleteOrphans,
		Trigger:       trigger,
		Progress:      progress,
	})
	if err := st.SaveState(store.StateKey(p.ID, t.server), state); err != nil {
		rec.Errors = append(rec.Errors, "Sync-Zustand speichern: "+err.Error())
	}
	p.LastRun = time.Now().Format(time.RFC3339)
	if _, err := st.SaveProfile(p); err != nil {
		rec.Errors = append(rec.Errors, "Profil speichern: "+err.Error())
	}
	// Runs without any change (typical for scheduled syncs) don't flood the history.
	if rec.Created+rec.Updated+rec.Deleted+rec.Marked+rec.Failed > 0 || len(rec.Errors) > 0 {
		_ = st.AddHistory(rec)
	}
	return rec, nil
}
