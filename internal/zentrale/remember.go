package zentrale

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"time"
)

// „Angemeldet bleiben“: Neben der Sitzung (sessionTTL, nur im Arbeitsspeicher) gibt die Zentrale auf
// Wunsch ein zweites, langlebiges Token aus. Es öffnet nichts selbst, sondern holt nur eine neue
// Sitzung (auth/resume). In der Datenbank steht nur sein SHA-256. Es gilt nicht mehr, wenn
//   - das Passwort gewechselt wurde (pw_key passt nicht mehr – egal, auf welchem Weg),
//   - das Konto gelöscht (Fremdschlüssel), umbenannt oder im AD gesperrt wurde,
//   - ein Admin die Anmeldungen beendet oder der Benutzer sich abmeldet,
//   - die Höchstdauer der Vorgaben (Policy.RememberDays) ab der Passworteingabe vorbei ist.

const (
	defaultRememberDays = 7
	maxRememberDays     = 90
	maxRememberPerUser  = 20 // ältere fallen heraus
)

// pwKey bindet ein gemerktes Token an das Passwort, ohne den Hash ein zweites Mal abzulegen.
func pwKey(method, state string) string {
	h := sha256.Sum256([]byte("raxoon-remember/1\x00" + method + "\x00" + state))
	return hex.EncodeToString(h[:])
}

// rememberDays: so viele Tage darf eine Anmeldung gemerkt werden; 0 = gar nicht. Im AD-Modus nur mit
// Dienstkonto: Ohne es ließe sich nicht prüfen, ob es das Konto noch gibt.
func (s *server) rememberDays(ctx context.Context) int {
	switch s.cfg.authMode() {
	case AuthPassword:
	case AuthLDAP:
		if s.ldap == nil || !s.ldap.canRefresh() {
			return 0
		}
	default:
		return 0
	}
	return s.loadPolicy(ctx).days()
}

// newRemember legt ein gemerktes Token an.
func (s *server) newRemember(ctx context.Context, userID int, method, key, computer string, days int) (token string, id int, exp time.Time, err error) {
	now := time.Now().UTC()
	exp = now.Add(time.Duration(days) * 24 * time.Hour)
	token = randomHex(32)
	if _, err = s.db.ExecContext(ctx, `DELETE FROM remember WHERE expires<=?`, now.Unix()); err != nil {
		return
	}
	if err = s.db.QueryRowContext(ctx, `INSERT INTO remember(user_id,token,method,pw_key,computer,created,expires) VALUES (?,?,?,?,?,?,?) RETURNING id`,
		userID, tokenKey(token), method, key, computer, now.Unix(), exp.Unix()).Scan(&id); err != nil {
		return
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM remember WHERE user_id=? AND id NOT IN (SELECT id FROM remember WHERE user_id=? ORDER BY id DESC LIMIT ?)`,
		userID, userID, maxRememberPerUser)
	return
}

const rememberGone = "Die gemerkte Anmeldung gilt nicht mehr – bitte neu anmelden"

// handleResume: POST auth/resume {token, computer} → neue Sitzung, ohne Passwort.
func (s *server) handleResume(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Computer string }
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Token) != 64 || len(in.Computer) > 100 {
		failMsg(w, 401, rememberGone)
		return
	}
	ctx := r.Context()
	var id, mustChange int
	var created, expires int64
	var method, key string
	var hash sql.NullString
	sess := session{}
	err := s.db.QueryRowContext(ctx, `SELECT r.id, r.method, r.pw_key, r.created, r.expires, u.id, u.account, u.pwhash, u.must_change
 FROM remember r JOIN users u ON u.id=r.user_id WHERE r.token=?`, tokenKey(in.Token)).
		Scan(&id, &method, &key, &created, &expires, &sess.userID, &sess.account, &hash, &mustChange)
	if errors.Is(err, sql.ErrNoRows) {
		failMsg(w, 401, rememberGone)
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	gone := func(why string) {
		s.db.ExecContext(ctx, `DELETE FROM remember WHERE id=?`, id)
		s.audit(ctx, sess.account, "gemerkte-anmeldung-abgelehnt", why+" "+in.Computer)
		failMsg(w, 401, rememberGone)
	}
	// Die Vorgabe gilt auch rückwirkend: Wird sie verkürzt, enden ältere Anmeldungen früher.
	end := time.Unix(expires, 0)
	if e := time.Unix(created, 0).Add(time.Duration(s.rememberDays(ctx)) * 24 * time.Hour); e.Before(end) {
		end = e
	}
	now := time.Now()
	if !now.Before(end) {
		gone("abgelaufen")
		return
	}
	if method != s.cfg.authMode() {
		gone("anderer Anmeldeweg")
		return
	}
	state := hash.String
	if method == AuthLDAP {
		u, err := s.ldap.refresh(ctx, sess.account)
		if errors.Is(err, errLDAPBadLogin) {
			gone("im AD gesperrt oder gelöscht")
			return
		}
		if err != nil {
			s.logf("AD für die gemerkte Anmeldung von %q nicht erreichbar: %v", sess.account, err)
			failMsg(w, 503, "Das AD ist gerade nicht erreichbar – bitte später erneut versuchen")
			return
		}
		state, sess.adGroups, sess.adChecked = u.pwdSet, u.groups, now
	}
	if key != pwKey(method, state) {
		gone("Passwort geändert")
		return
	}
	sess.method, sess.rememberID, sess.exp = method, id, now.Add(sessionTTL)
	token := s.newSession(sess)
	// Erst eintragen, dann nachsehen: Ein Widerruf während dieser Anfrage hat die Zeile gelöscht oder
	// geändert, bevor er die Sitzungen beendet hat – oder beendet diese gleich mit.
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM remember WHERE id=? AND pw_key=?`, id, key).Scan(&n); err != nil || n == 0 {
		s.endSession(token)
		failMsg(w, 401, rememberGone)
		return
	}
	s.audit(ctx, sess.account, "anmeldung", method+" (angemeldet geblieben) "+in.Computer)
	writeJSON(w, 200, map[string]any{"token": token, "expires": sess.exp.UTC().Format(time.RFC3339), "account": sess.account,
		"mustChangePassword": mustChange != 0 && method == AuthPassword})
}

