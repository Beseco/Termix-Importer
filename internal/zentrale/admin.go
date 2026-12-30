package zentrale

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
)

// Pflege von Benutzern, Gruppen, Freigaben und Geräten. Nur für Verwalter der Zentrale
// (Mitglied einer Gruppe mit dem Merkmal „admin“ oder Betreiber-Token), sonst 403.
func (s *server) adminOnly(h handler) http.HandlerFunc {
	return s.authed(func(w http.ResponseWriter, r *http.Request, p *principal) {
		if !p.admin {
			fail(w, 403)
			return
		}
		h(w, r, p)
	})
}

func (s *server) adminRoutes(mux *http.ServeMux, v string) {
	mux.HandleFunc("GET "+v+"users", s.adminOnly(s.listUsers))
	mux.HandleFunc("POST "+v+"users", s.adminOnly(s.saveUser))
	mux.HandleFunc("PUT "+v+"users/{id}", s.adminOnly(s.saveUser))
	mux.HandleFunc("PUT "+v+"users/{id}/password", s.adminOnly(s.setPassword))
	mux.HandleFunc("DELETE "+v+"users/{id}/sessions", s.adminOnly(s.endUserSessions))
	mux.HandleFunc("DELETE "+v+"users/{id}", s.adminOnly(s.deleteUser))
	mux.HandleFunc("GET "+v+"groups", s.adminOnly(s.listGroups))
	mux.HandleFunc("POST "+v+"groups", s.adminOnly(s.saveGroup))
	mux.HandleFunc("PUT "+v+"groups/{id}", s.adminOnly(s.changeableGroup(s.saveGroup)))
	mux.HandleFunc("DELETE "+v+"groups/{id}", s.adminOnly(s.changeableGroup(s.deleteByID("groups", "gruppe-löschen"))))
	mux.HandleFunc("POST "+v+"groups/{id}/members", s.adminOnly(s.changeableGroup(s.addMember)))
	mux.HandleFunc("DELETE "+v+"groups/{id}/members/{user}", s.adminOnly(s.changeableGroup(s.removeMember)))
	mux.HandleFunc("GET "+v+"grants", s.adminOnly(s.listGrants))
	mux.HandleFunc("POST "+v+"grants", s.adminOnly(s.addGrant))
	mux.HandleFunc("DELETE "+v+"grants/{id}", s.adminOnly(s.deleteByID("grants", "freigabe-löschen")))
	mux.HandleFunc("GET "+v+"devices", s.adminOnly(s.listDevices))
	mux.HandleFunc("POST "+v+"devices/{id}/approve", s.adminOnly(s.approveDevice))
	mux.HandleFunc("DELETE "+v+"devices/{id}", s.adminOnly(s.deleteByID("devices", "gerät-löschen")))
	mux.HandleFunc("GET "+v+"audit", s.adminOnly(s.listAudit))
	mux.HandleFunc("GET "+v+"audit/export", s.adminOnly(s.exportAudit))
	mux.HandleFunc("GET "+v+"admin/targets", s.adminOnly(s.adminTargets))
	mux.HandleFunc("GET "+v+"admin/settings", s.adminOnly(s.adminSettings))
	mux.HandleFunc("PUT "+v+"admin/policy", s.adminOnly(s.savePolicy))
	mux.HandleFunc("GET "+v+"admin/backup", s.adminOnly(s.backupDownload))
	mux.HandleFunc("POST "+v+"admin/restore", s.adminOnly(s.restoreUpload))
	mux.HandleFunc("POST "+v+"admin/import/plan", s.adminOnly(s.importPlan))
	mux.HandleFunc("POST "+v+"admin/import/apply", s.adminOnly(s.importApply))
}

// adminTargets listet alle Ordner und Server (nur Name, Adresse, Ordner, Tier), damit Verwalter
// Freigaben auch an Einträgen vergeben können, die sie selbst nicht sehen. Ein Verwalter kann sich
// ohnehin jede Freigabe geben; Notizen, Benutzernamen und Zugangsdaten bleiben draußen.
func (s *server) adminTargets(w http.ResponseWriter, r *http.Request, p *principal) {
	folders, err := s.folders(r.Context(), "")
	if err != nil {
		fail(w, 500)
		return
	}
	hosts, err := s.hostRows(r.Context(), "")
	if err != nil {
		fail(w, 500)
		return
	}
	type target struct {
		ID     int    `json:"id"`
		Name   string `json:"name"`
		IP     string `json:"ip"`
		Folder string `json:"folder"`
		Tier   int    `json:"tier"`
	}
	out := struct {
		Folders []Folder `json:"folders"`
		Hosts   []target `json:"hosts"`
	}{Folders: []Folder{}, Hosts: []target{}}
	out.Folders = append(out.Folders, folders...)
	for _, h := range hosts {
		if !isSyncStatus(h) {
			out.Hosts = append(out.Hosts, target{h.ID, h.Name, h.IP, h.Folder, s.cfg.hostTier(h.Tags)})
		}
	}
	writeJSON(w, 200, out)
}

