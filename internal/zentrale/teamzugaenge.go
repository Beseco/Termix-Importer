package zentrale

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"termix-explorer/internal/logins"
)

// Team-Zugänge: gemeinsame Passwörter und SSH-Schlüssel, z. B. für Switche.
//
// Regeln:
//   - Anlegen, ändern, löschen und Gruppen zuordnen dürfen nur Admins der Zentrale.
//   - Das Geheimnis verlässt die Zentrale nur über revealCredential: für einen Server, der auf den Zugang
//     verweist, an jemanden, der diesen Server verbinden darf, in einer berechtigten Gruppe ist und dessen Konto
//     den Tier des Zugangs verbinden darf (credentialRights). Das gilt auch für Admins. Jeder Abruf steht im Protokoll. Listen enthalten nie Geheimnisse, auch nicht für Admins.
//   - Wer einen Server nur verwaltet, darf ihm keinen Zugang zuordnen, für den er nicht berechtigt ist, und
//     ändert er das Ziel der Verbindung, wird die Zuordnung gelöst. Sonst ließe sich das Geheimnis über
//     arglose Kollegen an eine fremde Adresse schicken.

// Arten der Zugänge; zugleich der Name des verschlüsselten Feldes.
const (
	kindPassword = fieldPassword
	kindKey      = fieldKey
)

func (s *server) credentialRoutes(mux *http.ServeMux, v string) {
	mux.HandleFunc("GET "+v+"credentials", s.authed(s.listCredentials))
	mux.HandleFunc("POST "+v+"credentials", s.adminOnly(s.saveCredential))
	mux.HandleFunc("PUT "+v+"credentials/{id}", s.adminOnly(s.saveCredential))
	mux.HandleFunc("DELETE "+v+"credentials/{id}", s.adminOnly(s.deleteCredential))
	mux.HandleFunc("PUT "+v+"hosts/{id}/credential", s.authed(s.assignCredential))
	mux.HandleFunc("POST "+v+"hosts/{id}/credential/secret", s.authed(s.revealCredential))
}

// hostCredential sagt in der Serverliste, welcher Team-Zugang am Server hängt. Nie mit Geheimnis.
type hostCredential struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Usable bool   `json:"usable"`           // der Angemeldete darf damit verbinden
	Reason string `json:"reason,omitempty"` // warum nicht
	// Username meldet am Server an („“: der Benutzer des Servers); nur, wenn Usable.
	Username string `json:"username,omitempty"`
}

const (
	msgNotEntitled = "Du bist in keiner Gruppe, die diesen Team-Zugang benutzen darf."
	msgNoConnect   = "Auf diesem Server fehlt dir das Recht „Verbinden“."
)

// credentialFail meldet, dass die Team-Zugänge gerade nicht nutzbar sind.
func credentialFail(w http.ResponseWriter, st CredentialStatus) {
	writeJSON(w, 503, map[string]string{"error": st.Message, "code": "team-credentials-" + st.State})
}

// credentialRights sagt, welche Zugänge der Angemeldete benutzen darf: Eine seiner Gruppen ist berechtigt, und sein
// Konto darf den Tier des Zugangs verbinden. Der Tier hängt am Zugang selbst. Sonst käme ein normales Konto an das
// Passwort eines Tier-0-Servers, indem es den Zugang einem eigenen Server zuordnet oder den Tier-Tag des Servers ändert.
type credentialRights struct {
	p     *principal
	tiers map[int]int // Zugänge der eigenen Gruppen; -1: Tier noch nicht festgelegt
}

func loadCredentialRights(ctx context.Context, q querier, p *principal) (credentialRights, error) {
	r := credentialRights{p: p, tiers: map[int]int{}}
	rows, err := q.QueryContext(ctx, `SELECT cg.credential_id, cg.group_id, coalesce(c.tier,-1) FROM credential_groups cg JOIN credentials c ON c.id=cg.credential_id`)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var c, g, tier int
		if err := rows.Scan(&c, &g, &tier); err != nil {
			return r, err
		}
		if p.groupIDs[g] {
			r.tiers[c] = tier
		}
	}
	return r, rows.Err()
}

