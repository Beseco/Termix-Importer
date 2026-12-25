package zentrale

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Anmeldung mit Kontoname und Passwort: im Passwortmodus gegen den argon2id-Hash in der
// Datenbank, im LDAP-Modus per Bind am AD. Passwörter stehen nie im Klartext in
// Datenbank, Protokoll oder Antworten.

const (
	minPasswordLen = 10
	maxPasswordLen = 1024
	maxFailures    = 5                // Fehlversuche je Konto …
	lockTime       = 15 * time.Minute // … danach so lange gesperrt
	maxIPFailures  = 30               // Fehlversuche je Absender-Adresse (über alle Konten) …
	maxArgonJobs   = 4                // gleichzeitige Passwort-Berechnungen (je 64 MiB)
	argonWait      = 3 * time.Second  // so lange wartet eine Anmeldung auf einen freien Platz
)

// argonSem begrenzt, wie viele argon2-Berechnungen gleichzeitig Speicher belegen.
var argonSem = make(chan struct{}, maxArgonJobs)

// acquireArgon wartet kurz auf einen freien Platz; false = Zentrale ausgelastet.
func acquireArgon(ctx context.Context) bool {
	select {
	case argonSem <- struct{}{}:
		return true
	default:
	}
	t := time.NewTimer(argonWait)
	defer t.Stop()
	select {
	case argonSem <- struct{}{}:
		return true
	case <-t.C:
		return false
	case <-ctx.Done():
		return false
	}
}

func releaseArgon() { <-argonSem }

// checkPasswordLimited prüft das Passwort unter der Speicherbremse; busy=true, wenn kein Platz frei wurde.
func checkPasswordLimited(ctx context.Context, hash, pw string) (ok, busy bool) {
	if !acquireArgon(ctx) {
		return false, true
	}
	defer releaseArgon()
	return checkPassword(hash, pw), false
}

// hashLimited erzeugt den Hash unter der Speicherbremse; false = ausgelastet.
func hashLimited(ctx context.Context, pw string) (string, bool) {
	if !acquireArgon(ctx) {
		return "", false
	}
	defer releaseArgon()
	return HashPassword(pw), true
}

// ipKey: Schlüssel der Fehlversuchszählung je Absender-Adresse.
func ipKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return "ip:" + host
}

// argon2id-Parameter (RFC 9106, zweite Empfehlung: 64 MiB, 3 Durchläufe).
const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
)

// HashPassword erzeugt einen argon2id-Hash im üblichen Textformat.
func HashPassword(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads, b64(salt), b64(key))
}

// checkPassword vergleicht in konstanter Zeit; ein kaputter Hash passt nie.
func checkPassword(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false
	}
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || m > 1<<20 || t == 0 || t > 10 || p == 0 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 || len(want) > 64 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash wird geprüft, wenn es das Konto nicht gibt – damit dauert die Antwort gleich lang.
var dummyHash = HashPassword("raxoon-kein-konto")

func validNewPassword(pw string) error {
	switch {
	case utf8.RuneCountInString(pw) < minPasswordLen:
		return fmt.Errorf("Das Passwort muss mindestens %d Zeichen lang sein", minPasswordLen)
	case len(pw) > maxPasswordLen || strings.ContainsRune(pw, 0):
		return errors.New("Das Passwort ist zu lang oder enthält ungültige Zeichen")
	}
	return nil
}

type failState struct {
	n     int
	until time.Time
}

// locked: zu viele Fehlversuche für dieses Konto.
func (s *server) locked(account string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.failures[strings.ToLower(account)]
	return time.Now().Before(f.until)
}

func (s *server) noteFailure(account string) { s.noteFailureMax(account, maxFailures) }

func (s *server) noteFailureMax(account string, limit int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.failures) > 10000 { // Speicher begrenzen
		now := time.Now()
		for k, v := range s.failures {
			if now.After(v.until) {
				delete(s.failures, k)
			}
		}
	}
	k := strings.ToLower(account)
	f := s.failures[k]
	f.n++
	if f.n >= limit {
		f.n, f.until = 0, time.Now().Add(lockTime)
	}
	s.failures[k] = f
}

func (s *server) clearFailures(account string) {
	s.mu.Lock()
	delete(s.failures, strings.ToLower(account))
	s.mu.Unlock()
}