// adminSettings zeigt die Einstellungen der Zentrale, die in der Verwaltung gebraucht werden
// (Anmeldeweg, Tier-Kontoschema). Geändert werden sie in der Konfigurationsdatei am Server.
func (s *server) adminSettings(w http.ResponseWriter, r *http.Request, p *principal) {
	tiers := s.cfg.Tiers
	if tiers == nil {
		tiers = []TierRule{}
	}
	out := map[string]any{
		"auth": s.cfg.authMode(), "tiers": tiers, "defaultTier": s.cfg.DefaultTier,
		"domain": s.cfg.Domain, "connectDomain": s.cfg.ConnectDomain, "trustTest": s.cfg.TrustTest,
		"deviceLogin": s.cfg.DeviceLogin(), "ldapBaseDn": "",
	}
	if s.cfg.authMode() == AuthLDAP {
		out["ldapBaseDn"] = s.cfg.LDAP.BaseDN
	}
	writeJSON(w, 200, out)
}

// table stammt nur aus der festen Liste oben.
func (s *server) deleteByID(table, action string) handler {
	return func(w http.ResponseWriter, r *http.Request, p *principal) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		res, err := s.db.ExecContext(r.Context(), "DELETE FROM "+table+" WHERE id=?", id)
		if err != nil {
			dbFail(w, err)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			fail(w, 404)
			return
		}
		s.audit(r.Context(), p.name, action, strconv.Itoa(id))
		writeJSON(w, 204, nil)
	}
}

