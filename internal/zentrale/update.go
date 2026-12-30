package zentrale

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"time"

	"termix-explorer/internal/zentraleupdate"
)

// Update-Paket hochladen (nur Admins). Die Zentrale prüft es und legt es für den Starter bereit; der sichert,
// wechselt und kehrt notfalls zurück (cmd/raxoon-starter). Wer hier etwas einspielen könnte, das nicht von uns
// unterschrieben ist, könnte beliebige Programme auf dem Server ausführen: Angenommen wird nur über Store.Accept.

const msgOccupied = "Es läuft gerade eine Wiederherstellung oder ein anderes Update. Bitte später noch einmal versuchen."

func (s *server) updateRoutes(mux *http.ServeMux, v string) {
	mux.HandleFunc("GET "+v+"admin/update", s.adminOnly(s.updateStatus))
	mux.HandleFunc("POST "+v+"admin/update/check", s.updateAdmin(s.updateCheck))
	mux.HandleFunc("POST "+v+"admin/update", s.updateAdmin(s.updateUpload))
}

// updateAdmin ist adminOnly, hält aber auch den abgewiesenen Versuch im Protokoll fest.
func (s *server) updateAdmin(h handler) http.HandlerFunc {
	return s.authed(func(w http.ResponseWriter, r *http.Request, p *principal) {
		if !p.admin {
			s.auditUpload(r, p, "update-abgelehnt", "kein Admin der Zentrale")
			fail(w, 403)
			return
		}
		if s.cfg.DataDir == "" {
			failMsg(w, 501, "Updates sind in dieser Zentrale nicht eingerichtet (kein Datenverzeichnis).")
			return
		}
		h(w, r, p)
	})
}

// updateStatus: laufende Version, ob gerade gewechselt wird, und der Ausgang des letzten Wechsels.
func (s *server) updateStatus(w http.ResponseWriter, r *http.Request, p *principal) {
	out := map[string]any{"version": s.version(), "ready": s.cfg.DataDir != "" && len(s.cfg.UpdateKey) > 0, "busy": false, "last": nil}
	if s.cfg.DataDir != "" {
		store := zentraleupdate.NewStore(s.cfg.DataDir)
		// Reihenfolge: Der Starter schreibt das Ergebnis, bevor er ein abgelehntes Paket entfernt.
		out["busy"] = store.Busy()
		if o, ok := store.LastOutcome(); ok {
			out["last"] = o
		}
	}
	writeJSON(w, 200, out)
}

// updateCheck bekommt nur den Anfang des Pakets (HeadSize) und sagt, welche Version darin steckt.
func (s *server) updateCheck(w http.ResponseWriter, r *http.Request, p *principal) {
	if zentraleupdate.NewStore(s.cfg.DataDir).Busy() {
		failMsg(w, 423, zentraleupdate.ErrBusy.Error()+".")
		return
	}
	body := &notedReader{r: http.MaxBytesReader(w, r.Body, zentraleupdate.HeadSize)}
	h, err := zentraleupdate.Check(body, s.cfg.UpdateKey, s.cfg.Version)
	if err != nil {
		s.refuseUpdate(w, r, p, h, body.err, err)
		return
	}
	writeJSON(w, 200, map[string]string{"version": h.Version, "current": s.version()})
}

func (s *server) updateUpload(w http.ResponseWriter, r *http.Request, p *principal) {
	if !s.restoreMu.TryLock() {
		s.auditUpload(r, p, "update-abgelehnt", "es läuft schon etwas anderes")
		failMsg(w, 423, msgOccupied)
		return
	}
	defer s.restoreMu.Unlock()
	rc := http.NewResponseController(w)
	rc.SetReadDeadline(time.Now().Add(15 * time.Minute))
	rc.SetWriteDeadline(time.Now().Add(16 * time.Minute))

	body := &notedReader{r: http.MaxBytesReader(w, r.Body, zentraleupdate.MaxPackage)}
	h, err := zentraleupdate.NewStore(s.cfg.DataDir).Accept(body, s.cfg.UpdateKey, s.cfg.Version)
	if err != nil {
		if body.err == nil {
			// Den Rest noch annehmen (durch MaxBytesReader begrenzt): Sonst schließt die Verbindung,
			// während der Client noch sendet, und die Antwort kommt abgeschnitten an.
			io.Copy(io.Discard, body.r)
		}
		s.refuseUpdate(w, r, p, h, body.err, err)
		return
	}
	// Ab jetzt hält der Starter diese Zentrale jeden Moment an; die Antwort geht dabei noch hinaus.
	s.auditUpload(r, p, "update-hochgeladen", s.version()+" → "+h.Version)
	s.logf("Update-Paket %s von %s angenommen", h.Version, p.name)
	writeJSON(w, 202, map[string]string{"version": h.Version, "current": s.version()})
}

// auditUpload protokolliert ohne Abbruch durch den Client, sonst fehlte gerade bei getrennter Verbindung der Eintrag.
func (s *server) auditUpload(r *http.Request, p *principal, action, detail string) {
	s.audit(context.WithoutCancel(r.Context()), p.name, action, detail)
}

// refuseUpdate antwortet mit dem Grund und hält den Versuch fest. broken ist ein Fehler beim Empfangen.
func (s *server) refuseUpdate(w http.ResponseWriter, r *http.Request, p *principal, h zentraleupdate.Header, broken, err error) {
	code, msg := 422, err.Error()+"."
	var pe *fs.PathError
	var le *os.LinkError
	var big *http.MaxBytesError
	switch {
	case errors.As(broken, &big):
		code, msg = 413, "Die Datei ist zu groß für ein Update-Paket."
	case broken != nil:
		code, msg = 400, "Das Update-Paket wurde nicht vollständig übertragen."
	case errors.Is(err, zentraleupdate.ErrBusy):
		code = 423
	case errors.As(err, &pe), errors.As(err, &le):
		s.logf("Update-Paket nicht gespeichert: %v", err)
		code, msg = 500, "Das Update-Paket konnte auf dem Server nicht gespeichert werden. Ist dort noch Speicherplatz frei?"
	}
	detail := msg
	if h.Version != "" {
		detail = "Version " + h.Version + ": " + msg
	}
	s.auditUpload(r, p, "update-abgelehnt", detail)
	failMsg(w, code, msg+" Es wurde nichts verändert.")
}

// notedReader merkt sich einen Lesefehler, damit eine abgebrochene Übertragung nicht als beschädigtes Paket gilt.
type notedReader struct {
	r   io.Reader
	err error
}

func (n *notedReader) Read(b []byte) (int, error) {
	k, err := n.r.Read(b)
	if err != nil && err != io.EOF {
		n.err = err
	}
	return k, err
}