const badLogin = "Anmeldung fehlgeschlagen: Konto oder Passwort falsch"

// handlePasswordLogin: POST auth/password {account, password} → Sitzungs-Token.
func (s *server) handlePasswordLogin(w http.ResponseWriter, r *http.Request) {
	mode := s.cfg.authMode()
	if mode != AuthPassword && mode != AuthLDAP {
		failMsg(w, 403, "Die Zentrale ist nicht für die Anmeldung mit Passwort eingerichtet")
		return
	}
	var in struct {
		Account, Password, Computer string
		Remember                    bool // „Angemeldet bleiben“ (remember.go)
	}
	if !readJSON(w, r, &in) {
		return
	}
	name, ok := s.cfg.splitAccount(in.Account)
	if !ok || in.Password == "" || len(in.Password) > maxPasswordLen || len(in.Computer) > 100 {
		failMsg(w, 401, badLogin)
		return
	}
	ip := ipKey(r)
	if s.locked(name) || s.locked(ip) {
		failMsg(w, 429, "Zu viele Fehlversuche – bitte in 15 Minuten erneut versuchen")
		return
	}
	ctx := r.Context()
	var canonical string
	var ad *adUser
	var verified string // der geprüfte Hash; nur im Passwortmodus
	if mode == AuthLDAP {
		if s.ldap == nil {
			fail(w, 503)
			return
		}
		u, err := s.ldap.authenticate(ctx, name, in.Password)
		if err != nil {
			if !errors.Is(err, errLDAPBadLogin) {
				s.logf("LDAP-Anmeldung für %q nicht möglich: %v", name, err)
				failMsg(w, 503, "Das AD ist gerade nicht erreichbar – bitte später erneut versuchen")
				return
			}
			s.noteFailure(name)
			s.noteFailureMax(ip, maxIPFailures)
			s.audit(ctx, name, "anmeldung-fehlgeschlagen", "ldap "+in.Computer)
			failMsg(w, 401, badLogin)
			return
		}
		ad = u
		canonical = u.account
		// AD-Benutzer werden beim ersten Anmelden angelegt (Quelle „ad“).
		if _, err := s.db.ExecContext(ctx, `INSERT INTO users(account,source) VALUES (?, 'ad') ON CONFLICT(account) DO NOTHING`, canonical); err != nil {
			fail(w, 500)
			return
		}
		s.db.QueryRowContext(ctx, `SELECT account FROM users WHERE account=?`, canonical).Scan(&canonical)
	} else {
		var hash sql.NullString
		err := s.db.QueryRowContext(ctx, `SELECT account, pwhash FROM users WHERE account=?`, name).Scan(&canonical, &hash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			fail(w, 500)
			return
		}
		h := hash.String
		if !hash.Valid || h == "" {
			h = dummyHash
		}
		okPw, busy := checkPasswordLimited(ctx, h, in.Password)
		if busy {
			w.Header().Set("Retry-After", "5")
			failMsg(w, 503, "Die Zentrale ist gerade ausgelastet – bitte gleich erneut versuchen")
			return
		}
		if !okPw || !hash.Valid || err != nil {
			s.noteFailure(name)
			s.noteFailureMax(ip, maxIPFailures)
			s.audit(ctx, name, "anmeldung-fehlgeschlagen", "passwort "+in.Computer)
			failMsg(w, 401, badLogin)
			return
		}
		verified = h
		if s.afterPasswordCheck != nil {
			s.afterPasswordCheck()
		}
	}
	s.clearFailures(name) // die Zählung je Adresse bleibt bewusst stehen
	sess := session{account: canonical, method: mode, exp: time.Now().Add(sessionTTL)}
	var flag bool
	if err := s.db.QueryRowContext(ctx, `SELECT id, must_change FROM users WHERE account=?`, canonical).Scan(&sess.userID, &flag); err != nil {
		fail(w, 500)
		return
	}
	mustChange := flag && mode == AuthPassword
	if ad != nil {
		sess.adGroups, sess.adChecked = ad.groups, time.Now()
		if s.ldap == nil || !s.ldap.canRefresh() {
			// Ohne Dienstkonto lassen sich die Gruppen später nicht nachprüfen: kürzere Sitzung.
			sess.exp = time.Now().Add(ldapSessionNoRefresh)
		}
	}
	days := 0
	if in.Remember {
		days = s.rememberDays(ctx)
	}
	out := map[string]any{"account": canonical, "mustChangePassword": mustChange}
	if days > 0 {
		state := verified
		if ad != nil {
			state = ad.pwdSet
		}
		remember, id, until, err := s.newRemember(ctx, sess.userID, mode, pwKey(mode, state), in.Computer, days)
		if err != nil {
			fail(w, 500)
			return
		}
		sess.rememberID = id
		out["rememberToken"], out["rememberExpires"] = remember, until.Format(time.RFC3339)
	}
	token := s.newSession(sess)
	// Wurde das Passwort während der Anmeldung geändert, gilt die Sitzung nicht. Erst eintragen,
	// dann nachsehen: Ein späterer Wechsel beendet sie über endSessions.
	if mode == AuthPassword {
		var current sql.NullString
		err := s.db.QueryRowContext(ctx, `SELECT pwhash FROM users WHERE id=?`, sess.userID).Scan(&current)
		if err != nil || current.String != verified {
			s.endSession(token)
			s.db.ExecContext(ctx, `DELETE FROM remember WHERE id=?`, sess.rememberID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				fail(w, 500)
				return
			}
			s.audit(ctx, canonical, "anmeldung-fehlgeschlagen", "passwort inzwischen geändert "+in.Computer)
			failMsg(w, 401, badLogin)
			return
		}
	}
	s.audit(ctx, canonical, "anmeldung", mode+" "+in.Computer)
	out["token"], out["expires"] = token, sess.exp.UTC().Format(time.RFC3339)
	writeJSON(w, 200, out)
}

