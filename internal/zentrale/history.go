package zentrale

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

// change sagt, wer einen Server wann angelegt oder geändert hat.
type change struct {
	By string `json:"by"`
	At string `json:"at"` // UTC, RFC 3339
}

// hostHistory liefert nur Anlegen und letzte Änderung genau dieses Servers. Wer ihn sehen darf,
// darf auch das sehen; das übrige Protokoll bleibt den Admins vorbehalten.
func (s *server) hostHistory(w http.ResponseWriter, r *http.Request, p *principal) {
	h, ok := s.oneHost(w, r, p)
	if !ok {
		return
	}
	var out struct {
		Created  *change `json:"created,omitempty"`
		Changed  *change `json:"changed,omitempty"`
		Imported bool    `json:"imported"` // aus Termix übernommen: Dazu steht im Protokoll kein einzelner Server
	}
	var err error
	if out.Created, err = s.hostChange(r.Context(), "host-anlegen", h.ID); err == nil {
		out.Changed, err = s.hostChange(r.Context(), "host-ändern", h.ID)
	}
	if err == nil && out.Created == nil {
		err = s.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM import_map WHERE host_id=?)`, h.ID).Scan(&out.Imported)
	}
	if err != nil {
		fail(w, 500)
		return
	}
	writeJSON(w, 200, out)
}

// hostChange sucht den neuesten Eintrag. Die Einträge beginnen mit der Nummer des Servers und
// einem Leerzeichen; Nummern werden nie neu vergeben (AUTOINCREMENT).
func (s *server) hostChange(ctx context.Context, action string, id int) (*change, error) {
	var c change
	err := s.db.QueryRowContext(ctx, `SELECT actor,ts FROM audit WHERE action=? AND instr(detail,?)=1 ORDER BY id DESC LIMIT 1`,
		action, strconv.Itoa(id)+" ").Scan(&c.By, &c.At)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
