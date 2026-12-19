// Package tiers maps hosts to admin tiers through Termix tags: a tag that
// starts with "tier" and a digit (any case, e.g. "tier0", "Tier 1", "tier-2")
// names a tier; "tiered-storage" does not.
package tiers

import (
	"sort"
	"strings"
)

// Key is the comparable form of a tier tag: lower case, without spaces, "-" and "_".
func Key(tag string) string {
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(strings.TrimSpace(tag)))
}

// IsTier reports whether tag names a tier: "tier" followed by a digit.
func IsTier(tag string) bool {
	k := Key(tag)
	return len(k) > len("tier") && strings.HasPrefix(k, "tier") && k[4] >= '0' && k[4] <= '9'
}

// Has reports whether tags contain tier; an empty tier means "all hosts".
func Has(tags []string, tier string) bool {
	if strings.TrimSpace(tier) == "" {
		return true
	}
	want := Key(tier)
	for _, t := range tags {
		if IsTier(t) && Key(t) == want {
			return true
		}
	}
	return false
}

// List returns the tiers used in tagSets, sorted, each in its first spelling.
func List(tagSets [][]string) []string {
	seen := map[string]string{}
	for _, tags := range tagSets {
		for _, t := range tags {
			if IsTier(t) {
				if _, ok := seen[Key(t)]; !ok {
					seen[Key(t)] = strings.TrimSpace(t)
				}
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = seen[k]
	}
	return out
}

// Set replaces every tier tag with tier ("" = no tier); other tags stay in order.
func Set(tags []string, tier string) []string {
	out := []string{}
	for _, t := range tags {
		if !IsTier(t) {
			out = append(out, t)
		}
	}
	if tier = strings.TrimSpace(tier); tier != "" {
		out = append(out, tier)
	}
	return out
}