// handleMethods sagt dem Explorer, wie er sich anmelden soll (ohne Anmeldung abrufbar).
func (s *server) handleMethods(w http.ResponseWriter, r *http.Request) {
	m := []string{}
	if mode := s.cfg.authMode(); mode != AuthDevice {
		m = append(m, mode)
	}
	if s.cfg.DeviceLogin() {
		m = append(m, AuthDevice)
	}
	writeJSON(w, 200, map[string]any{"methods": m, "testmode": s.cfg.TrustTest, "rememberDays": s.rememberDays(r.Context())})
}

// setPassword: PUT users/{id}/password {password} – nur Verwalter, nur im Passwortmodus sinnvoll.
func (s *server) setPassword(w http.ResponseWriter, r *http.Request, p *principal) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct{ Password string }
	if !readJSON(w, r, &in) {
		return
	}
	if err := validNewPassword(in.Password); err != nil {
		failMsg(w, 400, err.Error())
		return
	}
	var account string
	if err := s.db.QueryRowContext(r.Context(), `SELECT account FROM users WHERE id=?`, id).Scan(&account); err != nil {
		dbFail(w, err)
		return
	}
	newHash, okHash := hashLimited(r.Context(), in.Password)
	if !okHash {
		w.Header().Set("Retry-After", "5")
		failMsg(w, 503, "Die Zentrale ist gerade ausgelastet – bitte gleich erneut versuchen")
		return
	}
	// Ein fremdes Passwort kennt der Verwalter: Es ist ein Startpasswort. Nur beim eigenen nicht.
	mustChange := p.all || id != p.userID
	if _, err := s.db.ExecContext(r.Context(), `UPDATE users SET pwhash=?, must_change=? WHERE id=?`, newHash, mustChange, id); err != nil {
		fail(w, 500)
		return
	}
	if err := s.forgetUser(r.Context(), id); err != nil {
		fail(w, 500)
		return
	}
	s.endSessions(account)
	s.audit(r.Context(), p.name, "passwort-setzen", strconv.Itoa(id)+" "+account)
	writeJSON(w, 204, nil)
}

