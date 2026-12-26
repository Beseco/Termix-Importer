package zentrale

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"modernc.org/sqlite"

	"termix-explorer/internal/serversync"
	"termix-explorer/internal/termix"
	"termix-explorer/internal/zentraleupdate"
)

// Nur ausdrücklich erlaubte Felder. Keine Rohdaten oder Zugangsdaten aus Termix.
type Host struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	IP             string   `json:"ip"`
	Port           int      `json:"port"`
	Username       string   `json:"username"`
	Folder         string   `json:"folder"`
	Tags           []string `json:"tags"`
	ConnectionType string   `json:"connectionType"`
	AuthType       string   `json:"authType"`
	Notes          string   `json:"notes"`
	Pin            bool     `json:"pin"`

	EnableSSH    bool `json:"enableSsh"`
	EnableRDP    bool `json:"enableRdp"`
	EnableVNC    bool `json:"enableVnc"`
	EnableTelnet bool `json:"enableTelnet"`
	SSHPort      int  `json:"sshPort"`
	RDPPort      int  `json:"rdpPort"`
	VNCPort      int  `json:"vncPort"`
	TelnetPort   int  `json:"telnetPort"`

	RDPUser            string `json:"rdpUser"`
	RDPDomain          string `json:"rdpDomain"`
	RDPIgnoreCert      bool   `json:"rdpIgnoreCert"`
	StatusCheckEnabled bool   `json:"statusCheckEnabled"`
	JumpHostIDs        []int  `json:"jumpHostIds"`
}

type Folder struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
}