// denied nennt den Grund, warum der Zugang nicht benutzt werden darf („“: er darf).
func (r credentialRights) denied(id int) string {
	tier, ok := r.tiers[id]
	switch {
	case !ok:
		return msgNotEntitled
	case tier < 0:
		return "Für diesen Team-Zugang ist noch kein Tier festgelegt. Ein Admin muss ihn bearbeiten."
	case !r.p.tierSees(tier):
		return fmt.Sprintf("Dieser Team-Zugang gehört zu Tier %d. Mit deinem angemeldeten Konto darfst du ihn nicht benutzen.", tier)
	}
	return ""
}

// fillCredentialTiers legt einmalig den Tier von Zugängen fest, die noch keinen haben (Stand vor Schema 3): der
// niedrigste Tier der zugeordneten Server, sonst der Standard-Tier. Danach zählen die Tags der Server nicht mehr.
func fillCredentialTiers(ctx context.Context, db *sql.DB, cfg Config) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	assigned, err := pairs(ctx, tx, `SELECT c.id, coalesce(hc.host_id,0) FROM credentials c LEFT JOIN host_credentials hc ON hc.credential_id=c.id WHERE c.tier IS NULL`)
	if err != nil || len(assigned) == 0 {
		return err
	}
	hosts, err := hostRowsFrom(ctx, tx, "")
	if err != nil {
		return err
	}
	for id, ids := range assigned {
		tier := -1
		for _, h := range hosts {
			if t := cfg.hostTier(h.Tags); slices.Contains(ids, h.ID) && (tier < 0 || t < tier) {
				tier = t
			}
		}
		if tier < 0 {
			tier = cfg.DefaultTier
		}
		if _, err := tx.ExecContext(ctx, `UPDATE credentials SET tier=? WHERE id=?`, tier, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// addCredentials ergänzt an den Servern den zugeordneten Team-Zugang.
func (s *server) addCredentials(ctx context.Context, p *principal, hosts []hostOut) error {
	rows, err := s.db.QueryContext(ctx, `SELECT hc.host_id, c.id, c.name, c.kind, c.username FROM host_credentials hc JOIN credentials c ON c.id=hc.credential_id`)
	if err != nil {
		return err
	}
	byHost := map[int]*hostCredential{}
	for rows.Next() {
		var host int
		c := &hostCredential{}
		if err := rows.Scan(&host, &c.ID, &c.Name, &c.Kind, &c.Username); err != nil {
			rows.Close()
			return err
		}
		byHost[host] = c
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(byHost) == 0 {
		return err
	}
	st, err := LoadCredentialStatus(ctx, s.db, s.cfg)
	if err != nil {
		return err
	}
	rights, err := loadCredentialRights(ctx, s.db, p)
	if err != nil {
		return err
	}
	for i := range hosts {
		c := byHost[hosts[i].ID]
		if c == nil {
			continue
		}
		switch {
		case !hosts[i].Access.Connect:
			c.Reason = msgNoConnect
		case rights.denied(c.ID) != "":
			c.Reason = rights.denied(c.ID)
		case !st.on():
			c.Reason = st.Message
		default:
			c.Usable = true
		}
		if !c.Usable {
			c.Username = ""
		}
		hosts[i].Credential = c
	}
	return nil
}

// writeHost antwortet mit dem aktuellen Stand eines Servers.
func (s *server) writeHost(w http.ResponseWriter, r *http.Request, p *principal, status, id int, released bool) {
	hosts, err := s.hostRows(r.Context(), "WHERE id=?", id)
	if err != nil || len(hosts) == 0 {
		fail(w, 500)
		return
	}
	out := []hostOut{{Host: hosts[0], Access: p.hostAccess(s.cfg, hosts[0]), CredentialReleased: released}}
	if s.addCredentials(r.Context(), p, out) != nil {
		fail(w, 500)
		return
	}
	writeJSON(w, status, out[0])
}

// ---- Pflege ----

type credentialOut struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"` // password | key
	Username    string `json:"username"`
	KeyType     string `json:"keyType,omitempty"`     // nur bei Schlüsseln, z. B. „Ed25519“
	Fingerprint string `json:"fingerprint,omitempty"` // nur bei Schlüsseln (öffentlicher Teil)
	Tier        *int   `json:"tier"`                  // nur Konten, die diesen Tier verbinden dürfen; null: noch nicht festgelegt
	Usable      bool   `json:"usable"`                // Gruppe und Tier des Angemeldeten passen
	Groups      []int  `json:"groups,omitempty"`      // berechtigte Gruppen, nur für Admins
	Hosts       []int  `json:"hosts,omitempty"`       // Server mit diesem Zugang, nur für Admins
}

func pairs(ctx context.Context, q querier, query string) (map[int][]int, error) {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]int{}
	for rows.Next() {
		var a, b int
		if err := rows.Scan(&a, &b); err != nil {
			return nil, err
		}
		out[a] = append(out[a], b)
	}
	return out, rows.Err()
}

// credentialList: Admins sehen alle Zugänge, andere nur die, für die sie berechtigt sind (zum Zuordnen).
func (s *server) credentialList(ctx context.Context, p *principal) ([]credentialOut, error) {
	rights, err := loadCredentialRights(ctx, s.db, p)
	if err != nil {
		return nil, err
	}
	groups, err := pairs(ctx, s.db, `SELECT credential_id, group_id FROM credential_groups ORDER BY group_id`)
	if err != nil {
		return nil, err
	}
	hosts, err := pairs(ctx, s.db, `SELECT credential_id, host_id FROM host_credentials ORDER BY host_id`)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, kind, username, key_type, fingerprint, tier FROM credentials ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []credentialOut{}
	for rows.Next() {
		var c credentialOut
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.Username, &c.KeyType, &c.Fingerprint, &c.Tier); err != nil {
			return nil, err
		}
		c.Usable = rights.denied(c.ID) == ""
		if p.admin {
			c.Groups, c.Hosts = groups[c.ID], hosts[c.ID]
		} else if !c.Usable {
			continue
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *server) listCredentials(w http.ResponseWriter, r *http.Request, p *principal) {
	st, err := LoadCredentialStatus(r.Context(), s.db, s.cfg)
	if err != nil {
		fail(w, 500)
		return
	}
	list, err := s.credentialList(r.Context(), p)
	if err != nil {
		fail(w, 500)
		return
	}
	writeJSON(w, 200, map[string]any{"status": st, "credentials": list})
}

type credentialIn struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Username   string `json:"username"`
	Secret     string `json:"secret"`     // Passwort oder privater Schlüssel; beim Ändern leer = bleibt
	Passphrase string `json:"passphrase"` // nur bei Schlüsseln, zusammen mit secret
	Groups     *[]int `json:"groups"`     // beim Ändern weggelassen = bleibt
	Tier       *int   `json:"tier"`       // weggelassen: beim Anlegen der Standard-Tier, beim Ändern bleibt er
}

func plainText(v string, max int) bool {
	return len(v) <= max && strings.IndexFunc(v, unicode.IsControl) < 0
}

// check prüft die Eingabe und normalisiert sie. Die Meldungen enthalten nie das Geheimnis.
func (in *credentialIn) check() (keyType, fingerprint string, err error) {
	in.Name, in.Username = strings.TrimSpace(in.Name), strings.TrimSpace(in.Username)
	switch {
	case in.Name == "" || !plainText(in.Name, 100):
		return "", "", errors.New("Bitte einen Namen für den Zugang angeben (höchstens 100 Zeichen).")
	case !plainText(in.Username, 128):
		return "", "", errors.New("Der Benutzername ist ungültig (höchstens 128 Zeichen).")
	case in.Kind != kindPassword && in.Kind != kindKey:
		return "", "", errors.New("Die Art des Zugangs muss „password“ oder „key“ sein.")
	case in.Passphrase != "" && (in.Kind != kindKey || in.Secret == ""):
		return "", "", errors.New("Eine Passphrase gehört immer zu einem mitgeschickten SSH-Schlüssel.")
	case in.Secret == "":
		return "", "", nil
	case in.Kind == kindPassword:
		if !plainText(in.Secret, 1024) {
			return "", "", errors.New("Das Passwort ist ungültig (höchstens 1024 Zeichen, keine Zeilenumbrüche).")
		}
		return "", "", nil
	}
	k, err := logins.CheckKey(in.Secret, in.Passphrase)
	if err != nil {
		return "", "", err
	}
	in.Secret = k.Key
	return k.Type, k.Fingerprint, nil
}

func (s *server) saveCredential(w http.ResponseWriter, r *http.Request, p *principal) {
	id, status, action := 0, 201, "zugang-anlegen"
	if r.Method == "PUT" {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
		status, action = 200, "zugang-ändern"
	}
	var in credentialIn
	if !readJSON(w, r, &in) {
		return
	}
	keyType, fingerprint, err := in.check()
	if err != nil {
		failMsg(w, 400, err.Error())
		return
	}
	if id == 0 && in.Tier == nil {
		in.Tier = &s.cfg.DefaultTier
	}
	if in.Tier != nil {
		if _, ok := s.cfg.rule(*in.Tier); !ok {
			failMsg(w, 400, fmt.Sprintf("Tier %d ist in dieser Zentrale nicht eingerichtet. Bitte einen anderen Tier wählen.", *in.Tier))
			return
		}
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 500)
		return
	}
	defer tx.Rollback()
	// In derselben Transaktion wie das Schreiben: Mit falschem Hauptschlüssel wird nie etwas überschrieben.
	st, err := LoadCredentialStatus(ctx, tx, s.cfg)
	if err != nil {
		fail(w, 500)
		return
	}
	if !st.on() {
		credentialFail(w, st)
		return
	}
	if id == 0 {
		if in.Secret == "" {
			failMsg(w, 400, "Bitte ein Passwort oder einen SSH-Schlüssel angeben.")
			return
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO credentials(name,kind,username,secret) VALUES (?,?,?,x'') RETURNING id`, in.Name, in.Kind, in.Username).Scan(&id)
	} else {
		var kind string
		if err = tx.QueryRowContext(ctx, `SELECT kind FROM credentials WHERE id=?`, id).Scan(&kind); err == nil {
			if kind != in.Kind && in.Secret == "" {
				failMsg(w, 400, "Beim Wechsel zwischen Passwort und SSH-Schlüssel muss der neue Wert mitgeschickt werden.")
				return
			}
			_, err = tx.ExecContext(ctx, `UPDATE credentials SET name=?, kind=?, username=? WHERE id=?`, in.Name, in.Kind, in.Username, id)
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			failMsg(w, 409, "Einen Zugang mit diesem Namen gibt es schon.")
		} else {
			dbFail(w, err)
		}
		return
	}
	detail := credentialLabel(id, in.Name)
	if in.Tier != nil {
		if _, err = tx.ExecContext(ctx, `UPDATE credentials SET tier=? WHERE id=?`, *in.Tier, id); err != nil {
			fail(w, 500)
			return
		}
		detail += fmt.Sprintf(" · Tier %d", *in.Tier)
	}
	if in.Secret != "" {
		var secret, passphrase []byte
		secret, err = sealField(s.cfg.MasterKey, id, in.Kind, in.Secret)
		if err == nil && in.Passphrase != "" {
			passphrase, err = sealField(s.cfg.MasterKey, id, fieldPassphrase, in.Passphrase)
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE credentials SET secret=?, passphrase=?, key_type=?, fingerprint=? WHERE id=?`, secret, passphrase, keyType, fingerprint, id)
		}
		if err != nil {
			fail(w, 500)
			return
		}
		if status == 200 {
			detail += " · neues Geheimnis"
		}
	}
	if in.Groups != nil {
		if _, err = tx.ExecContext(ctx, `DELETE FROM credential_groups WHERE credential_id=?`, id); err != nil {
			fail(w, 500)
			return
		}
		for _, g := range *in.Groups {
			if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO credential_groups(credential_id,group_id) VALUES (?,?)`, id, g); err != nil {
				failMsg(w, 400, fmt.Sprintf("Die Gruppe Nr. %d gibt es nicht. Es wurde nichts gespeichert.", g))
				return
			}
		}
		detail += fmt.Sprintf(" · Gruppen %v", *in.Groups)
	}
	if auditTo(ctx, tx, p.name, action, detail) != nil || tx.Commit() != nil {
		fail(w, 500)
		return
	}
	list, err := s.credentialList(ctx, p)
	i := slices.IndexFunc(list, func(c credentialOut) bool { return c.ID == id })
	if err != nil || i < 0 {
		fail(w, 500)
		return
	}
	writeJSON(w, status, list[i])
}

// deleteCredential geht auch ohne passenden Hauptschlüssel: Ist er endgültig verloren, lassen sich die
// unlesbaren Zugänge so entfernen und mit einem neuen Schlüssel neu anlegen.
func (s *server) deleteCredential(w http.ResponseWriter, r *http.Request, p *principal) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 500)
		return
	}
	defer tx.Rollback()
	var name string
	if err := tx.QueryRowContext(ctx, `DELETE FROM credentials WHERE id=? RETURNING name`, id).Scan(&name); err != nil {
		dbFail(w, err)
		return
	}
	// Ohne Protokolleintrag wird nicht gelöscht.
	err = auditTo(ctx, tx, p.name, "zugang-löschen", credentialLabel(id, name))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500)
		return
	}
	writeJSON(w, 204, nil)
}

// ---- Zuordnung am Server ----

func credentialLabel(id int, name string) string { return strconv.Itoa(id) + " „" + name + "“" }

func hostLabel(h Host) string { return strconv.Itoa(h.ID) + " " + h.Name }

// assignCredential ordnet dem Server einen Zugang zu; credentialId 0 löst die Zuordnung.
func (s *server) assignCredential(w http.ResponseWriter, r *http.Request, p *principal) {
	h, ok := s.oneHost(w, r, p)
	if !ok {
		return
	}
	if !h.Access.Manage {
		fail(w, 403)
		return
	}
	var in struct {
		CredentialID *int `json:"credentialId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.CredentialID == nil || *in.CredentialID < 0 {
		fail(w, 400)
		return
	}
	ctx, id := r.Context(), *in.CredentialID
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 500)
		return
	}
	defer tx.Rollback()
	if id == 0 {
		if err = releaseCredential(ctx, tx, p, h.Host, ""); err != nil {
			fail(w, 500)
			return
		}
	} else {
		rights, err := loadCredentialRights(ctx, tx, p)
		if err != nil {
			fail(w, 500)
			return
		}
		// Auch einen Zugang, den es nicht gibt, beantwortet das ohne Unterschied.
		if why := rights.denied(id); !p.admin && why != "" {
			failMsg(w, 403, why+" Deshalb kannst du ihn auch keinem Server zuordnen.")
			return
		}
		st, err := LoadCredentialStatus(ctx, tx, s.cfg)
		if err != nil {
			fail(w, 500)
			return
		}
		if !st.on() {
			credentialFail(w, st)
			return
		}
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM credentials WHERE id=?`, id).Scan(&name); err != nil {
			dbFail(w, err)
			return
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO host_credentials(host_id,credential_id) VALUES (?,?)
 ON CONFLICT(host_id) DO UPDATE SET credential_id=excluded.credential_id`, h.ID, id); err != nil {
			dbFail(w, err)
			return
		}
		if auditTo(ctx, tx, p.name, "zugang-zuordnen", hostLabel(h.Host)+" · Zugang "+credentialLabel(id, name)) != nil {
			fail(w, 500)
			return
		}
	}
	if tx.Commit() != nil {
		fail(w, 500)
		return
	}
	s.writeHost(w, r, p, 200, h.ID, false)
}

