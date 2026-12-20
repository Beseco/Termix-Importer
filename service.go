package main

import (
	"context"
	"fmt"
	"time"

	"termix-explorer/internal/engine"
	"termix-explorer/internal/sources"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

// Progress reports long-running work to the UI or console.
type Progress func(msg string, done, total int)

func clientFor(s store.Settings) *termix.Client {
	return termix.New(s.TermixURL, s.APIKey, s.VerifySSL)
}

// previewSync discovers the profile's source and compares it with Termix.
func previewSync(ctx context.Context, st *store.Store, p store.Profile, progress Progress) (engine.Plan, error) {
	s, err := st.Settings()
	if err != nil {
		return engine.Plan{}, err
	}
	if p.CredByFolder, err = store.NormalizeCredFolders(p.CredByFolder); err != nil {
		return engine.Plan{}, err
	}
	progress(fmt.Sprintf("Frage %s ab…", p.Name), 0, 0)
	devs, err := sources.Discover(ctx, p.SourceType, p.Source)
	if err != nil {
		return engine.Plan{}, err
	}
	progress(fmt.Sprintf("%d Geräte gefunden — gleiche mit Termix ab…", sources.Importable(devs)), 0, 0)
	hosts, err := clientFor(s).ListHosts()
	if err != nil {
		return engine.Plan{}, err
	}
	state, err := st.State(p.ID)
	if err != nil {
		return engine.Plan{}, err
	}
	return engine.BuildPlan(devs, hosts, state, p, s), nil
}

// runSync executes a plan and records state, history and the profile's last run.
func runSync(st *store.Store, p store.Profile, plan engine.Plan, deleteOrphans bool, trigger string, progress Progress) (store.RunRecord, error) {
	s, err := st.Settings()
	if err != nil {
		return store.RunRecord{}, err
	}
	rec, state := engine.Execute(clientFor(s), plan, p, s, engine.Options{
		DeleteOrphans: deleteOrphans,
		Trigger:       trigger,
		Progress:      progress,
	})
	if err := st.SaveState(p.ID, state); err != nil {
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