func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(10000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	// Ein älteres Programm kennt die Regeln einer neueren Datenbank nicht und würde sie beschädigen.
	var ver int
	if err = db.QueryRow("PRAGMA user_version").Scan(&ver); err == nil && ver > schemaVersion {
		err = fmt.Errorf("Die Datenbank stammt von einer neueren Zentrale (Stand %d, diese kennt bis %d). Bitte die neuere Zentrale starten oder eine Sicherung von vor dem Update einspielen", ver, schemaVersion)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	if err = initSchema(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// initSchema legt fehlende Tabellen an, ergänzt Spalten älterer Stände und setzt die Schemaversion.
// Sie wird beim Start und nach dem Wiederherstellen einer Sicherung ausgeführt.
func initSchema(db *sql.DB) error {
	_, err := db.Exec(`
 CREATE TABLE IF NOT EXISTS folders(id INTEGER PRIMARY KEY AUTOINCREMENT,path TEXT UNIQUE NOT NULL);
 CREATE TABLE IF NOT EXISTS hosts(id INTEGER PRIMARY KEY AUTOINCREMENT,
 folder TEXT REFERENCES folders(path) ON UPDATE CASCADE, data TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS import_map(source TEXT NOT NULL, source_id INTEGER NOT NULL,
 host_id INTEGER NOT NULL REFERENCES hosts(id) ON DELETE CASCADE, PRIMARY KEY(source, source_id));
 CREATE TABLE IF NOT EXISTS users(id INTEGER PRIMARY KEY AUTOINCREMENT,
 account TEXT UNIQUE COLLATE NOCASE NOT NULL, display TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS groups(id INTEGER PRIMARY KEY AUTOINCREMENT,
 name TEXT UNIQUE COLLATE NOCASE NOT NULL, admin INTEGER NOT NULL DEFAULT 0);
 CREATE TABLE IF NOT EXISTS members(group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, PRIMARY KEY(group_id,user_id));
 CREATE TABLE IF NOT EXISTS grants(id INTEGER PRIMARY KEY AUTOINCREMENT,
 group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
 host_id INTEGER REFERENCES hosts(id) ON DELETE CASCADE, folder TEXT,
 perm TEXT NOT NULL CHECK(perm IN ('connect','manage')),
 CHECK((host_id IS NULL) != (folder IS NULL)));
 CREATE UNIQUE INDEX IF NOT EXISTS grants_unique ON grants(group_id, coalesce(host_id,0), coalesce(folder,char(0)), perm);
 CREATE TABLE IF NOT EXISTS devices(id INTEGER PRIMARY KEY AUTOINCREMENT,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, computer TEXT NOT NULL,
 pubkey TEXT UNIQUE NOT NULL, approved INTEGER NOT NULL DEFAULT 0, created TEXT NOT NULL, last_seen TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS audit(id INTEGER PRIMARY KEY AUTOINCREMENT, ts TEXT NOT NULL, actor TEXT NOT NULL,
 action TEXT NOT NULL, detail TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS policy(key TEXT PRIMARY KEY, value TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS remember(id INTEGER PRIMARY KEY AUTOINCREMENT,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, token TEXT UNIQUE NOT NULL, method TEXT NOT NULL,
 pw_key TEXT NOT NULL, computer TEXT NOT NULL, created INTEGER NOT NULL, expires INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS credentials(id INTEGER PRIMARY KEY AUTOINCREMENT,
 name TEXT UNIQUE COLLATE NOCASE NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('password','key')),
 username TEXT NOT NULL DEFAULT '', secret BLOB NOT NULL, passphrase BLOB,
 key_type TEXT NOT NULL DEFAULT '', fingerprint TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS credential_groups(credential_id INTEGER NOT NULL REFERENCES credentials(id) ON DELETE CASCADE,
 group_id INTEGER NOT NULL REFERENCES groups(id) ON DELETE CASCADE, PRIMARY KEY(credential_id,group_id));
 CREATE TABLE IF NOT EXISTS host_credentials(host_id INTEGER PRIMARY KEY REFERENCES hosts(id) ON DELETE CASCADE,
 credential_id INTEGER NOT NULL REFERENCES credentials(id) ON DELETE CASCADE);`)
	if err == nil {
		err = migrate(db)
	}
	if err == nil {
		_, err = db.Exec("PRAGMA user_version = " + strconv.Itoa(schemaVersion))
	}
	return err
}

// migrate ergänzt Spalten, die ältere Datenbanken (erstes Testprogramm) noch nicht haben.
func migrate(db *sql.DB) error {
	add := []struct{ table, col, def string }{
		{"users", "source", "TEXT NOT NULL DEFAULT 'lokal'"},   // lokal | ad
		{"users", "pwhash", "TEXT"},                            // argon2id, nur Passwortmodus
		{"users", "must_change", "INTEGER NOT NULL DEFAULT 0"}, // 1: Startpasswort, zuerst ein eigenes setzen
		{"groups", "ad_group", "TEXT NOT NULL DEFAULT ''"},     // verknüpfte AD-Gruppe (vollständiger DN)
		{"groups", "all_users", "INTEGER NOT NULL DEFAULT 0"},  // 1: eingebaute Gruppe aller Benutzer (allusers.go)
		{"credentials", "tier", "INTEGER"},                     // NULL: noch nicht festgelegt, bis dahin für niemanden nutzbar (fillCredentialTiers)
	}
	for _, a := range add {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name=?`, a.table, a.col).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec("ALTER TABLE " + a.table + " ADD COLUMN " + a.col + " " + a.def); err != nil {
				return err
			}
		}
	}
	return ensureAllUsersGroup(db)
}

// New liefert die komplette API. Ohne gültiges Token (Anmeldung oder Betreiber-Token) gibt es nichts.
func New(db *sql.DB, cfg Config) http.Handler {
	return newServer(db, cfg, nil)
}

// NewWithLog ist New mit einem Protokoll für Betriebsmeldungen (nie mit Passwörtern).
func NewWithLog(db *sql.DB, cfg Config, logf func(string, ...any)) http.Handler {
	return newServer(db, cfg, logf)
}

func newServer(db *sql.DB, cfg Config, logf func(string, ...any)) http.Handler {
	return buildServer(db, cfg, logf).routes()
}

func buildServer(db *sql.DB, cfg Config, logf func(string, ...any)) *server {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	s := &server{db: db, cfg: cfg, challenges: map[string]challenge{}, sessions: map[string]session{}, failures: map[string]failState{}, logf: logf}
	if err := fillCredentialTiers(context.Background(), db, cfg); err != nil {
		logf("Team-Zugänge ohne Tier bleiben gesperrt: %v", err)
	}
	if cfg.authMode() == AuthLDAP {
		s.ldap = newLDAPAuth(cfg.LDAP)
	}
	return s
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	const v = "/api/v1/"
	// Ohne Anmeldung: nur Name und Version (info.go).
	mux.HandleFunc("GET /{$}", s.statusHandler())
	mux.HandleFunc("GET "+v+"info", s.handleInfo)
	mux.HandleFunc("GET "+zentraleupdate.HealthPath, s.handleHealth)
	mux.HandleFunc("GET "+v+"auth/methods", s.handleMethods)
	mux.HandleFunc("POST "+v+"auth/challenge", s.handleChallenge)
	mux.HandleFunc("POST "+v+"auth/login", s.handleLogin)
	mux.HandleFunc("POST "+v+"auth/password", s.handlePasswordLogin)
	mux.HandleFunc("POST "+v+"auth/resume", s.handleResume)
	mux.HandleFunc("POST "+v+"auth/forget", s.handleForget)
	mux.HandleFunc("GET "+v+"me", s.authedStartPassword(s.handleMe))
	mux.HandleFunc("POST "+v+"me/password", s.authedStartPassword(s.changeOwnPassword))

	mux.HandleFunc("GET "+v+"hosts", s.authed(s.listHosts))
	mux.HandleFunc("POST "+v+"hosts", s.authed(s.saveHost))
	mux.HandleFunc("GET "+v+"hosts/{id}", s.authed(s.getHost))
	mux.HandleFunc("GET "+v+"hosts/{id}/history", s.authed(s.hostHistory))
	mux.HandleFunc("PUT "+v+"hosts/{id}", s.authed(s.saveHost))
	mux.HandleFunc("DELETE "+v+"hosts/{id}", s.authed(s.deleteHost))
	mux.HandleFunc("GET "+v+"folders", s.authed(s.listFolders))
	mux.HandleFunc("POST "+v+"folders", s.authed(s.saveFolder))
	mux.HandleFunc("GET "+v+"folders/{id}", s.authed(s.getFolder))
	mux.HandleFunc("PUT "+v+"folders/{id}", s.authed(s.saveFolder))
	mux.HandleFunc("DELETE "+v+"folders/{id}", s.authed(s.deleteFolder))
	s.adminRoutes(mux, v)
	s.exportRoutes(mux, v)
	s.credentialRoutes(mux, v)
	s.updateRoutes(mux, v)
	return noStore(mux)
}

func noStore(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
	})
}

type handler func(w http.ResponseWriter, r *http.Request, p *principal)

// codePasswordChange ist die maschinenlesbare Kennung der Sperre nach einem Startpasswort.
const codePasswordChange = "password-change-required"

// authed verlangt eine Anmeldung. Wer noch ein Startpasswort benutzt, bekommt hier nichts:
// Jeder neue Weg ist damit von selbst gesperrt.
func (s *server) authed(h handler) http.HandlerFunc {
	return s.authedStartPassword(func(w http.ResponseWriter, r *http.Request, p *principal) {
		if p.mustChange {
			writeJSON(w, 403, map[string]string{"error": "Bitte zuerst ein eigenes Passwort festlegen. Das Startpasswort gilt nur für die erste Anmeldung.", "code": codePasswordChange})
			return
		}
		h(w, r, p)
	})
}

// authedStartPassword lässt auch Anmeldungen mit Startpasswort durch – nur für GET me und POST me/password.
func (s *server) authedStartPassword(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := s.who(r)
		if p == nil {
			fail(w, 401)
			return
		}
		h(w, r, p)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if code != 204 {
		json.NewEncoder(w).Encode(v)
	}
}

func fail(w http.ResponseWriter, code int) { failMsg(w, code, http.StatusText(code)) }

func failMsg(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// readJSON liest genau ein JSON-Objekt ohne unbekannte Felder.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400)
		return false
	}
	return true
}

func dbFail(w http.ResponseWriter, err error) {
	var e *sqlite.Error
	switch {
	case errors.Is(err, sql.ErrNoRows):
		fail(w, 404)
	case errors.As(err, &e) && e.Code()&255 == 19:
		fail(w, 409)
	default:
		fail(w, 500)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || n <= 0 {
		fail(w, 400)
		return 0, false
	}
	return n, true
}

func (s *server) handleMe(w http.ResponseWriter, r *http.Request, p *principal) {
	out := map[string]any{"account": p.name, "admin": p.admin, "groups": p.groups, "trustTest": s.cfg.TrustTest, "login": p.method, "mustChangePassword": p.mustChange}
	if p.all {
		out["groups"] = []string{}
		out["policy"] = s.loadPolicy(r.Context())
		writeJSON(w, 200, out)
		return
	}
	out["policy"] = s.loadPolicy(r.Context())
	out["baseName"], out["tier"] = p.base, nil
	if p.hasTier {
		out["tier"] = p.rule.Tier
	}
	if p.groups == nil {
		out["groups"] = []string{}
	}
	writeJSON(w, 200, out)
}

// ---- Hosts ----

type hostOut struct {
	Host
	Access     Access          `json:"access"`
	Credential *hostCredential `json:"credential,omitempty"` // zugeordneter Team-Zugang (teamzugaenge.go)
	// CredentialReleased: Beim Speichern wurde die Zuordnung gelöst, weil sich das Verbindungsziel geändert hat.
	CredentialReleased bool `json:"credentialReleased,omitempty"`
}

func (s *server) hostRows(ctx context.Context, where string, args ...any) ([]Host, error) {
	return hostRowsFrom(ctx, s.db, where, args...)
}

func hostRowsFrom(ctx context.Context, q querier, where string, args ...any) ([]Host, error) {
	rows, err := q.QueryContext(ctx, "SELECT id, coalesce(folder,''), data FROM hosts "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Host
	for rows.Next() {
		var h Host
		var data string
		if err := rows.Scan(&h.ID, &h.Folder, &data); err != nil {
			return nil, err
		}
		id, folder := h.ID, h.Folder
		if err := json.Unmarshal([]byte(data), &h); err != nil {
			return nil, err
		}
		h.ID, h.Folder = id, folder
		if h.Tags == nil {
			h.Tags = []string{}
		}
		if h.JumpHostIDs == nil {
			h.JumpHostIDs = []int{}
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *server) listHosts(w http.ResponseWriter, r *http.Request, p *principal) {
	hosts, err := s.hostRows(r.Context(), "")
	if err != nil {
		fail(w, 500)
		return
	}
	out := []hostOut{}
	for _, h := range hosts {
		if a := p.hostAccess(s.cfg, h); a.Visible() {
			out = append(out, hostOut{Host: h, Access: a})
		} else if isSyncStatus(h) {
			// Der Statuseintrag des Server-Sync ist für alle Angemeldeten lesbar (kein Server, nur Lauf-Ergebnis).
			out = append(out, hostOut{Host: h, Access: Access{Tier: s.cfg.hostTier(h.Tags), Reason: "Statuseintrag des Server-Sync"}})
		}
	}
	if s.addCredentials(r.Context(), p, out) != nil {
		fail(w, 500)
		return
	}
	writeJSON(w, 200, out)
}

// isSyncStatus erkennt den Platzhalter, der den Stand des Server-Sync trägt (wie in Termix).
func isSyncStatus(h Host) bool {
	return serversync.IsStatusHost(termix.Host{IP: h.IP, Port: h.Port, Username: h.Username, Tags: h.Tags})
}

// oneHost lädt einen Host; ohne Sichtrecht ist er für den Benutzer „nicht vorhanden“ (404).
func (s *server) oneHost(w http.ResponseWriter, r *http.Request, p *principal) (hostOut, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return hostOut{}, false
	}
	hosts, err := s.hostRows(r.Context(), "WHERE id=?", id)
	if err != nil {
		fail(w, 500)
		return hostOut{}, false
	}
	if len(hosts) == 0 {
		fail(w, 404)
		return hostOut{}, false
	}
	a := p.hostAccess(s.cfg, hosts[0])
	if !a.Visible() {
		fail(w, 404)
		return hostOut{}, false
	}
	return hostOut{Host: hosts[0], Access: a}, true
}

func (s *server) getHost(w http.ResponseWriter, r *http.Request, p *principal) {
	if h, ok := s.oneHost(w, r, p); ok {
		s.writeHost(w, r, p, 200, h.ID, false)
	}
}

func decodeHost(d *json.Decoder, id int) (Host, bool) {
	var h Host
	if d.Decode(&h) != nil || (h.ID != 0 && h.ID != id) || strings.TrimSpace(h.IP) == "" {
		return h, false
	}
	for _, p := range []int{h.Port, h.SSHPort, h.RDPPort, h.VNCPort, h.TelnetPort} {
		if p < 0 || p > 65535 {
			return h, false
		}
	}
	return h, true
}

// noManageIn sagt, wo das Recht „Verwalten“ fehlt ("" = ohne Ordner, also oberste Ebene).
func noManageIn(folder string) string {
	if folder == "" {
		return "Ohne Ordner (oberste Ebene) darfst du nichts anlegen. Bitte einen Ordner wählen, in dem du verwalten darfst."
	}
	return "Im Ordner „" + folder + "“ fehlt dir das Recht „Verwalten“."
}

func (s *server) saveHost(w http.ResponseWriter, r *http.Request, p *principal) {
	id := 0
	var old hostOut
	if r.Method == "PUT" {
		var ok bool
		if old, ok = s.oneHost(w, r, p); !ok {
			return
		}
		if !old.Access.Manage {
			fail(w, 403)
			return
		}
		id = old.ID
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	h, ok := decodeHost(d, id)
	if !ok || d.Decode(new(any)) != io.EOF {
		fail(w, 400)
		return
	}
	// Ein neuer oder verschobener Host muss in einem Ordner liegen, den man verwalten darf.
	if (id == 0 || h.Folder != old.Folder) && !p.manageFolder(h.Folder) {
		failMsg(w, 403, noManageIn(h.Folder))
		return
	}
	folder := h.Folder
	h.Folder = ""
	data, _ := json.Marshal(h)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500)
		return
	}
	defer tx.Rollback()
	released := false
	status := 200
	if id == 0 {
		status = 201
		err = tx.QueryRowContext(r.Context(), `INSERT INTO hosts(folder,data) VALUES (nullif(?,''),?) RETURNING id`, folder, string(data)).Scan(&id)
	} else {
		h.ID = id
		if released, err = s.guardCredentials(r.Context(), tx, p, h); err == nil {
			_, err = tx.ExecContext(r.Context(), `UPDATE hosts SET folder=nullif(?,''),data=? WHERE id=?`, folder, string(data), id)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, map[int]string{200: "host-ändern", 201: "host-anlegen"}[status], strconv.Itoa(id)+" "+h.Name)
	s.writeHost(w, r, p, status, id, released)
}

func (s *server) deleteHost(w http.ResponseWriter, r *http.Request, p *principal) {
	h, ok := s.oneHost(w, r, p)
	if !ok {
		return
	}
	if !h.Access.Manage {
		fail(w, 403)
		return
	}
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM hosts WHERE id=?`, h.ID); err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, "host-löschen", strconv.Itoa(h.ID)+" "+h.Name)
	writeJSON(w, 204, nil)
}

// ---- Ordner ----

type folderOut struct {
	Folder
	Manage bool `json:"manage"`
}

func (s *server) folders(ctx context.Context, where string, args ...any) ([]Folder, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, path FROM folders "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Folder
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Path); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// folderVisible: Ordner mit verwaltbarem Inhalt, mit sichtbaren Hosts darin oder darunter
// (so bleibt der Baum bis zum Host zusammenhängend).
func folderVisible(p *principal, f Folder, hostFolders []string) bool {
	if p.manageFolder(f.Path) {
		return true
	}
	for _, hf := range hostFolders {
		if hf == f.Path || strings.HasPrefix(hf, f.Path+" / ") {
			return true
		}
	}
	return false
}

func (s *server) visibleHostFolders(ctx context.Context, p *principal) ([]string, error) {
	hosts, err := s.hostRows(ctx, "")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, h := range hosts {
		if h.Folder != "" && p.hostAccess(s.cfg, h).Visible() {
			out = append(out, h.Folder)
		}
	}
	return out, nil
}

func (s *server) listFolders(w http.ResponseWriter, r *http.Request, p *principal) {
	all, err := s.folders(r.Context(), "")
	if err != nil {
		fail(w, 500)
		return
	}
	hf, err := s.visibleHostFolders(r.Context(), p)
	if err != nil {
		fail(w, 500)
		return
	}
	out := []folderOut{}
	for _, f := range all {
		if folderVisible(p, f, hf) {
			out = append(out, folderOut{f, p.manageFolder(f.Path)})
		}
	}
	writeJSON(w, 200, out)
}

func (s *server) oneFolder(w http.ResponseWriter, r *http.Request, p *principal) (Folder, bool) {
	id, ok := pathID(w, r)
	if !ok {
		return Folder{}, false
	}
	fs, err := s.folders(r.Context(), "WHERE id=?", id)
	if err != nil {
		fail(w, 500)
		return Folder{}, false
	}
	if len(fs) == 0 {
		fail(w, 404)
		return Folder{}, false
	}
	hf, err := s.visibleHostFolders(r.Context(), p)
	if err != nil {
		fail(w, 500)
		return Folder{}, false
	}
	if !folderVisible(p, fs[0], hf) {
		fail(w, 404)
		return Folder{}, false
	}
	return fs[0], true
}

func (s *server) getFolder(w http.ResponseWriter, r *http.Request, p *principal) {
	if f, ok := s.oneFolder(w, r, p); ok {
		writeJSON(w, 200, folderOut{f, p.manageFolder(f.Path)})
	}
}

func validFolderPath(path string) bool {
	if strings.ContainsRune(path, 0) {
		return false
	}
	for _, part := range strings.Split(path, " / ") {
		if part == "" || strings.TrimSpace(part) != part || strings.Contains(part, "/") {
			return false
		}
	}
	return true
}

func (s *server) saveFolder(w http.ResponseWriter, r *http.Request, p *principal) {
	var old Folder
	if r.Method == "PUT" {
		var ok bool
		if old, ok = s.oneFolder(w, r, p); !ok {
			return
		}
	}
	var f Folder
	if !readJSON(w, r, &f) {
		return
	}
	if (f.ID != 0 && f.ID != old.ID) || !validFolderPath(f.Path) {
		fail(w, 400)
		return
	}
	if old.ID != 0 && !p.manageFolder(old.Path) {
		failMsg(w, 403, noManageIn(old.Path))
		return
	}
	if !p.manageFolder(f.Path) {
		failMsg(w, 403, noManageIn(f.Path))
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500)
		return
	}
	defer tx.Rollback()
	status := 200
	if old.ID == 0 {
		status = 201
		err = tx.QueryRowContext(r.Context(), `INSERT INTO folders(path) VALUES (?) RETURNING id`, f.Path).Scan(&f.ID)
	} else {
		f.ID = old.ID
		if _, err = tx.ExecContext(r.Context(), `UPDATE folders SET path=? WHERE id=?`, f.Path, f.ID); err == nil {
			_, err = tx.ExecContext(r.Context(), `UPDATE grants SET folder=? WHERE folder=?`, f.Path, old.Path)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, map[int]string{200: "ordner-umbenennen", 201: "ordner-anlegen"}[status], old.Path+" -> "+f.Path)
	writeJSON(w, status, folderOut{f, true})
}

func (s *server) deleteFolder(w http.ResponseWriter, r *http.Request, p *principal) {
	f, ok := s.oneFolder(w, r, p)
	if !ok {
		return
	}
	if !p.manageFolder(f.Path) {
		fail(w, 403)
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500)
		return
	}
	defer tx.Rollback()
	// Check the complete subtree, including hosts invisible to the caller.
	const subtree = `(path = ?1 OR instr(path, ?1 || ' / ') = 1)`
	var empty bool
	err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM folders WHERE path=?1 AND id=?2)
 AND NOT EXISTS(SELECT 1 FROM hosts JOIN folders ON hosts.folder=folders.path WHERE `+subtree+`)`, f.Path, f.ID).Scan(&empty)
	if err == nil && !empty {
		fail(w, 409)
		return
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `DELETE FROM grants WHERE folder IN (SELECT path FROM folders WHERE `+subtree+`)`, f.Path)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `DELETE FROM folders WHERE `+subtree, f.Path)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, "ordner-löschen", f.Path)
	writeJSON(w, 204, nil)
}
