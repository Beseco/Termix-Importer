package zentrale

import (
	"context"
	"database/sql"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *server) auditRows(w http.ResponseWriter, r *http.Request, export bool) *sql.Rows {
	q := r.URL.Query()
	for _, key := range []string{"von", "bis"} {
		if v := q.Get(key); v != "" {
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				fail(w, 400)
				return nil
			}
		}
	}
	from, to := q.Get("von"), q.Get("bis")
	if to != "" && from > to {
		fail(w, 400)
		return nil
	}
	limit, before := int64(-1), int64(0)
	if !export {
		limit = 200
		for key, dst := range map[string]*int64{"limit": &limit, "vor": &before} {
			if v := q.Get(key); v != "" {
				n, err := strconv.ParseInt(v, 10, 64)
				if err != nil || n <= 0 || key == "limit" && n > 500 {
					fail(w, 400)
					return nil
				}
				*dst = n
			}
		}
	}
	rows, err := s.db.QueryContext(r.Context(), `SELECT id,ts,actor,action,detail FROM audit
 WHERE (?1=0 OR id<?1) AND ts>=?2 AND (?3='' OR substr(ts,1,10)<=?3)
 AND (?4='' OR actor=?4 COLLATE NOCASE) AND (?5='' OR action=?5 COLLATE NOCASE)
 AND instr(lower(detail),lower(?6))>0 ORDER BY id DESC LIMIT ?7`,
		before, from, to, q.Get("wer"), q.Get("aktion"), q.Get("q"), limit)
	if err != nil {
		fail(w, 500)
		return nil
	}
	return rows
}

type auditEntry struct {
	ID     int64  `json:"id"`
	TS     string `json:"ts"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Detail string `json:"detail"`
}

func (a *auditEntry) scan(rows *sql.Rows) error {
	return rows.Scan(&a.ID, &a.TS, &a.Actor, &a.Action, &a.Detail)
}

func (s *server) listAudit(w http.ResponseWriter, r *http.Request, p *principal) {
	rows := s.auditRows(w, r, false)
	if rows == nil {
		return
	}
	defer rows.Close()
	list := []auditEntry{}
	for rows.Next() {
		var a auditEntry
		if a.scan(rows) != nil {
			fail(w, 500)
			return
		}
		list = append(list, a)
	}
	if rows.Err() != nil {
		fail(w, 500)
		return
	}
	writeJSON(w, 200, list)
}

func spreadsheetField(v string) string {
	trimmed := strings.TrimSpace(v)
	if trimmed != "" && strings.ContainsAny(trimmed[:1], "=+-@") {
		return "'" + v
	}
	return v
}

func (s *server) exportAudit(w http.ResponseWriter, r *http.Request, p *principal) {
	rows := s.auditRows(w, r, true)
	if rows == nil {
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="protokoll.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte("\xef\xbb\xbf"))
	out := csv.NewWriter(w)
	out.Comma = ';'
	out.Write([]string{"Zeit (UTC)", "Wer", "Aktion", "Details"})
	for rows.Next() {
		var a auditEntry
		if a.scan(rows) != nil || out.Write([]string{spreadsheetField(a.TS), spreadsheetField(a.Actor), spreadsheetField(a.Action), spreadsheetField(a.Detail)}) != nil {
			panic(http.ErrAbortHandler)
		}
	}
	out.Flush()
	if rows.Err() != nil || out.Error() != nil {
		panic(http.ErrAbortHandler)
	}
	s.audit(r.Context(), p.name, "protokoll-export", "")
}

// AuditUpdate hält den Ausgang eines Programmwechsels im Protokoll fest.
func AuditUpdate(ctx context.Context, db *sql.DB, detail string) error {
	return auditTo(ctx, db, "Zentrale", "update", detail)
}
