package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ── Server view: overview ─────────────────────────────────────────

// HostChange says who created or changed a server, and when (RFC 3339).
type HostChange struct {
	By string `json:"by"`
	At string `json:"at"`
}

// HostHistory is what the Zentrale tells about the entry of a server.
type HostHistory struct {
	Created  *HostChange `json:"created,omitempty"`
	Changed  *HostChange `json:"changed,omitempty"`
	Imported bool        `json:"imported"` // taken over from Termix: nobody is named as creator
}

// HostHistory asks the Zentrale who created and last changed host id. It only
// exists there; an older Zentrale answers with an error, the view then leaves it out.
func (a *App) HostHistory(id int) (HostHistory, error) {
	c, err := a.centralAdminClient()
	if err != nil {
		return HostHistory{}, err
	}
	ctx, cancel := context.WithTimeout(a.bg(), 15*time.Second)
	defer cancel()
	out, err := c.Call(ctx, "GET", fmt.Sprintf("hosts/%d/history", id), nil)
	if err != nil {
		return HostHistory{}, err
	}
	var h HostHistory
	return h, json.Unmarshal(out, &h)
}
