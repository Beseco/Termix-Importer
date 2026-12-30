package zentrale

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
)

// Policy sind die Vorgaben der Zentrale für alle Raxoon-Programme. Sie stehen in der Tabelle
// policy und werden mit /v1/me an jeden angemeldeten Benutzer ausgeliefert.
type Policy struct {
	// AppLockRequired: die App-Sperre ist vorgeschrieben (Start, Windows-Sperre, Leerlauf).
	AppLockRequired bool `json:"appLockRequired"`
	// AppLockMaxIdleMinutes: längste erlaubte Zeit ohne Eingabe bis zur Sperre; 0 = keine Grenze.
	AppLockMaxIdleMinutes int `json:"appLockMaxIdleMinutes"`
	// RememberDays: so viele Tage darf „Angemeldet bleiben“ gelten; 0 = nicht erlaubt. Fehlt der Wert
	// beim Speichern (älteres Raxoon), bleibt der bisherige.
	RememberDays *int `json:"rememberDays"`
}

func (p Policy) days() int {
	if p.RememberDays == nil {
		return 0
	}
	return *p.RememberDays
}

// MaxPolicyIdleMinutes ist die größte einstellbare Leerlaufzeit (ein Tag).
const MaxPolicyIdleMinutes = 1440

func (s *server) loadPolicy(ctx context.Context) Policy {
	days := defaultRememberDays
	p := Policy{RememberDays: &days}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM policy`)
	if err != nil {
		days = 0 // Vorgabe unbekannt: nichts merken
		return p
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		switch k {
		case "app_lock_required":
			p.AppLockRequired = v == "1"
		case "app_lock_max_idle_minutes":
			p.AppLockMaxIdleMinutes, _ = strconv.Atoi(v)
		case "remember_days":
			days, _ = strconv.Atoi(v)
		}
	}
	return p
}

// savePolicy setzt die Vorgaben (nur Verwalter, siehe adminRoutes) und schreibt ein Protokoll.
func (s *server) savePolicy(w http.ResponseWriter, r *http.Request, p *principal) {
	var in Policy
	if !readJSON(w, r, &in) {
		return
	}
	if in.AppLockMaxIdleMinutes < 0 || in.AppLockMaxIdleMinutes > MaxPolicyIdleMinutes ||
		in.RememberDays != nil && (*in.RememberDays < 0 || *in.RememberDays > maxRememberDays) {
		fail(w, 400)
		return
	}
	if in.RememberDays == nil {
		in.RememberDays = s.loadPolicy(r.Context()).RememberDays
	}
	req := "0"
	if in.AppLockRequired {
		req = "1"
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		dbFail(w, err)
		return
	}
	defer tx.Rollback()
	for k, v := range map[string]string{"app_lock_required": req, "app_lock_max_idle_minutes": strconv.Itoa(in.AppLockMaxIdleMinutes),
		"remember_days": strconv.Itoa(in.days())} {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO policy(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			dbFail(w, err)
			return
		}
	}
	if in.days() == 0 { // verboten: gemerkte Anmeldungen enden endgültig, auch wenn es später wieder erlaubt wird
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM remember`); err != nil {
			dbFail(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		dbFail(w, err)
		return
	}
	s.audit(r.Context(), p.name, "richtlinie-speichern", fmt.Sprintf("app-sperre=%v max-leerlauf=%d angemeldet-bleiben=%d Tage", in.AppLockRequired, in.AppLockMaxIdleMinutes, in.days()))
	writeJSON(w, 200, in)
}