// changeOwnPassword: POST me/password {old, new} – nur mit Passwort-Sitzung.
func (s *server) changeOwnPassword(w http.ResponseWriter, r *http.Request, p *principal) {
	if p.all || p.method != AuthPassword {
		failMsg(w, 403, "Das Passwort lässt sich nur im Passwortmodus hier ändern")
		return
	}
	var in struct{ Old, New string }
	if !readJSON(w, r, &in) {
		return
	}
	if s.locked(p.name) {
		failMsg(w, 429, "Zu viele Fehlversuche – bitte in 15 Minuten erneut versuchen")
		return
	}
	var hash sql.NullString
	var okOld, busy bool
	err := s.db.QueryRowContext(r.Context(), `SELECT pwhash FROM users WHERE id=?`, p.userID).Scan(&hash)
	if err == nil && hash.Valid {
		okOld, busy = checkPasswordLimited(r.Context(), hash.String, in.Old)
	}
	if busy {
		w.Header().Set("Retry-After", "5")
		failMsg(w, 503, "Die Zentrale ist gerade ausgelastet – bitte gleich erneut versuchen")
		return
	}
	if !okOld {
		s.noteFailure(p.name)
		s.audit(r.Context(), p.name, "passwort-ändern-fehlgeschlagen", "")
		failMsg(w, 403, "Das bisherige Passwort stimmt nicht")
		return
	}
	if err := validNewPassword(in.New); err != nil {
		failMsg(w, 400, err.Error())
		return
	}
	if in.New == in.Old { // das bisherige ist oben bereits als richtig geprüft
		failMsg(w, 400, "Das neue Passwort muss sich vom bisherigen unterscheiden")
		return
	}
	newHash, okHash := hashLimited(r.Context(), in.New)
	if !okHash {
		w.Header().Set("Retry-After", "5")
		failMsg(w, 503, "Die Zentrale ist gerade ausgelastet – bitte gleich erneut versuchen")
		return
	}
	// Nur ersetzen, wenn das geprüfte Passwort noch gilt: Hat ein Verwalter inzwischen ein neues
	// Startpasswort gesetzt, darf diese Änderung es nicht überschreiben.
	res, err := s.db.ExecContext(r.Context(), `UPDATE users SET pwhash=?, must_change=0 WHERE id=? AND pwhash=?`, newHash, p.userID, hash.String)
	if err != nil {
		fail(w, 500)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		failMsg(w, 409, "Das Passwort wurde inzwischen geändert – bitte neu anmelden")
		return
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	// Auch die gemerkten Anmeldungen der anderen PCs enden. Die dieses PCs gilt weiter, wie seine Sitzung:
	// Das bisherige Passwort wurde gerade geprüft.
	s.mu.Lock()
	keep := s.sessions[tokenKey(token)].rememberID
	s.mu.Unlock()
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM remember WHERE user_id=? AND id<>?`, p.userID, keep); err != nil {
		s.logf("gemerkte Anmeldungen von %q nicht gelöscht: %v", p.name, err) // sie gelten trotzdem nicht mehr (pw_key)
	}
	if _, err := s.db.ExecContext(r.Context(), `UPDATE remember SET pw_key=? WHERE id=? AND pw_key=?`,
		pwKey(AuthPassword, newHash), keep, pwKey(AuthPassword, hash.String)); err != nil {
		s.logf("gemerkte Anmeldung von %q nicht übernommen: %v", p.name, err)
	}
	s.endOtherSessions(p.name, tokenKey(token))
	s.audit(r.Context(), p.name, "passwort-ändern", "")
	writeJSON(w, 204, nil)
}

// endSession verwirft eine einzelne Sitzung.
func (s *server) endSession(token string) {
	s.mu.Lock()
	delete(s.sessions, tokenKey(token))
	s.mu.Unlock()
}

// endSessions meldet alle Sitzungen eines Kontos ab (z. B. nach neuem Passwort).
func (s *server) endSessions(account string) { s.endOtherSessions(account, "") }

// endOtherSessions meldet alle Sitzungen eines Kontos außer keep ab.
func (s *server) endOtherSessions(account, keep string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.sessions {
		if k != keep && strings.EqualFold(v.account, account) {
			delete(s.sessions, k)
		}
	}
}

func (s *server) newSession(sess session) string {
	token := randomHex(32)
	s.mu.Lock()
	tnow := time.Now()
	for k, v := range s.sessions {
		if tnow.After(v.exp) {
			delete(s.sessions, k)
		}
	}
	s.sessions[tokenKey(token)] = sess
	s.mu.Unlock()
	return token
}
