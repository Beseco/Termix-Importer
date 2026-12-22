package zentrale

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"termix-explorer/internal/termix"
)

// Übernahme aus Termix für Verwalter: Raxoon liest Termix selbst und schickt Server und Ordner hierher.
// Die Zentrale braucht keinen Zugang zu Termix. Geheimnisse (Passwörter, Schlüssel, Passphrasen, Sudo-
// Passwörter …) werden hier nie gelesen: der Body wird in termix.Host entpackt, dessen Geheimnisfelder
// es nicht gibt, und ownHost übernimmt nur die erlaubten Felder – auch wenn der Client sie mitschickt.

const importMaxBody = 20 << 20 // 20 MB

type importRequest struct {
	Hosts   []termix.Host `json:"hosts"`
	Folders []string      `json:"folders"`
	Grants  []ImportGrant `json:"grants"`
}

func (s *server) readImport(w http.ResponseWriter, r *http.Request) (importRequest, bool) {
	var req importRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, importMaxBody))
	// Unbekannte Felder (z. B. Geheimnisse) werden bewusst überlesen und verworfen.
	if err := d.Decode(&req); err != nil || d.Decode(new(any)) != io.EOF {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			failMsg(w, 413, "Die Übernahme ist zu groß (mehr als 20 MB). Bitte weniger Server auf einmal übernehmen.")
		} else {
			failMsg(w, 400, "Die Übernahmedaten sind kein gültiges JSON mit „hosts“ und „folders“.")
		}
		return req, false
	}
	if len(req.Hosts) == 0 && len(req.Folders) == 0 {
		failMsg(w, 400, "Es wurden weder Server noch Ordner übergeben.")
		return req, false
	}
	return req, true
}

// importPlan zeigt, was die Übernahme täte. Schreibt nichts.
func (s *server) importPlan(w http.ResponseWriter, r *http.Request, p *principal) {
	req, ok := s.readImport(w, r)
	if !ok {
		return
	}
	plan, err := PlanTermixImport(r.Context(), s.db, req.Hosts, req.Folders)
	if err != nil {
		failMsg(w, 500, "Die Vorschau konnte nicht erstellt werden.")
		return
	}
	writeJSON(w, 200, plan)
}

// importApply wendet die Übernahme an und legt auf Wunsch Freigaben auf Ordner an (alles in einer Transaktion).
func (s *server) importApply(w http.ResponseWriter, r *http.Request, p *principal) {
	req, ok := s.readImport(w, r)
	if !ok {
		return
	}
	plan, err := PlanTermixImport(r.Context(), s.db, req.Hosts, req.Folders)
	if err != nil {
		failMsg(w, 500, "Die Übernahme konnte nicht vorbereitet werden.")
		return
	}
	res, err := plan.ApplyWithGrants(r.Context(), s.db, p.name, req.Grants)
	if err != nil {
		var ue *importUserError
		if errors.As(err, &ue) {
			failMsg(w, 400, ue.Error()+" Es wurde nichts übernommen.")
		} else {
			failMsg(w, 500, "Die Übernahme ist fehlgeschlagen. Es wurde nichts übernommen.")
		}
		return
	}
	writeJSON(w, 200, map[string]any{"result": res, "plan": plan})
}
