package hostsource

import (
	"time"

	"termix-explorer/internal/serversync"
)

// StaleAfter: an older status means the Server-Sync probably no longer runs.
const StaleAfter = 24 * time.Hour

// Sync status states for the Sync page.
const (
	SyncNone   = "none"   // no status host: no Server-Sync set up
	SyncOK     = "ok"     // recent status
	SyncStale  = "stale"  // older than StaleAfter
	SyncBroken = "broken" // status host exists, notes unreadable
)

// SyncStatusInfo is what the Sync page shows.
type SyncStatusInfo struct {
	State    string                     `json:"state"`
	Time     string                     `json:"time"` // end of the last run, RFC 3339
	Profiles int                        `json:"profiles"`
	Failed   int                        `json:"failed"`
	Results  []serversync.StatusProfile `json:"results"`
	Detail   string                     `json:"detail"`  // why the status is unreadable
	SavedAt  string                     `json:"savedAt"` // RFC 3339: set when the status comes from the offline copy
}

// extractSyncStatus removes the status host(s) from the host list and keeps
// the notes of the first one, so the status host never shows up as a host.
func extractSyncStatus(s *Snapshot) {
	kept := s.Hosts[:0:0]
	found := false
	for _, h := range s.Hosts {
		if serversync.IsStatusHost(h) {
			if !found {
				s.SyncStatus, found = h.Notes, true
			}
			continue
		}
		kept = append(kept, h)
	}
	if found {
		s.Hosts = kept
	}
}

// BuildSyncStatus interprets the status notes. notes == "" means there is no
// status host. savedAt is non-zero when the list is an offline copy.
func BuildSyncStatus(notes string, savedAt, now time.Time) SyncStatusInfo {
	info := SyncStatusInfo{State: SyncNone, Results: []serversync.StatusProfile{}}
	if !savedAt.IsZero() {
		info.SavedAt = savedAt.Format(time.RFC3339)
	}
	if notes == "" {
		return info
	}
	st, err := serversync.ParseStatus(notes)
	if err != nil {
		info.State, info.Detail = SyncBroken, err.Error()
		return info
	}
	t, err := time.Parse(time.RFC3339, st.Time)
	if err != nil {
		info.State, info.Detail = SyncBroken, "Zeitangabe der Statuszeile unlesbar"
		return info
	}
	info.State, info.Time, info.Profiles, info.Failed = SyncOK, st.Time, st.Profiles, st.Failed
	if st.Results != nil {
		info.Results = st.Results
	}
	ref := now
	if !savedAt.IsZero() {
		ref = savedAt // offline: judged as of the copy, not as of today
	}
	if ref.Sub(t) > StaleAfter {
		info.State = SyncStale
	}
	return info
}
