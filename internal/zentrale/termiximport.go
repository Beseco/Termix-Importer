package zentrale

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"termix-explorer/internal/serversync"
	"termix-explorer/internal/termix"
)

// Einmalige Übernahme der Server und Ordner aus Termix (Konzept, Abschnitt 1/9).
// Übernommen werden Name, Adresse, Ordner, Tags (auch Tier und „anmeldung:…“), Notizen und die
// Verbindungsarten. Passwörter, Schlüssel und Termix-Zugangsdaten werden NICHT übernommen
// (die Zentrale kennt dafür gar keine Felder, Anmeldungen laufen über Profile auf dem PC).
// Der Abgleich läuft über die Termix-ID (Tabelle import_map): ein zweiter Lauf legt nichts doppelt an.

const importSource = "termix"

// Aktionen je Server in der Übernahme.
const (
	ImportNew      = "neu"       // wird angelegt
	ImportKnown    = "vorhanden" // schon übernommen (Termix-ID bekannt), bleibt unverändert
	ImportLinked   = "verknüpft" // gleicher Server (Adresse, Port, Benutzer) existiert schon, wird nur verknüpft
	ImportSkipped  = "übersprungen"
	statusNotTaken = "Technischer Statuseintrag des Sync – wird nicht übernommen"
)

// ImportItem ist ein Server in der Vorschau.
type ImportItem struct {
	TermixID int      `json:"termixId"`
	Name     string   `json:"name"`
	Folder   string   `json:"folder"`
	Tags     []string `json:"tags"`
	Action   string   `json:"action"`
	Reason   string   `json:"reason,omitempty"`
	HostID   int      `json:"hostId,omitempty"` // Nummer in der Zentrale (vorhanden/verknüpft, nach dem Schreiben auch neu)

	host termix.Host
}

// ImportPlan ist die Vorschau; Apply schreibt sie.
type ImportPlan struct {
	Hosts      []ImportItem `json:"hosts"`
	NewFolders []string     `json:"newFolders"`
	// OldFolders: Ordner mit „\“ aus alter Schreibweise. Sie werden unverändert übernommen, nicht
	// umbenannt (Termix legt beim Umbenennen Ordner zusammen) – die Umbenennung geschieht nach Rückfrage.
	OldFolders []string `json:"oldFolders"`
	Warnings   []string `json:"warnings"`
}

// Count zählt die Server je Aktion.
func (p ImportPlan) Count(action string) (n int) {
	for _, h := range p.Hosts {
		if h.Action == action {
			n++
		}
	}
	return n
}

