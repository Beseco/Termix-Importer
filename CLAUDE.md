# Termix Explorer



## Arbeitsweise mit Klaus
- Der Projektplan steht in `PLAN.md`. Aufgaben dort abhaken bzw. den Status-Tag ändern.
- Größere Änderungen auf einem Branch `klaus/<kurzbeschreibung>`; Merge nach `main` nur nach Freigabe.
- Wenn ein Test durch den User nötig ist: konkrete Checkliste ausgeben und auf Antwort warten.

## Projektwissen
- **Technik:** Go 1.26 + Wails 2.17 + React/Vite (Fluent UI 2). Windows-Programm (`TermixExplorer.exe`); Quellcode liegt im Hauptordner (`app.go`, `internal/`, `frontend/`, `cmd/termix-sync`). Versionsnummer in `app.go` und `wails.json`.
- **Sprache:** Deutsch (Oberfläche, Doku, Commit-Nachrichten, Logbuch).
- **Alte Version:** Termix Importer 1.x (Python) wurde entfernt, liegt im Tag `v1-final`.
- **Releases** nur durch den Menschen: Tag `v2.*` pushen → GitHub-Action baut die EXE. Die Update-Adressen (`git.lrafs.net/beubl/Termix-Explorer`, GitHub `Beseco/Termix-Importer`) und die Versionsnummer nicht eigenmächtig ändern – laufende Explorer suchen dort. Tags nie selbst pushen.
- **git.lrafs.net** ist intern und von der Klaus-VM aus nicht erreichbar.
- **Frontend bauen:** `cd frontend && npm ci && npm run build`.
- **Go-Tests nur per Docker** (das Hauptpaket braucht Windows/WebKit und baut unter Linux nicht, nur `./internal/...`):
  `docker run --rm --volumes-from klaus -w /projects/termix-explorer golang:1.26 sh -c "mkdir -p frontend/dist && touch frontend/dist/index.html && go test ./internal/..."`
  `frontend/dist` danach nicht committen (steht in `.gitignore`).