// releaseCredential löst die Zuordnung, falls es eine gibt, und protokolliert das.
func releaseCredential(ctx context.Context, q querier, p *principal, h Host, why string) error {
	var id int
	var name string
	err := q.QueryRowContext(ctx, `SELECT c.id, c.name FROM host_credentials hc JOIN credentials c ON c.id=hc.credential_id WHERE hc.host_id=?`, h.ID).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM host_credentials WHERE host_id=?`, h.ID); err != nil {
		return err
	}
	return auditTo(ctx, q, p.name, "zugang-lösen", hostLabel(h)+" · Zugang "+credentialLabel(id, name)+why)
}

// sameTarget: Die Verbindung führt weiter auf demselben Weg zum selben Ziel. Dazu zählen neben der Adresse
// auch Ports, Verbindungsarten, Sprung-Hosts und ob ein falsches Zertifikat hingenommen wird.
func sameTarget(a, b Host) bool {
	return strings.EqualFold(strings.TrimSpace(a.IP), strings.TrimSpace(b.IP)) &&
		a.Port == b.Port && a.SSHPort == b.SSHPort && a.RDPPort == b.RDPPort && a.VNCPort == b.VNCPort && a.TelnetPort == b.TelnetPort &&
		a.ConnectionType == b.ConnectionType &&
		a.EnableSSH == b.EnableSSH && a.EnableRDP == b.EnableRDP && a.EnableVNC == b.EnableVNC && a.EnableTelnet == b.EnableTelnet &&
		a.RDPIgnoreCert == b.RDPIgnoreCert && slices.Equal(a.JumpHostIDs, b.JumpHostIDs)
}

// guardCredentials läuft in der Transaktion, die einen Server ändert, und zwar davor. Ändert jemand das Ziel, der
// für den Zugang nicht berechtigt ist, wird die Zuordnung gelöst: an diesem Server und an allen, die über ihn
// als Sprung-Host erreicht werden. released meldet, ob der geänderte Server selbst betroffen war.
func (s *server) guardCredentials(ctx context.Context, q querier, p *principal, changed Host) (released bool, err error) {
	if p.admin {
		return false, nil // darf Zugänge ohnehin frei zuordnen (auch der Server-Sync mit dem Betreiber-Token)
	}
	assigned, err := pairs(ctx, q, `SELECT host_id, credential_id FROM host_credentials`)
	if err != nil || len(assigned) == 0 {
		return false, err
	}
	hosts, err := hostRowsFrom(ctx, q, "")
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(hosts, func(h Host) bool { return h.ID == changed.ID })
	if i < 0 || sameTarget(hosts[i], changed) {
		return false, nil
	}
	rights, err := loadCredentialRights(ctx, q, p)
	if err != nil {
		return false, err
	}
	affected := map[int]bool{changed.ID: true}
	for grown := true; grown; {
		grown = false
		for _, h := range hosts {
			if !affected[h.ID] && slices.ContainsFunc(h.JumpHostIDs, func(j int) bool { return affected[j] }) {
				affected[h.ID], grown = true, true
			}
		}
	}
	for _, h := range hosts {
		c := assigned[h.ID]
		if !affected[h.ID] || len(c) == 0 || rights.denied(c[0]) == "" {
			continue
		}
		why := " · Verbindungsziel geändert"
		if h.ID != changed.ID {
			why = " · Sprung-Host " + hostLabel(hosts[i]) + " geändert"
		}
		if err := releaseCredential(ctx, q, p, h, why); err != nil {
			return false, err
		}
		released = released || h.ID == changed.ID
	}
	return released, nil
}

// ---- Abruf ----

// revealCredential gibt das Geheimnis zum Verbinden mit genau diesem Server heraus. Die Antwort enthält auch
// den Server in seinem jetzigen Stand: Nur dorthin darf Raxoon das Geheimnis schicken.
func (s *server) revealCredential(w http.ResponseWriter, r *http.Request, p *principal) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	// Alles in einer Transaktion: Zwischen Prüfung und Herausgabe kann niemand Server oder Zuordnung ändern.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 500)
		return
	}
	defer tx.Rollback()
	hosts, err := hostRowsFrom(ctx, tx, "WHERE id=?", id)
	if err != nil {
		fail(w, 500)
		return
	}
	if len(hosts) == 0 {
		fail(w, 404)
		return
	}
	h := hosts[0]
	a := p.hostAccess(s.cfg, h)
	if !a.Visible() {
		fail(w, 404)
		return
	}
	if !a.Connect {
		failMsg(w, 403, msgNoConnect)
		return
	}
	var c credentialOut
	var secret, passphrase []byte
	err = tx.QueryRowContext(ctx, `SELECT c.id, c.name, c.kind, c.username, c.secret, c.passphrase
 FROM host_credentials hc JOIN credentials c ON c.id=hc.credential_id WHERE hc.host_id=?`, h.ID).Scan(&c.ID, &c.Name, &c.Kind, &c.Username, &secret, &passphrase)
	if errors.Is(err, sql.ErrNoRows) {
		failMsg(w, 404, "Diesem Server ist kein Team-Zugang zugeordnet.")
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	rights, err := loadCredentialRights(ctx, tx, p)
	if err != nil {
		fail(w, 500)
		return
	}
	if why := rights.denied(c.ID); why != "" {
		failMsg(w, 403, why)
		return
	}
	st, err := LoadCredentialStatus(ctx, tx, s.cfg)
	if err != nil {
		fail(w, 500)
		return
	}
	if !st.on() {
		credentialFail(w, st)
		return
	}
	out := struct {
		CredentialID int    `json:"credentialId"`
		Name         string `json:"name"`
		Kind         string `json:"kind"`
		Username     string `json:"username"`
		Secret       string `json:"secret"`
		Passphrase   string `json:"passphrase,omitempty"`
		Host         Host   `json:"host"`
	}{CredentialID: c.ID, Name: c.Name, Kind: c.Kind, Username: c.Username, Host: h}
	out.Secret, err = openField(s.cfg.MasterKey, c.ID, c.Kind, secret)
	if err == nil && len(passphrase) > 0 {
		out.Passphrase, err = openField(s.cfg.MasterKey, c.ID, fieldPassphrase, passphrase)
	}
	if err != nil {
		s.logf("Team-Zugang %d ist nicht lesbar (beschädigt oder vertauscht)", c.ID)
		failMsg(w, 500, "Dieser Team-Zugang ist beschädigt und nicht lesbar. Ein Admin muss ihn neu eintragen.")
		return
	}
	// Ohne Eintrag im Protokoll keine Herausgabe.
	if auditTo(ctx, tx, p.name, "zugang-abruf", hostLabel(h)+" · Zugang "+credentialLabel(c.ID, c.Name)) != nil || tx.Commit() != nil {
		failMsg(w, 500, "Der Abruf konnte nicht protokolliert werden. Der Zugang wurde deshalb nicht herausgegeben.")
		return
	}
	writeJSON(w, 200, out)
}