// changeableGroup lehnt Änderungen an der eingebauten Gruppe aller Benutzer ab.
func (s *server) changeableGroup(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, p *principal) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var n int
		if err := s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM groups WHERE id=? AND all_users=1`, id).Scan(&n); err != nil {
			fail(w, 500)
			return
		}
		if n > 0 {
			failMsg(w, 409, msgBuiltinGroup)
			return
		}
		h(w, r, p)
	}
}

// deleteUser löscht einen Benutzer und beendet seine Sitzungen.
func (s *server) deleteUser(w http.ResponseWriter, r *http.Request, p *principal) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var account string
	s.db.QueryRowContext(r.Context(), `SELECT account FROM users WHERE id=?`, id).Scan(&account)
	res, err := s.db.ExecContext(r.Context(), "DELETE FROM users WHERE id=?", id)
	if err != nil {
		dbFail(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(w, 404)
		return
	}
	if account != "" {
		s.endSessions(account)
	}
	s.audit(r.Context(), p.name, "benutzer-löschen", strconv.Itoa(id))
	writeJSON(w, 204, nil)
}

func (s *server) list(w http.ResponseWriter, r *http.Request, query string, scan func(interface{ Scan(...any) error }) (any, error)) {
	rows, err := s.db.QueryContext(r.Context(), query)
	if err != nil {
		fail(w, 500)
		return
	}
	defer rows.Close()
	out := []any{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			fail(w, 500)
			return
		}
		out = append(out, v)
	}
	writeJSON(w, 200, out)
}

type userIn struct {
	ID      int    `json:"id"`
	Account string `json:"account"`
	Display string `json:"display"`
}

type userOut struct {
	userIn
	Source      string `json:"source"`      // lokal | ad
	HasPassword bool   `json:"hasPassword"` // eigenes Passwort gesetzt (der Hash wird nie ausgeliefert)
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request, p *principal) {
	s.list(w, r, `SELECT id, account, display, source, pwhash IS NOT NULL FROM users ORDER BY account`, func(row interface{ Scan(...any) error }) (any, error) {
		var u userOut
		return u, row.Scan(&u.ID, &u.Account, &u.Display, &u.Source, &u.HasPassword)
	})
}

func (s *server) saveUser(w http.ResponseWriter, r *http.Request, p *principal) {
	var u userIn
	if !readJSON(w, r, &u) {
		return
	}
	// Konto ohne Domäne; die Domäne prüft die Zentrale bei der Anmeldung.
	u.Account = strings.TrimSpace(u.Account)
	if u.Account == "" || len(u.Account) > 128 || strings.ContainsAny(u.Account, "\\@ \x00") || len(u.Display) > 200 {
		fail(w, 400)
		return
	}
	var err error
	status := 201
	if r.Method == "PUT" {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		status, u.ID = 200, id
		var oldAccount string
		if s.db.QueryRowContext(r.Context(), `SELECT account FROM users WHERE id=?`, id).Scan(&oldAccount) != nil {
			fail(w, 404)
			return
		}
		_, err = s.db.ExecContext(r.Context(), `UPDATE users SET account=?, display=? WHERE id=?`, u.Account, u.Display, id)
		if err == nil && oldAccount != u.Account {
			if err := s.forgetUser(r.Context(), id); err != nil {
				fail(w, 500)
				return
			}
			s.endSessions(oldAccount) // Umbenennen beendet die Sitzungen unter dem alten Namen
		}
	} else {
		err = s.db.QueryRowContext(r.Context(), `INSERT INTO users(account,display) VALUES (?,?) RETURNING id`, u.Account, u.Display).Scan(&u.ID)
	}
	if err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, "benutzer-speichern", u.Account)
	writeJSON(w, status, u)
}

type groupOut struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Admin   bool   `json:"admin"`
	ADGroup string `json:"adGroup"` // verknüpfte AD-Gruppe (vollständiger DN), "" = keine
	Members []int  `json:"members"`
	Builtin bool   `json:"builtin"` // Gruppe aller Benutzer: members nennt alle, nichts änderbar
}

func (s *server) listGroups(w http.ResponseWriter, r *http.Request, p *principal) {
	rows, err := s.db.QueryContext(r.Context(), `SELECT id, name, admin, ad_group, all_users FROM groups ORDER BY all_users DESC, name`)
	if err != nil {
		fail(w, 500)
		return
	}
	var gs []*groupOut
	byID := map[int]*groupOut{}
	for rows.Next() {
		g := &groupOut{Members: []int{}}
		var a int
		if rows.Scan(&g.ID, &g.Name, &a, &g.ADGroup, &g.Builtin) == nil {
			g.Admin = a == 1
			gs = append(gs, g)
			byID[g.ID] = g
		}
	}
	rows.Close()
	rows, err = s.db.QueryContext(r.Context(), `SELECT group_id, user_id FROM members
		UNION SELECT g.id, u.id FROM groups g, users u WHERE g.all_users=1 ORDER BY 2`)
	if err != nil {
		fail(w, 500)
		return
	}
	for rows.Next() {
		var gid, uid int
		if rows.Scan(&gid, &uid) == nil && byID[gid] != nil {
			byID[gid].Members = append(byID[gid].Members, uid)
		}
	}
	rows.Close()
	out := []*groupOut{}
	writeJSON(w, 200, append(out, gs...))
}

func (s *server) saveGroup(w http.ResponseWriter, r *http.Request, p *principal) {
	var g struct {
		Name    string `json:"name"`
		Admin   bool   `json:"admin"`
		ADGroup string `json:"adGroup"`
	}
	if !readJSON(w, r, &g) {
		return
	}
	g.Name, g.ADGroup = strings.TrimSpace(g.Name), strings.TrimSpace(g.ADGroup)
	if g.Name == "" || len(g.Name) > 128 || len(g.ADGroup) > 1024 || strings.ContainsRune(g.ADGroup, 0) {
		fail(w, 400)
		return
	}
	if !validADLink(g.ADGroup) {
		failMsg(w, 400, "Die AD-Gruppe muss mit dem vollständigen DN angegeben werden (z. B. CN=Raxoon-Admins,OU=Gruppen,DC=firma,DC=local) – Kurznamen sind im AD nicht eindeutig")
		return
	}
	admin := 0
	if g.Admin {
		admin = 1
	}
	out := groupOut{Name: g.Name, Admin: g.Admin, ADGroup: g.ADGroup, Members: []int{}}
	var err error
	status := 201
	if r.Method == "PUT" {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		status, out.ID = 200, id
		var res interface{ RowsAffected() (int64, error) }
		res, err = s.db.ExecContext(r.Context(), `UPDATE groups SET name=?, admin=?, ad_group=? WHERE id=?`, g.Name, admin, g.ADGroup, id)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				fail(w, 404)
				return
			}
		}
	} else {
		err = s.db.QueryRowContext(r.Context(), `INSERT INTO groups(name,admin,ad_group) VALUES (?,?,?) RETURNING id`, g.Name, admin, g.ADGroup).Scan(&out.ID)
	}
	if err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, "gruppe-speichern", g.Name+" ad="+g.ADGroup)
	writeJSON(w, status, out)
}

func (s *server) addMember(w http.ResponseWriter, r *http.Request, p *principal) {
	gid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		UserID int `json:"userId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.UserID <= 0 {
		fail(w, 400)
		return
	}
	if _, err := s.db.ExecContext(r.Context(), `INSERT OR IGNORE INTO members(group_id,user_id) VALUES (?,?)`, gid, in.UserID); err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, "mitglied-hinzu", strconv.Itoa(gid)+" "+strconv.Itoa(in.UserID))
	writeJSON(w, 204, nil)
}