// handleForget: POST auth/forget {token} – Abmelden. Das Token selbst ist der Nachweis; die Antwort
// verrät nicht, ob es das Token gab.
func (s *server) handleForget(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !readJSON(w, r, &in) {
		return
	}
	var id int
	var account string
	err := s.db.QueryRowContext(r.Context(), `SELECT r.id, u.account FROM remember r JOIN users u ON u.id=r.user_id WHERE r.token=?`, tokenKey(in.Token)).Scan(&id, &account)
	if err == nil {
		_, err = s.db.ExecContext(r.Context(), `DELETE FROM remember WHERE id=?`, id)
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		fail(w, 500)
		return
	default:
		s.mu.Lock()
		for k, v := range s.sessions {
			if v.rememberID == id {
				delete(s.sessions, k)
			}
		}
		s.mu.Unlock()
		s.audit(r.Context(), account, "abmeldung", "")
	}
	writeJSON(w, 204, nil)
}

// endUserSessions: DELETE users/{id}/sessions – ein Admin beendet alle Anmeldungen eines Benutzers,
// laufende und gemerkte (z. B. Notebook verloren).
func (s *server) endUserSessions(w http.ResponseWriter, r *http.Request, p *principal) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var account string
	if err := s.db.QueryRowContext(r.Context(), `SELECT account FROM users WHERE id=?`, id).Scan(&account); err != nil {
		dbFail(w, err)
		return
	}
	if err := s.forgetUser(r.Context(), id); err != nil {
		fail(w, 500)
		return
	}
	s.endSessions(account)
	s.audit(r.Context(), p.name, "anmeldungen-beenden", strconv.Itoa(id)+" "+account)
	writeJSON(w, 204, nil)
}

// forgetUser löscht alle gemerkten Anmeldungen eines Benutzers.
func (s *server) forgetUser(ctx context.Context, userID int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM remember WHERE user_id=?`, userID)
	return err
}
