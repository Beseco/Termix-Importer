package tiers

import (
	"reflect"
	"testing"
)

func TestIsTier(t *testing.T) {
	for _, s := range []string{"tier0", "Tier 1", "TIER-2", "tier_3"} {
		if !IsTier(s) {
			t.Errorf("%q must be a tier", s)
		}
	}
	for _, s := range []string{"frontier", "prod", "", "tie", "tiered-storage", "tierlist"} {
		if IsTier(s) {
			t.Errorf("%q must not be a tier", s)
		}
	}
}

func TestHasNormalizes(t *testing.T) {
	if !Has([]string{"prod", "Tier 0"}, "tier0") || !Has([]string{"tier-0"}, "TIER 0") {
		t.Fatal("same tier, different spelling")
	}
	if Has(nil, "tier0") || Has([]string{"tier1"}, "tier0") {
		t.Fatal("wrong tier must not match")
	}
	if !Has(nil, "") {
		t.Fatal("empty tier means all hosts")
	}
}

func TestList(t *testing.T) {
	got := List([][]string{{"tier1", "prod"}, {"Tier 1"}, {"tier0"}, nil})
	if !reflect.DeepEqual(got, []string{"tier0", "tier1"}) {
		t.Fatalf("%v", got)
	}
}

func TestSetKeepsOtherTags(t *testing.T) {
	if got := Set([]string{"prod", "tier1", "dc"}, "tier0"); !reflect.DeepEqual(got, []string{"prod", "dc", "tier0"}) {
		t.Fatalf("%v", got)
	}
	if got := Set([]string{"tier1"}, ""); got == nil || len(got) != 0 {
		t.Fatalf("no tier: %#v", got)
	}
	if got := Set(nil, " tier2 "); !reflect.DeepEqual(got, []string{"tier2"}) {
		t.Fatalf("%v", got)
	}
}
