package zentrale

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"termix-explorer/internal/hostsource"
	"termix-explorer/internal/termix"
)

// Unterschriebene Exportdatei für PCs ohne Zugang zur Zentrale (Tier 0), Konzept Abschnitt 5.
// Nur für Verwalter. Die Datei enthält Server und Ordner ohne Notizen und ohne Zugangsdaten;
// der private Schlüssel verlässt die Zentrale nie, nur der öffentliche wird gezeigt.

func (s *server) exportRoutes(mux *http.ServeMux, v string) {
	mux.HandleFunc("GET "+v+"export", s.adminOnly(s.handleExport))
	mux.HandleFunc("GET "+v+"export/key", s.adminOnly(s.handleExportKey))
}

func (s *server) exportKey() (ed25519.PrivateKey, bool) {
	k := s.cfg.ExportKey
	return k, len(k) == ed25519.PrivateKeySize
}

// handleExportKey zeigt den öffentlichen Schlüssel (zum Hinterlegen am Sprung-Host) und seinen Fingerabdruck.
func (s *server) handleExportKey(w http.ResponseWriter, r *http.Request, p *principal) {
	priv, ok := s.exportKey()
	if !ok {
		failMsg(w, 503, "Die Zentrale hat keinen Schlüssel für Exportdateien")
		return
	}
	pub := priv.Public().(ed25519.PublicKey)
	writeJSON(w, 200, map[string]string{"publicKey": hostsource.FormatPublicKey(pub), "fingerprint": hostsource.Fingerprint(pub)})
}

// handleExport liefert die Exportdatei für ?tier=N oder ?group=<Name> (optional &days=N).
func (s *server) handleExport(w http.ResponseWriter, r *http.Request, p *principal) {
	priv, ok := s.exportKey()
	if !ok {
		failMsg(w, 503, "Die Zentrale hat keinen Schlüssel für Exportdateien")
		return
	}
	q := r.URL.Query()
	tierQ, groupQ := q.Get("tier"), q.Get("group")
	if (tierQ == "") == (groupQ == "") {
		failMsg(w, 400, `Bitte genau eines angeben: tier=<Nummer> oder group=<Name>`)
		return
	}
	days := hostsource.DefaultExportDays
	if d := q.Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > 365 {
			failMsg(w, 400, "days muss zwischen 1 und 365 liegen")
			return
		}
		days = n
	}
	hosts, err := s.hostRows(r.Context(), "")
	if err != nil {
		fail(w, 500)
		return
	}
	var pick func(Host) bool
	label := ""
	if tierQ != "" {
		t, err := strconv.Atoi(tierQ)
		if err != nil || t < 0 || t > 3 {
			failMsg(w, 400, "tier muss 0 bis 3 sein")
			return
		}
		pick, label = func(h Host) bool { return s.cfg.hostTier(h.Tags) == t }, "tier"+tierQ
	} else {
		gs, found, err := s.groupGrants(r.Context(), groupQ)
		if err != nil {
			fail(w, 500)
			return
		}
		if !found {
			failMsg(w, 404, "Diese Gruppe gibt es nicht")
			return
		}
		pick, label = func(h Host) bool {
			for _, g := range gs {
				if g.matches(h.ID, h.Folder) {
					return true
				}
			}
			return false
		}, "gruppe "+groupQ
	}
	snap := hostsource.Snapshot{Hosts: []termix.Host{}, Folders: []string{}}
	in := map[int]bool{}
	folders := map[string]bool{}
	var picked []Host
	for _, h := range hosts {
		if pick(h) && !isSyncStatus(h) {
			in[h.ID] = true
			picked = append(picked, h)
		}
	}
	for _, h := range picked {
		var th termix.Host
		b, _ := json.Marshal(h)
		if json.Unmarshal(b, &th) != nil {
			fail(w, 500)
			return
		}
		th.AuthType = "none"
		th.Notes = ""
		jumps := []int{}
		for _, id := range th.JumpHostIDs { // Sprung-Hosts außerhalb des Exports gibt es dort nicht
			if in[id] {
				jumps = append(jumps, id)
			}
		}
		th.JumpHostIDs = jumps
		snap.Hosts = append(snap.Hosts, th)
		if h.Folder != "" {
			folders[h.Folder] = true
		}
	}
	for f := range folders {
		snap.Folders = append(snap.Folders, f)
	}
	sortStrings(snap.Folders)
	data, err := hostsource.SignExport(priv, snap, time.Now(), days)
	if err != nil {
		fail(w, 500)
		return
	}
	s.audit(r.Context(), p.name, "export", label+" ("+strconv.Itoa(len(snap.Hosts))+" Server)")
	w.Header().Set("Content-Disposition", `attachment; filename="raxoon-export.json"`)
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

// groupGrants lädt alle Freigaben der Gruppe (Verbinden und Verwalten).
func nilIfNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func sortStrings(a []string) { sort.Strings(a) }

func (s *server) groupGrants(ctx context.Context, name string) ([]grant, bool, error) {
	var gid int
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM groups WHERE name=?`, name).Scan(&gid); err != nil {
		return nil, false, nilIfNoRows(err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT host_id, folder, perm FROM grants WHERE group_id=?`, gid)
	if err != nil {
		return nil, true, err
	}
	defer rows.Close()
	var out []grant
	for rows.Next() {
		var g grant
		if err := rows.Scan(&g.HostID, &g.Folder, &g.Perm); err != nil {
			return nil, true, err
		}
		out = append(out, g)
	}
	return out, true, rows.Err()
}
