package main

import (
	"errors"
	"reflect"
	"testing"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/store"
)

func TestShareHostsCountsFailures(t *testing.T) {
	a, m, _ := tierApp(t, store.Settings{})
	ids := []int{1, 2, 3}
	m.ShareDenied = map[int]bool{2: true}
	r, err := a.ShareHosts(ids, []int{7})
	if err != nil {
		t.Fatal(err)
	}
	if r.Done != 2 || r.Failed != 1 || r.FirstError == "" {
		t.Fatalf("%+v", r)
	}
	if len(m.Shares) != 2 {
		t.Fatalf("shares: %v", m.Shares)
	}
}

func TestShareHostsOfflineRefused(t *testing.T) {
	a, _, _ := tierApp(t, store.Settings{})
	a.mode = hostsource.ModeCache
	if _, err := a.ShareHosts([]int{1}, []int{7}); !errors.Is(err, errNoTermix) {
		t.Fatalf("offline share must be refused: %v", err)
	}
	if _, err := a.SetHostsTier([]int{1}, "tier0"); !errors.Is(err, errNoTermix) {
		t.Fatalf("offline tier change must be refused: %v", err)
	}
}

func tagsOf(t *testing.T, h map[string]any) []string {
	t.Helper()
	out := []string{}
	raw, _ := h["tags"].([]any)
	for _, v := range raw {
		out = append(out, v.(string))
	}
	return out
}

func TestSetHostsTierKeepsTags(t *testing.T) {
	a, m, _ := tierApp(t, store.Settings{})
	r, err := a.SetHostsTier([]int{1}, "tier2")
	if err != nil || r.Done != 1 || r.Failed != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if got := tagsOf(t, m.Host(1)); !reflect.DeepEqual(got, []string{"ad", "tier2"}) {
		t.Fatalf("tags: %v", got)
	}
	if h, _ := a.cached(1); !reflect.DeepEqual(h.Tags, []string{"ad", "tier2"}) {
		t.Fatalf("cache must follow: %v", h.Tags)
	}
	if _, err := a.SetHostsTier([]int{1}, ""); err != nil {
		t.Fatal(err)
	}
	if got := tagsOf(t, m.Host(1)); !reflect.DeepEqual(got, []string{"ad"}) {
		t.Fatalf("no tier: %v", got)
	}
}

func TestSetHostsTierNormalizesInput(t *testing.T) {
	a, m, _ := tierApp(t, store.Settings{})
	if _, err := a.SetHostsTier([]int{1}, "0"); err != nil {
		t.Fatal(err)
	}
	if got := tagsOf(t, m.Host(1)); !reflect.DeepEqual(got, []string{"ad", "tier0"}) {
		t.Fatalf("bare number must become tierN: %v", got)
	}
	if _, err := a.SetHostsTier([]int{1}, "AD"); err == nil {
		t.Fatal("a name that is no tier must be refused")
	}
}
