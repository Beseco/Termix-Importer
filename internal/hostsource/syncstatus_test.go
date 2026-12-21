package hostsource

import (
	"errors"
	"strings"
	"testing"
	"time"

	"termix-explorer/internal/serversync"
	"termix-explorer/internal/termix"
)

func statusNotes(t time.Time, failed int) string {
	return `{"kind":"termix-sync-status","version":1,"time":"` + t.Format(time.RFC3339) +
		`","profiles":2,"failed":` + string(rune('0'+failed)) +
		`,"results":[{"name":"vc","source":"vcenter","error":"boom"},{"name":"px","source":"proxmox"}]}` +
		"\n\nText für Menschen"
}

func TestExtractSyncStatus(t *testing.T) {
	s := Snapshot{Hosts: []termix.Host{
		{ID: 1, Name: "a"},
		{ID: 2, Name: "irgendwie anders", IP: "127.0.0.1", Port: 1, Username: "termix-sync-status", Tags: []string{serversync.StatusTag}, Notes: "N"},
		{ID: 3, Name: "b", Tags: []string{"x"}},
		{ID: 4, Name: "echter Host", IP: "10.0.0.5", Port: 22, Username: "root", Tags: []string{serversync.StatusTag}, Notes: "Meine Notizen"},
	}}
	extractSyncStatus(&s)
	if len(s.Hosts) != 3 || s.Hosts[0].ID != 1 || s.Hosts[1].ID != 3 || s.Hosts[2].ID != 4 || s.SyncStatus != "N" {
		t.Fatalf("%+v", s)
	}
	none := Snapshot{Hosts: []termix.Host{{ID: 1}}}
	extractSyncStatus(&none)
	if len(none.Hosts) != 1 || none.SyncStatus != "" {
		t.Fatalf("%+v", none)
	}
}

func TestFromTermixHidesStatusHost(t *testing.T) {
	r := &fakeRemote{hosts: []termix.Host{{ID: 1, Name: "a"}, {ID: 2, Name: "st", IP: "127.0.0.1", Port: 1, Username: "termix-sync-status", Tags: []string{serversync.StatusTag}, Notes: "N"}}}
	dir := t.TempDir()
	res, err := Load(Config{Source: ModeTermix, CacheDir: dir, Remote: r})
	if err != nil || len(res.Hosts) != 1 || res.SyncStatus != "N" {
		t.Fatalf("%v %+v", err, res)
	}
	// the offline copy brings the status along
	down := &fakeRemote{reachErr: errors.New("timeout")}
	res, err = Load(Config{Source: ModeTermix, CacheDir: dir, Remote: down})
	if err != nil || res.Mode != ModeCache || len(res.Hosts) != 1 || res.SyncStatus != "N" {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestBuildSyncStatus(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	// valid
	i := BuildSyncStatus(statusNotes(now.Add(-12*time.Minute), 1), time.Time{}, now)
	if i.State != SyncOK || i.Profiles != 2 || i.Failed != 1 || len(i.Results) != 2 || i.Results[0].Error != "boom" || i.SavedAt != "" {
		t.Fatalf("%+v", i)
	}
	// missing
	if i := BuildSyncStatus("", time.Time{}, now); i.State != SyncNone || i.Results == nil {
		t.Fatalf("%+v", i)
	}
	// broken
	for _, n := range []string{"kein json", `{"kind":"x"}`, `{"kind":"termix-sync-status","time":"gestern"}`} {
		if i := BuildSyncStatus(n, time.Time{}, now); i.State != SyncBroken || i.Detail == "" {
			t.Fatalf("%q: %+v", n, i)
		}
	}
	// stale
	if i := BuildSyncStatus(statusNotes(now.Add(-25*time.Hour), 0), time.Time{}, now); i.State != SyncStale {
		t.Fatalf("%+v", i)
	}
	// offline copy: judged as of the copy
	saved := now.Add(-48 * time.Hour)
	i = BuildSyncStatus(statusNotes(saved.Add(-time.Hour), 0), saved, now)
	if i.State != SyncOK || !strings.HasPrefix(i.SavedAt, "2026-12-18") {
		t.Fatalf("%+v", i)
	}
}

func TestBuildSyncStatusLimits(t *testing.T) {
	now := time.Now()
	head := `{"kind":"termix-sync-status","version":1,"time":"` + now.Format(time.RFC3339) + `","results":[`
	huge := head + `{"name":"` + strings.Repeat("a", 70000) + `"}]}`
	if i := BuildSyncStatus(huge, time.Time{}, now); i.State != SyncBroken {
		t.Fatalf("zu große Zeile: %+v", i)
	}
	many := head + strings.Repeat(`{"name":"x"},`, 150) + `{"name":"y"}]}`
	if i := BuildSyncStatus(many, time.Time{}, now); i.State != SyncBroken {
		t.Fatalf("zu viele Ergebnisse: %+v", i)
	}
	long := head + `{"name":"` + strings.Repeat("n", 1000) + `","error":"` + strings.Repeat("e", 1000) + `"}]}`
	i := BuildSyncStatus(long, time.Time{}, now)
	if i.State != SyncOK || len([]rune(i.Results[0].Name)) > 301 || len([]rune(i.Results[0].Error)) > 301 {
		t.Fatalf("Texte nicht gekürzt: %d", len(i.Results[0].Name))
	}
}