func (s *server) removeMember(w http.ResponseWriter, r *http.Request, p *principal) {
	gid, ok := pathID(w, r)
	uid, err := strconv.Atoi(r.PathValue("user"))
	if !ok || err != nil {
		fail(w, 400)
		return
	}
	res, err := s.db.ExecContext(r.Context(), `DELETE FROM members WHERE group_id=? AND user_id=?`, gid, uid)
	if err != nil {
		dbFail(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(w, 404)
		return
	}
	s.audit(r.Context(), p.name, "mitglied-weg", strconv.Itoa(gid)+" "+strconv.Itoa(uid))
	writeJSON(w, 204, nil)
}

type grantOut struct {
	ID      int     `json:"id"`
	GroupID int     `json:"groupId"`
	HostID  *int    `json:"hostId,omitempty"`
	Folder  *string `json:"folder,omitempty"` // "" = alles
	Perm    string  `json:"perm"`             // connect | manage
}

func (s *server) listGrants(w http.ResponseWriter, r *http.Request, p *principal) {
	s.list(w, r, `SELECT id, group_id, host_id, folder, perm FROM grants ORDER BY id`, func(row interface{ Scan(...any) error }) (any, error) {
		var g grantOut
		return g, row.Scan(&g.ID, &g.GroupID, &g.HostID, &g.Folder, &g.Perm)
	})
}

func (s *server) addGrant(w http.ResponseWriter, r *http.Request, p *principal) {
	var g grantOut
	if !readJSON(w, r, &g) {
		return
	}
	if g.ID != 0 || (g.HostID == nil) == (g.Folder == nil) || (g.Perm != "connect" && g.Perm != "manage") {
		fail(w, 400)
		return
	}
	if g.Folder != nil && *g.Folder != "" {
		var n int
		s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM folders WHERE path=?`, *g.Folder).Scan(&n)
		if n == 0 {
			fail(w, 400)
			return
		}
	}
	err := s.db.QueryRowContext(r.Context(), `INSERT INTO grants(group_id,host_id,folder,perm) VALUES (?,?,?,?) RETURNING id`,
		g.GroupID, g.HostID, g.Folder, g.Perm).Scan(&g.ID)
	if err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, "freigabe-anlegen", strconv.Itoa(g.GroupID)+" "+g.Perm)
	writeJSON(w, 201, g)
}

func (s *server) listDevices(w http.ResponseWriter, r *http.Request, p *principal) {
	s.list(w, r, `SELECT d.id, u.account, d.computer, d.pubkey, d.approved, d.created, d.last_seen FROM devices d JOIN users u ON u.id=d.user_id ORDER BY d.approved, d.id`,
		func(row interface{ Scan(...any) error }) (any, error) {
			var id, ap int
			var account, computer, pub, created, seen string
			err := row.Scan(&id, &account, &computer, &pub, &ap, &created, &seen)
			raw, _ := base64.StdEncoding.DecodeString(pub)
			sum := sha256.Sum256(raw)
			return map[string]any{"id": id, "account": account, "computer": computer, "approved": ap == 1,
				"fingerprint": strings.ToUpper(hex.EncodeToString(sum[:8])), "created": created, "lastSeen": seen}, err
		})
}

func (s *server) approveDevice(w http.ResponseWriter, r *http.Request, p *principal) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	res, err := s.db.ExecContext(r.Context(), `UPDATE devices SET approved=1 WHERE id=?`, id)
	if err != nil {
		dbFail(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		fail(w, 404)
		return
	}
	s.audit(r.Context(), p.name, "gerät-freigeben", strconv.Itoa(id))
	writeJSON(w, 204, nil)
}