// PlanTermixImport vergleicht die Server und Ordner aus Termix mit der Zentrale. Es wird nichts geschrieben.
func PlanTermixImport(ctx context.Context, db *sql.DB, hosts []termix.Host, folders []string) (ImportPlan, error) {
	plan := ImportPlan{Hosts: []ImportItem{}, NewFolders: []string{}, OldFolders: []string{}, Warnings: []string{}}
	mapped := map[int]int{} // Termix-ID → Host in der Zentrale
	rows, err := db.QueryContext(ctx, `SELECT m.source_id, m.host_id FROM import_map m JOIN hosts h ON h.id=m.host_id WHERE m.source=?`, importSource)
	if err != nil {
		return plan, err
	}
	for rows.Next() {
		var a, b int
		if err := rows.Scan(&a, &b); err != nil {
			rows.Close()
			return plan, err
		}
		mapped[a] = b
	}
	rows.Close()
	byKey := map[string]int{} // Adresse:Port:Benutzer → Host in der Zentrale
	existing, err := (&server{db: db}).hostRows(ctx, "")
	if err != nil {
		return plan, err
	}
	for _, h := range existing {
		byKey[termix.Host{IP: h.IP, Port: h.Port, Username: h.Username}.ImportKey()] = h.ID
	}
	haveFolder := map[string]bool{}
	frows, err := db.QueryContext(ctx, `SELECT path FROM folders`)
	if err != nil {
		return plan, err
	}
	for frows.Next() {
		var f string
		if err := frows.Scan(&f); err != nil {
			frows.Close()
			return plan, err
		}
		haveFolder[f] = true
	}
	frows.Close()

	wantFolder := map[string]bool{}
	addFolder := func(f string) {
		parts := strings.Split(f, " / ")
		for i := range parts {
			wantFolder[strings.Join(parts[:i+1], " / ")] = true
		}
	}
	sorted := append([]termix.Host{}, hosts...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	seen := map[string]int{} // Schlüssel in dieser Übernahme (zwei Termix-Einträge, derselbe Server)
	for _, h := range sorted {
		it := ImportItem{TermixID: h.ID, Name: h.Name, Folder: h.Folder, Tags: append([]string{}, h.Tags...), host: h}
		switch {
		case serversync.IsStatusHost(h):
			it.Action, it.Reason = ImportSkipped, statusNotTaken
		case strings.TrimSpace(h.IP) == "":
			it.Action, it.Reason = ImportSkipped, "Keine Adresse eingetragen"
		case h.Folder != "" && !validFolderPath(h.Folder):
			it.Action, it.Reason = ImportSkipped, fmt.Sprintf("Ordnername %q ist nicht gültig", h.Folder)
		case mapped[h.ID] > 0:
			it.Action, it.HostID = ImportKnown, mapped[h.ID]
		default:
			key := h.ImportKey()
			if id := byKey[key]; id > 0 {
				it.Action, it.HostID = ImportLinked, id
			} else if first, dup := seen[key]; dup {
				it.Action, it.Reason = ImportSkipped, fmt.Sprintf("Gleiche Adresse, gleicher Port und Benutzer wie Termix-Eintrag %d", first)
			} else {
				it.Action = ImportNew
				seen[key] = h.ID
			}
		}
		if it.Action == ImportNew && h.Folder != "" {
			addFolder(h.Folder)
		}
		if strings.Contains(h.Folder, `\`) && it.Action != ImportSkipped {
			plan.OldFolders = appendUnique(plan.OldFolders, h.Folder)
		}
		plan.Hosts = append(plan.Hosts, it)
	}
	for _, f := range folders {
		switch {
		case f == "":
		case !validFolderPath(f):
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("Ordner %q hat keinen gültigen Namen und wird nicht übernommen", f))
		default:
			addFolder(f)
			if strings.Contains(f, `\`) {
				plan.OldFolders = appendUnique(plan.OldFolders, f)
			}
		}
	}
	for f := range wantFolder {
		if !haveFolder[f] {
			plan.NewFolders = append(plan.NewFolders, f)
		}
	}
	sort.Strings(plan.NewFolders) // Eltern vor Kindern
	sort.Strings(plan.OldFolders)
	if len(plan.OldFolders) > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("%d Ordner stehen noch in alter Schreibweise mit „\\“ (%s). Sie werden unverändert übernommen und nicht umbenannt; die Umbenennung geschieht erst nach Rückfrage",
			len(plan.OldFolders), strings.Join(plan.OldFolders, ", ")))
	}
	if n := plan.Count(ImportSkipped); n > 0 {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("%d Einträge werden nicht übernommen (Grund jeweils beim Eintrag)", n))
	}
	return plan, nil
}

func appendUnique(l []string, s string) []string {
	for _, x := range l {
		if x == s {
			return l
		}
	}
	return append(l, s)
}

// ImportResult ist das Ergebnis des Schreibens.
type ImportResult struct {
	Created        int      `json:"created"`
	Known          int      `json:"known"`
	Linked         int      `json:"linked"`
	Skipped        int      `json:"skipped"`
	FoldersCreated int      `json:"foldersCreated"`
	GrantsCreated  int      `json:"grantsCreated"`
	Warnings       []string `json:"warnings"`
}

// importUserError ist ein Fehler, den der Aufrufer verursacht hat (verständlicher Text, Antwort 400).
type importUserError struct{ msg string }

func (e *importUserError) Error() string { return e.msg }

// ImportGrant ist eine Freigabe, die bei der Übernahme auf einen Ordner gelegt wird.
type ImportGrant struct {
	Folder  string `json:"folder"`
	GroupID int    `json:"group_id"`
	Right   string `json:"right"` // connect | manage
}

// ownHost macht aus einem Termix-Eintrag den Eintrag der Zentrale – nur die erlaubten Felder, ohne Geheimnisse.
func ownHost(h termix.Host) Host {
	w := Host{Name: h.Name, IP: h.IP, Port: h.Port, Username: h.Username, Tags: append([]string{}, h.Tags...),
		ConnectionType: h.ConnectionType, AuthType: "none", Notes: h.Notes, Pin: h.Pin,
		EnableSSH: h.EnableSSH, EnableRDP: h.EnableRDP, EnableVNC: h.EnableVNC, EnableTelnet: h.EnableTelnet,
		SSHPort: h.SSHPort, RDPPort: h.RDPPort, VNCPort: h.VNCPort, TelnetPort: h.TelnetPort,
		RDPUser: h.RDPUser, RDPDomain: h.RDPDomain, RDPIgnoreCert: h.RDPIgnoreCert,
		StatusCheckEnabled: h.StatusCheckEnabled, JumpHostIDs: []int{}}
	if w.ConnectionType == "" {
		w.ConnectionType = termix.SSH
	}
	return w
}

// Apply schreibt die Vorschau in einem Zug (alles oder nichts). Bereits übernommene Server bleiben unangetastet.
func (p ImportPlan) Apply(ctx context.Context, db *sql.DB, actor string) (ImportResult, error) {
	return p.ApplyWithGrants(ctx, db, actor, nil)
}

// ApplyWithGrants wie Apply und legt in derselben Transaktion die Freigaben auf Ordner an.
// Ordner müssen schon in der Zentrale vorhanden sein oder von dieser Übernahme angelegt werden,
// Gruppen müssen existieren; sonst wird nichts geschrieben.
func (p ImportPlan) ApplyWithGrants(ctx context.Context, db *sql.DB, actor string, grants []ImportGrant) (ImportResult, error) {
	res := ImportResult{Warnings: []string{}}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	for _, f := range p.NewFolders {
		r, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO folders(path) VALUES (?)`, f)
		if err != nil {
			return res, err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.FoldersCreated++
		}
	}
	newID := map[int]int{} // Termix-ID → Zentrale, für die Sprung-Hosts
	for i := range p.Hosts {
		it := &p.Hosts[i]
		switch it.Action {
		case ImportKnown:
			res.Known++
			newID[it.TermixID] = it.HostID
		case ImportSkipped:
			res.Skipped++
		case ImportLinked:
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO import_map(source,source_id,host_id) VALUES (?,?,?)`, importSource, it.TermixID, it.HostID); err != nil {
				return res, err
			}
			res.Linked++
			newID[it.TermixID] = it.HostID
		case ImportNew:
			data, _ := json.Marshal(ownHost(it.host))
			if err := tx.QueryRowContext(ctx, `INSERT INTO hosts(folder,data) VALUES (nullif(?,''),?) RETURNING id`, it.Folder, string(data)).Scan(&it.HostID); err != nil {
				return res, fmt.Errorf("%s: %w", it.Name, err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO import_map(source,source_id,host_id) VALUES (?,?,?)`, importSource, it.TermixID, it.HostID); err != nil {
				return res, err
			}
			res.Created++
			newID[it.TermixID] = it.HostID
		}
	}
	// Sprung-Hosts: Termix-Nummern in Nummern der Zentrale umrechnen (nur bei neu angelegten Servern).
	for _, it := range p.Hosts {
		if it.Action != ImportNew || len(it.host.JumpHostIDs) == 0 {
			continue
		}
		var jumps []int
		for _, j := range it.host.JumpHostIDs {
			if id := newID[j]; id > 0 {
				jumps = append(jumps, id)
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s: Sprung-Host (Termix-Nr. %d) ist nicht in der Zentrale und wurde weggelassen", it.Name, j))
			}
		}
		h := ownHost(it.host)
		h.JumpHostIDs = jumps
		if jumps == nil {
			h.JumpHostIDs = []int{}
		}
		data, _ := json.Marshal(h)
		if _, err := tx.ExecContext(ctx, `UPDATE hosts SET data=? WHERE id=?`, string(data), it.HostID); err != nil {
			return res, err
		}
	}
	for _, g := range grants {
		if g.Right != "connect" && g.Right != "manage" {
			return res, &importUserError{fmt.Sprintf("Freigabe für Ordner %q: Das Recht muss „connect“ oder „manage“ sein.", g.Folder)}
		}
		if strings.TrimSpace(g.Folder) == "" {
			return res, &importUserError{"Eine Freigabe hat keinen Ordner."}
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM groups WHERE id=?`, g.GroupID).Scan(&n); err != nil {
			return res, err
		}
		if n == 0 {
			return res, &importUserError{fmt.Sprintf("Die Gruppe Nr. %d gibt es in der Zentrale nicht.", g.GroupID)}
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM folders WHERE path=?`, g.Folder).Scan(&n); err != nil {
			return res, err
		}
		if n == 0 {
			return res, &importUserError{fmt.Sprintf("Der Ordner %q für die Freigabe gibt es nicht und wird auch nicht übernommen.", g.Folder)}
		}
		r, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO grants(group_id,host_id,folder,perm) VALUES (?,NULL,?,?)`, g.GroupID, g.Folder, g.Right)
		if err != nil {
			return res, err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.GrantsCreated++
		}
	}
	detail := fmt.Sprintf("%d neu, %d schon da, %d verknüpft, %d übersprungen, %d Ordner, %d Freigaben", res.Created, res.Known, res.Linked, res.Skipped, res.FoldersCreated, res.GrantsCreated)
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit(ts,actor,action,detail) VALUES (?,?,?,?)`, time.Now().UTC().Format(time.RFC3339), actor, "termix-übernahme", detail); err != nil {
		return res, err
	}
	return res, tx.Commit()
}
