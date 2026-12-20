package main

import (
	"errors"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"termix-explorer/internal/secrets"
	"termix-explorer/internal/store"
	"termix-explorer/internal/termixmock"
)

// tierApp has three hosts: tier0 (10.0.0.1), tier1 (10.0.0.2), one without IP.
// Termix reports all of them online; the local check reaches nothing.
func tierApp(t *testing.T, s store.Settings) (*App, *termixmock.Server, *[]string) {
	t.Helper()
	m := termixmock.New("tmx_test")
	a0 := m.Add(map[string]any{"name": "dc01", "ip": "10.0.0.1", "port": 3389, "connectionType": "rdp", "enableRdp": true, "tags": []any{"Tier 0", "ad"}})
	a1 := m.Add(map[string]any{"name": "srv1", "ip": "10.0.0.2", "port": 22, "connectionType": "ssh", "enableSsh": true, "tags": []any{"tier1"}})
	a2 := m.Add(map[string]any{"name": "noip", "ip": "", "port": 22, "connectionType": "ssh", "enableSsh": true, "tags": []any{"tier0"}})
	m.Status = map[int]string{a0: "online", a1: "online", a2: "online"}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	st := &store.Store{Dir: t.TempDir(), Secrets: secrets.NewMemory()}
	s.TermixURL, s.APIKey, s.HostSource = srv.URL, "tmx_test", "termix"
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	a := NewApp(st)
	var mu sync.Mutex
	dialed := &[]string{}
	a.prober.Dial = func(_, addr string, _ time.Duration) (net.Conn, error) {
		mu.Lock()
		*dialed = append(*dialed, addr)
		mu.Unlock()
		return nil, errors.New("unreachable")
	}
	if _, err := a.LoadHosts(); err != nil {
		t.Fatal(err)
	}
	return a, m, dialed
}

func TestStatusOnlyTierHosts(t *testing.T) {
	a, _, dialed := tierApp(t, store.Settings{Tier: "tier0", LocalStatusCheck: true})
	st, err := a.HostStatus()
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 2 {
		t.Fatalf("only the two tier0 hosts: %+v", st)
	}
	for _, addr := range *dialed {
		if strings.HasPrefix(addr, "10.0.0.2") {
			t.Fatal("a host of another tier must not be probed")
		}
	}
}

func TestStatusOnlyReachableUsesLocalCheck(t *testing.T) {
	a, _, dialed := tierApp(t, store.Settings{OnlyReachable: true})
	st, err := a.HostStatus()
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 3 || len(*dialed) != 2 {
		t.Fatalf("all hosts with an address must be probed locally: %+v dialed %v", st, *dialed)
	}
	for id, s := range st {
		h, _ := a.cached(id)
		if h.IP == "" {
			if s.State != "unknown" {
				t.Fatalf("host without address: %+v", s)
			}
			continue
		}
		if s.State != "offline" || !strings.HasPrefix(s.Detail, "von diesem PC") {
			t.Fatalf("Termix' view must be ignored: %+v", s)
		}
	}
}

func TestSetHostViewKeepsOtherSettings(t *testing.T) {
	a, _, _ := tierApp(t, store.Settings{LocalStatusCheck: true})
	if err := a.SetHostView("tier1", true); err != nil {
		t.Fatal(err)
	}
	s, _ := a.store.Settings()
	if s.Tier != "tier1" || !s.OnlyReachable || !s.LocalStatusCheck || s.APIKey != "tmx_test" {
		t.Fatalf("%+v", s)
	}
}
