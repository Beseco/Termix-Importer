package zentrale

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"html/template"
	"net"
	"net/http"
)

// Name und Version der Zentrale sind ohne Anmeldung sichtbar (Statusseite im Browser und
// GET /api/v1/info für Raxoon). Mehr darf hier nie stehen: keine Benutzer, Server, Pfade,
// Anmeldewege oder Laufzeiten.

const infoName = "Raxoon-Zentrale"

//go:embed logo.png
var logoPNG []byte

var statusPage = template.Must(template.New("status").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Raxoon-Zentrale</title>
<style>
:root{color-scheme:light dark}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#f4f7f7;color:#1b2b2b;font:16px/1.5 "Segoe UI",system-ui,sans-serif}
main{background:#fff;border:1px solid #d7e1e1;border-radius:12px;padding:32px 48px;text-align:center}
h1{font-size:20px;margin:12px 0 4px}
p{margin:4px 0}
.dot{display:inline-block;width:10px;height:10px;border-radius:5px;background:#16a34a;margin-right:8px}
@media(prefers-color-scheme:dark){body{background:#0b1d1d;color:#e8f0f0}main{background:#122828;border-color:#24403f}}
</style>
</head>
<body>
<main>
<img src="{{.Logo}}" alt="" width="96" height="96">
<h1><span class="dot"></span>Raxoon-Zentrale läuft</h1>
<p>Version {{.Version}}</p>
</main>
</body>
</html>
`))

func (s *server) version() string {
	if s.cfg.Version == "" {
		return "unbekannt"
	}
	return s.cfg.Version
}

func (s *server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"name": infoName, "version": s.version()})
}

// handleHealth beantwortet dem Starter im selben Container, ob die Zentrale samt Datenbank arbeitet.
// Von außen gibt es den Weg nicht.
func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !IsLocal(r) {
		fail(w, 404)
		return
	}
	for _, t := range append([]string{"policy", "credentials"}, requiredTables...) {
		var n int
		if err := s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM "`+t+`"`).Scan(&n); err != nil {
			s.logf("Selbstprüfung: Tabelle %s nicht lesbar: %v", t, err)
			fail(w, 503)
			return
		}
	}
	writeJSON(w, 200, map[string]string{"version": s.version()})
}

// IsLocal: Die Anfrage kommt aus dem Container selbst (Docker reicht fremde über seine Netzadresse herein).
func IsLocal(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback()
}

// statusHandler liefert die Statusseite: nur Anzeige, ohne Skripte, Formulare und Verweise.
func (s *server) statusHandler() http.HandlerFunc {
	var page bytes.Buffer
	err := statusPage.Execute(&page, map[string]any{
		"Logo":    template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(logoPNG)),
		"Version": s.version(),
	})
	return func(w http.ResponseWriter, r *http.Request) {
		if err != nil {
			fail(w, 500)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		w.Write(page.Bytes())
	}
}
