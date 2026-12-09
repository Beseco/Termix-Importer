package main

import (
	"fmt"
	"strings"

	"termix-explorer/internal/tiers"
)

// BulkResult reports an action on several hosts.
type BulkResult struct {
	Done       int    `json:"done"`
	Failed     int    `json:"failed"`
	FirstError string `json:"firstError"`
}

func (r *BulkResult) add(err error) {
	if err == nil {
		r.Done++
		return
	}
	r.Failed++
	if r.FirstError == "" {
		r.FirstError = err.Error()
	}
}

// ShareHosts shares hosts with Termix roles, the same way the import does.
// A host counts as done when every role got it.
func (a *App) ShareHosts(ids, roleIDs []int) (BulkResult, error) {
	var r BulkResult
	if a.locked() {
		return r, errLocked
	}
	c, err := a.client()
	if err != nil {
		return r, err
	}
	for _, id := range ids {
		var herr error
		for _, rid := range roleIDs {
			if err := c.ShareHostWithRole(id, rid); err != nil && herr == nil {
				herr = err
			}
		}
		r.add(herr)
	}
	return r, nil
}

// SetHostsTier gives hosts the tier tag tier ("" = no tier); their other tags stay.
func (a *App) SetHostsTier(ids []int, tier string) (BulkResult, error) {
	var r BulkResult
	if a.locked() {
		return r, errLocked
	}
	if tier = strings.TrimSpace(tier); tier != "" && !tiers.IsTier(tier) {
		if strings.Trim(tier, "0123456789") != "" {
			return r, fmt.Errorf("„%s“ ist kein Tier — bitte z. B. tier0 oder tier1 eingeben", tier)
		}
		tier = "tier" + tier // "0" → "tier0"
	}
	c, err := a.client()
	if err != nil {
		return r, err
	}
	for _, id := range ids {
		h, err := a.cached(id)
		if err == nil {
			h.Tags = tiers.Set(h.Tags, tier)
			if err = c.UpdateHost(id, h.UpdatePayload()); err == nil {
				a.mu.Lock()
				a.hosts[id] = h
				a.mu.Unlock()
			}
		}
		r.add(err)
	}
	return r, nil
}
