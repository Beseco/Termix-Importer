package serversync

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"termix-explorer/internal/store"
	"termix-explorer/internal/termix"
)

func statusHosts(t *testing.T, cfg Config) []termix.Host {
	t.Helper()
	hs, err := termix.New(cfg.TermixURL, cfg.APIKey, cfg.VerifySSL).ListHosts()
	if err != nil {
		t.Fatal(err)
	}
	var out []termix.Host
	for _, h := range hs {
		if IsStatusHost(h) {
			out = append(out, h)
		}
	}
	return out
}

func TestStatusCreatedThenUpdated(t *testing.T) {
	m, cfg := mockConfig(t)
	f := File{Version: 1, Profiles: []store.Profile{csvProfile(t, t.TempDir(), "name,ip\nweb,10.0.0.1\n")}}
	var log bytes.Buffer
	res := RunOnceDetailed(context.Background(), cfg, f, &log)
	if err := WriteRunStatus(cfg, f, res); err != nil {
		t.Fatal(err)
	}
	hs := statusHosts(t, cfg)
	if len(hs) != 1 || m.Len() != 2 {
		t.Fatalf("status hosts %d, all %d", len(hs), m.Len())
	}
	st, err := ParseStatus(hs[0].Notes)
	if err != nil || st.Profiles != 1 || st.Failed != 0 || st.Time == "" || len(st.Results) != 1 || st.Results[0].Created != 1 {
		t.Fatalf("%+v %v\n%s", st, err, hs[0].Notes)
	}
	// Second run: updated, still one status host; the normal sync ignores it.
	res = RunOnceDetailed(context.Background(), cfg, f, &log)
	if res.Failed != 0 || res.Profiles[0].Unchanged != 1 || res.Profiles[0].Marked != 0 {
		t.Fatalf("status host disturbed the sync: %+v\n%s", res, log.String())
	}
	if err := WriteRunStatus(cfg, f, res); err != nil {
		t.Fatal(err)
	}
	hs = statusHosts(t, cfg)
	st, _ = ParseStatus(hs[0].Notes)
	if len(hs) != 1 || m.Len() != 2 || st.Results[0].Unchanged != 1 {
		t.Fatalf("second write: hosts %d, all %d, %+v", len(hs), m.Len(), st)
	}
}

func TestStatusSameIPDeviceDoesNotTakeOverStatusHost(t *testing.T) {
	m, cfg := mockConfig(t)
	f := File{Version: 1, Profiles: []store.Profile{csvProfile(t, t.TempDir(), "name,ip\nlokal,127.0.0.1\n")}}
	if err := WriteRunStatus(cfg, f, RunResult{}); err != nil {
		t.Fatal(err)
	}
	res := RunOnceDetailed(context.Background(), cfg, f, &bytes.Buffer{})
	if res.Failed != 0 || res.Profiles[0].Created != 1 || m.Len() != 2 || len(statusHosts(t, cfg)) != 1 {
		t.Fatalf("%+v hosts=%d", res, m.Len())
	}
}

func TestStatusHasNoSecrets(t *testing.T) {
	_, cfg := mockConfig(t)
	cfg.Getenv = func(k string) string {
		if k == "SYNC_PVE_TOKEN" {
			return "supergeheim"
		}
		return ""
	}
	pve := store.Profile{ID: "p", Name: "PVE", SourceType: "proxmox", Source: store.SourceConfig{TokenName: "t"}}
	f := File{Version: 1, Profiles: []store.Profile{pve}}
	res := RunResult{Failed: 1, Profiles: []ProfileResult{{Name: "PVE", Source: "proxmox",
		Error: "Anmeldung an https://root:hunter2@pve:8006 mit supergeheim abgelehnt"}}}
	if err := WriteRunStatus(cfg, f, res); err != nil {
		t.Fatal(err)
	}
	n := statusHosts(t, cfg)[0].Notes
	for _, bad := range []string{"supergeheim", "hunter2", "root:"} {
		if strings.Contains(n, bad) {
			t.Fatalf("%q in notes: %s", bad, n)
		}
	}
	if st, err := ParseStatus(n); err != nil || st.Failed != 1 || st.Results[0].Error == "" {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestStatusWriteFailureIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "kaputt", 500)
	}))
	defer srv.Close()
	err := WriteRunStatus(Config{TermixURL: srv.URL, APIKey: "k", VerifySSL: true}, File{}, RunResult{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestParseStatusBroken(t *testing.T) {
	for _, n := range []string{"", "irgendein Text", `{"kind":"anderes"}`, "{kaputt"} {
		if _, err := ParseStatus(n); err == nil {
			t.Fatalf("%q must fail", n)
		}
	}
}

func TestStatusHostNeedsMarks(t *testing.T) {
	real := termix.Host{Name: "x", IP: "10.0.0.5", Port: 22, Username: "root", Tags: []string{StatusTag}}
	if IsStatusHost(real) {
		t.Fatal("echter Host mit Tag darf kein Statushost sein")
	}
	st := termix.Host{IP: "127.0.0.1", Port: 1, Username: "termix-sync-status", Tags: []string{StatusTag}}
	if !IsStatusHost(st) {
		t.Fatal("Statushost nicht erkannt")
	}
	st.Tags = nil
	if IsStatusHost(st) {
		t.Fatal("ohne Tag kein Statushost")
	}
}
