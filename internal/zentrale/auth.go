package zentrale

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	sessionTTL   = 8 * time.Hour
	challengeTTL = time.Minute
	maxChallenge = 1000
	maxPending   = 20
)

// LoginMessage ist der Text, den der Explorer mit seinem Geräteschlüssel unterschreibt.
func LoginMessage(account string, nonce []byte) []byte {
	return append([]byte("raxoon-login/1\x00"+account+"\x00"), nonce...)
}

type challenge struct {
	account, computer string
	key               ed25519.PublicKey
	nonce             []byte
	exp               time.Time
}

type session struct {
	account  string
	userID   int    // Benutzer-Nummer bei der Anmeldung (0 = unbekannt); gilt nicht für einen gleichnamigen neuen Eintrag
	deviceID int    // 0: Anmeldung mit Passwort oder AD
	method   string // geraet | passwort | ldap
	exp      time.Time
	// rememberID: die gemerkte Anmeldung („Angemeldet bleiben“), zu der die Sitzung gehört; 0 = keine.
	rememberID int

	adGroups  []string // nur LDAP: Gruppen aus dem AD (DN und Name, klein)
	adChecked time.Time
}

type server struct {
	db  *sql.DB
	cfg Config

	mu         sync.Mutex
	restoreMu  sync.Mutex // Wiederherstellung und Update-Paket: immer nur eines
	challenges map[string]challenge
	sessions   map[string]session // Schlüssel: SHA-256 des Tokens
	failures   map[string]failState

	ldap directory
	logf func(format string, args ...any)

	afterPasswordCheck func() // nur für Tests: läuft zwischen Passwortprüfung und Sitzung
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func tokenKey(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// splitAccount zerlegt "DOMÄNE\Benutzer" oder "benutzer@domäne". Passt die Domäne nicht zur
// eingestellten, gilt das Konto als unbekannt.
func (c Config) splitAccount(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	domain, name := "", raw
	if i := strings.LastIndex(raw, `\`); i >= 0 {
		domain, name = raw[:i], raw[i+1:]
	} else if i := strings.LastIndex(raw, "@"); i >= 0 {
		name, domain = raw[:i], raw[i+1:]
	}
	if name == "" || strings.ContainsAny(name, " \x00") || len(raw) > 256 {
		return "", false
	}
	if c.Domain != "" && domain != "" && !strings.EqualFold(domain, c.Domain) {
		return "", false
	}
	return name, true
}

const deviceOffMsg = "Die Geräteanmeldung ist abgeschaltet – bitte mit Konto und Passwort anmelden"

func (s *server) handleChallenge(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.DeviceLogin() {
		failMsg(w, 403, deviceOffMsg)
		return
	}
	var in struct{ Account, Computer, PublicKey string }
	if !readJSON(w, r, &in) {
		return
	}
	key, err := base64.StdEncoding.DecodeString(in.PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize || in.Account == "" || len(in.Computer) > 100 {
		fail(w, 400)
		return
	}
	nonce := make([]byte, 32)
	rand.Read(nonce)
	id := randomHex(16)
	s.mu.Lock()
	tnow := time.Now()
	for k, c := range s.challenges {
		if tnow.After(c.exp) {
			delete(s.challenges, k)
		}
	}
	if len(s.challenges) >= maxChallenge {
		s.mu.Unlock()
		fail(w, 429)
		return
	}
	s.challenges[id] = challenge{in.Account, in.Computer, key, nonce, tnow.Add(challengeTTL)}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]string{"challengeId": id, "nonce": base64.StdEncoding.EncodeToString(nonce)})
}

const pendingMsg = "Dieses Gerät wartet auf Freigabe durch einen Admin der Zentrale."

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.DeviceLogin() {
		failMsg(w, 403, deviceOffMsg)
		return
	}
	var in struct{ ChallengeID, Signature string }
	if !readJSON(w, r, &in) {
		return
	}
	s.mu.Lock()
	c, ok := s.challenges[in.ChallengeID]
	delete(s.challenges, in.ChallengeID) // nur einmal benutzbar
	s.mu.Unlock()
	sig, err := base64.StdEncoding.DecodeString(in.Signature)
	if !ok || time.Now().After(c.exp) || err != nil || !ed25519.Verify(c.key, LoginMessage(c.account, c.nonce), sig) {
		fail(w, 401)
		return
	}
	ctx := r.Context()
	// Unbekannte Konten und fremde Schlüssel bekommen dieselbe Antwort wie „wartet auf Freigabe“.
	name, valid := s.cfg.splitAccount(c.account)
	var userID int
	var canonical string
	if valid {
		err = s.db.QueryRowContext(ctx, `SELECT id, account FROM users WHERE account=?`, name).Scan(&userID, &canonical)
		valid = err == nil
	}
	if !valid {
		failMsg(w, 403, pendingMsg)
		return
	}
	pub := base64.StdEncoding.EncodeToString(c.key)
	var devID, approved int
	var devUser sql.NullInt64
	err = s.db.QueryRowContext(ctx, `SELECT id, approved, user_id FROM devices WHERE pubkey=?`, pub).Scan(&devID, &approved, &devUser)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		var pending int
		s.db.QueryRowContext(ctx, `SELECT count(*) FROM devices WHERE user_id=? AND approved=0`, userID).Scan(&pending)
		if pending >= maxPending {
			fail(w, 429)
			return
		}
		approved = 0
		if s.cfg.TrustTest {
			approved = 1
		}
		err = s.db.QueryRowContext(ctx, `INSERT INTO devices(user_id,computer,pubkey,approved,created,last_seen) VALUES (?,?,?,?,?,?) RETURNING id`,
			userID, c.computer, pub, approved, stamp(), stamp()).Scan(&devID)
		if err != nil {
			fail(w, 500)
			return
		}
		s.audit(ctx, canonical, "gerät-neu", c.computer)
	case err != nil:
		fail(w, 500)
		return
	case !devUser.Valid || int(devUser.Int64) != userID:
		failMsg(w, 403, pendingMsg)
		return
	case approved == 0 && s.cfg.TrustTest:
		approved = 1
		s.db.ExecContext(ctx, `UPDATE devices SET approved=1 WHERE id=?`, devID)
	}
	if approved == 0 {
		failMsg(w, 403, pendingMsg)
		return
	}
	s.db.ExecContext(ctx, `UPDATE devices SET last_seen=?, computer=? WHERE id=?`, stamp(), c.computer, devID)
	exp := time.Now().Add(sessionTTL)
	token := s.newSession(session{account: canonical, userID: userID, deviceID: devID, method: AuthDevice, exp: exp})
	s.audit(ctx, canonical, "anmeldung", AuthDevice+" "+c.computer)
	writeJSON(w, 200, map[string]any{"token": token, "expires": exp.UTC().Format(time.RFC3339), "account": canonical})
}

func stamp() string { return time.Now().UTC().Format(time.RFC3339) }

// who liefert den angemeldeten Benutzer samt aktuellen Rechten (jedes Mal frisch aus der Datenbank,
// damit entzogene Rechte, gelöschte Benutzer und gesperrte Geräte sofort wirken).
func (s *server) who(r *http.Request) *principal {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return nil
	}
	if s.cfg.AdminToken != "" {
		a, b := sha256.Sum256([]byte(token)), sha256.Sum256([]byte(s.cfg.AdminToken))
		if subtle.ConstantTimeCompare(a[:], b[:]) == 1 {
			return &principal{all: true, admin: true, name: "Betreiber"}
		}
	}
	s.mu.Lock()
	sess, ok := s.sessions[tokenKey(token)]
	s.mu.Unlock()
	if !ok || time.Now().After(sess.exp) {
		return nil
	}
	// Geräte-Sitzungen gelten nicht mehr, wenn die Geräteanmeldung inzwischen abgeschaltet ist.
	if sess.method == AuthDevice && !s.cfg.DeviceLogin() {
		return nil
	}
	if sess.method == AuthLDAP && time.Since(sess.adChecked) > adGroupRefresh && s.ldap != nil && s.ldap.canRefresh() {
		u, err := s.ldap.refresh(r.Context(), sess.account)
		if err != nil {
			s.logf("AD-Gruppen für %q nicht nachprüfbar, Sitzung beendet: %v", sess.account, err)
			s.endSessions(sess.account)
			return nil
		}
		sess.adGroups, sess.adChecked = u.groups, time.Now()
		s.mu.Lock()
		if cur, ok := s.sessions[tokenKey(token)]; ok {
			cur.adGroups, cur.adChecked = u.groups, sess.adChecked
			s.sessions[tokenKey(token)] = cur
		}
		s.mu.Unlock()
	}
	p, err := s.loadPrincipal(r.Context(), sess)
	if err != nil {
		return nil
	}
	return p
}

func (s *server) loadPrincipal(ctx context.Context, sess session) (*principal, error) {
	p := &principal{name: sess.account, method: sess.method}
	if sess.deviceID > 0 {
		var approved int
		err := s.db.QueryRowContext(ctx, `SELECT u.id, d.approved FROM users u JOIN devices d ON d.user_id=u.id WHERE u.account=? AND d.id=?`,
			sess.account, sess.deviceID).Scan(&p.userID, &approved)
		if err != nil || approved == 0 {
			return nil, errors.New("Sitzung ungültig")
		}
	} else {
		var mustChange bool
		if err := s.db.QueryRowContext(ctx, `SELECT id, must_change FROM users WHERE account=?`, sess.account).Scan(&p.userID, &mustChange); err != nil {
			return nil, errors.New("Sitzung ungültig")
		}
		// Nur wer sich mit dem Passwort der Zentrale angemeldet hat, muss es ändern (nicht AD).
		p.mustChange = mustChange && sess.method == AuthPassword
	}
	if sess.userID != 0 && sess.userID != p.userID {
		return nil, errors.New("Sitzung ungültig") // Konto wurde gelöscht und unter gleichem Namen neu angelegt
	}
	p.rule, p.base, p.hasTier = s.cfg.matchAccount(sess.account)
	// Gruppen: eingetragene Mitgliedschaft, (nur bei AD-Anmeldung) verknüpfte AD-Gruppe oder die
	// eingebaute Gruppe aller Benutzer.
	rows, err := s.db.QueryContext(ctx, `SELECT g.id, g.name, g.admin, g.ad_group, g.all_users, EXISTS(SELECT 1 FROM members m WHERE m.group_id=g.id AND m.user_id=?) FROM groups g ORDER BY g.name`, p.userID)
	if err != nil {
		return nil, err
	}
	in := map[int]bool{}
	p.groupIDs = in
	for rows.Next() {
		var id, admin, everyone, member int
		var name, link string
		if rows.Scan(&id, &name, &admin, &link, &everyone, &member) != nil {
			continue
		}
		if everyone == 1 || member == 1 || (sess.method == AuthLDAP && adMatch(link, sess.adGroups)) {
			in[id] = true
			p.groups = append(p.groups, name)
			p.admin = p.admin || (admin == 1 && everyone == 0) // nie über die Gruppe aller
		}
	}
	rows.Close()
	rows, err = s.db.QueryContext(ctx, `SELECT group_id, host_id, folder, perm FROM grants`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var g grant
		var gid int
		var h sql.NullInt64
		var f sql.NullString
		if rows.Scan(&gid, &h, &f, &g.Perm) != nil || !in[gid] {
			continue
		}
		if h.Valid {
			id := int(h.Int64)
			g.HostID = &id
		}
		if f.Valid {
			g.Folder = &f.String
		}
		p.grants = append(p.grants, g)
	}
	return p, rows.Err()
}

func (s *server) audit(ctx context.Context, actor, action, detail string) {
	auditTo(ctx, s.db, actor, action, detail)
}

// auditTo schreibt in eine laufende Transaktion und meldet Fehler, wo ohne Eintrag nichts geschehen darf.
func auditTo(ctx context.Context, q querier, actor, action, detail string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO audit(ts,actor,action,detail) VALUES (?,?,?,?)`, stamp(), actor, action, detail)
	return err
}
