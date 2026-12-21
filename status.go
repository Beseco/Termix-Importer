package main

import (
	"strconv"
	"strings"

	"termix-explorer/internal/hoststore"
	"termix-explorer/internal/reach"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/tiers"
)

// HostState is the reachability shown next to a host.
type HostState struct {
	State  string `json:"state"`  // online | offline | unknown
	Detail string `json:"detail"` // e.g. "Termix: online", "von diesem PC: Port 22 offen"
}

// HostStatus combines Termix' own status checks with a TCP check from this PC
// for hosts Termix doesn't monitor (setting "localStatusCheck"). With a tier
// chosen only that tier's hosts are checked; with "onlyReachable" every host
// is checked from this PC, because Termix' status is the Termix server's view.
func (a *App) HostStatus() (map[int]HostState, error) {
	offline := a.offline()
	var c hoststore.TermixExtras
	if !offline {
		var err error
		if c, err = a.extras(); err != nil {
			return nil, err
		}
	}
	s, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	hosts := make([]termix.Host, 0, len(a.hosts))
	for _, h := range a.hosts {
		if tiers.Has(h.Tags, s.Tier) {
			hosts = append(hosts, h)
		}
	}
	a.mu.Unlock()

	out := make(map[int]HostState, len(hosts))
	termixStatus := map[int]string{}
	if c != nil && !s.OnlyReachable {
		termixStatus, _ = c.Statuses() // older Termix or no checks: empty
	}
	var probe []reach.Target
	webPorts := make(map[int]int)
	for _, h := range hosts {
		switch termixStatus[h.ID] {
		case "online", "reachable":
			out[h.ID] = HostState{reach.Online, "Termix: " + termixStatus[h.ID]}
		case "offline":
			out[h.ID] = HostState{reach.Offline, "Termix: offline"}
		default:
			out[h.ID] = HostState{reach.Unknown, "nicht geprüft"}
			if s.LocalStatusCheck || offline || s.OnlyReachable { // without Termix this is the only check
				port, web := h.StatusPort()
				if web {
					webPorts[h.ID] = port
				}
				probe = append(probe, reach.Target{ID: h.ID, Address: h.IP, Port: port})
			}
		}
	}
	for id, st := range a.prober.Check(probe) {
		if st == reach.Unknown {
			continue
		}
		detail := "von diesem PC: Port erreichbar"
		if st == reach.Offline {
			detail = "von diesem PC: Port nicht erreichbar"
		}
		if port := webPorts[id]; port != 0 {
			detail += " (geprüft über Web-Port " + strconv.Itoa(port) + ")"
		}
		out[id] = HostState{st, detail}
	}
	return out, nil
}

// SetHostView stores the host list view of this PC: tier ("" = all) and
// whether only hosts reachable from this PC are shown.
func (a *App) SetHostView(tier string, onlyReachable bool) error {
	s, err := a.store.Settings()
	if err != nil {
		return err
	}
	s.Tier, s.OnlyReachable = strings.TrimSpace(tier), onlyReachable
	return a.store.SaveSettings(s)
}
